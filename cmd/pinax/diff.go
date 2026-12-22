package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"pinax/internal/history"
	"pinax/internal/manifest"
)

const (
	diffSections = 6
	diffLines    = 4
	diffLineLen  = 110
)

type diffOpts struct {
	since *string
	limit *int
}

func newDiffFlags() (*flag.FlagSet, *diffOpts) {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	return fs, &diffOpts{
		since: fs.String("since", "", "compare with this moment: a date like 2026-12-01, or 48h, 7d or 2w ago (default: the previous refresh)"),
		limit: fs.Int("limit", 20, "max pages to show"),
	}
}

func cmdDiff(args []string) error {
	fs, o := newDiffFlags()
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("diff: missing <name>")
	}
	name := fs.Arg(0)
	if _, err := manifest.Load(name); err != nil {
		return err
	}
	at, err := history.ParseSince(*o.since, time.Now())
	if err != nil {
		return fmt.Errorf("diff: %w", err)
	}
	report, err := history.Since(name, at)
	if errors.Is(err, history.ErrMissing) {
		return fmt.Errorf("diff: no history for %s yet; it starts with the next `pinax refresh %s`", name, name)
	}
	if err != nil {
		return err
	}
	printReport(os.Stdout, name, report, max(*o.limit, 1))
	return nil
}

func printReport(w io.Writer, name string, r history.Report, limit int) {
	const stamp = "2 Jan 2006 15:04"
	if r.From.IsZero() {
		fmt.Fprintf(w, "%s has been read once, on %s. Changes show after the next `pinax refresh %s`.\n", name, r.To.Format(stamp), name)
		return
	}
	count := map[string]int{}
	for _, p := range r.Pages {
		count[p.Change]++
	}
	fmt.Fprintf(w, "%s, from %s to %s: %d changed, %d added, %d removed\n", name, r.From.Format(stamp), r.To.Format(stamp),
		count[history.Changed], count[history.Added], count[history.Removed])
	if r.LayoutEdits > 0 {
		fmt.Fprintf(w, "Left out %d edits that were the same on many pages.\n", r.LayoutEdits)
	}
	for _, p := range r.Pages[:min(len(r.Pages), limit)] {
		fmt.Fprintf(w, "\n%s: %s\n  %s\n", p.Change, p.Title, p.URL)
		short, cut := p.Shorten(diffSections, diffLines, diffLineLen)
		for _, s := range short.Sections {
			if s.Heading != "" {
				fmt.Fprintf(w, "  # %s (%s)\n", s.Heading, s.Change)
			}
			for _, l := range s.Removed {
				fmt.Fprintf(w, "    - %s\n", l)
			}
			for _, l := range s.Added {
				fmt.Fprintf(w, "    + %s\n", l)
			}
		}
		if cut {
			fmt.Fprintln(w, "    …")
		}
	}
	if len(r.Pages) > limit {
		fmt.Fprintf(w, "\n%d more; use --limit to see them.\n", len(r.Pages)-limit)
	}
}
