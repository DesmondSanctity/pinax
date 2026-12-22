package project

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDetect(t *testing.T) {
	for name, tc := range map[string]struct {
		files map[string]string
		want  []Dependency
	}{
		"installed version beats the range": {
			map[string]string{
				"package.json":                   `{"dependencies":{"next":"^14.0.0","react":"^18.2.0"},"devDependencies":{"vite":">=5","zod":"latest"}}`,
				"node_modules/next/package.json": `{"version":"14.2.3"}`,
			},
			[]Dependency{{NPM, "next", "14.2.3"}, {NPM, "react", "18.2.0"}, {NPM, "vite", ""}, {NPM, "zod", ""}},
		},
		"go.mod without indirect modules": {
			map[string]string{"go.mod": "module x\n\ngo 1.26\n\nrequire github.com/spf13/cobra v1.8.0\n\nrequire (\n\tgithub.com/gofiber/fiber/v2 v2.52.0\n\tgolang.org/x/sys v0.1.0 // indirect\n)\n"},
			[]Dependency{{Go, "github.com/gofiber/fiber/v2", "2.52.0"}, {Go, "github.com/spf13/cobra", "1.8.0"}},
		},
		"go.mod with replaced modules": {
			map[string]string{"go.mod": "module x\n\nrequire (\n\texample.com/a v1.0.0\n\texample.com/b v1.0.0 // why we need it\n\texample.com/c v1.0.0\n\texample.com/d v1.0.0\n)\n\nreplace example.com/a => ../a\n\nreplace (\n\texample.com/b v1.0.0 => example.com/fork v1.2.0\n\texample.com/c v0.9.0 => example.com/other v3.0.0\n)\n"},
			[]Dependency{{Go, "example.com/c", "1.0.0"}, {Go, "example.com/d", "1.0.0"}, {Go, "example.com/fork", "1.2.0"}},
		},
		"pyproject with a uv lock": {
			map[string]string{
				"pyproject.toml": "[project]\ndependencies = [\"Django[argon2]>=4.2,<5; python_version>'3.9'\", \"pydantic>=1.10\"]\n[dependency-groups]\ndev = [\"pytest==8.1\", {include-group = \"x\"}]\n",
				"uv.lock":        "[[package]]\nname = \"pydantic\"\nversion = \"2.10.1\"\n",
			},
			[]Dependency{{PyPI, "django", "4.2"}, {PyPI, "pydantic", "2.10.1"}, {PyPI, "pytest", "8.1"}},
		},
		"poetry": {
			map[string]string{"pyproject.toml": "[tool.poetry.dependencies]\npython = \"^3.12\"\nflask = \"^3.0\"\nnumpy = {version = \"~1.26\", optional = true}\n"},
			[]Dependency{{PyPI, "flask", "3.0"}, {PyPI, "numpy", "1.26"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, tc.files)
			got, _, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

func TestDetect_ReportsBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"package.json": "{"})
	if _, _, err := Detect(dir); err == nil {
		t.Error("want an error for a broken package.json")
	}
}

func TestLowest(t *testing.T) {
	for in, want := range map[string]string{
		"^18.2.0": "18.2.0", "~5.1": "5.1", "5": "5", "14.x": "14", ">=4.2,<5": "4.2", ">=18": "", "*": "", "": "",
		"workspace:*": "", "workspace:^1.2.0": "", "npm:react@^17.0.1": "17.0.1", "git+https://x.dev/a.git#v2": "", "<6": "", "==2.1": "2.1", "latest": "",
	} {
		if got := lowest(in); got != want {
			t.Errorf("lowest(%q) = %q, want %q", in, got, want)
		}
	}
}
