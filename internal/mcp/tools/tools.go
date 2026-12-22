// Package tools implements the MCP tools exposed by pinax:
// list_docs, list_sections, search_pages, get_section_pages, and get_page.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	mcpsrv "github.com/mark3labs/mcp-go/server"

	"pinax/internal/cache"
	"pinax/internal/crawler"
	"pinax/internal/extractor"
	"pinax/internal/fulltext"
	"pinax/internal/manifest"
	"pinax/internal/pagefetch"
	"pinax/internal/renderer"
)

// Deps wires the runtime resources the tool handlers need.
//
// A single Deps instance serves one of two modes:
//   - **Single-manifest** (legacy `pinax serve <name>`): Manifests has exactly
//     one entry and the `docs` argument is optional.
//   - **Unified** (`pinax serve` with no positional arg): Manifests holds every
//     server on disk; tools require `docs` to disambiguate. The `Reload` hook
//     is called at the start of each routing tool so newly-added manifests
//     appear without a server restart.
//   - AutoIndex lets search_pages index the page text of sites that don't have
//     it yet, such as those added by an older version. textMu guards the state
//     of that background work, keyed by manifest name.
type Deps struct {
	Cache *cache.PageCache
	HTTP  *http.Client

	// Renderers is a name→impl registry consulted by fetchPage when the
	// resolved manifest carries a non-empty Renderer field. Missing keys
	// are built lazily via resolveRenderer so hot-added manifests work
	// without a server restart.
	Renderers map[string]renderer.Renderer

	// rendererMu guards Renderers for concurrent lazy construction.
	rendererMu sync.Mutex

	// Reload, if non-nil, replaces Manifests on every routing call. Cheap —
	// manifests are tiny JSON files. Set by the server constructor in unified
	// mode; left nil in legacy single-manifest mode.
	Reload func() (map[string]*manifest.Manifest, error)

	AutoIndex bool

	textMu      sync.Mutex
	textRunning map[string]bool
	textFailed  map[string]time.Time

	mu        sync.RWMutex
	manifests map[string]*manifest.Manifest

	// indexMu protects the per-manifest BM25 index cache. Keyed by the
	// *manifest.Manifest pointer so stale entries fall out automatically when
	// Reload swaps in a fresh map.
	indexMu    sync.Mutex
	indexCache map[*manifest.Manifest]*manifest.Index

	// sessionMu protects sessionCache for concurrent tool calls within a single
	// running server process.
	sessionMu    sync.RWMutex
	sessionCache map[string]string
}

// New wires up dependencies, applying defaults. For the legacy single-manifest
// mode pass exactly one entry in manifests.
func New(manifests map[string]*manifest.Manifest, c *cache.PageCache) *Deps {
	if manifests == nil {
		manifests = map[string]*manifest.Manifest{}
	}
	return &Deps{
		manifests:    manifests,
		Cache:        c,
		HTTP:         &http.Client{Timeout: 30 * time.Second},
		indexCache:   make(map[*manifest.Manifest]*manifest.Index),
		sessionCache: make(map[string]string),
		textRunning:  make(map[string]bool),
		textFailed:   make(map[string]time.Time),
	}
}

// NewSingle is a convenience constructor for legacy single-manifest mode.
func NewSingle(m *manifest.Manifest, c *cache.PageCache) *Deps {
	return New(map[string]*manifest.Manifest{m.Name: m}, c)
}

// Manifests returns the current snapshot (after a refresh if Reload is set).
func (d *Deps) Manifests() map[string]*manifest.Manifest {
	d.refresh()
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make(map[string]*manifest.Manifest, len(d.manifests))
	for k, v := range d.manifests {
		out[k] = v
	}
	return out
}

// refresh re-loads manifests from disk if a Reload hook is configured. Errors
// during refresh are ignored: we keep serving the last good snapshot.
func (d *Deps) refresh() {
	if d.Reload == nil {
		return
	}
	fresh, err := d.Reload()
	if err != nil || fresh == nil {
		return
	}
	d.mu.Lock()
	d.manifests = fresh
	d.mu.Unlock()
}

// resolve picks the manifest for a tool call. In single-manifest mode `docs`
// may be empty. Otherwise it must match an available name.
func (d *Deps) resolve(docs string) (*manifest.Manifest, error) {
	d.refresh()
	d.mu.RLock()
	defer d.mu.RUnlock()
	switch {
	case docs != "":
		m, ok := d.manifests[docs]
		if !ok {
			return nil, fmt.Errorf("docs %q not found (available: %s)", docs, strings.Join(sortedNames(d.manifests), ", "))
		}
		return m, nil
	case len(d.manifests) == 1:
		for _, m := range d.manifests {
			return m, nil
		}
	}
	names := sortedNames(d.manifests)
	if len(names) == 0 {
		return nil, errors.New("no docs available — run `pinax add <url>` first")
	}
	return nil, fmt.Errorf("specify `docs` (available: %s)", strings.Join(names, ", "))
}

func sortedNames(m map[string]*manifest.Manifest) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// docsArg extracts the optional `docs` argument.
func docsArg(req mcp.CallToolRequest) string {
	return strings.TrimSpace(req.GetString("docs", ""))
}

// ---------- list_docs ----------

// DocSummary describes one indexed docs server.
type DocSummary struct {
	Name      string `json:"name"`
	BaseURL   string `json:"baseUrl"`
	PageCount int    `json:"pageCount"`
	Platform  string `json:"platform,omitempty"`
}

// ListDocsTool returns the tool spec for list_docs.
func ListDocsTool() mcp.Tool {
	return mcp.NewTool("list_docs",
		mcp.WithDescription(
			"List every documentation site indexed in this Pinax instance. Call "+
				"this first to discover available `docs` values for the other tools. "+
				"In single-docs mode this returns a one-entry list.",
		),
	)
}

// ListDocs handler.
func (d *Deps) ListDocs(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ms := d.Manifests()
	out := make([]DocSummary, 0, len(ms))
	for _, name := range sortedNames(ms) {
		m := ms[name]
		out = append(out, DocSummary{
			Name:      m.Name,
			BaseURL:   m.BaseURL,
			PageCount: len(m.Pages),
			Platform:  m.Platform,
		})
	}
	return jsonResult(out)
}

// ---------- list_sections ----------

// SectionSummary describes one logical doc section.
type SectionSummary struct {
	Name        string   `json:"name"`
	PageCount   int      `json:"pageCount"`
	SamplePages []string `json:"samplePages,omitempty"`
}

// ListSectionsTool returns the tool spec for list_sections.
func ListSectionsTool() mcp.Tool {
	return mcp.NewTool("list_sections",
		mcp.WithDescription(
			"List the high-level documentation sections (categories) available "+
				"for one indexed docs site, with a sample of pages per section. "+
				"Call this first to get an overview of what's available.",
		),
		mcp.WithString("docs", mcp.Description("Docs name from list_docs. Omit when only one site is indexed.")),
	)
}

// ListSections handles the list_sections call.
func (d *Deps) ListSections(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	m, err := d.resolve(docsArg(req))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	groups := map[string][]crawler.Page{}
	for _, p := range m.Pages {
		section := p.Section
		if section == "" {
			section = "/"
		}
		groups[section] = append(groups[section], p)
	}

	out := make([]SectionSummary, 0, len(groups))
	for name, pages := range groups {
		s := SectionSummary{Name: name, PageCount: len(pages)}
		for i := 0; i < len(pages) && i < 3; i++ {
			s.SamplePages = append(s.SamplePages, pages[i].URL)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	return jsonResult(out)
}

// ---------- search_pages ----------

// SearchHit describes one page that matched a search. URL is what get_page takes.
// Heading and Snippet show the best matching part, and are empty when only the
// title matched. Link opens that part in a browser. All three are empty when the
// site has no text index.
type SearchHit struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Section string `json:"section"`
	Docs    string `json:"docs,omitempty"`
	Heading string `json:"heading,omitempty"`
	Link    string `json:"link,omitempty"`
	Snippet string `json:"snippet,omitempty"`

	score float64
}

// defaultSearchLimit keeps results with snippets to a readable size.
const defaultSearchLimit = 20

// SearchPagesTool spec.
func SearchPagesTool() mcp.Tool {
	return mcp.NewTool("search_pages",
		mcp.WithDescription(
			"Search the full text of documentation pages. Works with questions, "+
				"error messages, and option or function names. Each hit is a page, "+
				"with the `heading` and `snippet` of its best matching part. To read "+
				"that part, call get_page with the hit's `url` and `heading`. Omit "+
				"`docs` to search across every indexed site at once — each hit then "+
				"carries a `docs` field.",
		),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search text")),
		mcp.WithString("docs", mcp.Description("Docs name from list_docs. Omit to search across all indexed sites.")),
		mcp.WithNumber("limit", mcp.Description("Max results, default 20")),
	)
}

// SearchPages handler.
func (d *Deps) SearchPages(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	q, err := req.RequireString("query")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return mcp.NewToolResultError("query must not be empty"), nil
	}
	limit := req.GetInt("limit", defaultSearchLimit)
	if limit <= 0 || limit > 200 {
		limit = defaultSearchLimit
	}

	docs := docsArg(req)
	all := d.Manifests()

	// Cross-doc search when caller omits `docs` and we host more than one.
	if docs == "" && len(all) > 1 {
		note := d.ensureText(all)
		return searchResult(d.searchAcross(all, q, limit), note)
	}

	m, err := d.resolve(docs)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	note := d.ensureText(map[string]*manifest.Manifest{m.Name: m})
	hits, _ := d.searchOne(m, q, limit, nil)
	return searchResult(hits, note)
}

// sectionTip gives the exact get_page call for the first hit that names a
// section, or "" when none does. Agents otherwise tend to read whole pages, even
// when the hit already says which part answers the question.
func sectionTip(hits []SearchHit) string {
	i := slices.IndexFunc(hits, func(h SearchHit) bool { return h.Heading != "" })
	if i < 0 {
		return ""
	}
	return fmt.Sprintf("Next: read only the matching part, for example get_page with url %q and heading %q. "+
		"Each hit's `url` and `heading` work the same way. Leave out `heading` only if that part isn't enough.", hits[i].URL, hits[i].Heading)
}

// searchResult returns hits as JSON. The note and tip go in content blocks of
// their own, so the first block is always just the list.
func searchResult(hits []SearchHit, note string) (*mcp.CallToolResult, error) {
	res, err := jsonResult(hits)
	if err != nil {
		return nil, err
	}
	if note != "" {
		res.Content = append(res.Content, mcp.NewTextContent(note))
	}
	if tip := sectionTip(hits); tip != "" {
		res.Content = append(res.Content, mcp.NewTextContent(tip))
	}
	return res, nil
}

// searchOne searches page text when m has a text index, then falls back to
// ranking titles and URLs, and finally to substring/fuzzy matching. When it is
// one of several sites being searched, across is not nil and the returned hits
// carry the manifest name in their Docs field. byText reports whether the hits
// came from the text index.
func (d *Deps) searchOne(m *manifest.Manifest, q string, limit int, across *fulltext.Rarity) (hits []SearchHit, byText bool) {
	hits = textSearch(m, q, limit, across)
	byText = len(hits) > 0
	if !byText {
		hits = d.bm25Search(m, q, limit)
	}
	if len(hits) == 0 {
		for _, h := range manifest.FallbackSearch(m.Pages, q, limit) {
			if h.DocID < 0 || h.DocID >= len(m.Pages) {
				continue
			}
			p := m.Pages[h.DocID]
			hits = append(hits, SearchHit{URL: p.URL, Title: p.Title, Section: p.Section})
		}
	}
	if across != nil {
		for i := range hits {
			hits[i].Docs = m.Name
		}
	}
	return hits, byText
}

// textSearch returns nil when m has no text index, or it can't be read, so the
// caller can fall back to searching titles.
func textSearch(m *manifest.Manifest, q string, limit int, across *fulltext.Rarity) []SearchHit {
	var found []fulltext.Hit
	var err error
	if across != nil {
		found, err = across.Search(m.Name, limit)
	} else {
		found, err = fulltext.Search(m.Name, q, limit)
	}
	if err != nil {
		return nil
	}
	hits := make([]SearchHit, 0, len(found))
	for _, h := range found {
		hits = append(hits, SearchHit{URL: h.URL, Title: h.Title, Section: h.Category, Heading: h.Heading, Link: h.Link, Snippet: h.Snippet, score: h.Score})
	}
	return hits
}

// searchAcross runs searchOne against every manifest. Text hits are merged by
// score. Other rankers' scores are not comparable between sites, so each of
// those sites is interleaved with the merged list instead.
func (d *Deps) searchAcross(all map[string]*manifest.Manifest, q string, limit int) []SearchHit {
	perDoc := max(limit, 5)
	names := sortedNames(all)
	across := fulltext.NewRarity(names, q)
	var merged []SearchHit
	var others [][]SearchHit
	for _, n := range names {
		hits, byText := d.searchOne(all[n], q, perDoc, across)
		if byText {
			merged = append(merged, hits...)
		} else {
			others = append(others, hits)
		}
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].score > merged[j].score })
	return interleave(append([][]SearchHit{merged}, others...), limit)
}

// interleave takes one hit from each bucket in turn until limit is reached.
func interleave(buckets [][]SearchHit, limit int) []SearchHit {
	out := make([]SearchHit, 0, limit)
	for i := 0; len(out) < limit; i++ {
		progressed := false
		for _, b := range buckets {
			if i < len(b) && len(out) < limit {
				out = append(out, b[i])
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return out
}

// bm25Search runs the BM25 ranker for q against m and returns SearchHits.
// Returns nil when the index is missing, stale, or has no matches — the
// caller then falls back to the legacy substring/fuzzy pipeline.
func (d *Deps) bm25Search(m *manifest.Manifest, q string, limit int) []SearchHit {
	idx := d.loadIndex(m)
	if idx == nil {
		return nil
	}
	hits := idx.Search(q, limit)
	if len(hits) == 0 {
		return nil
	}
	out := make([]SearchHit, 0, len(hits))
	for _, h := range hits {
		if h.DocID < 0 || h.DocID >= len(m.Pages) {
			continue
		}
		p := m.Pages[h.DocID]
		out = append(out, SearchHit{URL: p.URL, Title: p.Title, Section: p.Section})
	}
	return out
}

// loadIndex returns the BM25 index for m, lazily reading it from disk and
// caching it keyed by *Manifest pointer (so Reload-swapped manifests
// invalidate naturally). Returns nil when no usable index exists.
func (d *Deps) loadIndex(m *manifest.Manifest) *manifest.Index {
	if m == nil {
		return nil
	}
	d.indexMu.Lock()
	if idx, ok := d.indexCache[m]; ok {
		d.indexMu.Unlock()
		return idx
	}
	d.indexMu.Unlock()

	idx, err := manifest.LoadIndex(m.Name)
	if err != nil {
		return nil
	}

	d.indexMu.Lock()
	if d.indexCache == nil {
		d.indexCache = make(map[*manifest.Manifest]*manifest.Index)
	}
	d.indexCache[m] = idx
	d.indexMu.Unlock()
	return idx
}

// ---------- get_section_pages ----------

// GetSectionPagesTool spec.
func GetSectionPagesTool() mcp.Tool {
	return mcp.NewTool("get_section_pages",
		mcp.WithDescription(
			"Return every page belonging to a named section. Use after "+
				"list_sections to drill into one category.",
		),
		mcp.WithString("section", mcp.Required(), mcp.Description("Section name from list_sections")),
		mcp.WithString("docs", mcp.Description("Docs name from list_docs. Omit when only one site is indexed.")),
	)
}

// GetSectionPages handler.
func (d *Deps) GetSectionPages(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	m, err := d.resolve(docsArg(req))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	section, err := req.RequireString("section")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	var out []SearchHit
	seen := map[string]struct{}{}
	for _, p := range m.Pages {
		s := p.Section
		if s == "" {
			s = "/"
		}
		seen[s] = struct{}{}
		if p.Section == section || (section == "/" && p.Section == "") {
			out = append(out, SearchHit{URL: p.URL, Title: p.Title, Section: p.Section})
		}
	}
	if len(out) == 0 {
		available := make([]string, 0, len(seen))
		for s := range seen {
			available = append(available, s)
		}
		sort.Strings(available)
		return mcp.NewToolResultError(fmt.Sprintf("no pages found in section %q (available: %s)", section, strings.Join(available, ", "))), nil
	}
	return jsonResult(out)
}

// ---------- get_page ----------

// GetPageTool spec.
func GetPageTool() mcp.Tool {
	return mcp.NewTool("get_page",
		mcp.WithDescription(
			"Read documentation as Markdown. After search_pages, pass a hit's "+
				"`url` and `heading` to get only the matching part, which is usually "+
				"enough and much shorter. Omit `heading` when you need the whole page. "+
				"Pass the URL exactly as returned by search_pages or list_sections. "+
				"Cached for 24h.",
		),
		mcp.WithString("url", mcp.Required(), mcp.Description("Page URL")),
		mcp.WithString("heading", mcp.Description("The `heading` of a search_pages hit. Returns only that part of the page, with its subsections. Omit for the whole page.")),
	)
}

// GetPage handler.
func (d *Deps) GetPage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	url, err := req.RequireString("url")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	url = crawler.CanonicalURL(url)

	content, err := d.fetchPage(ctx, url)
	if err != nil {
		return jsonError(err.Error(), url, suggestionFor(err)), nil
	}
	heading := strings.TrimSpace(req.GetString("heading", ""))
	if heading == "" {
		return mcp.NewToolResultText(content), nil
	}
	part, ok := extractor.FindSection(content, heading)
	if !ok {
		return mcp.NewToolResultText(fmt.Sprintf("(No heading %q on this page now. Returning the whole page.)\n\n%s", heading, content)), nil
	}
	return mcp.NewToolResultText("Source: " + url + "\n\n" + part), nil
}

func (d *Deps) fetchPage(ctx context.Context, url string) (string, error) {
	d.sessionMu.RLock()
	if v, ok := d.sessionCache[url]; ok {
		d.sessionMu.RUnlock()
		return v, nil
	}
	d.sessionMu.RUnlock()

	if d.Cache != nil {
		if v, hit, err := d.Cache.Get(url); err == nil && hit {
			d.storeSession(url, v)
			return v, nil
		}
	}

	var r renderer.Renderer
	if name := d.rendererForURL(url); name != "" {
		var err error
		if r, err = d.resolveRenderer(name); err != nil {
			return "", &pagefetch.Error{Code: "RENDERER_UNAVAILABLE", Err: err}
		}
	}
	out, err := pagefetch.Get(ctx, d.HTTP, r, crawler.Page{URL: url, ContentURL: d.contentURLFor(url)})
	if err != nil {
		return "", err
	}

	d.storeSession(url, out)
	if d.Cache != nil {
		_ = d.Cache.Set(url, out)
	}
	return out, nil
}

// contentURLFor returns the per-page Markdown content URL recorded in any
// loaded manifest for canonicalURL, or canonicalURL itself when none is set.
func (d *Deps) contentURLFor(canonicalURL string) string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	for _, m := range d.manifests {
		for _, p := range m.Pages {
			if p.URL == canonicalURL && p.ContentURL != "" {
				return p.ContentURL
			}
		}
	}
	return canonicalURL
}

// rendererForURL returns the renderer name declared by whichever manifest
// owns canonicalURL, or "" when the URL isn't found or the owning manifest
// has no renderer configured.
func (d *Deps) rendererForURL(canonicalURL string) string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	for _, m := range d.manifests {
		if m.Renderer == "" {
			continue
		}
		for _, p := range m.Pages {
			if p.URL == canonicalURL {
				return m.Renderer
			}
		}
	}
	return ""
}

// resolveRenderer returns the renderer for `name`, constructing it once
// on first use. A missing JINA_API_KEY (or any other config error) is
// surfaced verbatim so the user gets a clear fix path in the tool result.
func (d *Deps) resolveRenderer(name string) (renderer.Renderer, error) {
	d.rendererMu.Lock()
	defer d.rendererMu.Unlock()
	if d.Renderers == nil {
		d.Renderers = map[string]renderer.Renderer{}
	}
	if r, ok := d.Renderers[name]; ok && r != nil {
		return r, nil
	}
	switch name {
	case renderer.NameJina:
		r, err := renderer.NewJina(renderer.DefaultOptions())
		if err != nil {
			return nil, err
		}
		d.Renderers[name] = r
		return r, nil
	default:
		return nil, fmt.Errorf("unknown renderer %q", name)
	}
}

func (d *Deps) storeSession(url, content string) {
	d.sessionMu.Lock()
	d.sessionCache[url] = content
	d.sessionMu.Unlock()
}

func suggestionFor(err error) string {
	var fe *pagefetch.Error
	if errors.As(err, &fe) {
		switch {
		case strings.HasPrefix(fe.Code, "HTTP_404"):
			return "Page may have moved. Try search_pages with related keywords."
		case strings.HasPrefix(fe.Code, "HTTP_5"):
			return "Upstream documentation site is currently failing. Retry shortly."
		case fe.Code == "FETCH_FAILED":
			return "Network error reaching the documentation site. Verify connectivity."
		case fe.Code == "RENDERER_UNAVAILABLE":
			return "This site needs a JS renderer. Set JINA_API_KEY (free key at https://jina.ai/reader) in the pinax server env and restart the MCP client."
		case fe.Code == "RENDERER_FAILED":
			return "The JS renderer errored — check that JINA_API_KEY is valid and the Jina Reader rate limit isn't exceeded."
		}
	}
	return ""
}

// ---------- Register ----------

// Register adds all tools to s, wrapping each handler with the supplied
// middleware (typically logging).
func (d *Deps) Register(s *mcpsrv.MCPServer, wrap func(mcpsrv.ToolHandlerFunc) mcpsrv.ToolHandlerFunc) {
	if wrap == nil {
		wrap = func(h mcpsrv.ToolHandlerFunc) mcpsrv.ToolHandlerFunc { return h }
	}
	s.AddTool(ListDocsTool(), wrap(d.ListDocs))
	s.AddTool(ListSectionsTool(), wrap(d.ListSections))
	s.AddTool(SearchPagesTool(), wrap(d.SearchPages))
	s.AddTool(GetSectionPagesTool(), wrap(d.GetSectionPages))
	s.AddTool(GetPageTool(), wrap(d.GetPage))
	s.AddTool(WhatChangedTool(), wrap(d.WhatChanged))
}

// ---------- helpers ----------

func jsonResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

func jsonError(msg, url, suggestion string) *mcp.CallToolResult {
	payload := map[string]string{"error": msg, "url": url}
	if suggestion != "" {
		payload["suggestion"] = suggestion
	}
	b, _ := json.Marshal(payload)
	return mcp.NewToolResultError(string(b))
}
