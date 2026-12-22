// Package project reads which packages a project depends on, and at which
// versions, from its manifest and lock files.
package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// The ecosystems a dependency can come from.
const (
	NPM  = "npm"
	PyPI = "pypi"
	Go   = "go"
)

// Dependency is a package a project uses directly. Version is the installed or
// locked version when known, else the lowest the project's range allows. It is
// empty when the project doesn't pin it down. The Name of a Go module is its
// whole path, including a suffix such as /v2.
type Dependency struct {
	Ecosystem string
	Name      string
	Version   string
}

// Files are the manifests Detect reads.
var Files = []string{"package.json", "go.mod", "pyproject.toml"}

// Detect returns the direct dependencies declared in dir, sorted by ecosystem
// and name, and the manifests they came from.
func Detect(dir string) ([]Dependency, []string, error) {
	var deps []Dependency
	var found []string
	for _, name := range Files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		var got []Dependency
		switch name {
		case "package.json":
			got, err = readPackageJSON(dir, data)
		case "go.mod":
			got = readGoMod(data)
		case "pyproject.toml":
			got, err = readPyproject(dir, data)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		found = append(found, name)
		deps = append(deps, got...)
	}
	sort.SliceStable(deps, func(i, j int) bool {
		if deps[i].Ecosystem != deps[j].Ecosystem {
			return deps[i].Ecosystem < deps[j].Ecosystem
		}
		return deps[i].Name < deps[j].Name
	})
	return deps, found, nil
}

func readPackageJSON(dir string, data []byte) ([]Dependency, error) {
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	ranges := map[string]string{}
	for _, group := range []map[string]string{pkg.DevDependencies, pkg.Dependencies} {
		for name, r := range group {
			ranges[name] = r
		}
	}
	var deps []Dependency
	for name, r := range ranges {
		version := installedNPM(dir, name)
		if version == "" {
			version = lowest(r)
		}
		deps = append(deps, Dependency{NPM, name, version})
	}
	return deps, nil
}

// installedNPM returns the version of a package in the nearest node_modules,
// looking in parent folders too because workspaces install at their root.
func installedNPM(dir, name string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "node_modules", filepath.FromSlash(name), "package.json"))
		if err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(data, &pkg) == nil {
				return pkg.Version
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// readGoMod returns the modules a go.mod file requires directly. A module that is
// replaced by another one is returned as that one, because its code is what the
// project runs. One replaced by a local folder has no published docs, so it is
// left out.
func readGoMod(data []byte) []Dependency {
	type module struct{ path, version string }
	var required []module
	replaced := map[module]module{}
	block := ""
	for line := range strings.Lines(string(data)) {
		code, comment, _ := strings.Cut(line, "//")
		fields := strings.Fields(code)
		switch {
		case len(fields) == 0:
			continue
		case fields[0] == ")":
			block = ""
			continue
		case len(fields) == 2 && fields[1] == "(":
			block = fields[0]
			continue
		}
		verb := block
		if verb == "" {
			verb, fields = fields[0], fields[1:]
		}
		switch {
		case verb == "require" && len(fields) == 2 && strings.TrimSpace(comment) != "indirect":
			required = append(required, module{fields[0], fields[1]})
		case verb == "replace":
			arrow := slices.Index(fields, "=>")
			if arrow < 1 || arrow+1 >= len(fields) {
				continue
			}
			from, to := module{path: fields[0]}, module{path: fields[arrow+1]}
			if arrow == 2 {
				from.version = fields[1]
			}
			if arrow+2 < len(fields) {
				to.version = fields[arrow+2]
			}
			replaced[from] = to
		}
	}
	var deps []Dependency
	for _, m := range required {
		to, ok := replaced[m]
		if !ok {
			to, ok = replaced[module{path: m.path}]
		}
		if ok {
			m = to
		}
		if m.version != "" {
			deps = append(deps, Dependency{Go, m.path, strings.TrimPrefix(m.version, "v")})
		}
	}
	return deps
}

type pyproject struct {
	Project struct {
		Dependencies []string            `toml:"dependencies"`
		Optional     map[string][]string `toml:"optional-dependencies"`
	} `toml:"project"`
	Groups map[string][]any `toml:"dependency-groups"`
	Tool   struct {
		Poetry struct {
			Dependencies map[string]any `toml:"dependencies"`
			Groups       map[string]struct {
				Dependencies map[string]any `toml:"dependencies"`
			} `toml:"group"`
		} `toml:"poetry"`
	} `toml:"tool"`
}

func readPyproject(dir string, data []byte) ([]Dependency, error) {
	var p pyproject
	if err := toml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	specs := append([]string{}, p.Project.Dependencies...)
	for _, group := range p.Project.Optional {
		specs = append(specs, group...)
	}
	for _, group := range p.Groups {
		for _, item := range group {
			if s, ok := item.(string); ok {
				specs = append(specs, s)
			}
		}
	}
	ranges := map[string]string{}
	for _, s := range specs {
		if name, r := splitRequirement(s); name != "" && ranges[name] == "" {
			ranges[name] = r
		}
	}
	poetry := []map[string]any{p.Tool.Poetry.Dependencies}
	for _, g := range p.Tool.Poetry.Groups {
		poetry = append(poetry, g.Dependencies)
	}
	for _, group := range poetry {
		for name, v := range group {
			if name = pythonName(name); name != "python" {
				ranges[name] = poetryRange(v)
			}
		}
	}
	locked := lockedPython(dir)
	var deps []Dependency
	for name, r := range ranges {
		version := locked[name]
		if version == "" {
			version = lowest(r)
		}
		deps = append(deps, Dependency{PyPI, name, version})
	}
	return deps, nil
}

var requirement = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*([^;]*)`)

// splitRequirement splits "Django[argon2]>=5.2,<6; python_version>'3.9'" into
// "django" and ">=5.2,<6".
func splitRequirement(s string) (name, versions string) {
	m := requirement.FindStringSubmatch(s)
	if m == nil {
		return "", ""
	}
	return pythonName(m[1]), strings.Trim(strings.TrimSpace(m[2]), "()")
}

var pythonSeparators = regexp.MustCompile(`[-_.]+`)

func pythonName(s string) string {
	return strings.ToLower(pythonSeparators.ReplaceAllString(s, "-"))
}

func poetryRange(v any) string {
	if table, ok := v.(map[string]any); ok {
		v = table["version"]
	}
	s, _ := v.(string)
	return s
}

// lockedPython returns the versions recorded by uv or Poetry.
func lockedPython(dir string) map[string]string {
	out := map[string]string{}
	for _, name := range []string{"poetry.lock", "uv.lock"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var lock struct {
			Package []struct {
				Name    string `toml:"name"`
				Version string `toml:"version"`
			} `toml:"package"`
		}
		if toml.Unmarshal(data, &lock) != nil {
			continue
		}
		for _, p := range lock.Package {
			out[pythonName(p.Name)] = p.Version
		}
	}
	return out
}

var versionNumber = regexp.MustCompile(`\d+(\.\d+)*`)

// lowest returns the lowest version a range allows, or "" when the range has no
// upper limit, because the project could then be using any later version.
func lowest(r string) string {
	r = strings.TrimSpace(strings.TrimPrefix(r, "npm:"))
	if strings.Contains(r, "://") || strings.HasPrefix(r, "file:") || strings.HasPrefix(r, "link:") || strings.HasPrefix(r, "<") {
		return ""
	}
	if strings.HasPrefix(r, ">") && !strings.Contains(r, "<") {
		return ""
	}
	if i := strings.LastIndex(r, "@"); i >= 0 {
		r = r[i+1:]
	}
	if r == "" || !strings.ContainsAny(r[:1], "0123456789^~=v>") {
		return ""
	}
	return versionNumber.FindString(r)
}
