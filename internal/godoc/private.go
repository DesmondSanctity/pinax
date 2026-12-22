package godoc

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Private reports whether the user told Go that a module is private, with the
// GOPRIVATE or GONOPROXY setting. The names of such modules must not be sent to
// pkg.go.dev.
func Private(module string) bool {
	return matches(setting("GOPRIVATE"), module) || matches(setting("GONOPROXY"), module)
}

// setting returns a Go setting from the environment, or from the file that
// `go env -w` writes.
func setting(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	file := os.Getenv("GOENV")
	if file == "off" {
		return ""
	}
	if file == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		file = filepath.Join(dir, "go", "env")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			return v
		}
	}
	return ""
}

// matches reports whether one of the comma-separated glob patterns matches the
// module's path or the start of it, up to a slash.
func matches(patterns, module string) bool {
	parts := strings.Split(module, "/")
	for p := range strings.SplitSeq(patterns, ",") {
		p = strings.TrimSuffix(strings.TrimSpace(p), "/")
		n := strings.Count(p, "/") + 1
		if p == "" || n > len(parts) {
			continue
		}
		if ok, _ := path.Match(p, strings.Join(parts[:n], "/")); ok {
			return true
		}
	}
	return false
}
