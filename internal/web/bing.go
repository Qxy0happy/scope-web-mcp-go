package web

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const bingSearchURL = "https://www.bing.com/search"

// decodeBingURL extracts the real URL from Bing's /ck/ redirect wrapper.
func decodeBingURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname != "bing.com" && !strings.HasSuffix(hostname, ".bing.com") {
		return rawURL
	}
	if !strings.HasPrefix(parsed.Path, "/ck/") {
		return rawURL
	}
	u := parsed.Query().Get("u")
	if u == "" {
		return rawURL
	}
	decoded, err := url.QueryUnescape(u)
	if err != nil {
		return rawURL
	}
	decoded = strings.TrimSpace(decoded)
	if strings.HasPrefix(decoded, "http://") || strings.HasPrefix(decoded, "https://") {
		return decoded
	}
	// Try base64 decode
	encoded := decoded
	if strings.HasPrefix(encoded, "a1") {
		encoded = encoded[2:]
	}
	// Add padding
	padding := (4 - len(encoded)%4) % 4
	for i := 0; i < padding; i++ {
		encoded += "="
	}
	rawDecoded, err := base64.URLEncoding.DecodeString(encoded)
	if err != nil {
		return rawURL
	}
	finalURL := strings.TrimSpace(string(rawDecoded))
	finalURL, _ = url.QueryUnescape(finalURL)
	if strings.HasPrefix(finalURL, "http://") || strings.HasPrefix(finalURL, "https://") {
		return finalURL
	}
	return rawURL
}

// bingChallengeReason checks if Bing returned a CAPTCHA/challenge page.
func bingChallengeReason(statusCode int, body string) string {
	if statusCode == 403 || statusCode == 429 {
		return "bing_challenge: status=" + itoa(statusCode)
	}
	lower := strings.ToLower(body)
	for _, marker := range []string{
		"b_captchaform",
		"/turing/captcha",
		"are you a human",
		"one last step",
		"unusual traffic",
		"verify you are",
		"captcha",
	} {
		if strings.Contains(lower, marker) {
			return "bing_challenge: " + marker
		}
	}
	return ""
}

// normalizeBingResults parses Bing/Bing CN search results HTML.
func normalizeBingResults(htmlBody string, maxResults int) []SearchResult {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}
	var results []SearchResult
	doc.Find("li.b_algo").EachWithBreak(func(i int, s *goquery.Selection) bool {
		if len(results) >= maxResults {
			return false
		}
		anchor := s.Find("h2 a[href]").First()
		if anchor.Length() == 0 {
			anchor = s.Find("a[href]").First()
		}
		if anchor.Length() == 0 {
			return true
		}
		title := strings.TrimSpace(anchor.Text())
		href, _ := anchor.Attr("href")
		url := decodeBingURL(strings.TrimSpace(href))
		if title == "" || url == "" {
			return true
		}
		snippet := ""
		snippetNode := s.Find(".b_caption p").First()
		if snippetNode.Length() == 0 {
			snippetNode = s.Find("p").First()
		}
		if snippetNode.Length() > 0 {
			snippet = strings.TrimSpace(snippetNode.Text())
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     url,
			Snippet: cleanText(snippet),
		})
		return true
	})
	return results
}

// SearchBing searches Bing.
func SearchBing(query, language string, maxResults int) (string, []SearchResult, error) {
	params := url.Values{"q": {query}}
	searchURL := bingSearchURL + "?" + params.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return "", nil, err
	}
	h := searchHeaders(language)
	h.Set("Accept-Language", languageOr(language, "zh-cn"))
	req.Header = h

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("bing: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	body := string(bodyBytes)

	if reason := bingChallengeReason(resp.StatusCode, body); reason != "" {
		return "", nil, fmt.Errorf("bing: %s", reason)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("bing: status=%d", resp.StatusCode)
	}
	results := normalizeBingResults(body, maxResults)
	if len(results) == 0 {
		return "", nil, fmt.Errorf("bing: empty_results")
	}
	return "bing", results, nil
}

// SearchBingCN searches Bing with Chinese (CN) market preference.
func SearchBingCN(query, language string, maxResults int) (string, []SearchResult, error) {
	params := url.Values{"q": {query}, "cc": {"cn"}, "mkt": {"zh-CN"}}
	searchURL := bingSearchURL + "?" + params.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return "", nil, err
	}
	h := searchHeaders(language)
	h.Set("Accept-Language", "zh-cn")
	req.Header = h

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("bing_cn: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	body := string(bodyBytes)

	if reason := bingChallengeReason(resp.StatusCode, body); reason != "" {
		return "", nil, fmt.Errorf("bing_cn: %s", reason)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("bing_cn: status=%d", resp.StatusCode)
	}
	results := normalizeBingResults(body, maxResults)
	if len(results) == 0 {
		return "", nil, fmt.Errorf("bing_cn: empty_results")
	}
	return "bing_cn", results, nil
}
