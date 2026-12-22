package history

import (
	"database/sql"
	"errors"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"pinax/internal/extractor"
)

// The kinds of change to a page or section.
const (
	Added   = "added"
	Removed = "removed"
	Changed = "changed"
)

// The same edit on this many pages, and on this share of the changed pages, is
// a change to the site's layout rather than to its documentation.
const (
	layoutPages = 5
	layoutShare = 0.1
)

// PageChange is a page that differs between two readings of a site. Sections is
// set for changed pages only.
type PageChange struct {
	URL      string          `json:"url"`
	Title    string          `json:"title"`
	Change   string          `json:"change"`
	Sections []SectionChange `json:"sections,omitempty"`
}

// SectionChange is a part of a page that differs, with the lines that were
// added and removed.
type SectionChange struct {
	Heading string   `json:"heading,omitempty"`
	Change  string   `json:"change"`
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

// Report compares two readings of a site. From is zero when there has only been
// one, so there is nothing to compare yet. LayoutEdits counts the edits that
// were left out because they were the same on many pages.
type Report struct {
	From, To    time.Time
	Pages       []PageChange
	LayoutEdits int
}

type reading struct {
	id       int64
	finished time.Time
}

// Since compares the site now with how it was at a moment in the past. A zero
// time means the reading before the latest one. When the history doesn't go back
// that far, the oldest reading is used.
func Since(name string, at time.Time) (Report, error) {
	path, err := Path(name)
	if err != nil {
		return Report{}, err
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Report{}, ErrMissing
		}
		return Report{}, err
	}
	db, err := open(path)
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = db.Close() }()

	readings, err := finished(db)
	if err != nil {
		return Report{}, err
	}
	if len(readings) == 0 {
		return Report{}, ErrMissing
	}
	to := readings[len(readings)-1]
	if len(readings) == 1 {
		return Report{To: to.finished}, nil
	}
	from := readings[len(readings)-2]
	if !at.IsZero() {
		from = readings[0]
		for _, r := range readings {
			if !r.finished.After(at) {
				from = r
			}
		}
	}
	pages, err := compare(db, from.id, to.id)
	if err != nil {
		return Report{}, err
	}
	report := Report{From: from.finished, To: to.finished}
	report.Pages, report.LayoutEdits = withoutLayoutEdits(pages)
	return report, nil
}

func finished(db *sql.DB) ([]reading, error) {
	rows, err := db.Query(`SELECT id, finished FROM passes WHERE finished > 0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []reading
	for rows.Next() {
		var r reading
		var ms int64
		if err := rows.Scan(&r.id, &ms); err != nil {
			return nil, err
		}
		r.finished = time.UnixMilli(ms)
		out = append(out, r)
	}
	return out, rows.Err()
}

func compare(db *sql.DB, from, to int64) ([]PageChange, error) {
	rows, err := db.Query(`SELECT DISTINCT url FROM revisions WHERE pass > ? AND pass <= ? ORDER BY url`, from, to)
	if err != nil {
		return nil, err
	}
	var urls []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			_ = rows.Close()
			return nil, err
		}
		urls = append(urls, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []PageChange
	for _, u := range urls {
		before, err := pageAt(db, u, from)
		if err != nil {
			return nil, err
		}
		after, err := pageAt(db, u, to)
		if err != nil {
			return nil, err
		}
		if c, ok := comparePage(u, before, after); ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func comparePage(url string, before, after *page) (PageChange, bool) {
	had, has := before != nil && !before.gone, after != nil && !after.gone
	switch {
	case !had && !has:
		return PageChange{}, false
	case !had:
		return PageChange{URL: url, Title: after.title, Change: Added}, true
	case !has:
		return PageChange{URL: url, Title: before.title, Change: Removed}, true
	case before.unread || after.unread:
		return PageChange{}, false
	}
	sections := compareText(before.text, after.text)
	return PageChange{URL: url, Title: after.title, Change: Changed, Sections: sections}, len(sections) > 0
}

// part identifies a section by its heading and by how many sections before it
// share that heading.
type part struct {
	heading string
	nth     int
}

func parts(text string) ([]part, map[part][]string) {
	var order []part
	lines := map[part][]string{}
	seen := map[string]int{}
	for _, s := range extractor.Sections(text) {
		p := part{extractor.PlainText(s.Heading), 0}
		p.nth = seen[p.heading]
		seen[p.heading]++
		order = append(order, p)
		lines[p] = readable(s.Body)
	}
	return order, lines
}

// readable returns the lines of a section that have text, without markup, so
// that a change to formatting alone doesn't count.
func readable(body string) []string {
	var out []string
	inCode := false
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inCode = !inCode
			continue
		}
		if strings.HasPrefix(line, "Source: http") {
			continue
		}
		if !inCode {
			line = extractor.PlainText(line)
		}
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func compareText(before, after string) []SectionChange {
	oldOrder, oldLines := parts(before)
	newOrder, newLines := parts(after)
	var out []SectionChange
	for _, p := range newOrder {
		old, had := oldLines[p]
		if !had {
			out = append(out, SectionChange{Heading: p.heading, Change: Added, Added: newLines[p]})
			continue
		}
		if added, removed := diffLines(old, newLines[p]); len(added)+len(removed) > 0 {
			out = append(out, SectionChange{Heading: p.heading, Change: Changed, Added: added, Removed: removed})
		}
	}
	for _, p := range oldOrder {
		if _, has := newLines[p]; !has {
			out = append(out, SectionChange{Heading: p.heading, Change: Removed, Removed: oldLines[p]})
		}
	}
	return out
}

// maxDiffCells bounds the work of comparing two sections. Larger ones are
// compared as sets of lines, which ignores their order.
const maxDiffCells = 4_000_000

// diffLines returns the lines only in after and only in before, using their
// longest common subsequence.
func diffLines(before, after []string) (added, removed []string) {
	for len(before) > 0 && len(after) > 0 && before[0] == after[0] {
		before, after = before[1:], after[1:]
	}
	for len(before) > 0 && len(after) > 0 && before[len(before)-1] == after[len(after)-1] {
		before, after = before[:len(before)-1], after[:len(after)-1]
	}
	if len(before)*len(after) > maxDiffCells {
		return without(after, before), without(before, after)
	}
	common := make([][]int, len(before)+1)
	for i := range common {
		common[i] = make([]int, len(after)+1)
	}
	for i := len(before) - 1; i >= 0; i-- {
		for j := len(after) - 1; j >= 0; j-- {
			if before[i] == after[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(before) && j < len(after) {
		switch {
		case before[i] == after[j]:
			i, j = i+1, j+1
		case common[i+1][j] >= common[i][j+1]:
			removed = append(removed, before[i])
			i++
		default:
			added = append(added, after[j])
			j++
		}
	}
	return append(added, after[j:]...), append(removed, before[i:]...)
}

func without(lines, drop []string) []string {
	gone := make(map[string]bool, len(drop))
	for _, l := range drop {
		gone[l] = true
	}
	return slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return gone[l] })
}

// withoutLayoutEdits drops section changes that are the same on many pages, and
// returns how many different ones there were. Pages left without any are dropped
// too. The rest are sorted with changed pages first, then added, then removed.
func withoutLayoutEdits(pages []PageChange) ([]PageChange, int) {
	key := func(s SectionChange) string {
		if len(s.Added)+len(s.Removed) == 0 {
			return s.Change + "\x00" + s.Heading
		}
		return s.Change + "\x00" + strings.Join(s.Added, "\n") + "\x00" + strings.Join(s.Removed, "\n")
	}
	count := map[string]int{}
	changed := 0
	for _, p := range pages {
		if p.Change == Changed {
			changed++
		}
		seen := map[string]bool{}
		for _, s := range p.Sections {
			if k := key(s); !seen[k] {
				seen[k] = true
				count[k]++
			}
		}
	}
	limit := max(layoutPages, int(layoutShare*float64(changed)))
	edits := 0
	for _, n := range count {
		if n >= limit {
			edits++
		}
	}
	var out []PageChange
	for _, p := range pages {
		if p.Change == Changed {
			p.Sections = slices.DeleteFunc(p.Sections, func(s SectionChange) bool { return count[key(s)] >= limit })
			if len(p.Sections) == 0 {
				continue
			}
		}
		out = append(out, p)
	}
	rank := map[string]int{Changed: 0, Added: 1, Removed: 2}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Change] < rank[out[j].Change] })
	return out, edits
}

// Mentions reports whether every word, in lower case, is in the page's address,
// title or changed text.
func (p PageChange) Mentions(words []string) bool {
	if len(words) == 0 {
		return true
	}
	var b strings.Builder
	b.WriteString(p.URL + "\n" + p.Title + "\n")
	for _, s := range p.Sections {
		b.WriteString(s.Heading + "\n" + strings.Join(s.Added, "\n") + "\n" + strings.Join(s.Removed, "\n") + "\n")
	}
	text := strings.ToLower(b.String())
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
}

// Shorten returns the change with at most the given number of sections, lines
// added and removed in each, and characters per line. It reports whether
// anything was left out.
func (p PageChange) Shorten(sections, lines, length int) (PageChange, bool) {
	cut := len(p.Sections) > sections
	short := make([]SectionChange, 0, min(len(p.Sections), sections))
	clip := func(in []string) []string {
		cut = cut || len(in) > lines
		var out []string
		for _, l := range in[:min(len(in), lines)] {
			if r := []rune(l); len(r) > length {
				l = string(r[:length-1]) + "…"
				cut = true
			}
			out = append(out, l)
		}
		return out
	}
	for _, s := range p.Sections[:min(len(p.Sections), sections)] {
		s.Added, s.Removed = clip(s.Added), clip(s.Removed)
		short = append(short, s)
	}
	p.Sections = short
	return p, cut
}
