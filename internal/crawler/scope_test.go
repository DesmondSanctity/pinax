package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestVersionScope(t *testing.T) {
	for in, want := range map[string]string{
		"https://nuxt.com/docs/3.x/getting-started":  "https://nuxt.com/docs/3.x",
		"https://fastify.dev/docs/v4.29.x/":          "https://fastify.dev/docs/v4.29.x",
		"https://expressjs.com/en/4x/api/":           "https://expressjs.com/en/4x",
		"https://docs.djangoproject.com/en/5.2/ref/": "https://docs.djangoproject.com/en/5.2",
		"https://v3.tailwindcss.com/docs":            "",
		"https://react.dev/learn":                    "",
		"https://x.dev/web3/intro":                   "",
	} {
		if got := VersionScope(in); got != want {
			t.Errorf("VersionScope(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInScope(t *testing.T) {
	const scope = "https://x.dev/docs/3"
	for in, want := range map[string]bool{
		"https://x.dev/docs/3": true, "https://x.dev/docs/3/a": true, "https://x.dev/docs/3.md": true,
		"https://x.dev/docs/30/a": false, "https://x.dev/docs/a": false, "https://y.dev/docs/3/a": false,
	} {
		if got := inScope(in, scope); got != want {
			t.Errorf("inScope(%q) = %v", in, got)
		}
	}
}

func scopedSite(t *testing.T, oldList string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/llms.txt":
			_, _ = fmt.Fprintf(w, "- [new](%s/docs/a)\n%s", srv.URL, strings.ReplaceAll(oldList, "HOST", srv.URL))
		case r.URL.Path == "/docs/3" && strings.Contains(r.Header.Get("Accept"), "text/markdown"):
			_, _ = fmt.Fprint(w, "# Markdown without links")
		case strings.HasPrefix(r.URL.Path, "/docs/3"):
			_, _ = fmt.Fprint(w, `<a href="/docs/3/a">a</a><a href="/docs/3/moved">m</a><a href="/docs/b">newest</a>`)
		case r.URL.Path == "/docs/b":
			_, _ = fmt.Fprint(w, "newest")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCrawl_StaysInOneVersion(t *testing.T) {
	for name, tc := range map[string]struct{ list, source string }{
		"the site lists the version":         {"- [old](HOST/docs/3/a)\n", "llmstxt"},
		"the site lists only the newest one": {"", "bfs"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := scopedSite(t, tc.list)
			opts := DefaultOptions()
			opts.Delay = time.Millisecond
			opts.Scope = srv.URL + "/docs/3"
			res, err := Crawl(context.Background(), srv.URL+"/docs/3", opts)
			if err != nil {
				t.Fatal(err)
			}
			if res.Source != tc.source {
				t.Errorf("source = %s", res.Source)
			}
			for _, p := range res.Pages {
				if !inScope(p.URL, opts.Scope) {
					t.Errorf("page from another version: %s", p.URL)
				}
			}
			if tc.source == "bfs" && len(res.Pages) < 3 {
				t.Errorf("links not followed: %+v", res.Pages)
			}
		})
	}
}

func TestCrawl_NoPagesIsAnError(t *testing.T) {
	srv := scopedSite(t, "")
	opts := DefaultOptions()
	opts.Scope = srv.URL + "/docs/2"
	if res, err := Crawl(context.Background(), opts.Scope, opts); err == nil {
		t.Errorf("want an error, got %+v", res.Pages)
	}
}

func TestTryParseSitemap_RetriesTemporaryFailures(t *testing.T) {
	waits := sitemapRetries
	sitemapRetries = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { sitemapRetries = waits })
	var calls atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sitemap.xml" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprintf(w, "<urlset><url><loc>%s/docs/a</loc></url></urlset>", srv.URL)
	}))
	t.Cleanup(srv.Close)
	if pages, _ := TryParseSitemap(context.Background(), srv.URL+"/docs"); len(pages) != 1 {
		t.Errorf("pages = %+v after %d calls", pages, calls.Load())
	}
}
