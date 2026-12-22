// Package pagefetch downloads one documentation page and returns its readable
// content as Markdown. `pinax add` uses it to index page text and the get_page
// tool uses it to read pages live, so both see the same content.
package pagefetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pinax/internal/buildinfo"
	"pinax/internal/crawler"
	"pinax/internal/extractor"
	"pinax/internal/godoc"
	"pinax/internal/renderer"
)

// maxBody caps how much of one page is read.
const maxBody = 8 * 1024 * 1024

// Error is a failed fetch with a stable code such as HTTP_404 or FETCH_FAILED.
// RetryAfter is set when the server asked for a pause.
type Error struct {
	Code       string
	Err        error
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Code + ": " + e.Err.Error() }

// Unwrap exposes the underlying error to errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Err }

// Get returns the Markdown content of p. A non-nil renderer r takes over the
// fetch; otherwise the page's own Markdown endpoint is preferred when known.
// Some sites answer 404 when asked for Markdown they don't have, so those
// requests are repeated asking for HTML.
func Get(ctx context.Context, client *http.Client, r renderer.Renderer, p crawler.Page) (string, error) {
	if r != nil {
		md, err := r.Fetch(ctx, p.URL)
		if err != nil {
			return "", &Error{Code: "RENDERER_FAILED", Err: err}
		}
		return extractor.FromMarkdown(p.URL, md), nil
	}

	fetchURL := p.URL
	if p.ContentURL != "" {
		fetchURL = p.ContentURL
	}
	fromGo := godoc.IsContentURL(fetchURL)
	if fromGo {
		if err := godoc.Wait(ctx); err != nil {
			return "", &Error{Code: "FETCH_FAILED", Err: err}
		}
	}
	resp, err := request(ctx, client, fetchURL, "text/markdown, text/html;q=0.9, */*;q=0.8")
	if err == nil && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotAcceptable) {
		_ = resp.Body.Close()
		resp, err = request(ctx, client, fetchURL, "text/html, */*;q=0.8")
	}
	if err != nil {
		return "", &Error{Code: "FETCH_FAILED", Err: err}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return "", &Error{
			Code:       fmt.Sprintf("HTTP_%d", resp.StatusCode),
			Err:        fmt.Errorf("http status %d", resp.StatusCode),
			RetryAfter: retryAfter(resp.Header.Get("Retry-After")),
		}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", &Error{Code: "FETCH_FAILED", Err: err}
	}

	if fromGo {
		md, err := godoc.Decode(body)
		if err != nil {
			return "", &Error{Code: "FETCH_FAILED", Err: err}
		}
		return extractor.FromMarkdown(p.URL, md), nil
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "text/markdown") || strings.HasSuffix(strings.ToLower(fetchURL), ".md") {
		return extractor.FromMarkdown(p.URL, string(body)), nil
	}
	return extractor.FromHTML(p.URL, string(body))
}

func request(ctx context.Context, client *http.Client, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", buildinfo.UserAgent())
	return client.Do(req)
}

// retryAfter parses the seconds form of a Retry-After header.
func retryAfter(v string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}
