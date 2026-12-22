package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"pinax/internal/history"
)

func TestPrintReport(t *testing.T) {
	now := time.Now()
	r := history.Report{From: now.Add(-time.Hour), To: now, Pages: []history.PageChange{
		{URL: "/a", Title: "A", Change: history.Changed, Sections: []history.SectionChange{
			{Heading: "Retry", Change: history.Changed, Added: []string{"five"}, Removed: []string{"three"}},
		}},
		{URL: "/b", Title: "B", Change: history.Added},
	}}
	var b bytes.Buffer
	printReport(&b, "x", r, 1)
	for _, want := range []string{"1 changed, 1 added, 0 removed", "# Retry (changed)", "- three", "+ five", "1 more; use --limit"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in:\n%s", want, b.String())
		}
	}
	b.Reset()
	printReport(&b, "x", history.Report{To: now}, 1)
	if !strings.Contains(b.String(), "read once") {
		t.Errorf("first reading: %s", b.String())
	}
}
