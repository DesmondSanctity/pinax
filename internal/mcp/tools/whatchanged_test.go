package tools_test

import (
	"encoding/json"
	"strings"
	"testing"

	"pinax/internal/crawler"
	"pinax/internal/history"
	"pinax/internal/manifest"
	"pinax/internal/mcp/tools"
)

func TestWhatChanged(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	m := &manifest.Manifest{Name: "x", BaseURL: "https://x.dev", Pages: []crawler.Page{{URL: "/a", Title: "Retries"}, {URL: "/b", Title: "Other"}}}
	d := tools.NewSingle(m, openCache(t))
	ask := func(args map[string]any) string {
		return toolText(t, callTool(t, d.WhatChanged, "what_changed", args))
	}
	if got := ask(nil); !strings.Contains(got, "no history") {
		t.Errorf("before any reading: %s", got)
	}
	for _, v := range []string{"three", "five"} {
		p, err := history.Begin(m)
		if err != nil {
			t.Fatal(err)
		}
		for _, pg := range m.Pages {
			if err := p.Page(pg.URL, pg.Title, "# "+pg.Title+"\nup to "+v); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.Finish(m.Pages); err != nil {
			t.Fatal(err)
		}
		_ = p.Close()
	}
	var out tools.ChangesResult
	if err := json.Unmarshal([]byte(ask(map[string]any{"query": "RETRIES five"})), &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 1 || len(out.Pages) != 1 || out.Pages[0].URL != "/a" || out.Pages[0].Sections[0].Added[0] != "up to five" {
		t.Errorf("result = %+v", out)
	}
	if got := ask(map[string]any{"since": "last week"}); !strings.Contains(got, "can't read") {
		t.Errorf("bad since: %s", got)
	}
}
