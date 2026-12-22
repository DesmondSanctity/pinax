package main

import (
	"fmt"
	"strings"

	"pinax/internal/crawler"
	"pinax/internal/manifest"
)

// suggestedMaxPages is the --max-pages value offered to someone whose site was
// cut off at the default limit.
const suggestedMaxPages = 5000

// limitNotice returns a message for a site that was cut off at the default page
// limit, with the command that reads more of it. It returns "" for a site that
// wasn't, and for one with a limit the user chose.
func limitNotice(m *manifest.Manifest) string {
	limit := crawler.DefaultOptions().MaxPages
	if m.Source != "bfs" || m.MaxPages > 0 || len(m.Pages) < limit {
		return ""
	}
	var more strings.Builder
	fmt.Fprintf(&more, "pinax add %s --name %s --max-pages %d", m.BaseURL, m.Name, suggestedMaxPages)
	for _, e := range m.Excludes {
		fmt.Fprintf(&more, " --exclude %q", e)
	}
	if m.TitlesOnly {
		more.WriteString(" --titles-only")
	}
	return fmt.Sprintf("Stopped at the %d-page limit, so some pages may be missing.\nTo get more: %s", limit, more.String())
}
