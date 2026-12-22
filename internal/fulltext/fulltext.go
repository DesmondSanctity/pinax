// Package fulltext searches the text inside documentation pages. Each indexed
// site has one SQLite file next to its manifest, holding every page split into
// sections by heading.
package fulltext

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	_ "modernc.org/sqlite"

	"pinax/internal/manifest"
)

// ErrMissing means the site has no text index: it was added by an older
// version or with --titles-only.
var ErrMissing = errors.New("text index missing")

// schemaVersion is stored in user_version. Files with another version are
// treated as missing and rebuilt by the next refresh.
const schemaVersion = 2

const schema = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS pages (
	id         INTEGER PRIMARY KEY,
	url        TEXT NOT NULL UNIQUE,
	title      TEXT NOT NULL,
	category   TEXT NOT NULL,
	fetched_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS sections (
	id      INTEGER PRIMARY KEY,
	page_id INTEGER NOT NULL,
	anchor  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS sections_page ON sections (page_id);
CREATE VIRTUAL TABLE IF NOT EXISTS page_text USING fts5(
	title, path, body, content='', contentless_delete=1, tokenize='porter unicode61'
);
CREATE VIRTUAL TABLE IF NOT EXISTS section_text USING fts5(
	title, path, heading, body, tokenize='porter unicode61'
);
`

// Column weights and the page/section blend, chosen on the "tune" half of
// eval/questions.json. maxSections bounds how many sections are scored.
const (
	pageWeights    = "3, 1, 1"
	sectionWeights = "3, 1, 2, 1"
	pageShare      = 0.5
	maxSections    = 400
	snippetTokens  = 32
)

// Hit is one page that matched, with its best section. URL identifies the page.
// Link is the address to open in a browser, at the section when there is one.
type Hit struct {
	URL      string
	Title    string
	Category string
	Heading  string
	Link     string
	Snippet  string
	Score    float64
}

// Path returns the text index file for a manifest name.
func Path(name string) (string, error) {
	p, err := manifest.Path(name)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(p, filepath.Ext(p)) + ".text.db", nil
}

// Exists reports whether name has a text index.
func Exists(name string) bool {
	p, err := Path(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// Complete reports whether name has a text index that covers all its pages. It
// is false when there is none, or while one is being built or was interrupted.
func Complete(name string) (bool, error) {
	db, err := openRead(name)
	if errors.Is(err, ErrMissing) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	return flag(db, "complete")
}

// flag reads a yes/no value from meta. A missing one is false.
func flag(db *sql.DB, key string) (on bool, err error) {
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM meta WHERE key = ? AND value = 1)`, key).Scan(&on)
	return on, err
}

// Delete removes the text index for name. A missing file is not an error.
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

// Search returns the pages in name's text index that best match query, one hit
// per page. It returns ErrMissing when there is no usable index.
func Search(name, query string, limit int) ([]Hit, error) {
	match := matchExpr(query)
	if match == "" || limit <= 0 {
		return nil, nil
	}
	db, err := openRead(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	scores := map[int64]float64{}
	if err := scorePages(db, match, scores); err != nil {
		return nil, fmt.Errorf("search %s: %w", name, err)
	}
	best, err := scoreSections(db, match, query, scores)
	if err != nil {
		return nil, fmt.Errorf("search %s: %w", name, err)
	}

	ids := make([]int64, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] != scores[ids[j]] {
			return scores[ids[i]] > scores[ids[j]]
		}
		return ids[i] < ids[j]
	})
	if len(ids) > limit {
		ids = ids[:limit]
	}

	webPages, err := flag(db, "web_pages")
	if err != nil {
		return nil, fmt.Errorf("search %s: %w", name, err)
	}
	hits := make([]Hit, 0, len(ids))
	for _, id := range ids {
		h, err := loadHit(db, match, id, best[id], webPages)
		if err != nil {
			return nil, fmt.Errorf("search %s: %w", name, err)
		}
		h.Score = scores[id]
		hits = append(hits, h)
	}
	return hits, nil
}

// scorePages adds each matching page's own share of the score.
func scorePages(db *sql.DB, match string, scores map[int64]float64) error {
	rows, err := db.Query(`SELECT rowid, -bm25(page_text, `+pageWeights+`) FROM page_text WHERE page_text MATCH ?`, match)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var score float64
		if err := rows.Scan(&id, &score); err != nil {
			return err
		}
		scores[id] = pageShare * score
	}
	return rows.Err()
}

// scoreSections adds the score of each page's best section, and returns the
// section to show for each page.
func scoreSections(db *sql.DB, match, query string, scores map[int64]float64) (map[int64]int64, error) {
	rows, err := db.Query(`
		SELECT t.id, s.page_id, t.heading, t.size, t.score FROM (
			SELECT rowid AS id, heading, length(body) AS size, -bm25(section_text, `+sectionWeights+`) AS score
			FROM section_text WHERE section_text MATCH ? ORDER BY score DESC LIMIT ?
		) t JOIN sections s ON s.id = t.id ORDER BY t.score DESC, t.id`, match, maxSections)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	show, showScore := map[int64]int64{}, map[int64]float64{}
	for rows.Next() {
		var section, page int64
		var heading string
		var size int
		var score float64
		if err := rows.Scan(&section, &page, &heading, &size, &score); err != nil {
			return nil, err
		}
		_, seen := show[page]
		if !seen {
			scores[page] += (1 - pageShare) * score
		}
		if s := displayScore(score, heading, size, query); !seen || s > showScore[page] {
			show[page], showScore[page] = section, s
		}
	}
	return show, rows.Err()
}

// loadHit reads the details of one result. section is zero when only the page
// as a whole matched. webPages drops the Markdown suffix from its link.
func loadHit(db *sql.DB, match string, page, section int64, webPages bool) (Hit, error) {
	var h Hit
	err := db.QueryRow(`SELECT url, title, category FROM pages WHERE id = ?`, page).Scan(&h.URL, &h.Title, &h.Category)
	h.Link = h.URL
	if webPages {
		h.Link = webURL(h.URL)
	}
	if err != nil || section == 0 {
		return h, err
	}
	var anchor string
	err = db.QueryRow(`
		SELECT heading, snippet(section_text, 3, '', '', '…', ?), (SELECT anchor FROM sections WHERE id = ?)
		FROM section_text WHERE section_text MATCH ? AND rowid = ?`,
		snippetTokens, section, match, section).Scan(&h.Heading, &h.Snippet, &anchor)
	if anchor != "" {
		h.Link += "#" + anchor
	}
	h.Snippet = strings.Join(strings.Fields(h.Snippet), " ")
	return h, err
}

var queryWord = regexp.MustCompile(`[\p{L}\p{N}_'-]+`)

// questionWords are dropped from queries: they fill natural-language questions
// but say nothing about the topic.
var questionWords = wordSet(`a about an and are as at be but by can could did do does for from had has
	have how i if in into is it its me my no not of on or should so than that the their then there these
	they this those to was were what when where which while who why will with would you your`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// matchExpr turns free text into an FTS5 expression matching any of its words.
// Every word is quoted, so FTS5 operators in the query have no effect. When a
// query holds only question words, they are kept.
func matchExpr(query string) string {
	var all, useful []string
	for _, w := range queryWord.FindAllString(query, -1) {
		w = strings.Trim(w, "'-_")
		if w == "" {
			continue
		}
		quoted := `"` + w + `"`
		all = append(all, quoted)
		if !questionWords[strings.ToLower(w)] {
			useful = append(useful, quoted)
		}
	}
	if len(useful) == 0 {
		useful = all
	}
	return strings.Join(useful, " OR ")
}

// openRead opens name's index without creating it. The mode is rw because SQLite
// can't undo a half-finished write, left by a killed process, in ro mode.
func openRead(name string) (*sql.DB, error) {
	p, err := Path(name)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrMissing
		}
		return nil, err
	}
	db, err := open(p, "rw")
	if err != nil {
		return nil, err
	}
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		_ = db.Close()
		return nil, err
	}
	if version != schemaVersion {
		_ = db.Close()
		return nil, ErrMissing
	}
	return db, nil
}

func open(path, mode string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", fileURI(path)+"?mode="+mode+"&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// fileURI writes path the way SQLite expects, including Windows drive paths
// (file:///C:/...) and names with spaces or reserved characters.
func fileURI(path string) string {
	path = strings.ReplaceAll(path, `\`, "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}
