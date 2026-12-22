package fulltext

import (
	"database/sql"
	"errors"
	"math"
)

// textTable holds the queries for one of the two full-text tables: count takes a
// word, score takes a word and returns the rows that have it, and record is where
// FTS5 keeps its own totals.
type textTable struct{ count, score, record string }

var (
	pageTable = textTable{
		count:  `SELECT count(*) FROM page_text WHERE page_text MATCH ?`,
		score:  `SELECT rowid, -bm25(page_text, ` + pageWeights + `) FROM page_text WHERE page_text MATCH ?`,
		record: `SELECT block FROM page_text_data WHERE id = 1`,
	}
	sectionTable = textTable{
		count:  `SELECT count(*) FROM section_text WHERE section_text MATCH ?`,
		score:  `SELECT rowid, -bm25(section_text, ` + sectionWeights + `) FROM section_text WHERE section_text MATCH ?`,
		record: `SELECT block FROM section_text_data WHERE id = 1`,
	}
)

// Rarity says how much each word of a query should count, by how rare it is. One
// that covers several sites makes their scores comparable. On its own, a site
// about UUIDs would give the word "uuid" no weight, since all its pages have it.
type Rarity struct {
	query         string
	page, section []float64
}

// wordCounts holds how many rows a table has, and how many contain each word.
type wordCounts struct {
	rows    float64
	matches []float64
}

func (c *wordCounts) add(o wordCounts) {
	c.rows += o.rows
	for i, n := range o.matches {
		c.matches[i] += n
	}
}

// weights uses the formula of FTS5's own bm25 function.
func (c wordCounts) weights() []float64 {
	out := make([]float64, len(c.matches))
	for i, n := range c.matches {
		out[i] = max(math.Log((c.rows-n+0.5)/(n+0.5)), 1e-6)
	}
	return out
}

// NewRarity measures the words of query across the named sites. Sites whose text
// index is missing or can't be read don't count.
func NewRarity(names []string, query string) *Rarity {
	words := matchWords(query)
	pages := wordCounts{matches: make([]float64, len(words))}
	sections := wordCounts{matches: make([]float64, len(words))}
	for _, name := range names {
		p, s, err := countWords(name, words)
		if err != nil {
			continue
		}
		pages.add(p)
		sections.add(s)
	}
	return &Rarity{query: query, page: pages.weights(), section: sections.weights()}
}

func countWords(name string, words []string) (pages, sections wordCounts, err error) {
	db, err := openRead(name)
	if err != nil {
		return pages, sections, err
	}
	defer func() { _ = db.Close() }()
	if pages, err = countTable(db, pageTable, words); err != nil {
		return pages, sections, err
	}
	sections, err = countTable(db, sectionTable, words)
	return pages, sections, err
}

// indexedRows returns the number of rows that FTS5 itself uses in bm25. It is
// more than the table has when rows were rewritten, because a table without
// stored content doesn't subtract the old ones. FTS5 keeps it as the first
// number, in SQLite's variable-length format, of the record with id 1.
func indexedRows(db *sql.DB, table textTable) (float64, error) {
	var record []byte
	err := db.QueryRow(table.record).Scan(&record)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := uint64(0)
	for _, b := range record[:min(len(record), 8)] {
		n = n<<7 | uint64(b&0x7f)
		if b < 0x80 {
			break
		}
	}
	return float64(n), nil
}

func countTable(db *sql.DB, table textTable, words []string) (wordCounts, error) {
	c := wordCounts{matches: make([]float64, len(words))}
	rows, err := indexedRows(db, table)
	if err != nil {
		return c, err
	}
	c.rows = rows
	for i, w := range words {
		if err := db.QueryRow(table.count, w).Scan(&c.matches[i]); err != nil {
			return c, err
		}
	}
	return c, nil
}

// scoreTable returns the bm25 score of every row that has one of the words, with
// weights in place of the rarity that the table itself would give them.
func scoreTable(db *sql.DB, table textTable, words []string, weights []float64) (map[int64]float64, error) {
	counts, err := countTable(db, table, words)
	if err != nil {
		return nil, err
	}
	scores := map[int64]float64{}
	for i, own := range counts.weights() {
		if counts.matches[i] == 0 {
			continue
		}
		if err := scoreWord(db, table, words[i], weights[i]/own, scores); err != nil {
			return nil, err
		}
	}
	return scores, nil
}

func scoreWord(db *sql.DB, table textTable, word string, factor float64, scores map[int64]float64) error {
	rows, err := db.Query(table.score, word)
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
		scores[id] += factor * score
	}
	return rows.Err()
}
