package web

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	duckduckgoHTMLURL = "https://html.duckduckgo.com/html/"
	duckduckgoLiteURL = "https://lite.duckduckgo.com/lite/"
)

// searchUserAgents is rotated through to reduce bot detection.
var searchUserAgents = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:125.0) Gecko/20100101 Firefox/125.0",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 14_4) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
}

// searchHeaders builds headers for search requests.
func searchHeaders(language string) http.Header {
	h := http.Header{}
	seed := time.Now().UnixMilli()
	ua := searchUserAgents[int(seed)%len(searchUserAgents)]
	h.Set("User-Agent", ua)
	h.Set("Accept-Language", languageOr(language, "zh-cn"))
	h.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	h.Set("Referer", "https://duckduckgo.com/")
	return h
}

func languageOr(lang, def string) string {
	if lang != "" {
		return lang
	}
	return def
}

// decodeDuckDuckGoURL extracts the real URL from DDG's redirect wrapper.
func decodeDuckDuckGoURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	hostname := strings.ToLower(parsed.Hostname())
	if !strings.Contains(hostname, "duckduckgo.com") || !strings.HasPrefix(parsed.Path, "/l/") {
		return rawURL
	}
	uddg := parsed.Query().Get("uddg")
	if uddg != "" {
		if decoded, err := url.QueryUnescape(uddg); err == nil {
			return decoded
		}
	}
	return rawURL
}

// normalizeDuckDuckGoResults parses the DDG HTML endpoint results.
func normalizeDuckDuckGoResults(htmlBody string, maxResults int) []SearchResult {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}
	var results []SearchResult
	doc.Find("a.result__a").EachWithBreak(func(i int, s *goquery.Selection) bool {
		if len(results) >= maxResults {
			return false
		}
		title := strings.TrimSpace(s.Text())
		href, _ := s.Attr("href")
		if title == "" || href == "" {
			return true
		}
		// Find snippet
		snippet := ""
		parent := s.ParentsFiltered(`[class*="result"]`).First()
		if parent.Length() > 0 {
			snippet = strings.TrimSpace(parent.Find(".result__snippet").First().Text())
		}
		if snippet == "" {
			snippet = strings.TrimSpace(s.Parent().Find(".result__snippet").First().Text())
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     decodeDuckDuckGoURL(href),
			Snippet: cleanText(snippet),
		})
		return true
	})
	return results
}

// normalizeDuckDuckGoLiteResults parses the DDG Lite endpoint results.
func normalizeDuckDuckGoLiteResults(htmlBody string, maxResults int) []SearchResult {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}
	var results []SearchResult
	seen := make(map[string]bool)

	doc.Find("a[href]").EachWithBreak(func(i int, s *goquery.Selection) bool {
		if len(results) >= maxResults {
			return false
		}
		href, _ := s.Attr("href")
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "javascript:") {
			return true
		}
		if !strings.Contains(href, "/l/?") && !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "https://") {
			return true
		}
		absURL := resolveURL("https://lite.duckduckgo.com", href)
		decoded := decodeDuckDuckGoURL(absURL)
		if !strings.HasPrefix(decoded, "http://") && !strings.HasPrefix(decoded, "https://") {
			return true
		}
		if seen[decoded] {
			return true
		}
		seen[decoded] = true

		title := strings.TrimSpace(s.Text())
		snippet := ""
		parent := s.Parent()
		if parent.Length() > 0 {
			snippet = strings.TrimSpace(parent.Text())
			// Remove the link text from snippet
			snippet = strings.TrimPrefix(snippet, title)
			snippet = strings.TrimSpace(snippet)
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     decoded,
			Snippet: cleanText(snippet),
		})
		return true
	})
	return results
}

// duckduckgoChallengeReason checks if DDG returned a challenge page.
func duckduckgoChallengeReason(statusCode int, body string) string {
	if statusCode == 202 {
		return "duckduckgo_challenge: status=202"
	}
	lower := strings.ToLower(body)
	for _, marker := range []string{
		"anomaly-modal",
		"unfortunately, bots use duckduckgo too",
		"challenge-form",
		"anomaly.js",
	} {
		if strings.Contains(lower, marker) {
			return "duckduckgo_challenge: " + marker
		}
	}
	return ""
}

// SearchDuckDuckGo attempts to search DDG via multiple endpoints.
func SearchDuckDuckGo(query, region, language string, maxResults int) (string, []SearchResult, error) {
	type attempt struct {
		name   string
		method string
		url    string
		data   url.Values
		parser func(string, int) []SearchResult
	}

	attempts := []attempt{
		{
			name:   "duckduckgo_html_post",
			method: "POST",
			url:    duckduckgoHTMLURL,
			data:   url.Values{"q": {query}, "b": {""}, "l": {regionOr(region, "wt-wt")}},
			parser: normalizeDuckDuckGoResults,
		},
		{
			name:   "duckduckgo_html_get",
			method: "GET",
			url:    duckduckgoHTMLURL,
			data:   url.Values{"q": {query}, "kl": {regionOr(region, "wt-wt")}},
			parser: normalizeDuckDuckGoResults,
		},
		{
			name:   "duckduckgo_lite",
			method: "POST",
			url:    duckduckgoLiteURL,
			data:   url.Values{"q": {query}, "kl": {regionOr(region, "wt-wt")}},
			parser: normalizeDuckDuckGoLiteResults,
		},
	}

	var errors []string
	client := &http.Client{Timeout: 15 * time.Second}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		return nil
	}

	for _, a := range attempts {
		var req *http.Request
		var err error
		h := searchHeaders(language)
		if a.method == "POST" {
			body := a.data.Encode()
			req, err = http.NewRequest("POST", a.url, strings.NewReader(body))
			if err == nil {
				h.Set("Content-Type", "application/x-www-form-urlencoded")
			}
		} else {
			req, err = http.NewRequest("GET", a.url+"?"+a.data.Encode(), nil)
		}
		if err != nil {
			errors = append(errors, a.name+": "+err.Error())
			continue
		}
		req.Header = h

		resp, err := client.Do(req)
		if err != nil {
			errors = append(errors, a.name+": "+err.Error())
			continue
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		body := string(bodyBytes)

		if reason := duckduckgoChallengeReason(resp.StatusCode, body); reason != "" {
			errors = append(errors, a.name+": "+reason)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			errors = append(errors, fmt.Sprintf("%s: status=%d", a.name, resp.StatusCode))
			continue
		}

		results := a.parser(body, maxResults)
		if len(results) == 0 {
			errors = append(errors, a.name+": empty_results")
			continue
		}
		backend := "duckduckgo_html"
		if a.name == "duckduckgo_lite" {
			backend = "duckduckgo_lite"
		}
		return backend, results, nil
	}
	return "", nil, fmt.Errorf("duckduckgo attempts failed: %s", strings.Join(errors, "; "))
}

func regionOr(r, def string) string {
	if r != "" {
		return r
	}
	return def
}

// resolveURL resolves a relative URL against a base.
func resolveURL(base, href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return href
	}
	return baseURL.ResolveReference(u).String()
}
