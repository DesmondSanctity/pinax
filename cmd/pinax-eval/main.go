// Command pinax-eval scores documentation search against a fixed question
// set. Each question names the pages that answer it; a question passes when
// one of them is in the top five results.
//
// It reads the manifests in ~/.pinax, so index the sites in the question file
// first. See eval/README.md.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"pinax/internal/manifest"
	"pinax/internal/mcp/tools"
)

type question struct {
	Docs  string   `json:"docs"`
	Query string   `json:"query"`
	Want  []string `json:"want"`
	Set   string   `json:"set"`
}

type tally struct {
	n, top1, top5 int
	mrr           float64
}

func (t *tally) add(rank int) {
	t.n++
	if rank == 0 {
		return
	}
	if rank == 1 {
		t.top1++
	}
	if rank <= 5 {
		t.top5++
	}
	t.mrr += 1 / float64(rank)
}

func main() {
	file := flag.String("questions", "eval/questions.json", "question file")
	verbose := flag.Bool("v", false, "list questions that miss the top five")
	across := flag.Bool("across", false, "search every site at once instead of the question's own")
	flag.Parse()
	if err := run(*file, *verbose, *across); err != nil {
		fmt.Fprintln(os.Stderr, "pinax-eval:", err)
		os.Exit(1)
	}
}

func run(file string, verbose, across bool) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var questions []question
	if err := json.Unmarshal(data, &questions); err != nil {
		return err
	}
	manifests, err := manifest.LoadAll()
	if err != nil {
		return err
	}
	deps := tools.New(manifests, nil)

	totals := map[string]*tally{}
	for _, q := range questions {
		m := manifests[q.Docs]
		if m == nil {
			return fmt.Errorf("docs %q not indexed", q.Docs)
		}
		if !hasAny(m, q.Want) {
			return fmt.Errorf("no expected page for %q exists in %q", q.Query, q.Docs)
		}
		urls, err := search(deps, q, across)
		if err != nil {
			return err
		}
		rank := rankOf(urls, q.Want)
		for _, key := range []string{"all", q.Set, q.Docs} {
			if totals[key] == nil {
				totals[key] = &tally{}
			}
			totals[key].add(rank)
		}
		if verbose && (rank == 0 || rank > 5) {
			fmt.Printf("miss  %-8s %-8s rank=%-3d %s\n", q.Docs, q.Set, rank, q.Query)
		}
	}
	for _, key := range []string{"all", "tune", "holdout", "nextjs", "react", "resend", "modal", "mono"} {
		if t := totals[key]; t != nil {
			fmt.Printf("%-8s top1 %2d/%d  top5 %2d/%d (%.0f%%)  mrr %.2f\n",
				key, t.top1, t.n, t.top5, t.n, 100*float64(t.top5)/float64(t.n), t.mrr/float64(t.n))
		}
	}
	return nil
}

// search calls the search_pages MCP tool, so the score reflects what an agent
// receives. Repeated URLs count once.
func search(deps *tools.Deps, q question, across bool) ([]string, error) {
	var req mcp.CallToolRequest
	args := map[string]any{"query": q.Query}
	if !across {
		args["docs"] = q.Docs
	}
	req.Params.Arguments = args
	res, err := deps.SearchPages(context.Background(), req)
	if err != nil {
		return nil, err
	}
	text, ok := mcp.AsTextContent(res.Content[0])
	if !ok || res.IsError {
		return nil, fmt.Errorf("search %q failed: %+v", q.Query, res.Content)
	}
	var hits []tools.SearchHit
	if err := json.Unmarshal([]byte(text.Text), &hits); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var urls []string
	for _, h := range hits {
		if u := pageKey(h.URL); !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	return urls, nil
}

func rankOf(urls, want []string) int {
	for i, u := range urls {
		for _, w := range want {
			if u == pageKey(w) {
				return i + 1
			}
		}
	}
	return 0
}

func hasAny(m *manifest.Manifest, want []string) bool {
	for _, p := range m.Pages {
		if rankOf([]string{pageKey(p.URL)}, want) == 1 {
			return true
		}
	}
	return false
}

// pageKey ignores the fragment and .md suffix, which vary between sites.
func pageKey(u string) string {
	u, _, _ = strings.Cut(u, "#")
	return strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".md")
}
