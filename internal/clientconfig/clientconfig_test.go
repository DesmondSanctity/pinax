package clientconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWrite_KeepsTheRestOfTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".mcp.json")
	before := `{"zeta":1,"mcpServers":{"other":{"command":"x","env":{"B":"1","A":"<2>"}},"pinax":{"command":"old"}},"alpha":[true]}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	c := InUse(dir)[0]
	if changed, err := c.Write(dir, "pinax", []string{"serve", "a"}); err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	got, _ := os.ReadFile(path)
	want := `{
  "zeta": 1,
  "mcpServers": {
    "other": {
      "command": "x",
      "env": {
        "B": "1",
        "A": "<2>"
      }
    },
    "pinax": {
      "command": "pinax",
      "args": [
        "serve",
        "a"
      ]
    }
  },
  "alpha": [
    true
  ]
}
`
	if string(got) != want {
		t.Errorf("got %s", got)
	}
	if changed, err := c.Write(dir, "pinax", []string{"serve", "a"}); err != nil || changed {
		t.Errorf("a second write should change nothing: %v, %v", changed, err)
	}
}

func TestWrite_LeavesFilesItCannotRead(t *testing.T) {
	for _, body := range []string{"{\n  // comment\n  \"mcpServers\": {}\n}", "[]", `{"mcpServers": []}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, ".mcp.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := InUse(dir)[0].Write(dir, "pinax", nil); err == nil {
			t.Errorf("%q: want an error", body)
		}
		if got, _ := os.ReadFile(path); string(got) != body {
			t.Errorf("file changed to %q", got)
		}
	}
}

func TestInUse_FindsClientsByTheirFiles(t *testing.T) {
	dir := t.TempDir()
	if got := InUse(dir); len(got) != 1 || got[0].Name != "Claude Code" {
		t.Errorf("empty project: %+v", got)
	}
	if err := os.Mkdir(filepath.Join(dir, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := InUse(dir); len(got) != 3 {
		t.Errorf("want all three clients: %+v", got)
	}
}
