package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"pinax/internal/history"
)

// Limits that keep the answer readable. Asking about one page lifts all but the
// line length.
const (
	changedPages    = 20
	changedSections = 5
	changedLines    = 6
	changedLineLen  = 240
	onePageLimit    = 200
)

// ChangesResult is what what_changed returns. Total counts every page that
// matched, including those left out of Pages.
type ChangesResult struct {
	Docs  string               `json:"docs"`
	From  string               `json:"from"`
	To    string               `json:"to"`
	Total int                  `json:"total"`
	Pages []history.PageChange `json:"pages"`
	Note  string               `json:"note,omitempty"`
}

// WhatChangedTool returns the tool spec for what_changed.
func WhatChangedTool() mcp.Tool {
	return mcp.NewTool("what_changed",
		mcp.WithDescription(
			"Show what changed in a documentation site between two times Pinax "+
				"read it: pages added, removed or changed, with the lines that "+
				"differ. Use it for upgrades, or when something that used to work "+
				"no longer matches the docs. It compares saved copies, so it can't "+
				"see changes made after the `to` time.",
		),
		mcp.WithString("docs", mcp.Description("Docs name from list_docs. Omit when only one site is indexed.")),
		mcp.WithString("since", mcp.Description("Compare with this moment: a date like 2026-12-01, or 48h, 7d or 2w ago. Omit to compare with the previous reading.")),
		mcp.WithString("query", mcp.Description("Only pages whose address, title or changed text has all of these words.")),
		mcp.WithString("url", mcp.Description("Show every change on this one page, as given by an earlier call.")),
	)
}

// WhatChanged handles the what_changed call.
func (d *Deps) WhatChanged(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	m, err := d.resolve(docsArg(req))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	at, err := history.ParseSince(req.GetString("since", ""), time.Now())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	report, err := history.Since(m.Name, at)
	if errors.Is(err, history.ErrMissing) {
		return mcp.NewToolResultText(fmt.Sprintf("Pinax has no history for %s yet. It starts with the next `pinax refresh %s`, and changes show from the one after.", m.Name, m.Name)), nil
	}
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if report.From.IsZero() {
		return mcp.NewToolResultText(fmt.Sprintf("Pinax has read %s once, on %s, so there is nothing to compare yet. Changes show after the next `pinax refresh %s`.", m.Name, report.To.Format(time.DateOnly), m.Name)), nil
	}

	url := strings.TrimSpace(req.GetString("url", ""))
	words := strings.Fields(strings.ToLower(req.GetString("query", "")))
	pages := slices.DeleteFunc(report.Pages, func(p history.PageChange) bool {
		return (url != "" && p.URL != url) || !p.Mentions(words)
	})
	out := ChangesResult{
		Docs:  m.Name,
		From:  report.From.Format(time.RFC3339),
		To:    report.To.Format(time.RFC3339),
		Total: len(pages),
		Pages: []history.PageChange{},
	}
	sections, lines := changedSections, changedLines
	if url != "" {
		sections, lines = onePageLimit, onePageLimit
	}
	shortened := len(pages) > changedPages
	for _, p := range pages[:min(len(pages), changedPages)] {
		short, cut := p.Shorten(sections, lines, changedLineLen)
		out.Pages = append(out.Pages, short)
		shortened = shortened || cut
	}
	if shortened {
		out.Note = "Shortened. Pass `url` for every change on one page, or `query` to narrow the list."
	}
	return jsonResult(out)
}
