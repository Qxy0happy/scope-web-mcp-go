package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"scope-web-mcp/internal/config"
)

// SearchCustomAPI searches via a configured custom search API.
func SearchCustomAPI(query string, apiName string, apiConf CustomSearchAPIConf, maxResults int) (string, []SearchResult, error) {
	enabled := apiConf.Enabled
	if enabled != nil && !*enabled {
		return "", nil, fmt.Errorf("custom_api %s: disabled", apiName)
	}
	generalEnabled := apiConf.GeneralSearchEnabled
	if generalEnabled != nil && !*generalEnabled {
		return "", nil, fmt.Errorf("custom_api %s: general_search disabled", apiName)
	}

	apiURL := apiConf.URL
	if apiURL == "" {
		return "", nil, fmt.Errorf("custom_api %s: url not configured", apiName)
	}
	// Replace {query} placeholder
	apiURL = strings.ReplaceAll(apiURL, "{query}", urlQueryEscape(query))
	if strings.Contains(apiURL, "{apikey}") {
		apiURL = strings.ReplaceAll(apiURL, "{apikey}", apiConf.APIKey)
	}

	method := strings.ToUpper(config.CoalesceStrings(apiConf.Method, "GET"))
	var bodyReader io.Reader
	contentType := apiConf.ContentType
	if method == "POST" {
		bodyTmpl := apiConf.BodyTemplate
		if bodyTmpl != "" {
			bodyStr := strings.ReplaceAll(bodyTmpl, "{query}", query)
			if strings.Contains(bodyStr, "{apikey}") {
				bodyStr = strings.ReplaceAll(bodyStr, "{apikey}", apiConf.APIKey)
			}
			bodyReader = strings.NewReader(bodyStr)
			if contentType == "" {
				contentType = "application/json"
			}
		}
	}

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(method, apiURL, bodyReader)
	if err != nil {
		return "", nil, fmt.Errorf("custom_api %s: %w", apiName, err)
	}
	h := searchHeaders("en")
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	// API key as header
	if apiConf.APIKeyHeader != "" && apiConf.APIKey != "" {
		h.Set(apiConf.APIKeyHeader, apiConf.APIKey)
	}
	req.Header = h

	// API key as query param
	if apiConf.APIKeyParam != "" && apiConf.APIKey != "" {
		q := req.URL.Query()
		q.Set(apiConf.APIKeyParam, apiConf.APIKey)
		req.URL.RawQuery = q.Encode()
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("custom_api %s: %w", apiName, err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)

	// Validate response code
	if apiConf.ExpectedCode > 0 && resp.StatusCode != apiConf.ExpectedCode {
		return "", nil, fmt.Errorf("custom_api %s: response code=%d, expected=%d", apiName, resp.StatusCode, apiConf.ExpectedCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("custom_api %s: status=%d", apiName, resp.StatusCode)
	}

	// Parse JSON
	var payload any
	if err := json.Unmarshal(bodyBytes, &payload); err != nil {
		return "", nil, fmt.Errorf("custom_api %s: json parse: %w", apiName, err)
	}

	results := normalizeCustomAPIResults(payload, apiConf, maxResults)
	if len(results) == 0 {
		return "", nil, fmt.Errorf("custom_api %s: empty_results", apiName)
	}
	return "custom:" + apiName, results, nil
}

// normalizeCustomAPIResults extracts search results from a JSON payload.
func normalizeCustomAPIResults(payload any, spec CustomSearchAPIConf, maxResults int) []SearchResult {
	resultsPath := config.CoalesceStrings(spec.ResultsPath, "results", "items", "data.results")
	rawResults := getByDotPath(payload, resultsPath)
	if rawResults == nil {
		return nil
	}

	// Coerce to list
	var items []any
	switch v := rawResults.(type) {
	case []any:
		items = v
	case []map[string]any:
		for _, m := range v {
			items = append(items, m)
		}
	case map[string]any:
		// Try common sub-keys
		for _, key := range []string{"items", "Items", "results", "Results"} {
			if sub, ok := v[key]; ok {
				if subSlice, ok := sub.([]any); ok {
					items = subSlice
					break
				}
			}
		}
	}

	titlePaths := strings.Split(config.CoalesceStrings(spec.TitlePath, "title", "Title", "name", "Name"), ",")
	urlPaths := strings.Split(config.CoalesceStrings(spec.URLPath, "url", "Url", "URL", "link", "Link"), ",")
	snippetPaths := strings.Split(config.CoalesceStrings(spec.SnippetPath, "snippet", "Snippet", "description", "Description", "content", "Content"), ",")

	var results []SearchResult
	for _, item := range items {
		if len(results) >= maxResults {
			break
		}
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		title := findFirstString(itemMap, titlePaths)
		url := findFirstString(itemMap, urlPaths)
		snippet := findFirstString(itemMap, snippetPaths)
		if title == "" || url == "" {
			continue
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     strings.TrimSpace(url),
			Snippet: cleanText(snippet),
		})
	}
	return results
}

// getByDotPath navigates a nested JSON structure via dot-separated path.
func getByDotPath(data any, path string) any {
	if path == "" {
		return data
	}
	parts := strings.Split(path, ".")
	current := data
	for _, part := range parts {
		switch v := current.(type) {
		case map[string]any:
			current = v[part]
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(v) {
				return nil
			}
			current = v[idx]
		default:
			return nil
		}
		if current == nil {
			return nil
		}
	}
	return current
}

// findFirstString searches a map for the first non-empty string matching any candidate key.
func findFirstString(m map[string]any, keys []string) string {
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

// urlQueryEscape is a helper for URL encoding.
func urlQueryEscape(s string) string {
	return url.PathEscape(s)
}
