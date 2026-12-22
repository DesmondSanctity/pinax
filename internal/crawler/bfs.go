package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

// BFSCrawl performs a same-origin breadth-first crawl from startURL.
// It deduplicates URLs by their canonical form (lowercased host, no fragment,
// no trailing slash) and treats redirect targets as already-visited so a
// URL and its redirect destination are not both processed.
func BFSCrawl(ctx context.Context, startURL string, opts Options) ([]Page, error) {
	origin, err := siteOrigin(startURL)
	if err != nil {
		return nil, err
	}
	baseHost, err := url.Parse(origin)
	if err != nil {
		return nil, err
	}

	c := &bfs{
		opts:     opts,
		origin:   origin,
		baseHost: strings.ToLower(baseHost.Host),
		visited:  make(map[string]bool),
		domainTs: make(map[string]time.Time),
	}
	return c.run(ctx, startURL)
}

type bfs struct {
	opts     Options
	origin   string
	baseHost string

	mu       sync.Mutex
	visited  map[string]bool
	domainTs map[string]time.Time
	results  []Page
}

// run visits pages in the order their links were found until there are none left,
// MaxPages is reached or ctx is done. The queue can grow without limit: a worker
// that had to wait for room in it could never go on to make that room. A crawl
// that is cut short returns an error, so that nobody takes the pages found until
// then for the whole site.
func (c *bfs) run(ctx context.Context, startURL string) ([]Page, error) {
	queue := []string{startURL}
	c.visited[CanonicalURL(startURL)] = true
	active := 0
	changed := sync.NewCond(&c.mu)

	work := func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		for {
			for len(queue) == 0 && active > 0 {
				changed.Wait()
			}
			if len(queue) == 0 || len(c.results) >= c.opts.MaxPages || ctx.Err() != nil {
				return
			}
			u := queue[0]
			queue = queue[1:]
			active++
			c.mu.Unlock()

			c.enforceDelay(u)
			page, links, err := c.fetch(ctx, u)

			c.mu.Lock()
			active--
			if err == nil && len(c.results) < c.opts.MaxPages {
				c.results = append(c.results, *page)
				queue = append(queue, c.unvisited(links)...)
				if c.opts.Progress != nil {
					c.opts.Progress(len(c.results))
				}
			}
			changed.Broadcast()
		}
	}

	var workers sync.WaitGroup
	for range max(c.opts.Concurrency, 1) {
		workers.Go(work)
	}
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.results, nil
}

// unvisited returns the links that belong to the crawl and haven't been queued
// before, and marks them as queued. The caller must hold c.mu.
func (c *bfs) unvisited(links []string) []string {
	var out []string
	for _, link := range links {
		if !c.isSameHost(link) || !inScope(link, c.opts.Scope) || IsExcluded(link) || matchesExclude(link, c.opts.ExcludePaths) {
			continue
		}
		canonical := CanonicalURL(link)
		if c.visited[canonical] {
			continue
		}
		c.visited[canonical] = true
		out = append(out, link)
	}
	return out
}

func (c *bfs) enforceDelay(pageURL string) {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return
	}
	domain := parsed.Host
	c.mu.Lock()
	last := c.domainTs[domain]
	c.mu.Unlock()
	if wait := c.opts.Delay - time.Since(last); wait > 0 {
		time.Sleep(wait)
	}
	c.mu.Lock()
	c.domainTs[domain] = time.Now()
	c.mu.Unlock()
}

// fetch reads a page and the links on it. It asks for HTML because the Markdown
// that some sites offer leaves out the menus, which hold most of the links.
func (c *bfs) fetch(ctx context.Context, pageURL string) (*Page, []string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Accept", "text/html, */*;q=0.8")

	client := &http.Client{
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			target := CanonicalURL(r.URL.String())
			c.mu.Lock()
			alreadyVisited := c.visited[target]
			c.visited[target] = true
			c.mu.Unlock()
			if alreadyVisited {
				// Skip following: the canonical target is already queued or
				// processed elsewhere. Returning ErrUseLastResponse hands the
				// 3xx response back so we treat this fetch as a no-op.
				return http.ErrUseLastResponse
			}
			return nil
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("fetch %s: HTTP %d", pageURL, resp.StatusCode)
	}

	finalURL := resp.Request.URL.String()
	if !inScope(finalURL, c.opts.Scope) {
		return nil, nil, fmt.Errorf("fetch %s: redirected to %s, outside %s", pageURL, finalURL, c.opts.Scope)
	}
	doc, err := html.Parse(resp.Body)
	if err != nil {
		return nil, nil, err
	}

	title := extractTitle(doc)
	links := extractLinks(doc, resp.Request.URL)

	return &Page{
		URL:     finalURL,
		Title:   title,
		Section: ExtractSection(finalURL, c.origin),
	}, links, nil
}

func (c *bfs) isSameHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.ToLower(u.Host) == c.baseHost
}

func extractTitle(n *html.Node) string {
	if n == nil {
		return ""
	}
	if n.Type == html.ElementNode && n.Data == "title" && n.FirstChild != nil {
		return strings.TrimSpace(n.FirstChild.Data)
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if t := extractTitle(child); t != "" {
			return t
		}
	}
	return ""
}

func extractLinks(n *html.Node, base *url.URL) []string {
	var out []string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key == "href" {
					if resolved := resolveURL(base, attr.Val); resolved != "" {
						out = append(out, resolved)
					}
					break
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return out
}

func resolveURL(base *url.URL, href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "javascript:") {
		return ""
	}
	ref, err := url.Parse(href)
	if err != nil {
		return ""
	}
	abs := base.ResolveReference(ref)
	abs.Fragment = ""
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return ""
	}
	return abs.String()
}
