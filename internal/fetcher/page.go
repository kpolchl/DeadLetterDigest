package fetcher

import (
	"context"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type HTTPInspector struct {
	client *http.Client
}

func NewHTTPInspector(timeout time.Duration) *HTTPInspector {
	return &HTTPInspector{
		client: &http.Client{Timeout: timeout},
	}
}

func (h *HTTPInspector) IsAlive(ctx context.Context, rawURL string) bool {
	if h.tryRequest(ctx, http.MethodHead, rawURL) {
		return true
	}
	return h.tryRequest(ctx, http.MethodGet, rawURL)
}

func (h *HTTPInspector) tryRequest(ctx context.Context, method, rawURL string) bool {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "DeadLetterDigest/1.0")
	resp, err := h.client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 400
}

var (
	reTitle  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reScript = regexp.MustCompile(`(?is)<(script|style|noscript)[^>]*>.*?</(script|style|noscript)>`)
	reTags   = regexp.MustCompile(`(?s)<[^>]+>`)
)

func (h *HTTPInspector) Inspect(ctx context.Context, rawURL string) (string, int) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", 8
	}
	req.Header.Set("User-Agent", "DeadLetterDigest/1.0")

	resp, err := h.client.Do(req)
	if err != nil {
		return "", 8
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", 8
	}
	htmlStr := string(body)

	var title string
	if m := reTitle.FindStringSubmatch(htmlStr); len(m) == 2 {
		unescaped := html.UnescapeString(m[1])
		title = strings.TrimSpace(strings.Join(strings.Fields(unescaped), " "))
	}

	cleaned := reScript.ReplaceAllString(htmlStr, " ")
	cleaned = reTags.ReplaceAllString(cleaned, " ")
	words := len(strings.Fields(cleaned))
	mins := words / 220
	if mins < 2 {
		mins = 5
	}
	if mins > 45 {
		mins = 45
	}
	return title, mins
}
