package extractor

import (
	"strings"
	"testing"
)

const sectionsPage = "intro text\n\n# Guide\n\nwelcome\n\n## Set up `foo` {/*setup*/}\n\nrun it\n\n```bash\n# not a heading\nfoo --init\n```\n\n### Options\n\nlist\n\n## [Next steps](/next)\n\nbye\n"

func TestSections_SplitsAtHeadingsOutsideFences(t *testing.T) {
	got := Sections(sectionsPage)
	want := []struct{ heading, anchor string }{
		{"", ""}, {"Guide", "guide"}, {"Set up foo", "setup"}, {"Options", "options"}, {"Next steps", "next-steps"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d sections, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Heading != w.heading || got[i].Anchor != w.anchor {
			t.Errorf("section %d = %q #%s, want %q #%s", i, got[i].Heading, got[i].Anchor, w.heading, w.anchor)
		}
	}
	if !strings.Contains(got[2].Body, "# not a heading") {
		t.Errorf("fenced comment missing from body: %q", got[2].Body)
	}
}

func TestFindSection_IncludesSubsectionsOnly(t *testing.T) {
	for _, name := range []string{"Set up foo", "set up `foo`", "setup"} {
		got, ok := FindSection(sectionsPage, name)
		if !ok {
			t.Fatalf("FindSection(%q) found nothing", name)
		}
		if !strings.Contains(got, "### Options") || strings.Contains(got, "bye") || strings.Contains(got, "welcome") {
			t.Errorf("FindSection(%q) = %q", name, got)
		}
	}
	if _, ok := FindSection(sectionsPage, "missing"); ok {
		t.Error("unknown heading should not match")
	}
	if _, ok := FindSection(sectionsPage, "?!"); ok {
		t.Error("a name with no letters should not match")
	}
}

func TestFindSection_ReturnsEveryPartWithTheHeading(t *testing.T) {
	page := "# API\n\n## Create\n\n### Request\n\nfirst\n\n## Delete\n\nother\n\n### Request\n\nsecond\n"
	got, ok := FindSection(page, "request")
	if !ok || got != "### Request\n\nfirst\n\n### Request\n\nsecond" {
		t.Errorf("got %q, %v", got, ok)
	}
}
