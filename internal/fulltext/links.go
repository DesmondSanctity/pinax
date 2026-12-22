package fulltext

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"

	"pinax/internal/buildinfo"
	"pinax/internal/crawler"
)

// linkSamples is how many pages are tried before trusting shortened links.
const linkSamples = 3

var markdownSuffix = regexp.MustCompile(`\.mdx?$`)

// webURL drops the Markdown suffix from a page address.
func webURL(u string) string { return markdownSuffix.ReplaceAllString(u, "") }

// hasWebPages reports whether a site that lists Markdown files also serves each
// one as a normal web page without the suffix. Some sites answer 404 there, so
// a few pages spread over the site are tried, and all of them must work.
func hasWebPages(ctx context.Context, client *http.Client, pages []crawler.Page) bool {
	var md []string
	for _, p := range pages {
		if markdownSuffix.MatchString(p.URL) {
			md = append(md, p.URL)
		}
	}
	if len(md) == 0 {
		return false
	}
	for i := range min(linkSamples, len(md)) {
		if !isWebPage(ctx, client, webURL(md[i*len(md)/linkSamples%len(md)])) {
			return false
		}
	}
	return true
}

func isWebPage(ctx context.Context, client *http.Client, u string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "text/html")
	req.Header.Set("User-Agent", buildinfo.UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	return resp.StatusCode == http.StatusOK && strings.Contains(resp.Header.Get("Content-Type"), "text/html")
}
