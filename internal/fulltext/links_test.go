package fulltext

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pinax/internal/crawler"
	"pinax/internal/manifest"
)

func TestSearch_LinksToTheWebPageOnlyWhenItExists(t *testing.T) {
	for name, webPages := range map[string]bool{"both forms": true, "markdown only": false} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, ".md"):
					w.Header().Set("Content-Type", "text/markdown")
					_, _ = w.Write([]byte("# Page\n\n## Limits\n\n> [card] [Quota](/q.md) resets daily\n"))
				case webPages:
					w.Header().Set("Content-Type", "text/html")
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			build(t, &manifest.Manifest{Name: "site", Pages: []crawler.Page{{URL: srv.URL + "/a.md", Title: "A"}}})

			want := srv.URL + "/a.md#limits"
			if webPages {
				want = srv.URL + "/a#limits"
			}
			hits := search(t, "quota")
			if len(hits) != 1 || hits[0].Link != want || hits[0].URL != srv.URL+"/a.md" || hits[0].Snippet != "Quota resets daily" {
				t.Errorf("hits = %+v, want link %s", hits, want)
			}
		})
	}
}

func TestSearch_SnippetLeavesOutTheSourceLine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		_, _ = w.Write([]byte("# Zebra guide\nSource: http://" + r.Host + "/a\n\nHow to care for one.\n"))
	}))
	defer srv.Close()
	build(t, &manifest.Manifest{Name: "site", Pages: []crawler.Page{{URL: srv.URL + "/a", Title: "A"}}})
	if hits := search(t, "zebra"); len(hits) != 1 || strings.Contains(hits[0].Snippet, "Source") {
		t.Errorf("hits = %+v", hits)
	}
}
