// Command pinax turns any documentation site into a local MCP server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"pinax/internal/buildinfo"
	"pinax/internal/cache"
	"pinax/internal/catalog"
	"pinax/internal/crawler"
	"pinax/internal/doctor"
	"pinax/internal/fulltext"
	"pinax/internal/godoc"
	"pinax/internal/history"
	"pinax/internal/logger"
	"pinax/internal/manifest"
	mcpserver "pinax/internal/mcp/server"
	"pinax/internal/preflight"
	"pinax/internal/renderer"
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}
	cmd, rest := os.Args[1], os.Args[2:]

	var err error
	switch cmd {
	case "init":
		err = cmdInit(rest)
	case "add":
		err = cmdAdd(rest)
	case "list":
		err = cmdList()
	case "remove", "rm":
		err = cmdRemove(rest)
	case "refresh":
		err = cmdRefresh(rest)
	case "diff":
		err = cmdDiff(rest)
	case "search":
		err = cmdSearch(rest)
	case "doctor":
		err = cmdDoctor(rest)
	case "serve":
		err = cmdServe(rest)
	case "cache":
		err = cmdCache(rest)
	case "config":
		err = cmdConfig(rest)
	case "catalog":
		err = cmdCatalog(rest)
	case "-v", "--version", "version":
		printVersion(os.Stdout)
	case "-h", "--help", "help":
		if len(rest) > 0 {
			printCommandHelp(os.Stdout, rest[0])
			return
		}
		usage(os.Stdout)
	default:
		usage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pinax:", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	if isTerminalWriter(w) {
		printBanner(w)
		fmt.Fprintln(w)
	}
	fmt.Fprintln(w, `pinax — turn any docs site into a local MCP server

Usage:
  pinax init [--yes] [--dry-run] [--skip NAME ...] [--no-config]
  pinax add <url|catalog-name[@version]> [--name NAME] [--exclude PATTERN ...] [--max-pages N] [--titles-only]
  pinax list
  pinax remove <name>
  pinax refresh <name> [--rebuild-index]
  pinax diff <name> [--since WHEN] [--limit N]
  pinax search <name> <query>
  pinax doctor <name> [--json]
  pinax serve [<name> ...] [--http] [--port N]
  pinax cache clear [--older-than DURATION]
  pinax config claude [--project]
  pinax catalog list|refresh
  pinax help <command>
  pinax --version`)
}

// printCommandHelp prints the FlagSet usage for a single subcommand.
func printCommandHelp(w io.Writer, cmd string) {
	switch cmd {
	case "init":
		fs, _ := newInitFlags()
		fmt.Fprintln(w, "Usage: pinax init [flags]")
		fmt.Fprintln(w, "  Adds the docs for the versions in package.json, go.mod or pyproject.toml.")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "add":
		fs, _ := newAddFlags()
		fmt.Fprintln(w, "Usage: pinax add <url> [flags]")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "serve":
		fs, _ := newServeFlags()
		fmt.Fprintln(w, "Usage: pinax serve [<name> ...] [flags]")
		fmt.Fprintln(w, "  With no <name>, hosts every indexed manifest in a single unified server.")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "cache":
		fs := newCacheFlags()
		fmt.Fprintln(w, "Usage: pinax cache clear [flags]")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "refresh":
		fs := flag.NewFlagSet("refresh", flag.ContinueOnError)
		fs.Bool("rebuild-index", false, "only rebuild the title index; skip re-crawling")
		fmt.Fprintln(w, "Usage: pinax refresh <name> [flags]")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "diff":
		fs, _ := newDiffFlags()
		fmt.Fprintln(w, "Usage: pinax diff <name> [flags]")
		fmt.Fprintln(w, "  Shows what changed in the docs since the previous `pinax refresh`.")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "search":
		fs := flag.NewFlagSet("search", flag.ContinueOnError)
		fs.Int("limit", 10, "max results")
		fmt.Fprintln(w, "Usage: pinax search <name> <query> [flags]")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "doctor":
		fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
		fs.Bool("json", false, "emit JSON suitable for bug reports")
		fmt.Fprintln(w, "Usage: pinax doctor <name> [flags]")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "config":
		fs, _, _, _ := newConfigClaudeFlags()
		fmt.Fprintln(w, "Usage: pinax config claude [flags]")
		fs.SetOutput(w)
		fs.PrintDefaults()
	case "list":
		fmt.Fprintln(w, "Usage: pinax list")
	case "remove", "rm":
		fmt.Fprintln(w, "Usage: pinax remove <name>")
	case "catalog":
		fmt.Fprintln(w, "Usage: pinax catalog list|refresh")
		fmt.Fprintln(w, "  list     print every curated docs site bundled with this binary")
		fmt.Fprintln(w, "  refresh  fetch the latest catalog from $PINAX_CATALOG_URL (or the default)")
	default:
		fmt.Fprintf(w, "unknown command %q\n\n", cmd)
		usage(w)
	}
}

// ---------- add ----------

type addOpts struct {
	name              *string
	maxPages          *int
	concurrency       *int
	excludes          multiString
	noPreflight       *bool
	rendererMode      *string
	renderConcurrency *int
	titlesOnly        *bool
}

func newAddFlags() (*flag.FlagSet, *addOpts) {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	o := &addOpts{
		name:              fs.String("name", "", "manifest name (defaults to derived from host)"),
		maxPages:          fs.Int("max-pages", 0, "override default max pages"),
		concurrency:       fs.Int("concurrency", 0, "override default number of parallel requests"),
		noPreflight:       fs.Bool("no-preflight", false, "skip the content-density check (use only if you know the site works)"),
		rendererMode:      fs.String("renderer", "auto", "JS renderer for SPA sites: auto|jina|off"),
		renderConcurrency: fs.Int("render-concurrency", 0, "override renderer worker count (default 8)"),
		titlesOnly:        fs.Bool("titles-only", false, "index page titles and URLs only; don't download page text"),
	}
	fs.Var(&o.excludes, "exclude", "URL substring(s) to skip (repeatable)")
	return fs, o
}

func cmdAdd(args []string) error {
	fs, o := newAddFlags()
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return fmt.Errorf("add: missing <url> or catalog name")
	}
	rawURL := fs.Arg(0)

	// Catalog shortcut: bare names (no scheme, no dot) resolve through the
	// curated catalog. URLs and host:port forms bypass the lookup.
	if !looksLikeURL(rawURL) {
		c := catalog.Load()
		if strings.Contains(rawURL, "@") {
			c = catalog.WithPackages()
		}
		d, ok := c.Resolve(rawURL)
		if !ok {
			return fmt.Errorf("add: %q is not a URL and not in the catalog (try `pinax catalog list`)", rawURL)
		}
		if strings.Contains(rawURL, "@") && d.Fit != catalog.Matched {
			return fmt.Errorf("add: the catalog has no docs for %s, only the current ones: `pinax add %s`", rawURL, d.Name)
		}
		if *o.name == "" {
			*o.name = d.Name
		}
		fmt.Printf("catalog: %s → %s\n", rawURL, d.URL)
		rawURL = d.URL
		if len(o.excludes) == 0 {
			o.excludes = append(o.excludes, d.Excludes...)
		}
	}

	if *o.name == "" {
		*o.name = deriveName(rawURL)
	}

	opts := crawler.DefaultOptions()
	if *o.maxPages > 0 {
		opts.MaxPages = *o.maxPages
		opts.PageLimit = *o.maxPages
	}
	if *o.concurrency > 0 {
		opts.Concurrency = *o.concurrency
	}
	opts.ExcludePaths = o.excludes
	opts.Scope = crawler.VersionScope(rawURL)

	fmt.Printf("crawling %s ...\n", rawURL)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	start := time.Now()
	res, err := crawlShown(ctx, rawURL, opts)
	if errors.Is(err, context.Canceled) {
		return errors.New("stopped; nothing was saved")
	}
	if err != nil {
		return fmt.Errorf("crawl: %w", err)
	}
	fmt.Printf("discovered %d pages via %s in %s\n", len(res.Pages), res.Source, time.Since(start).Truncate(time.Millisecond))

	rendererName := ""
	if !*o.noPreflight && res.Source != crawler.SourceGo {
		fmt.Print("running content-density check ... ")
		rep := preflight.Check(ctx, res.Pages, preflight.Options{})
		fmt.Printf("sampled %d, mean prose %d chars, mean ratio %.3f\n",
			rep.SampledTotal, rep.MeanProseLen, rep.MeanRatio)
		if rep.ShouldRefuse {
			// Escalate to renderer if allowed. `auto` and `jina` both try
			// the renderer; `off` refuses immediately with today's diagnostic.
			mode := strings.ToLower(strings.TrimSpace(*o.rendererMode))
			if mode == "off" {
				rep.FormatDiagnostic(os.Stderr, res.BaseURL, *o.name, res.Source)
				return fmt.Errorf("content-density check failed; manifest not written")
			}
			r, err := buildRenderer(mode, *o.renderConcurrency)
			if err != nil {
				// When the ONLY blocker is a missing key, lead with the
				// setup steps instead of dumping the density diagnostic.
				if errors.Is(err, renderer.ErrNoAPIKey) {
					printMissingKeyHint(os.Stderr, res.BaseURL)
					return fmt.Errorf("JINA_API_KEY not set; manifest not written")
				}
				rep.FormatDiagnostic(os.Stderr, res.BaseURL, *o.name, res.Source)
				fmt.Fprintln(os.Stderr, "")
				return fmt.Errorf("cannot escalate to renderer: %w", err)
			}
			printRendererETA(len(res.Pages), r.Name())
			fmt.Printf("re-checking via renderer '%s' ... ", r.Name())
			rep2 := preflight.Check(ctx, res.Pages, preflight.Options{Renderer: r})
			fmt.Printf("sampled %d, mean prose %d chars\n", rep2.SampledTotal, rep2.MeanProseLen)
			if rep2.ShouldRefuse {
				fmt.Fprintln(os.Stderr, "renderer still could not extract enough prose:")
				rep2.FormatDiagnostic(os.Stderr, res.BaseURL, *o.name, res.Source)
				return fmt.Errorf("content-density check failed even via renderer; manifest not written")
			}
			rendererName = r.Name()
			fmt.Printf("renderer '%s' rescued the site — manifest will route page fetches through it.\n", rendererName)
		}
	}

	m := manifest.FromCrawlResult(*o.name, res)
	m.Renderer = rendererName
	m.Excludes = o.excludes
	m.MaxPages = max(*o.maxPages, 0)
	m.Scope = opts.Scope
	m.TitlesOnly = *o.titlesOnly
	if err := manifest.Save(m); err != nil {
		return err
	}
	p, _ := manifest.Path(*o.name)
	fmt.Printf("saved manifest %s → %s\n", *o.name, p)
	if notice := limitNotice(m); notice != "" {
		fmt.Println(notice)
	}
	workers := *o.concurrency
	if rendererName != "" {
		workers = *o.renderConcurrency
	}
	return indexText(ctx, m, workers)
}

// crawlShown is crawler.Crawl with a page count that updates on the terminal
// while links are being followed.
func crawlShown(ctx context.Context, rawURL string, opts crawler.Options) (*crawler.CrawlResult, error) {
	shown := false
	if isTerminalWriter(os.Stdout) {
		opts.Progress = func(pages int) {
			shown = true
			fmt.Printf("\rno page list, so following links ... %d pages", pages)
		}
	}
	res, err := crawler.Crawl(ctx, rawURL, opts)
	if shown {
		fmt.Println()
	}
	return res, err
}

// indexText downloads and indexes the text of m's pages. The manifest is
// already saved, so title search works even if this fails or is interrupted.
func indexText(ctx context.Context, m *manifest.Manifest, workers int) error {
	if m.TitlesOnly {
		return fulltext.Delete(m.Name)
	}
	opts := fulltext.Options{Concurrency: workers}
	if m.Renderer != "" {
		r, err := buildRenderer(m.Renderer, workers)
		if err != nil {
			return fmt.Errorf("index page text: %w (title search still works)", err)
		}
		opts.Renderer = r
		if workers <= 0 {
			opts.Concurrency = renderer.DefaultOptions().Concurrency
		}
	}
	interactive := isTerminalWriter(os.Stdout)
	if interactive {
		opts.Progress = func(done, total int) { fmt.Printf("\rindexing page text ... %d/%d", done, total) }
	} else {
		fmt.Printf("indexing text of %d pages ...\n", len(m.Pages))
	}
	start := time.Now()
	stats, err := fulltext.Build(ctx, m, opts)
	if interactive {
		fmt.Println()
	}
	if errors.Is(err, fulltext.ErrBusy) {
		return fmt.Errorf("another pinax process is indexing the text of %s — wait for it to finish, then run `pinax refresh %s` if it needs updating", m.Name, m.Name)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("stopped after %d of %d pages — run `pinax refresh %s` to continue", stats.Resumed+stats.Read, stats.Total, m.Name)
	}
	if err != nil {
		return fmt.Errorf("index page text: %w (title search still works)", err)
	}
	fmt.Printf("indexed text of %d pages in %s", stats.Resumed+stats.Read, time.Since(start).Truncate(time.Millisecond))
	if stats.Resumed > 0 {
		fmt.Printf(" (%d from the earlier run)", stats.Resumed)
	}
	fmt.Println()
	if stats.Failed > 0 {
		fmt.Printf("%d pages could not be read; they may only be found by title\n", stats.Failed)
	}
	return nil
}

// buildRenderer wires the requested renderer with the given concurrency
// override. Mode "auto" today means "jina" — kept as a separate token so a
// future release can add more renderers without a CLI break.
func buildRenderer(mode string, concurrency int) (renderer.Renderer, error) {
	switch mode {
	case "", "auto", "jina":
		opts := renderer.DefaultOptions()
		if concurrency > 0 {
			opts.Concurrency = concurrency
		}
		return renderer.NewJina(opts)
	default:
		return nil, fmt.Errorf("unknown renderer mode %q (want auto|jina|off)", mode)
	}
}

// printRendererETA prints a one-line time estimate so users understand why
// SPA sites take longer than static sites. Assumes ~7s avg latency per page
// (Jina's published number) and the renderer's own concurrency ceiling.
func printRendererETA(pages int, name string) {
	// The renderer's default concurrency is 8 and RPM cap is 400 (see
	// renderer.DefaultOptions). Effective throughput is bounded by whichever
	// hits first: latency * workers or RPM cap.
	const avgLatency = 7 * time.Second
	const workers = 8
	const rpmCap = 400
	throughputPerMin := float64(workers) * 60.0 / avgLatency.Seconds()
	if throughputPerMin > float64(rpmCap) {
		throughputPerMin = float64(rpmCap)
	}
	eta := time.Duration(float64(pages)/throughputPerMin*float64(time.Minute)) + 5*time.Second
	fmt.Printf("site is a JavaScript SPA — will route through renderer '%s' (~%s for %d pages).\n",
		name, eta.Truncate(time.Second), pages)
}

// printMissingKeyHint is shown when the escalation path is needed but no
// Jina key is configured. Leads with the fix so users don't have to parse
// the density diagnostic first.
func printMissingKeyHint(w io.Writer, baseURL string) {
	fmt.Fprintf(w, "\n%s is a JavaScript SPA — plain HTTP returns empty page shells.\n", baseURL)
	fmt.Fprintln(w, "Pinax can rescue it by routing through Jina Reader (https://r.jina.ai),")
	fmt.Fprintln(w, "but that needs a free API key. To finish this add:")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "  1. Get a free key   →  https://jina.ai/reader")
	fmt.Fprintln(w, "  2. Set it in your shell:")
	fmt.Fprintln(w, "       export JINA_API_KEY=jina_...")
	fmt.Fprintln(w, "     (add the line to ~/.zshrc or ~/.bashrc to persist across sessions)")
	fmt.Fprintln(w, "  3. Re-run the same pinax add command.")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Prefer not to use a renderer? Re-run with `--renderer=off` — pinax will")
	fmt.Fprintln(w, "refuse SPA sites but never send URLs to a third-party service.")
	fmt.Fprintln(w, "")
}

// looksLikeURL is a cheap heuristic to distinguish a URL from a catalog key.
// We treat anything with a scheme, a dot, or a slash as a URL; everything
// else is a candidate catalog name.
func looksLikeURL(s string) bool {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "@")
	return strings.Contains(s, ".") || strings.Contains(s, "/")
}

// ---------- list ----------

func cmdList() error {
	names, err := manifest.List()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Println("(no manifests — run 'pinax add <url>' to create one)")
		return nil
	}
	for _, name := range names {
		m, err := manifest.Load(name)
		if err != nil {
			fmt.Printf("%-30s  ERROR: %v\n", name, err)
			continue
		}
		note := ""
		if !fulltext.Exists(name) {
			note = "  titles only"
		}
		fmt.Printf("%-30s  %4d pages  %s  (%s)%s\n",
			name, len(m.Pages), m.BaseURL, m.Source, note)
	}
	return nil
}

// ---------- remove ----------

func cmdRemove(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("remove: missing <name>")
	}
	if err := manifest.Delete(args[0]); err != nil {
		return err
	}
	if err := fulltext.Delete(args[0]); err != nil {
		return err
	}
	if err := history.Delete(args[0]); err != nil {
		return err
	}
	fmt.Printf("removed %s\n", args[0])
	return nil
}

// ---------- refresh ----------

func cmdRefresh(args []string) error {
	fs := flag.NewFlagSet("refresh", flag.ContinueOnError)
	rebuildOnly := fs.Bool("rebuild-index", false, "only rebuild the title index; skip re-crawling")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return fmt.Errorf("refresh: missing <name>")
	}
	name := fs.Arg(0)
	m, err := manifest.Load(name)
	if err != nil {
		return err
	}
	if *rebuildOnly {
		if err := manifest.SaveIndex(name, manifest.BuildIndex(m.Pages)); err != nil {
			return err
		}
		fmt.Printf("rebuilt title index for %s (%d pages)\n", name, len(m.Pages))
		return nil
	}
	fmt.Printf("re-crawling %s ...\n", m.BaseURL)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	updated, err := recrawl(ctx, m)
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("stopped; %s is unchanged", name)
	}
	if err != nil {
		return err
	}
	if m.Renderer != "" && updated.Renderer == "" {
		fmt.Printf("pages now extract directly — no longer routing through renderer '%s'\n", m.Renderer)
	}
	if err := manifest.Save(updated); err != nil {
		return err
	}
	fmt.Printf("refreshed %s — %d pages\n", name, len(updated.Pages))
	if notice := limitNotice(updated); notice != "" {
		fmt.Println(notice)
	}
	return indexText(ctx, updated, 0)
}

// recrawl rebuilds m from the live site using the options it was added with.
// A recorded renderer is dropped once pages extract well without it, and kept
// otherwise (including when the direct probes fail to fetch).
func recrawl(ctx context.Context, m *manifest.Manifest) (*manifest.Manifest, error) {
	res, err := crawlShown(ctx, m.BaseURL, m.CrawlOptions())
	if err != nil {
		return nil, err
	}
	updated := manifest.FromCrawlResult(m.Name, res)
	updated.Excludes = m.Excludes
	updated.MaxPages = m.MaxPages
	updated.Scope = m.Scope
	updated.TitlesOnly = m.TitlesOnly
	if m.Renderer != "" {
		rep := preflight.Check(ctx, res.Pages, preflight.Options{})
		if rep.SampledTotal == 0 || rep.ShouldRefuse {
			updated.Renderer = m.Renderer
		}
	}
	return updated, nil
}

// ---------- search ----------

func cmdSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	limit := fs.Int("limit", 10, "max results")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return fmt.Errorf("search: usage: pinax search <name> <query>")
	}
	name := fs.Arg(0)
	query := strings.Join(fs.Args()[1:], " ")

	m, err := manifest.Load(name)
	if err != nil {
		return err
	}

	found, err := fulltext.Search(name, query, *limit)
	if err != nil && !errors.Is(err, fulltext.ErrMissing) {
		return err
	}
	if done, err := fulltext.Complete(name); err == nil && !done && !m.TitlesOnly {
		fmt.Fprintf(os.Stderr, "page text is not fully indexed — run `pinax refresh %s` for better results\n", name)
	}
	if len(found) > 0 {
		printTextHits(os.Stdout, found)
		return nil
	}

	// BM25 first, fall back to the shared substring+fuzzy pipeline so the
	// CLI matches the MCP search_pages tool. A missing index is non-fatal:
	// older manifests just go straight to the fallback.
	var hits []manifest.Hit
	idx, err := manifest.LoadIndex(name)
	switch err {
	case nil:
		hits = idx.Search(query, *limit)
	case manifest.ErrIndexMissing:
		// pre-v0.2 manifest — silent fallback
	default:
		return err
	}
	if len(hits) == 0 {
		hits = manifest.FallbackSearch(m.Pages, query, *limit)
	}
	if len(hits) == 0 {
		fmt.Println("(no matches)")
		return nil
	}
	for _, h := range hits {
		if h.DocID < 0 || h.DocID >= len(m.Pages) {
			continue
		}
		p := m.Pages[h.DocID]
		fmt.Printf("%7.3f  %-40s  %s\n", h.Score, truncate(p.Title, 40), p.URL)
	}
	return nil
}

// printTextHits lists each page with its best matching section below it.
func printTextHits(w io.Writer, hits []fulltext.Hit) {
	for _, h := range hits {
		fmt.Fprintf(w, "%7.3f  %-40s  %s\n", h.Score, truncate(h.Title, 40), h.Link)
		if h.Snippet != "" {
			fmt.Fprintf(w, "         %s\n", truncate(h.Snippet, 160))
		}
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// ---------- doctor ----------

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "emit JSON suitable for bug reports")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return fmt.Errorf("doctor: missing <name>")
	}
	name := fs.Arg(0)
	m, err := manifest.Load(name)
	if err != nil {
		return err
	}
	if !*jsonOut {
		fmt.Fprintf(os.Stderr, "diagnosing %s ...\n", m.BaseURL)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	rep, err := doctor.Diagnose(ctx, m, buildinfoVersion())
	if err != nil {
		return err
	}
	if *jsonOut {
		return rep.FormatJSON(os.Stdout)
	}
	rep.FormatText(os.Stdout)
	if !rep.Healthy {
		return fmt.Errorf("manifest unhealthy")
	}
	return nil
}

func buildinfoVersion() string {
	v, _, _ := buildinfo.Resolve()
	return v
}

// ---------- serve ----------

type serveOpts struct {
	useHTTP *bool
	host    *string
	port    *int
}

func newServeFlags() (*flag.FlagSet, *serveOpts) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	o := &serveOpts{
		useHTTP: fs.Bool("http", false, "run HTTP transport instead of stdio"),
		host:    fs.String("host", "127.0.0.1", "HTTP address to listen on; 0.0.0.0 lets your whole network in, with no login"),
		port:    fs.Int("port", 8080, "HTTP port"),
	}
	return fs, o
}

// cmdServe serves every manifest when no name is given, and otherwise only the
// named ones. With several names, those that aren't added yet are left out until
// they are, so a project's config works before all its docs are there.
func cmdServe(args []string) error {
	fs, o := newServeFlags()
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}

	unified := fs.NArg() == 0

	var (
		manifests   map[string]*manifest.Manifest
		reload      func() (map[string]*manifest.Manifest, error)
		displayName string
		labelForUI  string // shown in startup hint/HTTP banner
		err         error
	)
	if unified {
		manifests, err = manifest.LoadAll()
		if err != nil {
			return err
		}
		if len(manifests) == 0 {
			return fmt.Errorf("no docs indexed — run `pinax add <url>` first")
		}
		reload = manifest.LoadAll
		displayName = "pinax"
		labelForUI = "pinax (unified)"
	} else if fs.NArg() > 1 {
		names := fs.Args()
		reload = func() (map[string]*manifest.Manifest, error) { return loadNamed(names) }
		if manifests, err = reload(); err != nil {
			return err
		}
		for _, n := range names {
			if manifests[n] == nil {
				fmt.Fprintf(os.Stderr, "pinax: %s isn't added here yet; run `pinax init` in the project\n", n)
			}
		}
		if len(manifests) == 0 {
			return errors.New("serve: none of these docs are added; run `pinax init` in the project")
		}
		displayName = "pinax"
		labelForUI = strings.Join(names, " ")
	} else {
		name := fs.Arg(0)
		m, err := manifest.Load(name)
		if err != nil {
			return err
		}
		manifests = map[string]*manifest.Manifest{name: m}
		displayName = "pinax/" + name
		labelForUI = name
	}

	pinaxDir, err := pinaxHome()
	if err != nil {
		return err
	}
	c, err := cache.Open(filepath.Join(pinaxDir, "cache.db"), cache.DefaultTTL)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	logStore, err := logger.Open(filepath.Join(pinaxDir, "calls.db"))
	if err != nil {
		return err
	}
	defer func() { _ = logStore.Close() }()

	mcpSrv := mcpserver.New(manifests, c, logStore, displayName, reload)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	stdinIsTTY := isTerminal(os.Stdin)
	if !*o.useHTTP && stdinIsTTY {
		printConfigHint(unified, labelForUI)
	}

	if *o.useHTTP {
		addr := net.JoinHostPort(*o.host, strconv.Itoa(*o.port))
		url, warning := serveNotice(*o.host, *o.port)
		fmt.Fprintf(os.Stderr, "pinax serving %s on %s (POST /mcp, log UI /)\n%s", labelForUI, url, warning)
		return mcpserver.ListenAndServeHTTP(ctx, mcpSrv, logStore, mcpserver.HTTPOptions{Addr: addr})
	}
	return mcpserver.ServeStdio(ctx, mcpSrv)
}

// serveNotice returns the address to open for an HTTP server on host, and a
// warning when other computers can reach it.
func serveNotice(host string, port int) (url, warning string) {
	shown := host
	ip := net.ParseIP(host)
	if host == "" || mcpserver.IsLocal(host) || (ip != nil && ip.IsUnspecified()) {
		shown = "localhost"
	}
	if !mcpserver.IsLocal(host) {
		warning = "warning: there is no login, so anyone who can reach this address can search your docs and read or clear the log\n"
	}
	return "http://" + net.JoinHostPort(shown, strconv.Itoa(port)), warning
}

// loadNamed loads the named manifests that exist.
func loadNamed(names []string) (map[string]*manifest.Manifest, error) {
	all, err := manifest.LoadAll()
	if err != nil {
		return nil, err
	}
	out := map[string]*manifest.Manifest{}
	for _, n := range names {
		if m := all[n]; m != nil {
			out[n] = m
		}
	}
	return out, nil
}

func printConfigHint(unified bool, name string) {
	exe, _ := os.Executable()
	if exe == "" {
		exe = "pinax"
	}
	if unified {
		fmt.Fprintf(os.Stderr, `
pinax is waiting on stdio (unified mode, all docs available via list_docs).
To use from Claude Desktop, add to your config:

  "mcpServers": {
    "pinax": { "command": "%s", "args": ["serve"] }
  }

Or run 'pinax serve --http' for HTTP mode with the log viewer.

`, exe)
		return
	}
	fmt.Fprintf(os.Stderr, `
pinax is waiting on stdio. To use it from Claude Desktop, add to your config:

  "mcpServers": {
    "%s": { "command": "%s", "args": ["serve", "%s"] }
  }

Or run 'pinax serve %s --http' for HTTP mode with the log viewer.

`, name, exe, name, name)
}

// ---------- cache ----------

func newCacheFlags() *flag.FlagSet {
	fs := flag.NewFlagSet("cache clear", flag.ContinueOnError)
	fs.Duration("older-than", 0, "only clear entries older than this duration")
	return fs
}

func cmdCache(args []string) error {
	if len(args) < 1 || args[0] != "clear" {
		return fmt.Errorf("cache: only 'cache clear' is supported")
	}
	fs := newCacheFlags()
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	older, _ := time.ParseDuration(fs.Lookup("older-than").Value.String())
	dir, err := pinaxHome()
	if err != nil {
		return err
	}
	c, err := cache.Open(filepath.Join(dir, "cache.db"), cache.DefaultTTL)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var n int64
	if older > 0 {
		n, err = c.ClearOlderThan(older)
	} else {
		n, err = c.Clear()
	}
	if err != nil {
		return err
	}
	fmt.Printf("cleared %d cache entries\n", n)
	return nil
}

// ---------- config ----------

func cmdConfig(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("config: missing target (try 'config claude')")
	}
	switch args[0] {
	case "claude":
		fs, project, split, force := newConfigClaudeFlags()
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return configClaude(*project, *split, *force)
	default:
		return fmt.Errorf("config: unknown target %q", args[0])
	}
}

func newConfigClaudeFlags() (*flag.FlagSet, *bool, *bool, *bool) {
	fs := flag.NewFlagSet("config claude", flag.ContinueOnError)
	project := fs.Bool("project", false, "write to ./.mcp.json instead of printing to stdout")
	split := fs.Bool("split", false, "emit one entry per manifest (legacy form) instead of one unified entry")
	force := fs.Bool("force", false, "with --project, overwrite an existing ./.mcp.json")
	return fs, project, split, force
}

// claudeDesktopConfig returns where Claude Desktop keeps its settings.
func claudeDesktopConfig() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "claude_desktop_config.json"
	}
	return filepath.Join(dir, "Claude", "claude_desktop_config.json")
}

func configClaude(project, split, force bool) error {
	names, err := manifest.List()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("no manifests — run 'pinax add <url>' first")
	}
	exe, _ := os.Executable()
	if exe == "" {
		exe = "pinax"
	}

	var sb strings.Builder
	sb.WriteString("{\n  \"mcpServers\": {\n")
	if split {
		// Legacy: one MCP server entry per manifest.
		for i, n := range names {
			fmt.Fprintf(&sb, "    %q: { \"command\": %q, \"args\": [\"serve\", %q] }", n, exe, n)
			if i < len(names)-1 {
				sb.WriteString(",")
			}
			sb.WriteString("\n")
		}
	} else {
		// Unified (default): one entry serving every indexed docs site.
		fmt.Fprintf(&sb, "    \"pinax\": { \"command\": %q, \"args\": [\"serve\"] }\n", exe)
	}
	sb.WriteString("  }\n}\n")

	if project {
		const path = ".mcp.json"
		if _, err := os.Stat(path); err == nil && !force {
			return fmt.Errorf("%s already exists — pass --force to overwrite", path)
		}
		if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", path)
		return nil
	}
	fmt.Print("Nothing has been changed yet. Connect Pinax to the app you use:\n\nClaude Code: run\n\n")
	if split {
		for _, n := range names {
			fmt.Printf("  claude mcp add --scope user %s -- \"%s\" serve %s\n", n, exe, n)
		}
	} else {
		fmt.Printf("  claude mcp add --scope user pinax -- \"%s\" serve\n", exe)
	}
	fmt.Printf("\nClaude Desktop: add this to %s, then restart the app\n\n%s", claudeDesktopConfig(), sb.String())
	return nil
}

// ---------- catalog ----------

func cmdCatalog(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("catalog: missing subcommand (try 'catalog list' or 'catalog refresh')")
	}
	switch args[0] {
	case "list":
		c := catalog.Load()
		fmt.Printf("# pinax catalog (version %s, %d entries)\n", c.Version, len(c.Entries))
		for _, name := range c.Names() {
			e := c.Entries[name]
			tag := ""
			if len(e.Tags) > 0 {
				tag = "  [" + strings.Join(e.Tags, ", ") + "]"
			}
			fmt.Printf("  %-14s  %s%s\n", name, e.URL, tag)
		}
		return nil
	case "refresh":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		c, err := catalog.Refresh(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("catalog refreshed (version %s, %d entries)\n", c.Version, len(c.Entries))
		return nil
	default:
		return fmt.Errorf("catalog: unknown subcommand %q (try 'list' or 'refresh')", args[0])
	}
}

// ---------- helpers ----------

func pinaxHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".pinax")
	return dir, os.MkdirAll(dir, 0o700)
}

func deriveName(rawURL string) string {
	if m, ok := godoc.ParseURL(rawURL); ok {
		return m.Name()
	}
	s := strings.TrimPrefix(rawURL, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimSuffix(s, "/")
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, ".", "-")
	if s == "" {
		s = "server"
	}
	return s
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

type multiString []string

func (m *multiString) String() string     { return strings.Join(*m, ",") }
func (m *multiString) Set(v string) error { *m = append(*m, v); return nil }

// reorderArgs moves positional args after any flags so flag.Parse, which
// stops at the first non-flag token, sees every flag regardless of position.
// It consults fs to know which flags are boolean (and therefore take no value).
func reorderArgs(fs *flag.FlagSet, args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
		if strings.Contains(a, "=") {
			continue
		}
		name := strings.TrimLeft(a, "-")
		f := fs.Lookup(name)
		if f == nil {
			continue // unknown flag — let flag.Parse report the error
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			flags = append(flags, args[i+1])
			i++
		}
	}
	return append(flags, positional...)
}
