package crawler

import (
	"net/url"
	"regexp"
	"strings"
)

var versionSegment = regexp.MustCompile(`(?i)^v?\d+x?(\.(\d+|x))*$`)

// VersionScope returns the part of rawURL up to and including a version in its
// path, such as "https://nuxt.com/docs/3.x", or "" when the path has none.
// Sites often list only their latest pages, so a crawl that starts at a
// version has to be held to it.
func VersionScope(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, s := range segs {
		if versionSegment.MatchString(s) {
			return u.Scheme + "://" + u.Host + "/" + strings.Join(segs[:i+1], "/")
		}
	}
	return ""
}

// inScope reports whether rawURL is the scope page or below it. An empty scope
// allows everything.
func inScope(rawURL, scope string) bool {
	if scope == "" {
		return true
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	s, err := url.Parse(scope)
	if err != nil || !strings.EqualFold(u.Host, s.Host) {
		return false
	}
	path, base := strings.TrimSuffix(u.Path, "/"), strings.TrimSuffix(s.Path, "/")
	return path == base || path == base+".md" || strings.HasPrefix(path, base+"/")
}

func pagesInScope(pages []Page, scope string) []Page {
	if scope == "" {
		return pages
	}
	var kept []Page
	for _, p := range pages {
		if inScope(p.URL, scope) {
			kept = append(kept, p)
		}
	}
	return kept
}
