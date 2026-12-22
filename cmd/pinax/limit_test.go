package main

import (
	"strings"
	"testing"

	"pinax/internal/crawler"
	"pinax/internal/manifest"
)

func TestLimitNotice(t *testing.T) {
	limit := crawler.DefaultOptions().MaxPages
	site := func(source string, pages, maxPages int) *manifest.Manifest {
		return &manifest.Manifest{Name: "np", BaseURL: "https://numpy.org/doc/2.0/", Source: source, Pages: make([]crawler.Page, pages), MaxPages: maxPages}
	}
	for name, m := range map[string]*manifest.Manifest{
		"under the limit":     site("bfs", limit-1, 0),
		"has a page list":     site("sitemap", limit+500, 0),
		"limit set by user":   site("bfs", limit, limit),
		"raised limit is met": site("bfs", 5000, 5000),
	} {
		if got := limitNotice(m); got != "" {
			t.Errorf("%s: unexpected notice %q", name, got)
		}
	}

	m := site("bfs", limit, 0)
	m.Excludes, m.TitlesOnly = []string{"_sources"}, true
	got := limitNotice(m)
	for _, want := range []string{
		"2000-page limit",
		`pinax add https://numpy.org/doc/2.0/ --name np --max-pages 5000 --exclude "_sources" --titles-only`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
