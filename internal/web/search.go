package web

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// SearchBackendCooldown tracks cooldown state for search backends.
type SearchBackendCooldown struct {
	mu       sync.Mutex
	entries  map[string]*backendCooldownEntry
}

type backendCooldownEntry struct {
	Until    time.Time
	Reason   string
	Failures int
}

var globalCooldown = &SearchBackendCooldown{entries: make(map[string]*backendCooldownEntry)}

// ProviderBackendName returns the backend name for a normalized provider.
func ProviderBackendName(provider string) string {
	norm := NormalizeSearchProviderName(provider)
	if _, ok := customAPIs[norm]; ok {
		return "custom:" + norm
	}
	if norm == "duckduckgo" {
		return "duckduckgo_html"
	}
	return norm
}

// SearchResultRaw is the intermediate response format from search_web.
type SearchResultRaw struct {
	OK            bool           `json:"ok"`
	Query         string         `json:"query"`
	Backend       string         `json:"backend"`
	StatusSummary string         `json:"status_summary"`
	Results       []SearchResult `json:"results"`
	Error         string         `json:"error,omitempty"`
	FallbackReason string        `json:"fallback_reason,omitempty"`
}

// SearchWeb is the main search entry point. It tries configured providers in order.
func SearchWeb(
	query string,
	maxResults int,
	region string,
	language string,
	domains []string,
	config GlobalWebConfig,
) SearchResultRaw {
	query = cleanText(query)
	if query == "" {
		return SearchResultRaw{
			OK:    false,
			Query: query,
			Error: "query 不能为空",
		}
	}
	if maxResults < 1 {
		maxResults = 5
	}
	if maxResults > config.MaxSearchResults && config.MaxSearchResults > 0 {
		maxResults = config.MaxSearchResults
	}

	providers := config.SearchProviders
	if len(providers) == 0 {
		providers = DefaultSearchProviders
	}
	normalizedDomains := normalizeDomains(domains)
	providerQuery := queryWithDomainHints(query, normalizedDomains)
	providerResultLimit := maxResults
	if len(normalizedDomains) > 0 && maxResults*3 > providerResultLimit {
		providerResultLimit = maxResults * 3
	}

	var lastError string
	var fallbackReason string

	for _, provider := range providers {
		backend := ProviderBackendName(provider)
		normProvider := NormalizeSearchProviderName(provider)

		// Check cooldown
		if cooldown := globalCooldown.Status(backend); cooldown != "" {
			fallbackReason = fmt.Sprintf("%s skipped: %s", backend, cooldown)
			continue
		}

		results, err := searchWithProvider(normProvider, providerQuery, providerResultLimit, region, language, config)
		if err != nil {
			lastError = fmt.Sprintf("%s: %v", backend, err)
			globalCooldown.Record(backend, err, config.SearchBackendCooldownSeconds)
			if fallbackReason == "" {
				fallbackReason = lastError
			}
			continue
		}

		// Success — clear cooldown
		globalCooldown.Clear(backend)

		// Domain filter
		if len(normalizedDomains) > 0 {
			var filtered []SearchResult
			for _, r := range results {
				if domainMatchesResult(r.URL, normalizedDomains) {
					filtered = append(filtered, r)
				}
			}
			results = filtered
		}

		// Trim to max
		if len(results) > maxResults {
			results = results[:maxResults]
		}

		return SearchResultRaw{
			OK:            true,
			Query:         query,
			Backend:       backend,
			StatusSummary: fmt.Sprintf("search complete: %d results from %s", len(results), backend),
			Results:       results,
		}
	}

	return SearchResultRaw{
		OK:             false,
		Query:          query,
		Backend:        ProviderBackendName(providers[len(providers)-1]),
		StatusSummary:  "search failed: all configured backends failed",
		Error:          lastError,
		FallbackReason: fallbackReason,
	}
}

// searchWithProvider dispatches to the correct backend.
func searchWithProvider(provider, query string, maxResults int, region, language string, config GlobalWebConfig) ([]SearchResult, error) {
	switch provider {
	case "duckduckgo":
		_, results, err := SearchDuckDuckGo(query, region, language, maxResults)
		return results, err
	case "bing":
		_, results, err := SearchBing(query, language, maxResults)
		return results, err
	case "bing_cn":
		_, results, err := SearchBingCN(query, language, maxResults)
		return results, err
	case "searxng":
		_, results, err := SearchSearXNG(query, config.SearxngBaseURL, language, maxResults)
		return results, err
	case "mojeek":
		_, results, err := SearchMojeek(query, language, maxResults)
		return results, err
	default:
		if strings.HasPrefix(provider, "custom:") {
			name := strings.TrimPrefix(provider, "custom:")
			apiConf, ok := config.CustomSearchAPIs[name]
			if !ok {
				return nil, fmt.Errorf("custom search api not configured: %s", name)
			}
			_, results, err := SearchCustomAPI(query, name, apiConf, maxResults)
			return results, err
		}
		return nil, fmt.Errorf("unsupported search provider: %s", provider)
	}
}

// Cooldown management

func (c *SearchBackendCooldown) Status(backend string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[backend]
	if !ok {
		return ""
	}
	if time.Now().Before(entry.Until) {
		return fmt.Sprintf("cooldown %s remaining", time.Until(entry.Until).Round(time.Second))
	}
	delete(c.entries, backend)
	return ""
}

func (c *SearchBackendCooldown) Record(backend string, err error, baseSeconds int) {
	if baseSeconds <= 0 {
		baseSeconds = 60
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[backend]
	if !ok {
		entry = &backendCooldownEntry{Failures: 0}
		c.entries[backend] = entry
	}
	entry.Failures++
	cooldown := baseSeconds * (1 << (entry.Failures - 1))
	if cooldown > 300 {
		cooldown = 300
	}
	entry.Until = time.Now().Add(time.Duration(cooldown) * time.Second)
	entry.Reason = fmt.Sprintf("%v", err)
}

func (c *SearchBackendCooldown) Clear(backend string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, backend)
}

// normalizeDomains normalizes domain strings.
func normalizeDomains(domains []string) []string {
	var out []string
	for _, d := range domains {
		d = strings.TrimSpace(strings.ToLower(d))
		d = strings.TrimPrefix(d, "*.")
		if d != "" {
			out = append(out, d)
		}
	}
	return out
}

// queryWithDomainHints appends site: filters to a query.
func queryWithDomainHints(query string, domains []string) string {
	if len(domains) == 0 {
		return query
	}
	var siteClauses []string
	for _, d := range domains {
		siteClauses = append(siteClauses, "site:"+d)
	}
	return query + " (" + strings.Join(siteClauses, " OR ") + ")"
}

// domainMatchesResult checks if a result URL matches any domain filter.
func domainMatchesResult(resultURL string, domains []string) bool {
	resultURL = strings.ToLower(resultURL)
	for _, d := range domains {
		if strings.Contains(resultURL, d) {
			return true
		}
	}
	return false
}

// customAPIs is a registry of available custom search API names for lookup.
var customAPIs = map[string]bool{}
