package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"

	"pinax/internal/catalog"
	"pinax/internal/clientconfig"
	"pinax/internal/crawler"
	"pinax/internal/fulltext"
	"pinax/internal/godoc"
	"pinax/internal/manifest"
	"pinax/internal/preflight"
	"pinax/internal/project"
)

// initCrawls is how many sites `pinax init` crawls at once. They are different
// sites, so this doesn't add load to any one of them. Go modules do share one
// site, and package godoc limits the requests to it.
const initCrawls = 6

// initReportEvery is how many pages pass between progress lines for a site whose
// links have to be followed.
const initReportEvery = 100

type initOpts struct {
	yes      *bool
	dryRun   *bool
	noConfig *bool
	skip     multiString
}

func newInitFlags() (*flag.FlagSet, *initOpts) {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	o := &initOpts{
		yes:      fs.Bool("yes", false, "add the docs without asking"),
		dryRun:   fs.Bool("dry-run", false, "show what would be added, then stop"),
		noConfig: fs.Bool("no-config", false, "don't write MCP config files"),
	}
	fs.Var(&o.skip, "skip", "docs name to leave out (repeatable)")
	return fs, o
}

// planned is one docs site to add, and the dependencies that asked for it.
type planned struct {
	catalog.Docs
	packages []project.Dependency
}

// proposal is what `pinax init` found for a project's dependencies. The wrong
// ones have docs, but only for another version, so they are not added. The
// private ones are Go modules whose names must not leave the machine.
type proposal struct {
	sites   []planned
	wrong   []planned
	unknown []string
	private []string
}

// docsFor finds the docs for a dependency. The catalog's guides come first, and
// other Go modules get their reference from pkg.go.dev, which has every version.
func docsFor(c *catalog.Catalog, d project.Dependency) (docs catalog.Docs, ok, private bool) {
	docs, ok = c.ForPackage(d.Ecosystem, d.Name, d.Version)
	if d.Ecosystem != project.Go || d.Version == "" || ok && docs.Fit != catalog.Mismatched {
		return docs, ok, false
	}
	if godoc.Private(d.Name) {
		return docs, ok, !ok
	}
	m := godoc.Module{Path: d.Name, Version: "v" + d.Version}
	return catalog.Docs{Name: m.Name(), URL: m.URL(), Version: d.Version}, true, false
}

// plan groups the dependencies by the docs that cover them.
func plan(c *catalog.Catalog, deps []project.Dependency, skip []string) proposal {
	var p proposal
	at := map[string]int{}
	for _, d := range deps {
		docs, ok, private := docsFor(c, d)
		if private {
			p.private = append(p.private, d.Name)
			continue
		}
		if !ok {
			p.unknown = append(p.unknown, d.Name)
			continue
		}
		if slices.Contains(skip, docs.Name) {
			continue
		}
		if docs.Fit == catalog.Mismatched {
			p.wrong = append(p.wrong, planned{docs, []project.Dependency{d}})
			continue
		}
		i, seen := at[docs.Name]
		if !seen {
			i = len(p.sites)
			at[docs.Name] = i
			p.sites = append(p.sites, planned{Docs: docs})
		}
		p.sites[i].packages = append(p.sites[i].packages, d)
		p.sites[i].Fit = max(p.sites[i].Fit, docs.Fit)
	}
	return p
}

// describe explains in a few words which version the docs are for.
func (p planned) describe() string {
	if _, ok := godoc.ParseURL(p.URL); ok {
		return "reference for " + p.Version + ", from pkg.go.dev"
	}
	switch p.Fit {
	case catalog.Unversioned:
		return "one set of docs for all versions"
	case catalog.Unknown:
		return fmt.Sprintf("docs for %s; the project doesn't say which version it uses", p.Version)
	default:
		return "docs for " + p.Version
	}
}

func (p planned) uses() string {
	var out []string
	for _, d := range p.packages {
		out = append(out, strings.TrimSpace(d.Name+" "+d.Version))
	}
	return strings.Join(out, ", ")
}

// nameWidth is how wide the column of names has to be.
func (p proposal) nameWidth() int {
	width := 18
	for _, s := range p.sites {
		width = max(width, len(s.Name))
	}
	return width
}

func (p proposal) print(w io.Writer, files []string) {
	fmt.Fprintf(w, "Read %s. ", strings.Join(files, ", "))
	if len(p.sites) > 0 {
		fmt.Fprint(w, "Docs to add:\n\n")
	} else {
		fmt.Fprint(w, "Pinax has no matching docs to add for this project yet.\n")
	}
	for _, s := range p.sites {
		fmt.Fprintf(w, "  %-*s %-34s %s\n", p.nameWidth(), s.Name, truncate(s.uses(), 34), s.describe())
	}
	if len(p.wrong) > 0 {
		fmt.Fprint(w, "\nLeft out, because the docs are for another version:\n\n")
		for _, s := range p.wrong {
			fmt.Fprintf(w, "  %-18s %-34s only %s; to use those anyway: pinax add %s\n", s.Name, truncate(s.uses(), 34), s.Version, s.Name)
		}
	}
	if len(p.private) > 0 {
		fmt.Fprintf(w, "\nLeft out, because your Go settings say they are private: %s\n", truncate(strings.Join(p.private, ", "), 200))
	}
	if len(p.unknown) > 0 {
		fmt.Fprintf(w, "\nNot in the catalog: %s\nTo add one yourself, use the address of its docs: pinax add <url>\n", truncate(strings.Join(p.unknown, ", "), 200))
	}
}

func cmdInit(args []string) error {
	fs, o := newInitFlags()
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	deps, files, err := project.Detect(".")
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("init: no %s here; run this in your project's folder", strings.Join(project.Files, ", "))
	}
	found := plan(catalog.WithPackages(), deps, o.skip)
	found.print(os.Stdout, files)
	if len(found.sites) == 0 || *o.dryRun {
		return nil
	}
	if !*o.yes {
		if !isTerminal(os.Stdin) {
			return errors.New("init: nothing has been added; run again with --yes to go ahead")
		}
		fmt.Print("\nAdd these? [Y/n] ")
		if !confirmed(os.Stdin) {
			fmt.Println("Nothing has been added. To skip this question, use --yes.")
			return nil
		}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	fmt.Println()
	return runInit(ctx, found.sites, !*o.noConfig)
}

// runInit adds the sites side by side. Each one is listed first, which is enough
// to use it, and its page text follows. The agents are connected as soon as every
// site is listed, without waiting for the text.
func runInit(ctx context.Context, sites []planned, connect bool) error {
	added := make([]*manifest.Manifest, len(sites))
	width := proposal{sites: sites}.nameWidth()
	var printing sync.Mutex
	report := func(name, format string, a ...any) {
		printing.Lock()
		defer printing.Unlock()
		fmt.Printf("  %-*s %s\n", width, name, fmt.Sprintf(format, a...))
	}
	crawls, reads := make(chan struct{}, initCrawls), make(chan struct{}, initCrawls)
	var listed, finished sync.WaitGroup
	for i, s := range sites {
		listed.Add(1)
		finished.Go(func() {
			crawls <- struct{}{}
			m, err := addSite(ctx, s.Docs, func(pages int) {
				if pages%initReportEvery == 0 {
					report(s.Name, "still finding pages, %d so far", pages)
				}
			})
			<-crawls
			added[i] = m
			if err == nil {
				report(s.Name, "added, %d pages", len(m.Pages))
				if notice := limitNotice(m); notice != "" {
					report(s.Name, "%s", notice)
				}
			} else if ctx.Err() == nil {
				report(s.Name, "skipped: %v", err)
			}
			listed.Done()
			if err != nil {
				return
			}
			reads <- struct{}{}
			defer func() { <-reads }()
			readText(ctx, m, report)
		})
	}
	listed.Wait()
	if ctx.Err() != nil {
		finished.Wait()
		return errors.New("init: stopped; run it again to continue")
	}
	ready := slices.DeleteFunc(slices.Clone(added), func(m *manifest.Manifest) bool { return m == nil })
	if len(ready) == 0 {
		return errors.New("init: none of the sites could be added")
	}
	printing.Lock()
	if connect {
		writeConfigs(".", ready)
	}
	fmt.Print("\nReady to use. Still reading page text for better search; Ctrl-C is safe, and the rest is read later.\n\n")
	printing.Unlock()
	finished.Wait()
	if ctx.Err() != nil {
		fmt.Println("Stopped. The rest is read when an agent first searches it.")
	}
	return nil
}

// readText downloads and indexes a site's page text, unless that was done before
// or the site is one that shouldn't be read without asking.
func readText(ctx context.Context, m *manifest.Manifest, report func(name, format string, a ...any)) {
	if m.TitlesOnly || m.Renderer != "" {
		return
	}
	if done, err := fulltext.Complete(m.Name); err == nil && done {
		return
	}
	stats, err := fulltext.Build(ctx, m, fulltext.Options{})
	switch {
	case ctx.Err() != nil:
	case err != nil:
		report(m.Name, "text not read: %v (titles still work)", err)
	case stats.Failed > 0:
		report(m.Name, "text ready, except %d pages that could not be read", stats.Failed)
	default:
		report(m.Name, "text ready")
	}
}

// confirmed reads a yes or no, where just pressing Enter means yes.
func confirmed(r io.Reader) bool {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return true
	}
	return false
}

// addSite lists a site's pages and saves its manifest. A site that was already
// added from the same address is kept as it is.
func addSite(ctx context.Context, d catalog.Docs, progress func(pages int)) (*manifest.Manifest, error) {
	if m, err := manifest.Load(d.Name); err == nil {
		if m.BaseURL == d.URL {
			return m, nil
		}
		return nil, fmt.Errorf("you already have different docs called %q; rename or remove those first", d.Name)
	}
	opts := crawler.DefaultOptions()
	opts.ExcludePaths = d.Excludes
	opts.Scope = crawler.VersionScope(d.URL)
	opts.Progress = progress
	res, err := crawler.Crawl(ctx, d.URL, opts)
	if err != nil {
		return nil, err
	}
	if res.Source != crawler.SourceGo && preflight.Check(ctx, res.Pages, preflight.Options{}).ShouldRefuse {
		return nil, fmt.Errorf("its pages need a renderer; try `pinax add %s --name %s`", d.URL, d.Name)
	}
	m := manifest.FromCrawlResult(d.Name, res)
	m.Excludes = d.Excludes
	m.Scope = opts.Scope
	return m, manifest.Save(m)
}

// writeConfigs connects the agents used in dir to just these docs, so another
// project's version of the same docs can't turn up in results.
func writeConfigs(dir string, added []*manifest.Manifest) {
	command := "pinax"
	if _, err := exec.LookPath(command); err != nil {
		if exe, err := os.Executable(); err == nil {
			command = exe
		}
	}
	args := []string{"serve"}
	for _, m := range added {
		args = append(args, m.Name)
	}
	fmt.Println()
	for _, c := range clientconfig.InUse(dir) {
		changed, err := c.Write(dir, command, args)
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "pinax: %v\n", err)
		case changed:
			fmt.Printf("Connected %s in %s\n", c.Name, c.Path)
		default:
			fmt.Printf("%s was already connected in %s\n", c.Name, c.Path)
		}
	}
	fmt.Println("Restart your agent so it picks this up.")
}
