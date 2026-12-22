// Package godoc reads the documentation of Go modules, at exact versions, from
// the JSON API of pkg.go.dev.
package godoc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"pinax/internal/buildinfo"
)

// Site is where people read the docs that this package gets from API.
const Site = "https://pkg.go.dev/"

// API is the address of the JSON API. Tests replace it.
var API = "https://pkg.go.dev/v1/"

// interval is the least time between two requests. The API allows 45 a second.
const interval = time.Second / 30

// maxBody caps how much of one response is read.
const maxBody = 32 * 1024 * 1024

// ErrNotFound means pkg.go.dev has nothing for a module at that version. It is
// also the answer for private modules.
var ErrNotFound = errors.New("pkg.go.dev has no docs for this version")

// Module is a Go module, and the version of it to read. An empty Version means
// the latest.
type Module struct {
	Path    string
	Version string
}

// Page is one readable page of a module: its README or one of its packages.
// ContentURL is the API address that Decode understands the answer of.
type Page struct {
	URL        string
	ContentURL string
	Title      string
	Section    string
}

// ParseURL returns the module that a pkg.go.dev address is about. The path of an
// address without a version may turn out to be a package inside a module.
func ParseURL(rawURL string) (Module, bool) {
	path, ok := strings.CutPrefix(rawURL, Site)
	if !ok {
		return Module{}, false
	}
	path, _, _ = strings.Cut(path, "#")
	path, _, _ = strings.Cut(path, "?")
	mod, rest, _ := strings.Cut(strings.Trim(path, "/"), "@")
	version, _, _ := strings.Cut(rest, "/")
	host, _, hasPath := strings.Cut(mod, "/")
	if !hasPath || !strings.Contains(host, ".") {
		return Module{}, false
	}
	if version == "latest" {
		version = ""
	}
	return Module{Path: mod, Version: version}, true
}

// URL is the address of the module's page.
func (m Module) URL() string { return m.packageURL(m.Path) }

func (m Module) packageURL(pkg string) string {
	out := Site + m.Path
	if m.Version != "" {
		out += "@" + m.Version
	}
	return out + strings.TrimPrefix(pkg, m.Path)
}

var (
	notNameSafe = regexp.MustCompile(`[^a-z0-9]+`)
	untagged    = regexp.MustCompile(`[-.]\d{14}-([0-9a-f]{8})[0-9a-f]*$`)
)

// Name is a short name for the module's docs, such as "google-uuid-1-6-0". For a
// version without a tag, it has the start of the commit instead.
func (m Module) Name() string {
	path := strings.TrimPrefix(m.Path, "github.com/")
	version := strings.TrimPrefix(m.Version, "v")
	if commit := untagged.FindStringSubmatch(version); commit != nil {
		version = commit[1]
	}
	name := strings.ToLower(path + "-" + version)
	return strings.Trim(notNameSafe.ReplaceAllString(name, "-"), "-")
}

func (m Module) apiURL(route, path string, query url.Values) string {
	if m.Version != "" {
		query.Set("version", m.Version)
	}
	return API + route + "/" + path + "?" + query.Encode()
}

type packageList struct {
	Packages struct {
		Items []struct {
			Path            string `json:"path"`
			Name            string `json:"name"`
			Synopsis        string `json:"synopsis"`
			Redistributable bool   `json:"isRedistributable"`
		} `json:"items"`
		Next string `json:"nextPageToken"`
	} `json:"packages"`
}

// Pages lists the README and the packages of m that other modules can use.
// Internal packages and undocumented commands, which are mostly examples, are
// left out.
func Pages(ctx context.Context, client *http.Client, m Module) ([]Page, error) {
	var list packageList
	err := get(ctx, client, m.apiURL("packages", m.Path, url.Values{"limit": {"1000"}}), &list)
	var api *apiError
	if errors.As(err, &api) && api.Code == http.StatusBadRequest {
		if m.Path, err = moduleOf(ctx, client, m); err == nil {
			err = get(ctx, client, m.apiURL("packages", m.Path, url.Values{"limit": {"1000"}}), &list)
		}
	}
	if err != nil {
		return nil, describe(m, err)
	}
	pages := []Page{{
		URL:        m.URL() + "?tab=readme",
		ContentURL: m.apiURL("module", m.Path, url.Values{"readme": {"true"}}),
		Title:      m.Path + " README",
		Section:    "readme",
	}}
	restricted := false
	for {
		for _, p := range list.Packages.Items {
			restricted = restricted || !p.Redistributable
			if !p.Redistributable || isInternal(p.Path) || p.Name == "main" && p.Synopsis == "" {
				continue
			}
			pages = append(pages, Page{
				URL:        m.packageURL(p.Path),
				ContentURL: m.apiURL("package", p.Path, url.Values{"module": {m.Path}, "doc": {"md"}, "examples": {"true"}}),
				Title:      p.Path,
				Section:    "packages",
			})
		}
		token := list.Packages.Next
		if token == "" {
			break
		}
		list = packageList{}
		if err := get(ctx, client, m.apiURL("packages", m.Path, url.Values{"limit": {"1000"}, "token": {token}}), &list); err != nil {
			return nil, describe(m, err)
		}
	}
	if restricted && len(pages) == 1 {
		return nil, fmt.Errorf("%s: its license doesn't let pkg.go.dev show its docs", m.Path)
	}
	return pages, nil
}

func isInternal(pkg string) bool {
	return strings.Contains("/"+pkg+"/", "/internal/")
}

// moduleOf returns the path of the module that contains the package m.Path.
func moduleOf(ctx context.Context, client *http.Client, m Module) (string, error) {
	var pkg struct {
		ModulePath string `json:"modulePath"`
	}
	if err := get(ctx, client, m.apiURL("package", m.Path, url.Values{}), &pkg); err != nil {
		return "", err
	}
	if pkg.ModulePath == "" {
		return "", ErrNotFound
	}
	return pkg.ModulePath, nil
}

func describe(m Module, err error) error {
	name := m.Path
	if m.Version != "" {
		name += "@" + m.Version
	}
	return fmt.Errorf("%s: %w", name, err)
}

// apiError is the API's own description of what went wrong.
type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return fmt.Sprintf("pkg.go.dev: %s (%d)", e.Message, e.Code) }

func get(ctx context.Context, client *http.Client, address string, into any) error {
	if err := Wait(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", buildinfo.UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		failed := &apiError{Code: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
		_ = json.Unmarshal(body, failed)
		return failed
	}
	return json.Unmarshal(body, into)
}

var turn struct {
	sync.Mutex
	next time.Time
}

// Wait blocks until the next request to the API may be sent. All requests share
// one limit, however many modules are being read.
func Wait(ctx context.Context) error {
	turn.Lock()
	now := time.Now()
	at := turn.next
	if at.Before(now) {
		at = now
	}
	turn.next = at.Add(interval)
	turn.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(at)):
		return nil
	}
}

// IsContentURL reports whether address is the ContentURL of a Page.
func IsContentURL(address string) bool { return strings.HasPrefix(address, API) }

// Decode returns the Markdown in the API's answer for a Page.
func Decode(body []byte) (string, error) {
	var answer struct {
		Docs   string `json:"docs"`
		Path   string `json:"path"`
		Readme struct {
			Contents string `json:"contents"`
		} `json:"readme"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return "", fmt.Errorf("pkg.go.dev: %w", err)
	}
	if answer.Docs == "" {
		return answer.Readme.Contents, nil
	}
	docs := answer.Docs
	if _, rest, ok := strings.Cut(docs, "\n"); ok && strings.HasPrefix(docs, "# package ") {
		docs = "# " + answer.Path + "\n" + rest
	}
	return addHeadings(docs), nil
}

var (
	funcLine = regexp.MustCompile(`^func (?:\((?:\w+ )?\*?(\w+)(?:\[[^\]]*\])?\) )?(\w+)`)
	typeLine = regexp.MustCompile(`^type (\w+)`)
)

// addHeadings gives every function, method and type a heading of its own. The
// API only has one for all functions and one for all types, which would make them
// a single long section.
func addHeadings(docs string) string {
	lines := strings.Split(docs, "\n")
	out := make([]string, 0, len(lines))
	declarations, fenced := false, false
	for i, line := range lines {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
			if fenced && declarations && i+1 < len(lines) {
				if h := declarationHeading(lines[i+1]); h != "" {
					out = append(out, h, "")
				}
			}
		} else if !fenced && strings.HasPrefix(line, "## ") {
			declarations = line == "## Functions" || line == "## Types"
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// declarationHeading returns a heading with the anchor that pkg.go.dev uses.
func declarationHeading(line string) string {
	if m := typeLine.FindStringSubmatch(line); m != nil {
		return fmt.Sprintf("### type %s {#%s}", m[1], m[1])
	}
	m := funcLine.FindStringSubmatch(line)
	switch {
	case m == nil:
		return ""
	case m[1] != "":
		return fmt.Sprintf("### func %s.%s {#%s.%s}", m[1], m[2], m[1], m[2])
	default:
		return fmt.Sprintf("### func %s {#%s}", m[2], m[2])
	}
}
