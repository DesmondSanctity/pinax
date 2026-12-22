// Package history remembers what documentation pages said each time a site was
// read, so that changes can be shown later. Each site has one SQLite file next
// to its manifest, apart from the text index, which may be rebuilt at any time.
package history

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"pinax/internal/crawler"
	"pinax/internal/extractor"
	"pinax/internal/fileuri"
	"pinax/internal/manifest"
)

// ErrMissing means the site has no history yet.
var ErrMissing = errors.New("no history yet")

// keepFor is how far back changes can be shown. Older text is dropped, except
// for the version of each page that was current at that point.
const keepFor = 180 * 24 * time.Hour

// A pass is one reading of the whole site. A revision is stored only for the
// passes in which a page was new, different or gone. It has no text when the page
// is gone, or when it was listed but could not be read.
const schema = `
CREATE TABLE IF NOT EXISTS site (base_url TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS passes (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	finished INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS revisions (
	url   TEXT NOT NULL,
	pass  INTEGER NOT NULL,
	title TEXT NOT NULL,
	gone  INTEGER NOT NULL DEFAULT 0,
	text  BLOB,
	PRIMARY KEY (url, pass)
);
`

// Path returns the history file for a manifest name.
func Path(name string) (string, error) {
	p, err := manifest.Path(name)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(p, filepath.Ext(p)) + ".history.db", nil
}

// Delete removes a site's history. It is not an error when there is none.
func Delete(name string) error {
	p, err := Path(name)
	if err != nil {
		return err
	}
	for _, f := range []string{p, p + "-journal"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", fileuri.From(path)+"?mode=rwc&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Pass records one reading of a site.
type Pass struct {
	db *sql.DB
	id int64
}

// Begin starts recording a reading of m, or carries on with one that was cut
// short. History kept for another address under the same name is dropped.
func Begin(m *manifest.Manifest) (*Pass, error) {
	path, err := Path(m.Name)
	if err != nil {
		return nil, err
	}
	db, err := open(path)
	if err != nil {
		return nil, err
	}
	p := &Pass{db: db}
	if err := p.begin(m.BaseURL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("page history: %w", err)
	}
	return p, nil
}

func (p *Pass) begin(baseURL string) error {
	if _, err := p.db.Exec(schema); err != nil {
		return err
	}
	var known string
	err := p.db.QueryRow(`SELECT base_url FROM site`).Scan(&known)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if known != baseURL {
		for _, q := range []string{`DELETE FROM revisions`, `DELETE FROM passes`, `DELETE FROM site`} {
			if _, err := p.db.Exec(q); err != nil {
				return err
			}
		}
		if _, err := p.db.Exec(`INSERT INTO site VALUES (?)`, baseURL); err != nil {
			return err
		}
	}
	err = p.db.QueryRow(`SELECT id FROM passes WHERE finished = 0`).Scan(&p.id)
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return p.db.QueryRow(`INSERT INTO passes DEFAULT VALUES RETURNING id`).Scan(&p.id)
}

// Page records what a page says now. Nothing is stored when it reads the same
// as before.
func (p *Pass) Page(url, title, text string) error {
	if _, err := p.db.Exec(`DELETE FROM revisions WHERE url = ? AND pass = ?`, url, p.id); err != nil {
		return err
	}
	old, err := pageAt(p.db, url, p.id)
	if err != nil {
		return err
	}
	if old != nil && !old.gone && !old.unread && extractor.PlainText(old.text) == extractor.PlainText(text) {
		return nil
	}
	packed, err := pack(text)
	if err != nil {
		return err
	}
	_, err = p.db.Exec(`INSERT INTO revisions (url, pass, title, text) VALUES (?, ?, ?, ?)`, url, p.id, title, packed)
	return err
}

// Finish completes the pass. Pages that are no longer listed are recorded as
// gone, and listed ones that were never read as unread, so that reading them
// later doesn't look like an addition to the site.
func (p *Pass) Finish(listed []crawler.Page) error {
	pages, err := siteAt(p.db, p.id)
	if err != nil {
		return err
	}
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, l := range listed {
		if known, ok := pages[l.URL]; !ok || known.gone {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO revisions (url, pass, title) VALUES (?, ?, ?)`, l.URL, p.id, l.Title); err != nil {
				return err
			}
		}
		delete(pages, l.URL)
	}
	for url, page := range pages {
		if page.gone {
			continue
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO revisions (url, pass, title, gone) VALUES (?, ?, ?, 1)`, url, p.id, page.title); err != nil {
			return err
		}
	}
	now := time.Now()
	if _, err := tx.Exec(`UPDATE passes SET finished = ? WHERE id = ?`, now.UnixMilli(), p.id); err != nil {
		return err
	}
	if err := prune(tx, now.Add(-keepFor)); err != nil {
		return err
	}
	return tx.Commit()
}

// Close ends recording. A pass that wasn't finished can be carried on later.
func (p *Pass) Close() error { return p.db.Close() }

// prune drops what is only needed to show changes from before cutoff.
func prune(tx *sql.Tx, cutoff time.Time) error {
	var oldest sql.NullInt64
	if err := tx.QueryRow(`SELECT MAX(id) FROM passes WHERE finished > 0 AND finished < ?`, cutoff.UnixMilli()).Scan(&oldest); err != nil || !oldest.Valid {
		return err
	}
	if _, err := tx.Exec(`
		DELETE FROM revisions WHERE EXISTS (
			SELECT 1 FROM revisions newer
			WHERE newer.url = revisions.url AND newer.pass > revisions.pass AND newer.pass <= ?
		)`, oldest.Int64); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM passes WHERE id < ?`, oldest.Int64)
	return err
}

type page struct {
	title  string
	text   string
	gone   bool
	unread bool
}

// pageAt returns a page as of a pass, or nil when it wasn't known then.
func pageAt(db *sql.DB, url string, pass int64) (*page, error) {
	var p page
	var packed []byte
	err := db.QueryRow(`SELECT title, gone, text FROM revisions WHERE url = ? AND pass <= ? ORDER BY pass DESC LIMIT 1`, url, pass).
		Scan(&p.title, &p.gone, &packed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.unread = !p.gone && len(packed) == 0
	p.text, err = unpack(packed)
	return &p, err
}

// siteAt returns the title and state of every page as of a pass, without text.
func siteAt(db *sql.DB, pass int64) (map[string]page, error) {
	rows, err := db.Query(`
		SELECT url, title, gone FROM revisions r
		WHERE pass = (SELECT MAX(pass) FROM revisions WHERE url = r.url AND pass <= ?)`, pass)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]page{}
	for rows.Next() {
		var url string
		var p page
		if err := rows.Scan(&url, &p.title, &p.gone); err != nil {
			return nil, err
		}
		out[url] = p
	}
	return out, rows.Err()
}

func pack(text string) ([]byte, error) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := io.WriteString(w, text); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func unpack(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	text, err := io.ReadAll(r)
	return string(text), err
}
