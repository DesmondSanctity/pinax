// Package crawler discovers documentation pages for a site via three strategies,
// tried in priority order: llms.txt probe, sitemap, then BFS link crawl.
package crawler

import (
	"fmt"
	"time"

	"pinax/internal/buildinfo"
)

// userAgent is a function so tests can override Version via buildinfo.
func userAgent() string { return buildinfo.UserAgent() }

// Page is a single documentation URL discovered during crawl.
type Page struct {
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	Section string `json:"section,omitempty"`
	// ContentURL, when non-empty, is the URL the runtime should fetch to
	// get the readable content of this page (typically a sibling Markdown
	// endpoint exposed by docs-ai.json or llms.txt). URL stays the
	// canonical, user-facing URL.
	ContentURL string `json:"contentUrl,omitempty"`
}

// CrawlResult is the output of Crawl.
type CrawlResult struct {
	Pages     []Page     `json:"pages"`
	BaseURL   string     `json:"baseUrl"`
	Platform  string     `json:"platform"`
	Source    string     `json:"source"` // "llmstxt" | "docs-ai-json" | "sitemap" | "bfs"
	CrawledAt time.Time  `json:"crawledAt"`
	Stats     CrawlStats `json:"stats"`
	// Discovery records every probe Crawl attempted, in order, so doctor
	// can render a matrix explaining why a given source was chosen.
	Discovery []DiscoveryProbe `json:"discovery,omitempty"`
}

// DiscoveryProbe is one row in the discovery matrix: which strategy tried
// which URL and what came back.
type DiscoveryProbe struct {
	Strategy string `json:"strategy"` // "llmstxt" | "docs-ai-json" | "sitemap" | "bfs"
	URL      string `json:"url,omitempty"`
	Status   string `json:"status"` // "200" | "404" | "no-links" | "ok" | "skipped" | err msg
	Pages    int    `json:"pages,omitempty"`
	Used     bool   `json:"used,omitempty"`
}

// CrawlStats summarises the crawl run.
type CrawlStats struct {
	Total     int           `json:"total"`
	Succeeded int           `json:"succeeded"`
	Skipped   int           `json:"skipped"`
	Failed    int           `json:"failed"`
	Duration  time.Duration `json:"durationNs"`
}

// Options configures Crawl.
//
// MaxPages is the safety ceiling for the BFS crawl. PageLimit caps the result
// of every strategy; zero means no cap, so site owners' own page lists are
// taken whole unless the user asks otherwise. ExcludePaths drops every
// discovered URL containing one of its substrings, whichever strategy found it.
// Scope, when set, is a URL that every page must be at or below. A strategy that
// finds no page there is passed over for the next one. Progress, if set, is
// called with the number of pages found so far while links are being followed,
// which can take minutes. It is never called twice at once.
type Options struct {
	MaxPages     int
	Concurrency  int
	Delay        time.Duration
	ExcludePaths []string
	PageLimit    int
	Progress     func(pages int)
	Scope        string
	Timeout      time.Duration
}

// DefaultOptions returns conservative defaults suitable for static doc sites.
func DefaultOptions() Options {
	return Options{
		MaxPages:    2000,
		Concurrency: 2,
		Delay:       500 * time.Millisecond,
		Timeout:     10 * time.Second,
	}
}

// UnsupportedPlatformError is returned when DetectPlatform identifies a site
// that requires JavaScript rendering, which Pinax does not currently support.
type UnsupportedPlatformError struct {
	Platform string
}

func (e *UnsupportedPlatformError) Error() string {
	return fmt.Sprintf("platform %s requires JavaScript rendering, which Pinax does not currently support", e.Platform)
}
