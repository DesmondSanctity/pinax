package fulltext

import (
	"regexp"
	"strings"
)

// Sections below minSectionBody characters show the reader almost nothing, and
// background sections rarely hold the answer, so both give way to others with
// a similar score.
const (
	minSectionBody  = 40
	shortFactor     = 0.3
	backgroundScale = 0.85
)

var backgroundHeading = regexp.MustCompile(`(?i)^(why|prerequisites|overview|introduction|background|related|on this page|version history|next steps|see also|learn more|what's next)\b`)

// displayScore adjusts a section's score for choosing which part of a page to
// show. It has no effect on how pages are ranked. A background section keeps
// its score when the query asks for it by name.
func displayScore(score float64, heading string, bodyLen int, query string) float64 {
	if bodyLen < minSectionBody {
		score *= shortFactor
	}
	if m := backgroundHeading.FindString(heading); m != "" && !strings.Contains(strings.ToLower(query), strings.ToLower(m)) {
		score *= backgroundScale
	}
	return score
}
