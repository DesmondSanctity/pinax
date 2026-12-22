package fulltext

import (
	"fmt"
	"testing"
)

func TestSearch_ShowsAUsefulSection(t *testing.T) {
	s := newSite(t, map[string]string{"/a": "# Webhooks\n\nVerify webhooks.\n\n" +
		"## Why verify webhooks\n\nVerify webhooks so that attackers can't send you fake requests.\n\n" +
		"## How to verify webhooks\n\nVerify webhooks by checking the signing secret in each header.\n"})
	build(t, s.manifest("/a"))
	for query, want := range map[string]string{
		"verify webhooks":              "How to verify webhooks",
		"why should I verify webhooks": "Why verify webhooks",
	} {
		if hits := search(t, query); len(hits) != 1 || hits[0].Heading != want {
			t.Errorf("%q: hits = %+v, want heading %q", query, hits, want)
		}
	}
}

func TestBuild_DropsSectionsRepeatedAcrossTheSite(t *testing.T) {
	pages := map[string]string{}
	var paths []string
	for i := range 8 {
		p := fmt.Sprintf("/p%d", i)
		shared := ""
		if i < 3 {
			shared = "## Limits\n\nThe giraffe limit applies here.\n\n"
		}
		pages[p] = fmt.Sprintf("# Page %d\n\nword%d is explained here.\n\n%s## Menu\n\nzebra links to everything\n", i, i, shared)
		paths = append(paths, p)
	}
	s := newSite(t, pages)
	build(t, s.manifest(paths...))
	if hits := search(t, "zebra"); len(hits) != 0 {
		t.Errorf("menu text still matches: %+v", hits)
	}
	if hits := search(t, "giraffe"); len(hits) != 3 {
		t.Errorf("text on a few pages should stay: %+v", hits)
	}
	if hits := search(t, "word5"); len(hits) != 1 || hits[0].URL != s.URL+"/p5" {
		t.Errorf("page text lost: %+v", hits)
	}
}
