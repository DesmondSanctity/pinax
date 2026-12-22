package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pinax/internal/godoc"
)

// Crawl is the top-level entrypoint. It selects a discovery strategy in priority
// order: llms.txt probe → docs-ai.json probe → sitemap → BFS. JS-rendered
// platforms can still be crawled if they expose llms.txt, docs-ai.json or a
// sitemap; only when BFS would be required do we surface an
// UnsupportedPlatformError. A sitemap with a single page is usually a list of
// versions or languages, so links are followed instead. The full probe matrix is recorded on
// CrawlResult.Discovery for `pinax doctor` to render.
func Crawl(ctx context.Context, baseURL string, opts Options) (*CrawlResult, error) {
	start := time.Now()

	if m, ok := godoc.ParseURL(baseURL); ok {
		return crawlGoModule(ctx, m, baseURL, start, opts)
	}

	detection := DetectPlatform(baseURL)
	var discovery []DiscoveryProbe

	listURL := baseURL
	if opts.Scope != "" {
		listURL = opts.Scope
	}
	pages, probes, _ := ProbeLLMSTxtReport(ctx, listURL)
	pages, probes = holdToScope(pages, probes, opts.Scope)
	discovery = append(discovery, probes...)
	if len(pages) > 0 {
		return buildResult(pages, baseURL, string(detection.Platform), "llmstxt", start, discovery, opts)
	}

	pages, probes, _ = ProbeDocsAIJSONReport(ctx, listURL)
	pages, probes = holdToScope(pages, probes, opts.Scope)
	discovery = append(discovery, probes...)
	if len(pages) > 0 {
		return buildResult(pages, baseURL, string(detection.Platform), "docs-ai-json", start, discovery, opts)
	}

	pages, _ = TryParseSitemap(ctx, listURL)
	pages = pagesInScope(pages, opts.Scope)
	if len(pages) > 1 || (len(pages) == 1 && !detection.Supported) {
		discovery = append(discovery, DiscoveryProbe{Strategy: "sitemap", Status: "ok", Pages: len(pages), Used: true})
		return buildResult(pages, baseURL, string(detection.Platform), "sitemap", start, discovery, opts)
	}
	discovery = append(discovery, DiscoveryProbe{Strategy: "sitemap", Status: "no-pages", Pages: len(pages)})

	if !detection.Supported {
		return nil, &UnsupportedPlatformError{Platform: string(detection.Platform)}
	}

	pages, err := BFSCrawl(ctx, baseURL, opts)
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages found under %s", listURL)
	}
	discovery = append(discovery, DiscoveryProbe{Strategy: "bfs", Status: "ok", Pages: len(pages), Used: true})
	return buildResult(pages, baseURL, string(detection.Platform), "bfs", start, discovery, opts)
}

// SourceGo is the Source of docs that come from the pkg.go.dev API. Their pages
// are always readable, so they need no content-density check.
const SourceGo = "pkg.go.dev"

func crawlGoModule(ctx context.Context, m godoc.Module, baseURL string, start time.Time, opts Options) (*CrawlResult, error) {
	found, err := godoc.Pages(ctx, &http.Client{Timeout: 30 * time.Second}, m)
	if err != nil {
		return nil, err
	}
	pages := make([]Page, 0, len(found))
	for _, p := range found {
		pages = append(pages, Page{URL: p.URL, Title: p.Title, Section: p.Section, ContentURL: p.ContentURL})
	}
	discovery := []DiscoveryProbe{{Strategy: SourceGo, Status: "ok", Pages: len(pages), Used: true}}
	return buildResult(pages, baseURL, SourceGo, SourceGo, start, discovery, opts)
}

// holdToScope drops pages outside scope, and marks the probes as unused when
// that leaves nothing.
func holdToScope(pages []Page, probes []DiscoveryProbe, scope string) ([]Page, []DiscoveryProbe) {
	kept := pagesInScope(pages, scope)
	if len(kept) == len(pages) {
		return pages, probes
	}
	for i := range probes {
		if probes[i].Used {
			probes[i].Pages, probes[i].Used = len(kept), len(kept) > 0
			if len(kept) == 0 {
				probes[i].Status = "other-version"
			}
		}
	}
	return kept, probes
}

func buildResult(pages []Page, baseURL, platform, source string, start time.Time, discovery []DiscoveryProbe, opts Options) (*CrawlResult, error) {
	found := len(pages)
	pages = applyLimits(pages, opts)
	if found > 0 && len(pages) == 0 {
		return nil, fmt.Errorf("all %d pages found via %s were excluded by %q", found, source, opts.ExcludePaths)
	}
	for i := range pages {
		if pages[i].Title == "" {
			pages[i].Title = titleFromURL(pages[i].URL)
		}
	}
	return &CrawlResult{
		Pages:     pages,
		BaseURL:   baseURL,
		Platform:  platform,
		Source:    source,
		CrawledAt: time.Now().UTC(),
		Stats: CrawlStats{
			Total:     len(pages),
			Succeeded: len(pages),
			Duration:  time.Since(start),
		},
		Discovery: discovery,
	}, nil
}

// applyLimits drops pages matching opts.ExcludePaths, then caps the rest at
// opts.PageLimit.
func applyLimits(pages []Page, opts Options) []Page {
	if len(opts.ExcludePaths) > 0 {
		kept := make([]Page, 0, len(pages))
		for _, p := range pages {
			if !matchesExclude(p.URL, opts.ExcludePaths) {
				kept = append(kept, p)
			}
		}
		pages = kept
	}
	if opts.PageLimit > 0 && len(pages) > opts.PageLimit {
		pages = pages[:opts.PageLimit]
	}
	return pages
}

// matchesExclude reports whether rawURL contains any non-empty pattern.
func matchesExclude(rawURL string, patterns []string) bool {
	for _, p := range patterns {
		if p != "" && strings.Contains(rawURL, p) {
			return true
		}
	}
	return false
}

// titleFromURL derives a human-readable title from a URL when the discovery
// source didn't provide one (typical for sitemap-only sites). Strips common
// page extensions, takes the last non-empty path segment, and turns slug
// separators into spaces. Falls back to the host when the path is empty.
func titleFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	var slug string
	for i := len(segs) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(segs[i]); s != "" {
			slug = s
			break
		}
	}
	if slug == "" {
		return u.Host
	}
	if dec, err := url.PathUnescape(slug); err == nil {
		slug = dec
	}
	for _, ext := range []string{".md", ".mdx", ".html", ".htm"} {
		slug = strings.TrimSuffix(slug, ext)
	}
	slug = strings.ReplaceAll(slug, "-", " ")
	slug = strings.ReplaceAll(slug, "_", " ")
	return strings.TrimSpace(slug)
}
