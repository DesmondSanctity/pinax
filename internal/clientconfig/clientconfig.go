// Package clientconfig adds Pinax to the MCP config files that coding agents
// read from a project folder.
package clientconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Client is an agent that reads an MCP config from the project folder. Marker
// is the file or folder that shows it is in use there.
type Client struct {
	Name   string
	Path   string
	Marker string
	keys   []string
	entry  func(command string, args []string) any
}

func stdioEntry(command string, args []string) any {
	return struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}{command, args}
}

func openCodeEntry(command string, args []string) any {
	return struct {
		Type    string   `json:"type"`
		Command []string `json:"command"`
		Enabled bool     `json:"enabled"`
	}{"local", append([]string{command}, args...), true}
}

var clients = []Client{
	{Name: "Claude Code", Path: ".mcp.json", keys: []string{"mcpServers", "pinax"}, entry: stdioEntry},
	{Name: "Cursor", Path: ".cursor/mcp.json", Marker: ".cursor", keys: []string{"mcpServers", "pinax"}, entry: stdioEntry},
	{Name: "OpenCode", Path: "opencode.json", Marker: "opencode.json", keys: []string{"mcp", "pinax"}, entry: openCodeEntry},
}

// InUse returns the clients to configure in dir: Claude Code always, because
// other tools read .mcp.json too, and the rest when their marker is there.
func InUse(dir string) []Client {
	var out []Client
	for _, c := range clients {
		if c.Marker != "" {
			if _, err := os.Stat(filepath.Join(dir, c.Marker)); err != nil {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// Write sets the Pinax entry in the client's config in dir and leaves everything
// else in the file as it was. It reports whether the file changed.
func (c Client) Write(dir, command string, args []string) (bool, error) {
	path := filepath.Join(dir, filepath.FromSlash(c.Path))
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	entry, err := json.Marshal(c.entry(command, args))
	if err != nil {
		return false, err
	}
	doc := old
	if len(bytes.TrimSpace(doc)) == 0 {
		doc = []byte("{}")
	}
	updated, err := set(doc, c.keys, entry)
	if err != nil {
		return false, fmt.Errorf("%s: %w", c.Path, err)
	}
	var out bytes.Buffer
	if err := json.Indent(&out, updated, "", "  "); err != nil {
		return false, err
	}
	out.WriteByte('\n')
	if bytes.Equal(old, out.Bytes()) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, out.Bytes(), 0o600)
}

type member struct {
	key   string
	value json.RawMessage
}

// set returns the JSON object doc with the value at keys replaced or added. It
// keeps the order of the other members, which a Go map would lose.
func set(doc []byte, keys []string, value json.RawMessage) ([]byte, error) {
	members, err := decode(doc)
	if err != nil {
		return nil, err
	}
	at := -1
	for i, m := range members {
		if m.key == keys[0] {
			at = i
		}
	}
	if at < 0 {
		members = append(members, member{keys[0], json.RawMessage("{}")})
		at = len(members) - 1
	}
	if len(keys) > 1 {
		if value, err = set(members[at].value, keys[1:], value); err != nil {
			return nil, err
		}
	}
	members[at].value = value

	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range members {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := json.Marshal(m.key)
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(m.value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func decode(doc []byte) ([]member, error) {
	if !json.Valid(doc) {
		return nil, errors.New("not plain JSON, so it was left alone")
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("expected a JSON object, so it was left alone")
	}
	var out []member
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := t.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, member{key, v})
	}
	return out, nil
}
