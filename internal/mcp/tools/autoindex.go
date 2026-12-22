package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"pinax/internal/fulltext"
	"pinax/internal/manifest"
)

// indexRetry is how long to wait before trying again after a failed attempt.
const indexRetry = 10 * time.Minute

// ensureText starts indexing the page text of every site in ms that should
// have it but doesn't, and returns a note for the agent about those sites. It
// returns "" when there is nothing to say. Sites that need a renderer are left
// to the user, because reading every page spends their renderer quota.
func (d *Deps) ensureText(ms map[string]*manifest.Manifest) string {
	if !d.AutoIndex {
		return ""
	}
	var indexing, manual []string
	for _, name := range sortedNames(ms) {
		m := ms[name]
		if m.TitlesOnly {
			continue
		}
		if done, err := fulltext.Complete(name); done || err != nil {
			continue
		}
		if m.Renderer != "" {
			manual = append(manual, name)
		} else if d.startIndexing(m) {
			indexing = append(indexing, name)
		}
	}
	var notes []string
	if len(indexing) > 0 {
		notes = append(notes, fmt.Sprintf("Page text is being indexed now for: %s. Until that finishes, results from there may match titles only. Search again in about a minute for better results.", strings.Join(indexing, ", ")))
	}
	if len(manual) > 0 {
		notes = append(notes, fmt.Sprintf("Page text is not fully indexed for: %s. Ask the user to run `pinax refresh <name>`.", strings.Join(manual, ", ")))
	}
	return strings.Join(notes, "\n")
}

// startIndexing indexes m in the background unless that is already happening.
// It returns false when a recent attempt failed.
func (d *Deps) startIndexing(m *manifest.Manifest) bool {
	d.textMu.Lock()
	defer d.textMu.Unlock()
	if d.textRunning[m.Name] {
		return true
	}
	if time.Since(d.textFailed[m.Name]) < indexRetry {
		return false
	}
	d.textRunning[m.Name] = true
	go func() {
		_, err := fulltext.Build(context.Background(), m, fulltext.Options{Client: d.HTTP})
		d.textMu.Lock()
		defer d.textMu.Unlock()
		delete(d.textRunning, m.Name)
		if err != nil && !errors.Is(err, fulltext.ErrBusy) {
			d.textFailed[m.Name] = time.Now()
		}
	}()
	return true
}
