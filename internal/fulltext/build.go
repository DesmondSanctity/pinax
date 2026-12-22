package fulltext

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"pinax/internal/crawler"
	"pinax/internal/extractor"
	"pinax/internal/history"
	"pinax/internal/manifest"
	"pinax/internal/pagefetch"
	"pinax/internal/renderer"
)

// passMaxAge is how long an interrupted run can still be resumed. After that
// its pages are old enough to read again.
const passMaxAge = 24 * time.Hour

const (
	defaultConcurrency = 5
	fetchAttempts      = 3
	maxRetryWait       = 30 * time.Second
)

// Options configures Build. Renderer is required when the manifest names one.
// Progress, if set, is called after each page.
type Options struct {
	Client      *http.Client
	Renderer    renderer.Renderer
	Concurrency int
	Progress    func(done, total int)
}

// Stats summarises a Build. Resumed pages were read by an earlier, interrupted
// run. Failed pages stay searchable by title.
type Stats struct {
	Total, Read, Resumed, Failed int
}

type fetched struct {
	page crawler.Page
	text string
	err  error
}

// Build downloads the text of every page in m and indexes it. Pages are saved
// as they arrive, so a cancelled Build can be continued by calling it again.
// Existing text stays searchable until its replacement has been read. What each
// page says is also added to the site's history. It returns ErrBusy when the same index is already being built.
func Build(ctx context.Context, m *manifest.Manifest, opts Options) (Stats, error) {
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 30 * time.Second}
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = defaultConcurrency
	}
	stats := Stats{Total: len(m.Pages)}

	unlock, err := lock(m.Name)
	if err != nil {
		return stats, err
	}
	defer unlock()

	db, err := openWrite(m.Name)
	if err != nil {
		return stats, err
	}
	defer func() { _ = db.Close() }()

	todo, err := startPass(db, m.Pages)
	if err != nil {
		return stats, err
	}
	stats.Resumed = stats.Total - len(todo)
	past, err := history.Begin(m)
	if err != nil {
		return stats, err
	}
	defer func() { _ = past.Close() }()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var lastErr error
	for f := range fetchAll(runCtx, todo, opts) {
		if ctx.Err() != nil {
			continue
		}
		if f.err != nil {
			stats.Failed++
			lastErr = f.err
		} else {
			if err := storePage(db, f.page, f.text); err != nil {
				return stats, fmt.Errorf("index %s: %w", f.page.URL, err)
			}
			if err := past.Page(f.page.URL, f.page.Title, f.text); err != nil {
				return stats, fmt.Errorf("page history: %w", err)
			}
			stats.Read++
		}
		if opts.Progress != nil {
			opts.Progress(stats.Resumed+stats.Read+stats.Failed, stats.Total)
		}
	}
	if err := ctx.Err(); err != nil {
		return stats, err
	}
	if stats.Failed > 0 && stats.Read+stats.Resumed == 0 {
		return stats, fmt.Errorf("no page could be read: %w", lastErr)
	}
	if err := past.Finish(m.Pages); err != nil {
		return stats, fmt.Errorf("page history: %w", err)
	}
	if err := dropRepeated(db, stats.Total); err != nil {
		return stats, fmt.Errorf("drop repeated sections: %w", err)
	}
	_, err = db.Exec(`INSERT OR REPLACE INTO meta VALUES ('web_pages', ?), ('complete', 1)`,
		hasWebPages(ctx, opts.Client, m.Pages))
	return stats, err
}

// openWrite opens name's index for writing, starting afresh when the file was
// written with another schema version.
func openWrite(name string) (*sql.DB, error) {
	db, err := openRead(name)
	if err == nil {
		_ = db.Close()
	} else if errors.Is(err, ErrMissing) {
		if err := Delete(name); err != nil {
			return nil, err
		}
	} else {
		return nil, err
	}
	p, err := Path(name)
	if err != nil {
		return nil, err
	}
	db, err = open(p, "rwc")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema + fmt.Sprintf("PRAGMA user_version = %d;", schemaVersion)); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("text index schema: %w", err)
	}
	return db, nil
}

// startPass syncs the page list and returns the pages still to read. It
// continues the previous pass when that one was cut short recently.
func startPass(db *sql.DB, pages []crawler.Page) ([]crawler.Page, error) {
	meta := map[string]int64{}
	rows, err := db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			_ = rows.Close()
			return nil, err
		}
		meta[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	now := time.Now()
	started := meta["started"]
	if meta["complete"] == 1 || now.Sub(time.UnixMilli(started)) > passMaxAge {
		started = now.UnixMilli()
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT OR REPLACE INTO meta VALUES ('complete', 0), ('started', ?)`, started); err != nil {
		return nil, err
	}
	stored, err := storedPages(tx)
	if err != nil {
		return nil, err
	}
	var todo []crawler.Page
	for _, p := range pages {
		old, known := stored[p.URL]
		delete(stored, p.URL)
		if !known {
			if err := writePage(tx, p, "", 0); err != nil {
				return nil, err
			}
		}
		if !known || old.fetchedAt < started {
			todo = append(todo, p)
		}
	}
	for _, gone := range stored {
		if err := clearPage(tx, gone.id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`DELETE FROM pages WHERE id = ?`, gone.id); err != nil {
			return nil, err
		}
	}
	return todo, tx.Commit()
}

type storedPage struct {
	id        int64
	fetchedAt int64
}

func storedPages(tx *sql.Tx) (map[string]storedPage, error) {
	rows, err := tx.Query(`SELECT id, url, fetched_at FROM pages`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]storedPage{}
	for rows.Next() {
		var p storedPage
		var u string
		if err := rows.Scan(&p.id, &u, &p.fetchedAt); err != nil {
			return nil, err
		}
		out[u] = p
	}
	return out, rows.Err()
}

func storePage(db *sql.DB, p crawler.Page, text string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := writePage(tx, p, text, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// writePage replaces everything stored for p.
func writePage(tx *sql.Tx, p crawler.Page, text string, fetchedAt int64) error {
	var id int64
	err := tx.QueryRow(`
		INSERT INTO pages (url, title, category, fetched_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(url) DO UPDATE SET
			title = excluded.title, category = excluded.category, fetched_at = excluded.fetched_at
		RETURNING id`, p.URL, p.Title, p.Section, fetchedAt).Scan(&id)
	if err != nil {
		return err
	}
	if err := clearPage(tx, id); err != nil {
		return err
	}
	path := searchablePath(p.URL)
	if _, err := tx.Exec(`INSERT INTO page_text (rowid, title, path, body) VALUES (?, ?, ?, ?)`, id, p.Title, path, text); err != nil {
		return err
	}
	for _, s := range extractor.Sections(strings.ReplaceAll(text, "Source: "+p.URL+"\n", "")) {
		res, err := tx.Exec(`INSERT INTO sections (page_id, anchor) VALUES (?, ?)`, id, s.Anchor)
		if err != nil {
			return err
		}
		sid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO section_text (rowid, title, path, heading, body) VALUES (?, ?, ?, ?, ?)`,
			sid, p.Title, path, extractor.PlainText(s.Heading), extractor.PlainText(s.Body)); err != nil {
			return err
		}
	}
	return nil
}

func clearPage(tx *sql.Tx, id int64) error {
	for _, q := range []string{
		`DELETE FROM page_text WHERE rowid = ?`,
		`DELETE FROM section_text WHERE rowid IN (SELECT id FROM sections WHERE page_id = ?)`,
		`DELETE FROM sections WHERE page_id = ?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}

// searchablePath returns the words in a URL path.
func searchablePath(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		raw = u.Path
	}
	return strings.TrimSpace(strings.NewReplacer("/", " ", "-", " ", "_", " ", ".", " ").Replace(raw))
}

// fetchAll reads pages with a fixed number of workers. The channel closes when
// every page is done or ctx is cancelled.
func fetchAll(ctx context.Context, pages []crawler.Page, opts Options) <-chan fetched {
	jobs := make(chan crawler.Page)
	out := make(chan fetched)
	go func() {
		defer close(jobs)
		for _, p := range pages {
			select {
			case jobs <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	var wg sync.WaitGroup
	for range opts.Concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				text, err := fetchWithRetry(ctx, opts, p)
				select {
				case out <- fetched{page: p, text: text, err: err}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

// fetchWithRetry reads one page, waiting and trying again when the site is
// rate limiting or briefly failing.
func fetchWithRetry(ctx context.Context, opts Options, p crawler.Page) (string, error) {
	wait := time.Second
	for attempt := 1; ; attempt++ {
		text, err := pagefetch.Get(ctx, opts.Client, opts.Renderer, p)
		var fe *pagefetch.Error
		if err == nil || attempt == fetchAttempts || !errors.As(err, &fe) || !retryable(fe) {
			return text, err
		}
		pause := min(max(wait, fe.RetryAfter), maxRetryWait)
		select {
		case <-time.After(pause):
		case <-ctx.Done():
			return "", ctx.Err()
		}
		wait *= 2
	}
}

func retryable(e *pagefetch.Error) bool {
	return e.Code == "HTTP_429" || strings.HasPrefix(e.Code, "HTTP_5") || e.Code == "FETCH_FAILED"
}
