package crawler_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pinax/internal/crawler"
)

// --exclude and --max-pages used to be ignored unless the crawl fell back to
// BFS (and --exclude even then).
func TestCrawl_AppliesExcludeAndPageLimit(t *testing.T) {
	paths := []string{"/docs/a", "/docs/blog/x", "/docs/b", "/docs/c"}
	links := func(format string) string {
		var b strings.Builder
		for _, p := range paths {
			fmt.Fprintf(&b, format, p)
		}
		return b.String()
	}
	for _, source := range []string{"llmstxt", "sitemap", "bfs"} {
		t.Run(source, func(t *testing.T) {
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case source == "llmstxt" && r.URL.Path == "/llms.txt":
					_, _ = fmt.Fprint(w, links("- [T]("+srv.URL+"%s)\n"))
				case source == "sitemap" && r.URL.Path == "/sitemap.xml":
					_, _ = fmt.Fprint(w, "<urlset>"+links("<url><loc>"+srv.URL+"%s</loc></url>")+"</urlset>")
				case source == "bfs" && strings.HasPrefix(r.URL.Path, "/docs"):
					w.Header().Set("Content-Type", "text/html")
					_, _ = fmt.Fprint(w, "<html><body>"+links(`<a href="%s">x</a>`)+"</body></html>")
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()

			opts := crawler.DefaultOptions()
			opts.Delay = 0
			opts.ExcludePaths = []string{"/blog/"}
			res, err := crawler.Crawl(context.Background(), srv.URL+"/docs", opts)
			if err != nil {
				t.Fatal(err)
			}
			if res.Source != source {
				t.Fatalf("source = %q, want %q", res.Source, source)
			}
			if len(res.Pages) < 3 {
				t.Errorf("got %d pages, want at least 3", len(res.Pages))
			}
			for _, p := range res.Pages {
				if strings.Contains(p.URL, "/blog/") {
					t.Errorf("excluded page returned: %s", p.URL)
				}
			}

			opts.PageLimit = 2
			res, err = crawler.Crawl(context.Background(), srv.URL+"/docs", opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Pages) != 2 {
				t.Errorf("PageLimit=2 returned %d pages", len(res.Pages))
			}

			opts.ExcludePaths = []string{"/docs"}
			if _, err = crawler.Crawl(context.Background(), srv.URL+"/docs", opts); err == nil {
				t.Error("excluding every page should be an error, not an empty manifest")
			}
		})
	}
}
