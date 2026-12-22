package tools_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"pinax/internal/crawler"
	"pinax/internal/fulltext"
	"pinax/internal/manifest"
	"pinax/internal/mcp/tools"
)

// oldSite returns auto-indexing deps for a one-page site without a text index,
// and a counter of the requests it receives.
func oldSite(t *testing.T, status int, change func(*manifest.Manifest)) (*tools.Deps, *atomic.Int32) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/markdown")
		w.WriteHeader(status)
		_, _ = w.Write([]byte("# Home\n\n## Limits\n\nReturns ERR_QUOTA when throttled.\n"))
	}))
	t.Cleanup(srv.Close)
	m := &manifest.Manifest{Name: "old", BaseURL: srv.URL, Pages: []crawler.Page{{URL: srv.URL + "/home", Title: "Home"}}}
	if change != nil {
		change(m)
	}
	d := tools.NewSingle(m, nil)
	d.AutoIndex = true
	return d, &calls
}

// note returns what search_pages says about indexing after its hits, if anything.
func note(t *testing.T, d *tools.Deps, query string) string {
	t.Helper()
	res := callTool(t, d.SearchPages, "search_pages", map[string]any{"query": query})
	for _, c := range res.Content[1:] {
		if text := c.(mcp.TextContent).Text; strings.HasPrefix(text, "Page text") {
			return text
		}
	}
	return ""
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestAutoIndex_FirstSearchIndexesAnOldSite(t *testing.T) {
	d, calls := oldSite(t, http.StatusOK, nil)
	if n := note(t, d, "home"); !strings.Contains(n, "being indexed now for: old") {
		t.Fatalf("note = %q", n)
	}
	waitFor(t, "the index", func() bool { done, _ := fulltext.Complete("old"); return done })

	hits := searchHits(t, d, map[string]any{"query": "ERR_QUOTA"})
	if len(hits) != 1 || hits[0].Heading != "Limits" {
		t.Errorf("hits = %+v", hits)
	}
	if n := note(t, d, "home"); n != "" {
		t.Errorf("note after indexing = %q", n)
	}
	if calls.Load() != 1 {
		t.Errorf("page was fetched %d times, want 1", calls.Load())
	}
}

func TestAutoIndex_LeavesSomeSitesAlone(t *testing.T) {
	d, calls := oldSite(t, http.StatusOK, func(m *manifest.Manifest) { m.TitlesOnly = true })
	if n := note(t, d, "home"); n != "" {
		t.Errorf("titles-only note = %q", n)
	}
	if calls.Load() != 0 {
		t.Error("a titles-only site must not be downloaded")
	}

	d, calls = oldSite(t, http.StatusOK, func(m *manifest.Manifest) { m.Renderer = "jina" })
	if n := note(t, d, "home"); !strings.Contains(n, "pinax refresh") {
		t.Errorf("renderer note = %q", n)
	}
	if calls.Load() != 0 {
		t.Error("a site that needs a renderer must not be downloaded")
	}
}

func TestAutoIndex_WaitsAfterAFailure(t *testing.T) {
	d, calls := oldSite(t, http.StatusNotFound, nil)
	waitFor(t, "the failed attempt", func() bool { return note(t, d, "home") == "" })
	seen := calls.Load()
	if n := note(t, d, "home"); n != "" || calls.Load() != seen {
		t.Errorf("retried at once: note %q, %d calls after %d", n, calls.Load(), seen)
	}
}
