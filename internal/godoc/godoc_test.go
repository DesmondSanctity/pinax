package godoc_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pinax/internal/crawler"
	"pinax/internal/extractor"
	"pinax/internal/godoc"
	"pinax/internal/pagefetch"
)

func serve(t *testing.T, answer func(path, version, token string) (int, any)) *http.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		status, body := answer(r.URL.Path, q.Get("version"), q.Get("token"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	old := godoc.API
	godoc.API = srv.URL + "/v1/"
	t.Cleanup(func() { godoc.API = old; srv.Close() })
	return srv.Client()
}

type object = map[string]any

func list(next string, items ...object) object {
	return object{"packages": object{"items": items, "nextPageToken": next}}
}

func pkg(path, name, synopsis string) object {
	return object{"path": path, "name": name, "synopsis": synopsis, "isRedistributable": true}
}

func TestParseURL(t *testing.T) {
	for url, want := range map[string]godoc.Module{
		"https://pkg.go.dev/github.com/google/uuid@v1.6.0":                 {Path: "github.com/google/uuid", Version: "v1.6.0"},
		"https://pkg.go.dev/github.com/gofiber/fiber/v2@v2.52.0/log":       {Path: "github.com/gofiber/fiber/v2", Version: "v2.52.0"},
		"https://pkg.go.dev/golang.org/x/net/html?tab=versions#Parse":      {Path: "golang.org/x/net/html"},
		"https://pkg.go.dev/github.com/docker/docker@v27.0.0+incompatible": {Path: "github.com/docker/docker", Version: "v27.0.0+incompatible"},
		"https://pkg.go.dev/gorm.io/gorm@latest":                           {Path: "gorm.io/gorm"},
	} {
		if got, ok := godoc.ParseURL(url); !ok || got != want {
			t.Errorf("%s: got %+v %v, want %+v", url, got, ok, want)
		}
	}
	for _, url := range []string{"https://pkg.go.dev/", "https://pkg.go.dev/about", "https://pkg.go.dev/net/http", "https://go.dev/doc/effective_go"} {
		if got, ok := godoc.ParseURL(url); ok {
			t.Errorf("%s is not a module, got %+v", url, got)
		}
	}
}

func TestModuleName(t *testing.T) {
	for want, m := range map[string]godoc.Module{
		"google-uuid-1-6-0":                 {Path: "github.com/google/uuid", Version: "v1.6.0"},
		"gorilla-websocket-d67f4185":        {Path: "github.com/gorilla/websocket", Version: "v1.5.4-0.20240701034025-d67f41855da4"},
		"vt10x-820417d0":                    {Path: "github.com/vt10x", Version: "v0.0.0-20220119200601-820417d04eec"},
		"golang-org-x-net":                  {Path: "golang.org/x/net"},
		"docker-docker-27-0-0-incompatible": {Path: "github.com/docker/docker", Version: "v27.0.0+incompatible"},
	} {
		if got := m.Name(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestPages(t *testing.T) {
	client := serve(t, func(path, version, token string) (int, any) {
		switch {
		case path == "/v1/packages/example.com/m/sub":
			return 400, object{"code": 400, "message": "is a package, not a module"}
		case path == "/v1/package/example.com/m/sub":
			return 200, object{"modulePath": "example.com/m"}
		case path != "/v1/packages/example.com/m" || version != "v1.2.0":
			return 404, object{"code": 404, "message": "not found"}
		case token == "":
			return 200, list("more",
				pkg("example.com/m", "m", "Package m."),
				pkg("example.com/m/internal/x", "x", "Package x."),
				pkg("example.com/m/examples/one", "main", ""))
		default:
			return 200, list("", pkg("example.com/m/sub", "sub", ""), pkg("example.com/m/cmd/tool", "main", "Tool does things."))
		}
	})
	for _, path := range []string{"example.com/m", "example.com/m/sub"} {
		pages, err := godoc.Pages(t.Context(), client, godoc.Module{Path: path, Version: "v1.2.0"})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range pages {
			got = append(got, strings.TrimPrefix(p.URL, godoc.Site))
		}
		want := "example.com/m@v1.2.0?tab=readme example.com/m@v1.2.0 example.com/m@v1.2.0/sub example.com/m@v1.2.0/cmd/tool"
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %v", path, got)
		}
	}
	if _, err := godoc.Pages(t.Context(), client, godoc.Module{Path: "example.com/m", Version: "v9.0.0"}); !errors.Is(err, godoc.ErrNotFound) {
		t.Errorf("unknown version: got %v", err)
	}
}

const docs = "# package m\n\nPackage m does things.\n\n## Functions\n\n```go\nfunc New(r io.Reader) *Decoder\n```\nNew makes one.\n\n#### Example\n\n```go\nfunc main() {}\n```\n\n## Types\n\n```go\ntype Decoder struct {\n```\nDecoder decodes.\n\n```go\nfunc (d *Decoder) Decode(v any) error\n```\nDecode reads v.\n\n```go\nfunc (l *List[T]) Push(v T)\n```\nPush adds v.\n"

func TestGet_EveryDeclarationIsASection(t *testing.T) {
	client := serve(t, func(string, string, string) (int, any) {
		return 200, object{"path": "example.com/m", "docs": docs}
	})
	got, err := pagefetch.Get(t.Context(), client, nil, crawler.Page{URL: "https://pkg.go.dev/example.com/m@v1.2.0", ContentURL: godoc.API + "package/example.com/m"})
	if err != nil {
		t.Fatal(err)
	}
	anchors := map[string]string{}
	for _, s := range extractor.Sections(got) {
		anchors[s.Heading] = s.Anchor
	}
	for heading, anchor := range map[string]string{"func New": "New", "type Decoder": "Decoder", "func Decoder.Decode": "Decoder.Decode", "func List.Push": "List.Push", "example.com/m": ""} {
		if a, ok := anchors[heading]; !ok || anchor != "" && a != anchor {
			t.Errorf("%q: anchor %q, found %v", heading, a, ok)
		}
	}
	if part, ok := extractor.FindSection(got, "func Decoder.Decode"); !ok || !strings.Contains(part, "Decode reads v.") || strings.Contains(part, "Push") {
		t.Errorf("one method: %q", part)
	}
}

func TestDecode_Readme(t *testing.T) {
	got, err := godoc.Decode([]byte(`{"path":"example.com/m","readme":{"filepath":"README.md","contents":"# M\n\nHello."}}`))
	if err != nil || got != "# M\n\nHello." {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestPrivate(t *testing.T) {
	t.Setenv("GOPRIVATE", "*.corp.com, github.com/me/*")
	t.Setenv("GONOPROXY", "")
	for module, want := range map[string]bool{
		"git.corp.com/a/b":      true,
		"github.com/me/secret":  true,
		"github.com/me/a/v2":    true,
		"github.com/you/public": false,
		"github.com/me":         false,
	} {
		if got := godoc.Private(module); got != want {
			t.Errorf("%s: got %v", module, got)
		}
	}
	file := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(file, []byte("GOFLAGS=-mod=mod\nGOPRIVATE=example.org/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPRIVATE", "")
	t.Setenv("GOENV", file)
	if !godoc.Private("example.org/x/y") || godoc.Private("example.org/z") {
		t.Error("the setting saved by `go env -w` was not used")
	}
}
