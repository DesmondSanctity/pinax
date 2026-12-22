package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// manyLinks serves a site whose every page links to n others.
func manyLinks(t *testing.T, n int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>page</title>")
		for i := range n {
			fmt.Fprintf(w, `<a href="/docs/%d">x</a>`, i)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// crawlWithin fails the test if the crawl is still running after limit.
func crawlWithin(ctx context.Context, t *testing.T, limit time.Duration, url string, opts Options) []Page {
	t.Helper()
	done := make(chan []Page, 1)
	go func() {
		pages, _ := BFSCrawl(ctx, url, opts)
		done <- pages
	}()
	select {
	case pages := <-done:
		return pages
	case <-time.After(limit):
		t.Fatalf("the crawl was still running after %s", limit)
		return nil
	}
}

func TestBFSCrawl_ManyLinksDoNotHang(t *testing.T) {
	srv := manyLinks(t, 3000)
	pages := crawlWithin(t.Context(), t, 20*time.Second, srv.URL+"/docs", Options{MaxPages: 30, Concurrency: 2, Timeout: 5 * time.Second})
	if len(pages) != 30 {
		t.Errorf("got %d pages, want 30", len(pages))
	}
}

func TestBFSCrawl_VisitsEveryPageOnce(t *testing.T) {
	srv := manyLinks(t, 40)
	pages := crawlWithin(t.Context(), t, 20*time.Second, srv.URL+"/docs", Options{MaxPages: 2000, Concurrency: 4, Timeout: 5 * time.Second})
	seen := map[string]bool{}
	for _, p := range pages {
		seen[p.URL] = true
	}
	if len(pages) != 41 || len(seen) != 41 {
		t.Errorf("got %d pages, %d of them different, want 41", len(pages), len(seen))
	}
}

func TestBFSCrawl_StopsWhenCancelled(t *testing.T) {
	srv := manyLinks(t, 3000)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	crawlWithin(ctx, t, 10*time.Second, srv.URL+"/docs", Options{MaxPages: 2000, Concurrency: 2, Delay: 50 * time.Millisecond, Timeout: 5 * time.Second})
}
