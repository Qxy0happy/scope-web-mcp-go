package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// SearchSearXNG searches a SearXNG instance via its JSON API.
func SearchSearXNG(query, baseURL, language string, maxResults int) (string, []SearchResult, error) {
	if baseURL == "" {
		return "", nil, fmt.Errorf("searxng: base_url not configured")
	}
	params := url.Values{
		"q":      {query},
		"format": {"json"},
		"language": {languageOr(language, "zh-cn")},
	}
	searchURL := strings.TrimRight(baseURL, "/") + "/search?" + params.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return "", nil, err
	}
	h := searchHeaders(language)
	h.Set("Accept", "application/json")
	req.Header = h

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("searxng: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Try HTML parse as fallback
		bodyBytes, _ := io.ReadAll(resp.Body)
		return searchSearXNGHTML(string(bodyBytes), maxResults)
	}

	bodyBytes, _ := io.ReadAll(resp.Body)
	var payload struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err != nil {
		return "", nil, fmt.Errorf("searxng: json parse: %w", err)
	}
	var results []SearchResult
	for _, r := range payload.Results {
		if len(results) >= maxResults {
			break
		}
		title := strings.TrimSpace(r.Title)
		url := strings.TrimSpace(r.URL)
		snippet := strings.TrimSpace(r.Content)
		if title == "" || url == "" {
			continue
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     url,
			Snippet: cleanText(snippet),
		})
	}
	if len(results) == 0 {
		return "", nil, fmt.Errorf("searxng: empty_results")
	}
	return "searxng", results, nil
}

// searchSearXNGHTML falls back to parsing SearXNG HTML page.
func searchSearXNGHTML(htmlBody string, maxResults int) (string, []SearchResult, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return "", nil, fmt.Errorf("searxng_html: parse error: %w", err)
	}
	var results []SearchResult
	doc.Find("article.result").EachWithBreak(func(i int, s *goquery.Selection) bool {
		if len(results) >= maxResults {
			return false
		}
		anchor := s.Find("h3 a[href]").First()
		if anchor.Length() == 0 {
			anchor = s.Find("a[href]").First()
		}
		if anchor.Length() == 0 {
			return true
		}
		title := strings.TrimSpace(anchor.Text())
		href, _ := anchor.Attr("href")
		if title == "" || href == "" {
			return true
		}
		snippet := ""
		snippetNode := s.Find(".content, .result-content, p").First()
		if snippetNode.Length() > 0 {
			snippet = strings.TrimSpace(snippetNode.Text())
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     href,
			Snippet: cleanText(snippet),
		})
		return true
	})
	if len(results) == 0 {
		return "", nil, fmt.Errorf("searxng_html: empty_results")
	}
	return "searxng_html", results, nil
}
