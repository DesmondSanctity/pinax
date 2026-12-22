# Pinax roadmap

**Goal:** the right docs for the versions in your project, searchable locally.

Last updated: 2026-12-22. Releases are in order; scope may change as we learn
from users.

## v0.5.1: Make fetching trustworthy

- [x] **Streamed pages.** Move content that Next.js streams into hidden segments
      back into `<main>` before extraction. `docs.mono.co` now yields 6,000
      characters per page (20 pages sampled), up from 83, with no renderer.
- [x] **Re-check the renderer on refresh.** `pinax refresh` drops a recorded
      renderer once pages can be read directly.
- [x] **Make crawl options work and persist.** `--exclude` was never applied and
      `--max-pages` only affected BFS crawls. Both now apply everywhere and are
      saved in the manifest for `refresh` and `doctor`.
- [x] **Repair the canary config.** Update the Claude threshold, add the OpenAI
      docs at their new host, and check `docs.mono.co` without a renderer.
- [x] **Re-enable the canary workflow.** GitHub disabled it for inactivity. Do
      this after the new config is on `main`.
- [x] **Fix catalog URLs.** OpenAI and Anthropic had moved hosts, and the
      Kubernetes URL matched only two pages.
- [x] **Update the docs.** Stop using `docs.mono.co` as the example of a site
      that needs Jina.

**Done when:** `docs.mono.co` indexes without an API key and the canary passes.

## v0.6: Search inside pages

Before v0.6, search covered only URLs, titles and section names.

- [x] **Fix BM25 ranking.** A misplaced bracket in the IDF formula in
      `internal/manifest/index.go` gives common words too much weight.
- [x] **Index page text.** Fetch every page during `pinax add`, split it by
      heading, and store it in SQLite. Show progress and allow resuming.
- [x] **Return sections.** Search results include the matching section and its
      link, and `get_page` can return a single section.
- [x] **Update the README promise.** It says there is no re-indexing pipeline.
      Change it to "search locally, read live".

**Done when:** on about 50 real questions, the right page is in the top 5 at
least 80% of the time. Measure v0.5 first for comparison.

**Result (December 2026, `eval/questions.json`):** 45 of 50 (90%), up from 18
(36%). On the 25 questions never used for tuning, 20 (80%), up from 9.

## v0.7: `pinax init`

- [x] Read `package.json`, `go.mod` and `pyproject.toml`, match dependencies to
      docs, and let the user confirm.
- [x] Add package names and versioned URLs to the catalog, starting with 30
      popular packages.
- [x] Say clearly when a version can't be matched. Many sites publish only
      their latest docs, so this is the hard part.
- [x] Write the MCP client config.

**Done when:** a new project goes from install to a useful answer in under two
minutes.

## v0.8: What changed

- [x] Keep page history. The page cache overwrites old copies.
- [x] Add `pinax diff` and a `what_changed` MCP tool.

## v0.9: Go packages

- [x] Read Go module docs from pkg.go.dev at the versions in `go.mod`, and use
      them in `pinax init`.
- [x] Make scores comparable between sites, so that searching all of them finds
      the right package.

**Result (December 2026):** on 24 questions about six Go modules
(`eval/go-questions.json`), searching all of them puts the right page in the top
5 for 23, up from 14.

## After v0.9: Easier to discover and install

- [x] Redesign the landing page.
- [x] Give the docs and catalog the same design.
- [x] Add one prompt to copy into an agent that installs Pinax and connects it,
      so nobody has to use a terminal.

## Later, if users ask

- Local folders and private docs
- Local Chrome or Keenable as renderers
- Shared team indexes

## Not planned

- General web search
- A hosted scraping API
- Embeddings, until full-text search has been measured
