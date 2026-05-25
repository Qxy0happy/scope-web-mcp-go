package web

import (
	"time"
)

// SearchResult represents a single web search result.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// FetchTarget holds resolved fetch connection parameters.
type FetchTarget struct {
	URL           string `json:"url"`
	ConnectURL    string `json:"connect_url"`
	ConnectHost   string `json:"connect_host"`
	Hostname      string `json:"hostname"`
	HostHeader    string `json:"host_header"`
	RequestTarget string `json:"request_target"`
}

// BrowseRef is a lightweight reference to a previously returned search result.
type BrowseRef struct {
	RefID     string    `json:"ref_id"`
	Kind      string    `json:"kind"`
	URL       string    `json:"url"`
	Title     string    `json:"title,omitempty"`
	Snippet   string    `json:"snippet,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// BrowseSession manages time-limited references to search results.
type BrowseSession struct {
	ttlSeconds int
	maxEntries int
	counter    int
	entries    []*BrowseRef // sorted by recency (newest first)
}

// NewBrowseSession creates a fresh browse session.
func NewBrowseSession(ttlSeconds, maxEntries int) *BrowseSession {
	if ttlSeconds < 1 {
		ttlSeconds = 1800
	}
	if maxEntries < 1 {
		maxEntries = 200
	}
	return &BrowseSession{
		ttlSeconds: ttlSeconds,
		maxEntries: maxEntries,
	}
}

func (s *BrowseSession) prune(now time.Time) {
	alive := make([]*BrowseRef, 0, len(s.entries))
	for _, ref := range s.entries {
		if now.Sub(ref.CreatedAt) <= time.Duration(s.ttlSeconds)*time.Second {
			alive = append(alive, ref)
		}
	}
	// Trim to max
	if len(alive) > s.maxEntries {
		alive = alive[len(alive)-s.maxEntries:]
	}
	s.entries = alive
}

// Add inserts a new ref and returns its ref_id.
func (s *BrowseSession) Add(kind, url, title, snippet string) string {
	now := time.Now()
	s.prune(now)
	s.counter++
	refID := "ccweb-" + kind + "-" + itoa(s.counter)
	s.entries = append([]*BrowseRef{{
		RefID:     refID,
		Kind:      kind,
		URL:       url,
		Title:     cleanText(title),
		Snippet:   cleanText(snippet),
		CreatedAt: now,
	}}, s.entries...)
	s.prune(now)
	return refID
}

// Get retrieves a ref by ID, or nil.
func (s *BrowseSession) Get(refID string) *BrowseRef {
	if refID == "" {
		return nil
	}
	s.prune(time.Now())
	for _, ref := range s.entries {
		if ref.RefID == refID {
			return ref
		}
	}
	return nil
}

// FindByURL finds the most recent ref matching the URL.
func (s *BrowseSession) FindByURL(url string) *BrowseRef {
	if url == "" {
		return nil
	}
	s.prune(time.Now())
	for _, ref := range s.entries {
		if resultMatchesTargetURL(ref.URL, url) {
			return ref
		}
	}
	return nil
}

// GlobalWebConfig holds all configuration for the web module.
type GlobalWebConfig struct {
	AllowedModelPatterns           []string                       `json:"allowed_model_patterns"`
	SearchProvider                 string                         `json:"search_provider"`
	SearchProviders                []string                       `json:"search_providers"`
	CustomSearchAPIs               map[string]CustomSearchAPIConf `json:"custom_search_apis,omitempty"`
	AllowFetchURLForClaude         bool                           `json:"allow_fetch_url_for_claude"`
	BlockNativeWebForAllowedModels bool                           `json:"block_native_web_for_allowed_models"`
	SearxngBaseURL                 string                         `json:"searxng_base_url"`
	PreferTechnicalSources         bool                           `json:"prefer_technical_sources"`
	DefaultFetchChars              int                            `json:"default_fetch_chars"`
	MaxFetchChars                  int                            `json:"max_fetch_chars"`
	MaxSearchResults               int                            `json:"max_search_results"`
	MaxBriefSources                int                            `json:"max_brief_sources"`
	BriefCharsPerSource            int                            `json:"brief_chars_per_source"`
	EnableJinaFallback             bool                           `json:"enable_jina_fallback"`
	JinaMinChars                   int                            `json:"jina_min_chars"`
	EnableFetchSearchFallback      bool                           `json:"enable_fetch_search_fallback"`
	FetchSearchFallbackDomains     []string                       `json:"fetch_search_fallback_domains,omitempty"`
	FetchSearchFallbackProviders   []string                       `json:"fetch_search_fallback_providers,omitempty"`
	FetchSearchFallbackMode        string                         `json:"fetch_search_fallback_mode"`
	MaxFetchSearchFallbackResults  int                            `json:"max_fetch_search_fallback_results"`
	AllowPrivateNetworks           bool                           `json:"allow_private_networks"`
	CacheTTLSeconds                int                            `json:"cache_ttl_seconds"`
	SearchCacheTTLSeconds          int                            `json:"search_cache_ttl_seconds"`
	SearchBackendCooldownSeconds   int                            `json:"search_backend_cooldown_seconds"`
	SearchCooldownEmptyResults     bool                           `json:"search_cooldown_empty_results"`
	SearchParallelEnabled          bool                           `json:"search_parallel_enabled"`
	SearchParallelMaxBackends      int                            `json:"search_parallel_max_backends"`
	TrustTunFakeIPDNS              bool                           `json:"trust_tun_fake_ip_dns"`
	CacheDir                       string                         `json:"cache_dir"`
	TrustedProxyDomains            []string                       `json:"trusted_proxy_domains,omitempty"`
	BriefConcurrency               int                            `json:"brief_concurrency"`
	DedupeDomains                  bool                           `json:"dedupe_domains"`
	EnablePDFExtract               bool                           `json:"enable_pdf_extract"`
}

// CustomSearchAPIConf holds config for a custom search API backend.
type CustomSearchAPIConf struct {
	URL                  string `json:"url"`
	APIKey               string `json:"api_key,omitempty"`
	SearchParam          string `json:"search_param"`
	APIKeyParam          string `json:"api_key_param,omitempty"`
	APIKeyHeader         string `json:"api_key_header,omitempty"`
	ResultsPath          string `json:"results_path,omitempty"`
	TitlePath            string `json:"title_path,omitempty"`
	URLPath              string `json:"url_path,omitempty"`
	SnippetPath          string `json:"snippet_path,omitempty"`
	MessagePath          string `json:"message_path,omitempty"`
	Method               string `json:"method,omitempty"`
	ContentType          string `json:"content_type,omitempty"`
	BodyTemplate         string `json:"body_template,omitempty"`
	ResponseCodePath     string `json:"response_code_path,omitempty"`
	ExpectedCode         int    `json:"expected_code,omitempty"`
	Enabled              *bool  `json:"enabled,omitempty"`
	MaxResults           int    `json:"max_results,omitempty"`
	GeneralSearchEnabled *bool  `json:"general_search_enabled,omitempty"`
}

// DefaultConfig returns the default configuration.
func DefaultConfig() GlobalWebConfig {
	return GlobalWebConfig{
		AllowedModelPatterns:           []string{"deepseek"},
		SearchProvider:                 "duckduckgo",
		SearchProviders:                []string{"duckduckgo", "bing", "bing_cn"},
		AllowFetchURLForClaude:         false,
		BlockNativeWebForAllowedModels: true,
		PreferTechnicalSources:         true,
		DefaultFetchChars:              10_000,
		MaxFetchChars:                  60_000,
		MaxSearchResults:               10,
		MaxBriefSources:                3,
		BriefCharsPerSource:            2_500,
		EnableJinaFallback:             true,
		JinaMinChars:                   300,
		EnableFetchSearchFallback:      false,
		FetchSearchFallbackMode:        "exact_or_candidates",
		MaxFetchSearchFallbackResults:  3,
		AllowPrivateNetworks:           false,
		CacheTTLSeconds:                1800,
		SearchCacheTTLSeconds:          300,
		SearchBackendCooldownSeconds:   60,
		SearchCooldownEmptyResults:     true,
		SearchParallelEnabled:          false,
		SearchParallelMaxBackends:      2,
		TrustTunFakeIPDNS:              false,
		CacheDir:                       "",
		BriefConcurrency:               3,
		DedupeDomains:                  true,
		EnablePDFExtract:               false,
	}
}

// NormalizeSearchProviderName normalizes a provider name.
func NormalizeSearchProviderName(provider string) string {
	switch provider {
	case "ddg", "duckduckgo_html", "duckduckgo":
		return "duckduckgo"
	case "bingcn", "bing_china", "bing_cn":
		return "bing_cn"
	case "mojeek_html", "mojeek":
		return "mojeek"
	default:
		return provider
	}
}

// DefaultSearchProviders is the default list of search providers.
var DefaultSearchProviders = []string{"duckduckgo", "bing", "bing_cn"}

// Helper: int to string without fmt dependency in low-level pkg
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := make([]byte, 0, 10)
	for n > 0 {
		buf = append(buf, byte('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}

func cleanText(s string) string {
	// Simple whitespace collapse
	out := make([]byte, 0, len(s))
	prevSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			if !prevSpace {
				out = append(out, ' ')
				prevSpace = true
			}
		} else {
			out = append(out, c)
			prevSpace = false
		}
	}
	return string(out)
}

func resultMatchesTargetURL(refURL, targetURL string) bool {
	// Simple substring match for ref lookup
	return refURL == targetURL
}
