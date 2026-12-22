package fulltext

import (
	"database/sql"
	"strings"
)

// A section with the same heading and text on this many pages, and on this
// share of the site, is a menu, header or footer rather than documentation.
const (
	repeatedPages = 5
	repeatedShare = 0.1
)

// dropRepeated removes repeated sections from the index, so they neither match
// searches nor show up as a page's best section.
func dropRepeated(db *sql.DB, pages int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`
		CREATE TEMP TABLE repeated AS
		WITH parts AS (
			SELECT s.id, s.page_id, t.heading, t.body FROM sections s JOIN section_text t ON t.rowid = s.id
		)
		SELECT id, page_id FROM parts WHERE (heading, body) IN (
			SELECT heading, body FROM parts GROUP BY heading, body HAVING COUNT(DISTINCT page_id) >= ?
		)`, max(repeatedPages, int(repeatedShare*float64(pages)))); err != nil {
		return err
	}
	affected, err := pageIDs(tx, `SELECT DISTINCT page_id FROM repeated`)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM section_text WHERE rowid IN (SELECT id FROM repeated)`,
		`DELETE FROM sections WHERE id IN (SELECT id FROM repeated)`,
		`DROP TABLE repeated`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	for _, id := range affected {
		if err := rebuildPageText(tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func pageIDs(tx *sql.Tx, query string) ([]int64, error) {
	rows, err := tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// rebuildPageText indexes a page's text again from the sections it has left.
func rebuildPageText(tx *sql.Tx, page int64) error {
	rows, err := tx.Query(`
		SELECT t.heading, t.body FROM sections s JOIN section_text t ON t.rowid = s.id
		WHERE s.page_id = ? ORDER BY s.id`, page)
	if err != nil {
		return err
	}
	var body strings.Builder
	for rows.Next() {
		var heading, text string
		if err := rows.Scan(&heading, &text); err != nil {
			_ = rows.Close()
			return err
		}
		body.WriteString(heading + "\n" + text + "\n")
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var url, title string
	if err := tx.QueryRow(`SELECT url, title FROM pages WHERE id = ?`, page).Scan(&url, &title); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM page_text WHERE rowid = ?`, page); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO page_text (rowid, title, path, body) VALUES (?, ?, ?, ?)`, page, title, searchablePath(url), body.String())
	return err
}
