package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pinax/internal/catalog"
	"pinax/internal/fulltext"
	"pinax/internal/manifest"
	"pinax/internal/project"
)

func TestPlan(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := plan(catalog.WithPackages(), []project.Dependency{
		{Ecosystem: "npm", Name: "react", Version: "18.3.1"},
		{Ecosystem: "npm", Name: "react-dom", Version: "18.3.1"},
		{Ecosystem: "npm", Name: "next", Version: "12.0.0"},
		{Ecosystem: "npm", Name: "left-pad", Version: "1.0.0"},
		{Ecosystem: "npm", Name: "resend", Version: "4.0.0"},
	}, []string{"resend"})
	if len(p.sites) != 1 || p.sites[0].Name != "react-18" || len(p.sites[0].packages) != 2 {
		t.Errorf("sites: %+v", p.sites)
	}
	if len(p.wrong) != 1 || p.wrong[0].Name != "nextjs" {
		t.Errorf("docs for another version should be left out: %+v", p.wrong)
	}
	if len(p.unknown) != 1 || p.unknown[0] != "left-pad" {
		t.Errorf("unknown: %v", p.unknown)
	}
	var out bytes.Buffer
	p.print(&out, []string{"package.json"})
	for _, want := range []string{"react 18.3.1, react-dom 18.3.1", "another version", "left-pad"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPlan_GoModules(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GOPRIVATE", "corp.example.com")
	p := plan(catalog.WithPackages(), []project.Dependency{
		{Ecosystem: "go", Name: "github.com/google/uuid", Version: "1.6.0"},
		{Ecosystem: "go", Name: "github.com/spf13/cobra", Version: "1.8.0"},
		{Ecosystem: "go", Name: "github.com/gofiber/fiber/v2", Version: "2.52.0"},
		{Ecosystem: "go", Name: "github.com/gofiber/fiber/v9", Version: "9.0.0"},
		{Ecosystem: "go", Name: "corp.example.com/secret", Version: "1.0.0"},
	}, nil)
	var got []string
	for _, s := range p.sites {
		got = append(got, s.URL)
	}
	for _, want := range []string{"https://pkg.go.dev/github.com/google/uuid@v1.6.0", "https://pkg.go.dev/github.com/gofiber/fiber/v9@v9.0.0"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if slices.ContainsFunc(got, func(u string) bool { return strings.Contains(u, "cobra@") || strings.Contains(u, "corp.") }) {
		t.Errorf("cobra has a guide in the catalog and corp is private, got %v", got)
	}
	if len(p.private) != 1 || p.private[0] != "corp.example.com/secret" {
		t.Errorf("private: %v", p.private)
	}
}

func TestProposalPrint_NothingToAdd(t *testing.T) {
	p := plan(catalog.WithPackages(), []project.Dependency{
		{Ecosystem: "npm", Name: "left-pad", Version: "1.0.0"},
	}, nil)
	var out bytes.Buffer
	p.print(&out, []string{"package.json"})
	got := out.String()
	if strings.Contains(got, "Docs to add") {
		t.Errorf("announced a list with nothing in it:\n%s", got)
	}
	for _, want := range []string{"Read package.json.", "no matching docs", "left-pad", "pinax add <url>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRunInit_AddsOnlyTheRightVersionAndConnects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/llms.txt":
			for _, p := range []string{"docs/4/a", "docs/4/b", "docs/3/a", "docs/3/b"} {
				_, _ = fmt.Fprintf(w, "- [%s](%s/%s)\n", p, srv.URL, p)
			}
		case strings.HasPrefix(r.URL.Path, "/docs/3"), strings.HasPrefix(r.URL.Path, "/docs/4"):
			_, _ = fmt.Fprintf(w, "<html><body><main><h1>Page</h1><p>%s</p></main></body></html>", strings.Repeat("useful words here ", 60))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	err := runInit(context.Background(), []planned{
		{Docs: catalog.Docs{Name: "thing-3", URL: srv.URL + "/docs/3"}},
		{Docs: catalog.Docs{Name: "gone", URL: srv.URL + "/docs/2"}},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load("thing-3")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Pages) != 2 || !strings.Contains(m.Pages[0].URL, "/docs/3/") || m.Scope != srv.URL+"/docs/3" {
		t.Errorf("wrong pages: %+v", m)
	}
	if done, err := fulltext.Complete("thing-3"); err != nil || !done {
		t.Errorf("page text not read: %v, %v", done, err)
	}
	config, err := os.ReadFile(filepath.Join(".", ".mcp.json"))
	if err != nil || !strings.Contains(string(config), `"thing-3"`) || strings.Contains(string(config), "gone") {
		t.Errorf("config: %s, %v", config, err)
	}
}

func TestLooksLikeURL(t *testing.T) {
	for in, want := range map[string]bool{"nextjs": false, "nextjs@15": false, "django@5.2": false, "x.dev": true, "https://x.dev/@scope/a": true, "localhost/docs": true} {
		if got := looksLikeURL(in); got != want {
			t.Errorf("looksLikeURL(%q) = %v", in, got)
		}
	}
}

func TestLoadNamed_LeavesOutMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, n := range []string{"a", "b"} {
		if err := manifest.Save(&manifest.Manifest{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := loadNamed([]string{"a", "missing"})
	if err != nil || len(got) != 1 || got["a"] == nil {
		t.Errorf("got %v, %v", got, err)
	}
}
