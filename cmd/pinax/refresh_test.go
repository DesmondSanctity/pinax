package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"pinax/internal/manifest"
	"pinax/internal/renderer"
)

func docsServer(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/llms.txt":
			for _, p := range []string{"a", "blog/x", "b", "c"} {
				_, _ = fmt.Fprintf(w, "- [%s](%s/docs/%s)\n", p, srv.URL, p)
			}
		case strings.HasPrefix(r.URL.Path, "/docs/"):
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(status)
			_, _ = fmt.Fprint(w, body)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRecrawl_KeepsAddOptions(t *testing.T) {
	srv := docsServer(t, "", http.StatusOK)
	m := &manifest.Manifest{Name: "x", BaseURL: srv.URL, Excludes: []string{"/blog/"}, MaxPages: 2}
	got, err := recrawl(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Pages) != 2 || strings.Contains(got.Pages[1].URL, "/blog/") {
		t.Errorf("options not applied: %+v", got.Pages)
	}
	if !reflect.DeepEqual(got.Excludes, m.Excludes) || got.MaxPages != m.MaxPages {
		t.Errorf("options not carried forward: %+v", got)
	}
}

func TestRecrawl_RechecksRenderer(t *testing.T) {
	full := "<html><body><main><p>" + strings.Repeat("real docs text ", 60) + "</p></main></body></html>"
	shell := `<html><body><div id="root"></div></body></html>`
	for _, tc := range []struct {
		name, body string
		status     int
		want       string
	}{
		{"readable pages drop it", full, http.StatusOK, ""},
		{"empty shells keep it", shell, http.StatusOK, renderer.NameJina},
		{"failed fetches keep it", full, http.StatusBadGateway, renderer.NameJina},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := docsServer(t, tc.body, tc.status)
			got, err := recrawl(context.Background(), &manifest.Manifest{Name: "x", BaseURL: srv.URL, Renderer: renderer.NameJina})
			if err != nil {
				t.Fatal(err)
			}
			if got.Renderer != tc.want {
				t.Errorf("renderer = %q, want %q", got.Renderer, tc.want)
			}
		})
	}
}
