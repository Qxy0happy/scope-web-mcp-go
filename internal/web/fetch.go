package web

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const maxDownloadBytes = 5_000_000
const maxRedirects = 5

// FetchPage fetches a URL and converts it to markdown text.
func FetchPage(rawURL string, maxChars int, startIndex int, extractMode string, config GlobalWebConfig) (FetchResult, error) {
	if rawURL == "" {
		return FetchResult{}, fmt.Errorf("url is required")
	}

	target, err := BuildFetchTarget(rawURL, config.AllowPrivateNetworks, config.TrustedProxyDomains, config.TrustTunFakeIPDNS)
	if err != nil {
		return FetchResult{}, err
	}

	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("too many redirects")
			}
			redirectURL := req.URL.String()
			_, err := ValidateFetchURL(redirectURL, config.AllowPrivateNetworks, true, config.TrustedProxyDomains, config.TrustTunFakeIPDNS)
			return err
		},
	}

	req, err := http.NewRequest("GET", target.URL, nil)
	if err != nil {
		return FetchResult{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", searchUserAgents[0])
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-cn,en;q=0.9")
	if target.HostHeader != "" {
		req.Host = target.HostHeader
	}

	resp, err := client.Do(req)
	if err != nil {
		return FetchResult{}, fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close()

	// Size-limited read
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes))
	if err != nil {
		return FetchResult{}, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FetchResult{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	markdown := formatResponseContent(string(bodyBytes), contentType, target.URL, extractMode)

	// Slice text window
	if maxChars <= 0 {
		maxChars = config.DefaultFetchChars
	}
	if maxChars <= 0 {
		maxChars = 10_000
	}
	result := sliceTextWindow(markdown, maxChars, startIndex)
	return FetchResult{
		URL:        target.URL,
		Markdown:   result.Text,
		ContentLen: result.ContentLength,
		StartIndex: startIndex,
		EndIndex:   result.EndIndex,
		Truncated:  result.Truncated,
		NextStart:  result.NextStart,
	}, nil
}

// FetchResult is the result of a fetch operation.
type FetchResult struct {
	URL         string `json:"url"`
	Markdown    string `json:"markdown"`
	ContentLen  int    `json:"content_length"`
	StartIndex  int    `json:"start_index"`
	EndIndex    int    `json:"end_index"`
	Truncated   bool   `json:"truncated"`
	NextStart   *int   `json:"next_start_index,omitempty"`
}

// TextWindow contains a slice of text with metadata.
type TextWindow struct {
	Text          string
	ContentLength int
	StartIndex    int
	EndIndex      int
	Truncated     bool
	NextStart     *int
}

// sliceTextWindow extracts a portion of text.
func sliceTextWindow(text string, maxChars, startIndex int) TextWindow {
	contentLen := len(text)
	if startIndex < 0 {
		startIndex = 0
	}
	if startIndex > contentLen {
		startIndex = contentLen
	}
	end := startIndex + maxChars
	if end > contentLen {
		end = contentLen
	}
	truncated := end < contentLen
	var nextStart *int
	if truncated {
		n := end
		nextStart = &n
	}
	return TextWindow{
		Text:          strings.TrimRight(text[startIndex:end], " \n\r\t"),
		ContentLength: contentLen,
		StartIndex:    startIndex,
		EndIndex:      end,
		Truncated:     truncated,
		NextStart:     nextStart,
	}
}

// formatResponseContent converts HTTP response body to text based on content type.
func formatResponseContent(body, contentType, baseURL, extractMode string) string {
	ct := strings.Split(contentType, ";")[0]
	ct = strings.TrimSpace(strings.ToLower(ct))

	switch {
	case ct == "text/html" || ct == "application/xhtml+xml" || ct == "":
		return extractMarkdown(body, baseURL, extractMode)
	case ct == "text/plain" || ct == "text/markdown":
		return cleanMultiline(body)
	case ct == "application/json" || strings.HasSuffix(ct, "+json"):
		return body
	case ct == "application/pdf":
		return "[PDF content not supported in this build]"
	default:
		if strings.HasPrefix(ct, "text/") {
			return cleanMultiline(body)
		}
		return fmt.Sprintf("[unsupported content type: %s]", ct)
	}
}

// extractMarkdown converts HTML to Markdown text using goquery.
func extractMarkdown(htmlContent, baseURL, extractMode string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return cleanMultiline(htmlContent)
	}

	// Remove unwanted elements
	doc.Find("script, style, noscript, template, svg").Remove()

	// Make links absolute
	if baseURL != "" {
		doc.Find("a").Each(func(i int, s *goquery.Selection) {
			href, exists := s.Attr("href")
			if exists {
				absURL := resolveURL(baseURL, href)
				s.SetAttr("href", absURL)
			}
		})
	}

	mode := strings.ToLower(extractMode)
	if mode == "" {
		mode = "auto"
	}

	var contentNode *goquery.Selection
	if mode == "text" {
		text := doc.Find("body").Text()
		return cleanMultiline(text)
	} else if mode == "body" {
		contentNode = doc.Find("body").First()
	} else {
		// auto mode — find best content node
		for _, sel := range []string{"main", "article", "[role=main]", ".content", "#content"} {
			node := doc.Find(sel).First()
			if node.Length() > 0 && strings.TrimSpace(node.Text()) != "" {
				contentNode = node
				break
			}
		}
		if contentNode == nil || contentNode.Length() == 0 {
			contentNode = doc.Find("body").First()
		}
	}

	if contentNode.Length() == 0 {
		return ""
	}

	// Convert to simple markdown-like text
	text := contentNode.Text()
	return cleanMultiline(text)
}

// cleanMultiline collapses whitespace while preserving paragraph structure.
func cleanMultiline(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, "\n\n")
}
