package extractor

import (
	"regexp"
	"strings"
)

var (
	quoteMark    = regexp.MustCompile(`^\s*(?:>\s?)+`)
	calloutLabel = regexp.MustCompile(`^\s*\[(?:card|!\w+)\]\s*`)
	zeroWidth    = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\ufeff", "")
)

// PlainText removes the Markdown that is noise in a search snippet: quote
// marks, card and callout labels, link addresses, code fence markers and
// invisible characters. The code inside fences is kept as it is.
func PlainText(markdown string) string {
	var b strings.Builder
	fence := ""
	for _, line := range strings.Split(zeroWidth.Replace(markdown), "\n") {
		before := fence
		fence = nextFence(fence, line)
		if fence != before {
			continue
		}
		if fence == "" {
			line = quoteMark.ReplaceAllString(line, "")
			line = calloutLabel.ReplaceAllString(line, "")
			line = markdownLink.ReplaceAllString(line, "$1")
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}
