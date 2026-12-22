package extractor

import (
	"regexp"
	"strings"
	"unicode"
)

// Section is the part of a Markdown page under one heading, up to the next
// heading of any level. Text before the first heading has Level 0 and no
// Heading. Anchor is the URL fragment most docs sites give the heading.
type Section struct {
	Heading string
	Anchor  string
	Level   int
	Body    string
}

// maxSectionLevel is the deepest heading that starts its own section.
const maxSectionLevel = 4

var (
	headingLine  = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	jsxAnchor    = regexp.MustCompile(`\s*\{/\*\s*(.*?)\s*\*/\}`)
	curlyAnchor  = regexp.MustCompile(`\s*\{#([\w.-]+)\}\s*$`)
	markdownLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
)

// Sections splits a Markdown page at its headings. Lines inside code fences
// are never treated as headings.
func Sections(markdown string) []Section {
	var out []Section
	var body strings.Builder
	cur := Section{}
	fence := ""
	flush := func() {
		cur.Body = strings.TrimSpace(body.String())
		if cur.Heading != "" || cur.Body != "" {
			out = append(out, cur)
		}
		body.Reset()
	}
	for _, line := range strings.Split(markdown, "\n") {
		fence = nextFence(fence, line)
		if fence == "" {
			if m := headingLine.FindStringSubmatch(line); m != nil && len(m[1]) <= maxSectionLevel {
				flush()
				text, anchor := parseHeading(m[2])
				cur = Section{Heading: text, Anchor: anchor, Level: len(m[1])}
				continue
			}
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	flush()
	return out
}

// FindSection returns the Markdown under the named heading, including its
// subsections. The name matches a heading's text or anchor, ignoring case. When
// a page repeats the heading, every part under it is returned, in page order.
func FindSection(markdown, name string) (string, bool) {
	want := Slug(name)
	if want == "" {
		return "", false
	}
	sections := Sections(markdown)
	var b strings.Builder
	for i := 0; i < len(sections); {
		s := sections[i]
		if s.Heading == "" || (Slug(s.Heading) != want && s.Anchor != want) {
			i++
			continue
		}
		for start := i; i < len(sections) && (i == start || sections[i].Level > s.Level); i++ {
			sub := sections[i]
			b.WriteString(strings.Repeat("#", sub.Level) + " " + sub.Heading + "\n\n")
			if sub.Body != "" {
				b.WriteString(sub.Body + "\n\n")
			}
		}
	}
	return strings.TrimSpace(b.String()), b.Len() > 0
}

// Slug turns heading text into a GitHub-style URL fragment.
func Slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// nextFence tracks whether the line after this one is inside a code fence. It
// returns the open fence's marker, or "" when outside one.
func nextFence(open, line string) string {
	t := strings.TrimSpace(line)
	if open != "" {
		if strings.HasPrefix(t, open) && strings.Trim(t, open[:1]) == "" {
			return ""
		}
		return open
	}
	for _, marker := range []string{"`", "~"} {
		n := len(t) - len(strings.TrimLeft(t, marker))
		if n >= 3 && !strings.Contains(t[n:], marker) {
			return t[:n]
		}
	}
	return ""
}

// parseHeading strips Markdown from a heading and finds its anchor, honouring
// explicit ones written as {/*id*/} or {#id}.
func parseHeading(raw string) (text, anchor string) {
	if m := jsxAnchor.FindStringSubmatch(raw); m != nil {
		anchor = m[1]
		raw = jsxAnchor.ReplaceAllString(raw, "")
	} else if m := curlyAnchor.FindStringSubmatch(raw); m != nil {
		anchor = m[1]
		raw = curlyAnchor.ReplaceAllString(raw, "")
	}
	text = markdownLink.ReplaceAllString(raw, "$1")
	text = strings.TrimSpace(strings.NewReplacer("`", "", "**", "", `\_`, "_").Replace(text))
	if anchor == "" {
		anchor = Slug(text)
	}
	return text, anchor
}
