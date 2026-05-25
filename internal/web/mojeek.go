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

const mojeekSearchURL = "https://www.mojeek.com/search"

// SearchMojeek searches Mojeek.
func SearchMojeek(query, language string, maxResults int) (string, []SearchResult, error) {
	params := url.Values{"q": {query}}
	searchURL := mojeekSearchURL + "?" + params.Encode()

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
		return "", nil, fmt.Errorf("mojeek: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	body := string(bodyBytes)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("mojeek: status=%d", resp.StatusCode)
	}

	results := normalizeMojeekResults(body, maxResults)
	if len(results) == 0 {
		return "", nil, fmt.Errorf("mojeek: empty_results")
	}
	return "mojeek", results, nil
}

// normalizeMojeekResults parses Mojeek's HTML results page.
func normalizeMojeekResults(htmlBody string, maxResults int) []SearchResult {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}
	var results []SearchResult
	doc.Find("a.title[href]").EachWithBreak(func(i int, s *goquery.Selection) bool {
		if len(results) >= maxResults {
			return false
		}
		title := strings.TrimSpace(s.Text())
		href, _ := s.Attr("href")
		if title == "" || href == "" {
			return true
		}
		// Try to get snippet from parent or nearby
		snippet := ""
		parent := s.Parent()
		if parent.Length() > 0 {
			snippet = strings.TrimSpace(parent.Find("p, .snippet, .desc").First().Text())
		}
		results = append(results, SearchResult{
			Title:   cleanText(title),
			URL:     href,
			Snippet: cleanText(snippet),
		})
		return true
	})
	return results
}
