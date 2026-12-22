// Package fileuri writes file paths the way SQLite expects them.
package fileuri

import (
	"net/url"
	"strings"
)

// From returns path as a file URI, including Windows drive paths (file:///C:/...)
// and names with spaces or reserved characters.
func From(path string) string {
	path = strings.ReplaceAll(path, `\`, "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}
