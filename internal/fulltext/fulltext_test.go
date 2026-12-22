package fulltext

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pinax/internal/crawler"
	"pinax/internal/manifest"
)

// site serves Markdown pages by path and counts the requests for each.
type site struct {
	*httptest.Server
	mu    sync.Mutex
	pages map[string]string
	hits  map[string]int
}

func newSite(t *testing.T, pages map[string]string) *site {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	s := &site{pages: pages, hits: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.hits[r.URL.Path]++
		body, ok := s.pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *site) manifest(paths ...string) *manifest.Manifest {
	m := &manifest.Manifest{Name: "site", BaseURL: s.URL}
	for _, p := range paths {
		m.Pages = append(m.Pages, crawler.Page{URL: s.URL + p, Title: strings.Trim(p, "/"), Section: "docs"})
	}
	return m
}

func build(t *testing.T, m *manifest.Manifest) Stats {
	t.Helper()
	stats, err := Build(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return stats
}

func search(t *testing.T, q string) []Hit {
	t.Helper()
	hits, err := Search("site", q, 10)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func TestSearch_FindsTextInsidePagesAndItsSection(t *testing.T) {
	s := newSite(t, map[string]string{
		"/a": "# Alpha\n\nintro\n\n## Limits\n\nReturns ERR_QUOTA_EXCEEDED when requests are throttled.\n",
		"/b": "# Beta\n\nnothing relevant\n",
	})
	build(t, s.manifest("/a", "/b"))

	hits := search(t, "why do I get ERR_QUOTA_EXCEEDED?")
	if len(hits) != 1 {
		t.Fatalf("got %d hits, want 1: %+v", len(hits), hits)
	}
	h := hits[0]
	if h.URL != s.URL+"/a" || h.Heading != "Limits" || h.Link != s.URL+"/a#limits" || !strings.Contains(h.Snippet, "ERR_QUOTA_EXCEEDED") {
		t.Errorf("unexpected hit: %+v", h)
	}
	if hits := search(t, "throttling request"); len(hits) != 1 {
		t.Errorf("word forms should match, got %+v", hits)
	}
}

func TestSearch_QueryOperatorsAreHarmless(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\nplain words\n"})
	build(t, s.manifest("/a"))
	for _, q := range []string{`"`, `plain AND`, `title:plain*`, `NEAR(plain`, `plain -words ^`, `''`, `how to`, ``} {
		if _, err := Search("site", q, 5); err != nil {
			t.Errorf("Search(%q): %v", q, err)
		}
	}
}

func TestSearch_MissingIndex(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, err := Search("nope", "anything", 5); !errors.Is(err, ErrMissing) {
		t.Fatalf("err = %v, want ErrMissing", err)
	}
	if Exists("nope") {
		t.Error("searching must not create an index")
	}
}

func TestBuild_UnreadablePageStaysFindableByTitle(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\ntext\n"})
	stats := build(t, s.manifest("/a", "/gone"))
	if stats.Read != 1 || stats.Failed != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	if hits := search(t, "gone"); len(hits) != 1 || hits[0].URL != s.URL+"/gone" || hits[0].Heading != "" {
		t.Errorf("title-only hit = %+v", hits)
	}
}

func TestBuild_AgainReplacesTextAndDropsRemovedPages(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\nzebra\n", "/b": "# Beta\n\ngiraffe\n"})
	build(t, s.manifest("/a", "/b"))
	s.pages["/a"] = "# Alpha\n\nelephant\n"
	stats := build(t, s.manifest("/a"))
	if stats.Read != 1 || stats.Resumed != 0 {
		t.Fatalf("a finished index should be read again in full: %+v", stats)
	}
	if hits := search(t, "elephant"); len(hits) != 1 {
		t.Errorf("new text not found: %+v", hits)
	}
	if hits := search(t, "zebra giraffe"); len(hits) != 0 {
		t.Errorf("old text still found: %+v", hits)
	}
}

func TestBuild_ResumesAfterCancel(t *testing.T) {
	pages := map[string]string{}
	var paths []string
	for i := range 12 {
		p := fmt.Sprintf("/p%d", i)
		pages[p] = fmt.Sprintf("# Page %d\n\nword%d\n", i, i)
		paths = append(paths, p)
	}
	s := newSite(t, pages)
	m := s.manifest(paths...)

	ctx, cancel := context.WithCancel(context.Background())
	first, err := Build(ctx, m, Options{Concurrency: 1, Progress: func(done, _ int) {
		if done == 4 {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) || first.Read != 4 {
		t.Fatalf("first run: stats %+v, err %v", first, err)
	}
	if hits := search(t, "word0"); len(hits) != 1 {
		t.Errorf("pages read before the cancel should be searchable: %+v", hits)
	}
	second := build(t, m)
	if second.Resumed != 4 || second.Read != 8 {
		t.Fatalf("second run: %+v, want 4 resumed and 8 read", second)
	}
	if n := s.hits["/p0"]; n != 1 {
		t.Errorf("/p0 was fetched %d times, want 1", n)
	}
}

func TestBuild_NothingReadableIsAnError(t *testing.T) {
	s := newSite(t, nil)
	if _, err := Build(context.Background(), s.manifest("/a"), Options{}); err == nil {
		t.Fatal("want an error when no page can be read")
	}
}

func TestBuild_RetriesWhenRateLimited(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Ok\n\nfine\n")
	}))
	defer srv.Close()
	m := &manifest.Manifest{Name: "site", Pages: []crawler.Page{{URL: srv.URL + "/a", Title: "a"}}}
	if stats := build(t, m); stats.Read != 1 || calls.Load() != 2 {
		t.Errorf("stats %+v after %d calls", stats, calls.Load())
	}
}

func TestDelete_RemovesIndex(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\ntext\n"})
	build(t, s.manifest("/a"))
	if !Exists("site") {
		t.Fatal("index should exist")
	}
	if err := Delete("site"); err != nil {
		t.Fatal(err)
	}
	if Exists("site") {
		t.Error("index should be gone")
	}
	if err := Delete("site"); err != nil {
		t.Errorf("deleting twice: %v", err)
	}
}

func TestFileURI(t *testing.T) {
	for in, want := range map[string]string{
		"/home/a b/x#1.db": "file:///home/a%20b/x%231.db",
		`C:\Users\me\x.db`: "file:///C:/Users/me/x.db",
	} {
		if got := fileURI(in); got != want {
			t.Errorf("fileURI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuild_HomeWithSpaces(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\nzebra\n"})
	t.Setenv("HOME", t.TempDir()+"/my home #1")
	build(t, s.manifest("/a"))
	if hits := search(t, "zebra"); len(hits) != 1 || !Exists("site") {
		t.Errorf("hits = %+v", hits)
	}
}

func TestComplete_OnlyAfterAFinishedBuild(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\ntext\n", "/b": "# Beta\n\ntext\n"})
	m := s.manifest("/a", "/b")
	check := func(want bool) {
		t.Helper()
		if done, err := Complete("site"); err != nil || done != want {
			t.Fatalf("Complete = %v, %v, want %v", done, err, want)
		}
	}
	check(false)
	ctx, cancel := context.WithCancel(context.Background())
	_, _ = Build(ctx, m, Options{Concurrency: 1, Progress: func(int, int) { cancel() }})
	check(false)
	build(t, m)
	check(true)
}

func TestBuild_OneAtATimePerSite(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\ntext\n"})
	m := s.manifest("/a")
	unlock, err := lock("site")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), m, Options{}); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	unlock()
	build(t, m)

	if _, err := lock("site"); err != nil {
		t.Fatal(err)
	}
	p, _ := Path("site")
	old := time.Now().Add(-2 * lockExpiry)
	if err := os.Chtimes(p+".lock", old, old); err != nil {
		t.Fatal(err)
	}
	build(t, m)
}

// A process killed while writing leaves a rollback journal next to the index.
func TestSearch_RecoversAfterAKilledWrite(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Alpha\n\nzebra\n"})
	m := s.manifest("/a")
	build(t, m)
	p, _ := Path("site")

	db, err := open(p, "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, q := range []string{
		`PRAGMA cache_size = 1`,
		`BEGIN`,
		`UPDATE meta SET value = 0`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 2000)
			INSERT INTO pages (url, title, category) SELECT 'u' || i, hex(randomblob(100)), '' FROM n`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	killed, _ := Path("killed")
	for _, suffix := range []string{"", "-journal"} {
		data, err := os.ReadFile(p + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(killed+suffix, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	hits, err := Search("killed", "zebra", 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("hits = %+v, err = %v", hits, err)
	}
	m.Name = "killed"
	if stats := build(t, m); stats.Read != 1 {
		t.Errorf("stats = %+v", stats)
	}
}
