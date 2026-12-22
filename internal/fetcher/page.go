package fetcher

import (
	"context"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"daily-reader/internal/domain"
)

type HTTPInspector struct {
	client *http.Client
}

func NewHTTPInspector(timeout time.Duration) *HTTPInspector {
	return &HTTPInspector{
		client: &http.Client{Timeout: timeout},
	}
}

// Check tries HEAD first, then GET, because some servers reject HEAD.
// Only 404 and 410 mean the page is gone.
func (h *HTTPInspector) Check(ctx context.Context, rawURL string) domain.LinkStatus {
	if code := h.statusCode(ctx, http.MethodHead, rawURL); code >= 200 && code < 400 {
		return domain.LinkOK
	}
	switch code := h.statusCode(ctx, http.MethodGet, rawURL); {
	case code >= 200 && code < 400:
		return domain.LinkOK
	case code == http.StatusNotFound || code == http.StatusGone:
		return domain.LinkGone
	}
	return domain.LinkUnknown
}

// statusCode returns 0 when no response was received.
func (h *HTTPInspector) statusCode(ctx context.Context, method, rawURL string) int {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("User-Agent", "DeadLetterDigest/1.0")
	resp, err := h.client.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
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