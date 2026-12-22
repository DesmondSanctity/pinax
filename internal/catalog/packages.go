package catalog

import (
	"regexp"
	"strings"
)

// Fit says how well an entry's docs match the version a project uses:
//
//   - Matched: the docs are for that version.
//   - Unversioned: the site doesn't split its docs by version.
//   - Unknown: the project doesn't say which version it uses.
//   - Mismatched: the site has docs, but only for another version.
type Fit int

// The possible fits, from best to worst.
const (
	Matched Fit = iota
	Unversioned
	Unknown
	Mismatched
)

// Docs is where to read about one version of a package. Version is the one the
// docs are for, and is empty when the site has a single set.
type Docs struct {
	Name     string
	URL      string
	Version  string
	Excludes []string
	Fit      Fit
}

// WithPackages returns the loaded catalog, or the built-in one when a copy
// saved by an older version has no package names.
func WithPackages() *Catalog {
	c := Load()
	for _, e := range c.Entries {
		if len(e.Packages) > 0 {
			return c
		}
	}
	if builtin, err := parse(embedded); err == nil {
		return builtin
	}
	return c
}

var majorSuffix = regexp.MustCompile(`/v\d+$`)

// ForPackage finds the docs for a package at a version, which may be empty. Go
// modules are listed without a major version suffix such as /v2.
func (c *Catalog) ForPackage(ecosystem, name, version string) (Docs, bool) {
	if ecosystem == "go" {
		name = majorSuffix.ReplaceAllString(name, "")
	}
	for _, key := range c.Names() {
		for _, p := range c.Entries[key].Packages[ecosystem] {
			if p == name {
				return c.Entries[key].docsFor(key, version), true
			}
		}
	}
	return Docs{}, false
}

// Resolve finds the docs for a catalog name with an optional version, such as
// "nextjs" or "nextjs@15".
func (c *Catalog) Resolve(ref string) (Docs, bool) {
	name, version, _ := strings.Cut(strings.ToLower(strings.TrimSpace(ref)), "@")
	e, ok := c.Lookup(name)
	if !ok {
		return Docs{}, false
	}
	return e.docsFor(name, version), true
}

var notNameSafe = regexp.MustCompile(`[^a-z0-9]+`)

func (e Entry) docsFor(key, version string) Docs {
	current := Docs{Name: key, URL: e.URL, Version: e.Version, Excludes: e.Excludes}
	switch {
	case e.Version == "":
		current.Fit = Unversioned
		return current
	case version == "":
		current.Fit = Unknown
		return current
	case covers(e.Version, version):
		return current
	}
	best := ""
	for v := range e.Versions {
		if covers(v, version) && len(v) > len(best) {
			best = v
		}
	}
	if best == "" {
		current.Fit = Mismatched
		return current
	}
	return Docs{Name: key + "-" + notNameSafe.ReplaceAllString(best, "-"), URL: e.Versions[best], Version: best}
}

// covers reports whether docs for version docs describe version v: "5" covers
// "5.2.1", and "5.2" doesn't cover "5.1".
func covers(docs, v string) bool {
	return v == docs || strings.HasPrefix(v, docs+".")
}
