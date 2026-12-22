package catalog_test

import (
	"net/url"
	"testing"

	"pinax/internal/catalog"
)

func TestForPackage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c := catalog.WithPackages()
	for _, tc := range []struct {
		ecosystem, name, version string
		docs, docsVersion        string
		fit                      catalog.Fit
	}{
		{"npm", "next", "14.2.3", "nextjs-14", "14", catalog.Matched},
		{"npm", "next", "16.1.0", "nextjs", "16", catalog.Matched},
		{"npm", "next", "12.0.0", "nextjs", "16", catalog.Mismatched},
		{"npm", "next", "", "nextjs", "16", catalog.Unknown},
		{"npm", "convex", "1.2.0", "convex", "", catalog.Unversioned},
		{"pypi", "django", "4.2.11", "django-4-2", "4.2", catalog.Matched},
		{"go", "github.com/gofiber/fiber", "2.52.0", "fiber-2", "2", catalog.Matched},
	} {
		got, ok := c.ForPackage(tc.ecosystem, tc.name, tc.version)
		if !ok || got.Name != tc.docs || got.Version != tc.docsVersion || got.Fit != tc.fit {
			t.Errorf("%s %s: got %+v, %v", tc.name, tc.version, got, ok)
		}
	}
	if _, ok := c.ForPackage("npm", "left-pad", "1.0.0"); ok {
		t.Error("left-pad should have no docs")
	}
}

func TestResolve(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c := catalog.WithPackages()
	if d, ok := c.Resolve("NextJS@15"); !ok || d.Name != "nextjs-15" || d.Fit != catalog.Matched {
		t.Errorf("got %+v, %v", d, ok)
	}
	if d, ok := c.Resolve("nextjs"); !ok || d.Name != "nextjs" {
		t.Errorf("got %+v, %v", d, ok)
	}
}

func TestEmbedded_PackagesAreConsistent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	seen := map[string]string{}
	for key, e := range catalog.WithPackages().Entries {
		for ecosystem, names := range e.Packages {
			for _, n := range names {
				if other := seen[ecosystem+n]; other != "" {
					t.Errorf("%s is listed under both %s and %s", n, key, other)
				}
				seen[ecosystem+n] = key
			}
		}
		if len(e.Versions) > 0 && e.Version == "" {
			t.Errorf("%s has other versions but doesn't say which one its url is for", key)
		}
		for v, raw := range e.Versions {
			if u, err := url.Parse(raw); err != nil || u.Scheme != "https" || v == e.Version {
				t.Errorf("%s %s: bad address %q", key, v, raw)
			}
		}
	}
	if len(seen) < 30 {
		t.Errorf("only %d packages", len(seen))
	}
}
