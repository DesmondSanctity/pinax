package history

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"pinax/internal/crawler"
	"pinax/internal/manifest"
)

func site(t *testing.T) *manifest.Manifest {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	return &manifest.Manifest{Name: "x", BaseURL: "https://x.dev/docs"}
}

// read records one reading. A page with empty text is listed but unreadable.
func read(t *testing.T, m *manifest.Manifest, pages map[string]string) {
	t.Helper()
	p, err := Begin(m)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	var listed []crawler.Page
	for u, text := range pages {
		listed = append(listed, crawler.Page{URL: u, Title: "T " + u})
		if text == "" {
			continue
		}
		if err := p.Page(u, "T "+u, text); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Finish(listed); err != nil {
		t.Fatal(err)
	}
}

func since(t *testing.T, at time.Time) Report {
	t.Helper()
	r, err := Since("x", at)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func kinds(r Report) map[string]string {
	out := map[string]string{}
	for _, p := range r.Pages {
		out[p.URL] = p.Change
	}
	return out
}

func TestSince_ShowsAddedRemovedAndChangedPages(t *testing.T) {
	m := site(t)
	if _, err := Since("x", time.Time{}); !errors.Is(err, ErrMissing) {
		t.Fatalf("err = %v, want ErrMissing", err)
	}
	read(t, m, map[string]string{"/a": "# A\nintro\n\n## Retry\nThree times.\nWaits.", "/b": "# B\nold", "/same": "# S\nsame"})
	if r := since(t, time.Time{}); !r.From.IsZero() {
		t.Fatalf("one reading gave %+v", r)
	}
	read(t, m, map[string]string{"/a": "# A\nintro\n\n## Retry\nFive times.\nWaits.", "/c": "# C\nnew", "/same": "# S\nsame"})
	r := since(t, time.Time{})
	if got := fmt.Sprint(kinds(r)); got != "map[/a:changed /b:removed /c:added]" {
		t.Fatalf("changes = %s", got)
	}
	s := r.Pages[0].Sections
	if len(s) != 1 || s[0].Heading != "Retry" || !slices.Equal(s[0].Added, []string{"Five times."}) || !slices.Equal(s[0].Removed, []string{"Three times."}) {
		t.Errorf("sections = %+v", s)
	}
}

func TestSince_IgnoresFormattingAndUnreadPages(t *testing.T) {
	m := site(t)
	read(t, m, map[string]string{"/a": "# A\nSee [the guide](/old).", "/b": "", "/c": "# C\ntext"})
	read(t, m, map[string]string{"/a": "# A\n\nSee  [the guide](/new).", "/b": "# B\nread now", "/c": ""})
	if r := since(t, time.Time{}); len(r.Pages) != 0 {
		t.Errorf("changes = %+v", r.Pages)
	}
}

func TestSince_LeavesOutLayoutEdits(t *testing.T) {
	m := site(t)
	before, after := map[string]string{}, map[string]string{}
	for i := range 8 {
		u := fmt.Sprintf("/p%d", i)
		before[u] = "# P\nbody\nCopyright 2025"
		after[u] = "# P\nbody\nCopyright 2026"
	}
	before["/real"] = "# R\nlimit is 10"
	after["/real"] = "# R\nlimit is 20"
	read(t, m, before)
	read(t, m, after)
	r := since(t, time.Time{})
	if len(r.Pages) != 1 || r.Pages[0].URL != "/real" || r.LayoutEdits != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestSince_ComparesWithAnOlderReading(t *testing.T) {
	m := site(t)
	for _, v := range []string{"one", "two", "three"} {
		read(t, m, map[string]string{"/a": "# A\n" + v})
	}
	r := since(t, time.Now().Add(-time.Hour))
	if s := r.Pages[0].Sections[0]; s.Removed[0] != "one" || s.Added[0] != "three" {
		t.Errorf("section = %+v", s)
	}
}

func TestBegin_ContinuesAndStartsOverForAnotherSite(t *testing.T) {
	m := site(t)
	p, err := Begin(m)
	if err != nil {
		t.Fatal(err)
	}
	first := p.id
	_ = p.Close()
	if p, err = Begin(m); err != nil || p.id != first {
		t.Fatalf("pass %d after %d, err %v", p.id, first, err)
	}
	_ = p.Close()
	read(t, m, map[string]string{"/a": "# A\none"})
	m.BaseURL = "https://other.dev"
	read(t, m, map[string]string{"/b": "# B\ntwo"})
	if r := since(t, time.Time{}); !r.From.IsZero() {
		t.Errorf("compared two different sites: %+v", r)
	}
}

func TestPrune_KeepsWhatRecentChangesNeed(t *testing.T) {
	m := site(t)
	for _, v := range []string{"one", "two", "three"} {
		read(t, m, map[string]string{"/a": "# A\n" + v})
	}
	path, err := Path("x")
	if err != nil {
		t.Fatal(err)
	}
	db, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-keepFor - time.Hour).UnixMilli()
	if _, err := db.Exec(`UPDATE passes SET finished = ? WHERE id <= 2`, old); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	read(t, m, map[string]string{"/a": "# A\nthree"})
	r := since(t, time.Now().Add(-10*keepFor))
	if s := r.Pages[0].Sections[0]; s.Removed[0] != "two" || s.Added[0] != "three" {
		t.Errorf("section = %+v", s)
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{"7d": "2026-12-15", "2w": "2026-12-08", "48h": "2026-12-20", "2026-11-01": "2026-11-01"} {
		if got, err := ParseSince(in, now); err != nil || got.Format(time.DateOnly) != want {
			t.Errorf("ParseSince(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseSince("last week", now); err == nil {
		t.Error("nonsense was accepted")
	}
}
