package fulltext

import (
	"fmt"
	"math"
	"testing"
)

// twoSites indexes a small site about UUIDs, where every page has that word, and
// a bigger one that never mentions it but often parses strings.
func twoSites(t *testing.T) {
	t.Helper()
	pages := map[string]string{}
	var small, big []string
	for i := range 4 {
		p := fmt.Sprintf("/uuid/%d", i)
		pages[p] = fmt.Sprintf("# Part %d\n\nA uuid is an identifier. This uuid page is number %d.", i, i)
		small = append(small, p)
	}
	pages["/uuid/0"] = "# Parse\n\nParse reads a uuid from a string and reports an invalid uuid."
	for i := range 40 {
		p := fmt.Sprintf("/big/%d", i)
		pages[p] = fmt.Sprintf("# Topic %d\n\nUnrelated words about topic %d.", i, i)
		if i < 3 {
			pages[p] = fmt.Sprintf("# Topic %d\n\nParse the string, then parse the next string.", i)
		}
		big = append(big, p)
	}
	s := newSite(t, pages)
	for name, paths := range map[string][]string{"small": small, "big": big} {
		m := s.manifest(paths...)
		m.Name = name
		build(t, m)
	}
}

func best(t *testing.T, r *Rarity, name string) float64 {
	t.Helper()
	hits, err := r.Search(name, 1)
	if err != nil || len(hits) == 0 {
		t.Fatalf("%s: %d hits, %v", name, len(hits), err)
	}
	return hits[0].Score
}

func TestRarity_AWordEveryPageOfASiteHasStillCounts(t *testing.T) {
	twoSites(t)
	const q = "parse a uuid from a string"
	if alone := best(t, NewRarity([]string{"small"}, q), "small"); alone > best(t, NewRarity([]string{"big"}, q), "big") {
		t.Fatal("the small site wins even on its own, so this test shows nothing")
	}
	both := NewRarity([]string{"small", "big", "not-there"}, q)
	if small, big := best(t, both, "small"), best(t, both, "big"); small <= big {
		t.Errorf("the uuid site scored %.3f, below %.3f for a site that never mentions uuids", small, big)
	}
}

// Pinax rewrites rows while indexing, after which FTS5 counts more of them than
// the table has. The weights have to follow FTS5's count.
func TestCountTable_MatchesFTS5(t *testing.T) {
	twoSites(t)
	db, err := openRead("big")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`UPDATE page_text SET title = 'x', path = 'y', body = 'parse the string' WHERE rowid <= 3`); err != nil {
		t.Fatal(err)
	}
	words := []string{`"parse"`, `"topic"`}
	for _, table := range []textTable{pageTable, sectionTable} {
		c, err := countTable(db, table, words)
		if err != nil {
			t.Fatal(err)
		}
		scores, err := scoreTable(db, table, words, c.weights())
		if err != nil {
			t.Fatal(err)
		}
		together := map[int64]float64{}
		if err := scoreWord(db, table, `"parse" OR "topic"`, 1, together); err != nil {
			t.Fatal(err)
		}
		for id, want := range together {
			if math.Abs(scores[id]-want) > 1e-9 {
				t.Errorf("row %d: got %f, FTS5 says %f", id, scores[id], want)
			}
		}
		for i, weight := range c.weights() {
			alone := map[int64]float64{}
			if err := scoreWord(db, table, words[i], 1, alone); err != nil {
				t.Fatal(err)
			}
			for id, score := range alone {
				if score > 2.2*weight {
					t.Errorf("%s in row %d: a weight of %f can't give a score of %f", words[i], id, weight, score)
				}
			}
		}
	}
}
