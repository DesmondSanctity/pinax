# Pinax

<p align="center">
  <img src="assets/banner.svg" alt="Pinax — any docs site → local MCP server" width="520">
</p>

[![CI](https://github.com/desmondsanctity/pinax/actions/workflows/ci.yml/badge.svg)](https://github.com/desmondsanctity/pinax/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/desmondsanctity/pinax)](https://goreportcard.com/report/github.com/desmondsanctity/pinax)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/desmondsanctity/pinax?include_prereleases)](https://github.com/desmondsanctity/pinax/releases)

> Turn any documentation site into a local MCP server in under a minute.

**Live site:** [pinax.dev](https://pinax.dev) · **What's new:** [changelog](CHANGELOG.md)

<p align="center">
  <img src="assets/demo.gif" alt="Pinax demo — banner, list indexed docs, serve MCP over HTTP" width="800">
</p>

Pinax is a small Go CLI that crawls a public documentation site, indexes its
text, and exposes it to any [Model Context Protocol](https://modelcontextprotocol.io)
client (Claude Code, Cursor, OpenCode, Copilot, custom agents) as six focused
tools. **Search locally, read live:** searches run against a text index
on your machine, and the page your agent then reads is fetched from the docs
site. No embeddings and no cloud. Run `pinax refresh` to update the index.

## Why

Coding agents hallucinate deprecated APIs because their training data has a
cutoff. Pinax gives the agent a live window into the docs the developer is
actually targeting today.

- `pinax init` adds the docs for the versions your project uses
- Zero infrastructure — single static binary, no daemons, no cloud account
- Full-text search that returns the matching section, not just the page
- Live fetch with content-negotiated `Accept: text/markdown` and an in-memory
  session cache plus a persistent SQLite page cache
- Reads Go module docs at the exact version from pkg.go.dev
- Discovers pages via `llms.txt`, then sitemap, then a bounded BFS crawl
- Six-tool agent interface (`list_docs`, `list_sections`, `search_pages`,
  `get_section_pages`, `get_page`, `what_changed`), with no job management
- Shows what changed in the docs since you last refreshed them
- Built-in dark-themed log UI at the HTTP root so you can see exactly which
  tool calls your agent is making

## Install

### Homebrew (macOS / Linux)

```sh
brew install desmondsanctity/tap/pinax
```

### Pre-built binaries

Download the latest release for your platform from the
[releases page](https://github.com/desmondsanctity/pinax/releases) and drop it on
your `$PATH`.

### From source

Requires Go 1.26 or newer.

```sh
git clone https://github.com/desmondsanctity/pinax.git
cd pinax
make build
# binary lands at ./bin/pinax — put it on your $PATH
```

## Quick start

In a project with a `package.json`, `go.mod` or `pyproject.toml`:

```sh
pinax init
```

It finds the docs for the versions your project uses, asks before adding them,
and connects Claude Code, Cursor and OpenCode in that folder. Or add sites one
at a time:

```sh
# 1. Index a docs site from the curated catalog…
pinax add stripe

# …or the docs for an older version
pinax add nextjs@14

# …or any URL
pinax add https://docs.convex.dev

# 2. List what you've indexed
pinax list

# 3. Serve every indexed site at once over stdio (what MCP clients launch)
pinax serve
# …or pin a single one: pinax serve stripe

# Or serve over HTTP with the log viewer
pinax serve --http --port 8423
# → http://localhost:8423/      (log UI, with per-docs filtering)
# → http://localhost:8423/mcp   (Streamable HTTP MCP endpoint)
# → http://localhost:8423/sse   (legacy SSE)
# Only your own computer can reach it, unless you change --host.

# 4. Check a manifest's health (page-count drift, mean prose, etc.)
pinax doctor stripe
```

With several sites loaded, `search_pages` searches all of them unless you pass
`docs`. `list_docs` shows what's loaded.

### Catalog

`pinax add <name>` and `pinax init` use a built-in catalog of popular docs, with
older versions where the site still has them. Anything containing `://`, `.` or
`/` is still treated as a URL, so existing scripts keep working.

```sh
pinax catalog list      # show every catalog entry with tags + URL
pinax catalog refresh   # fetch the latest catalog from GitHub (cached under ~/.pinax/)
```

Set `PINAX_CATALOG_URL` to point `refresh` at a private/forked catalog.

### Connect to an MCP client

`pinax init` connects Claude Code, Cursor and OpenCode for one project. To
connect a client to everything you've added, use the command `pinax serve`. Add a
name, as in `pinax serve stripe`, to share just that site.

<details>
<summary><b>Claude Desktop</b> — <code>~/Library/Application Support/Claude/claude_desktop_config.json</code></summary>

```jsonc
{
  "mcpServers": {
    "pinax": {
      "command": "pinax",
      "args": ["serve"],
    },
  },
}
```

`pinax config claude` prints this with the full path to `pinax`, which Claude
Desktop often needs.

</details>

<details>
<summary><b>Claude Code</b> — register from the CLI</summary>

```sh
claude mcp add --scope user pinax -- pinax serve
```

</details>

<details>
<summary><b>OpenCode</b> — <code>~/.config/opencode/opencode.json</code> (or <code>opencode.json</code> in the project)</summary>

```jsonc
{
  "mcp": {
    "pinax": {
      "type": "local",
      "command": ["pinax", "serve"],
      "enabled": true,
    },
  },
}
```

</details>

<details>
<summary><b>Cursor</b> — <code>~/.cursor/mcp.json</code> (or <code>.cursor/mcp.json</code> in the project)</summary>

```jsonc
{
  "mcpServers": {
    "pinax": {
      "command": "pinax",
      "args": ["serve"],
    },
  },
}
```

</details>

<details>
<summary><b>Windsurf</b> — <code>~/.codeium/windsurf/mcp_config.json</code></summary>

```jsonc
{
  "mcpServers": {
    "pinax": {
      "command": "pinax",
      "args": ["serve"],
    },
  },
}
```

</details>

<details>
<summary><b>Cline (VS Code)</b> — <code>cline_mcp_settings.json</code></summary>

```jsonc
{
  "mcpServers": {
    "pinax": {
      "command": "pinax",
      "args": ["serve"],
    },
  },
}
```

</details>

## Commands

```
pinax init [--yes] [--dry-run] [--skip NAME ...] [--no-config]
pinax add <url|catalog-name[@version]> [--name NAME] [--exclude PATTERN ...] [--max-pages N] [--titles-only] [--no-preflight]
pinax list
pinax remove <name>
pinax refresh <name> [--rebuild-index]
pinax diff <name> [--since WHEN] [--limit N]
pinax search <name> <query> [--limit N]
pinax doctor <name> [--json]
pinax serve [<name> ...] [--http] [--host ADDRESS] [--port N]
pinax cache clear [--older-than DURATION]
pinax catalog list|refresh
pinax config claude [--project] [--split] [--force]
```

## The MCP tools

`docs` is a name from `list_docs`. With several sites loaded, `list_sections`,
`get_section_pages` and `what_changed` need it, and `search_pages` searches every
site without it.

| Tool                | Description                                                                          | Args                                                                |
| ------------------- | ------------------------------------------------------------------------------------ | ------------------------------------------------------------------- |
| `list_docs`         | Names, base URLs and page counts of every loaded manifest                            | none                                                                |
| `list_sections`     | Sections of one site, with page counts and sample pages                              | `docs?: string`                                                     |
| `search_pages`      | Full-text search; each hit has the best matching heading, a link to it and a snippet | `query: string`, `limit?: number`, `docs?: string`                  |
| `get_section_pages` | All pages in one section                                                             | `section: string`, `docs?: string`                                  |
| `get_page`          | Live-fetch a page, or one section of it; returns clean extracted Markdown            | `url: string`, `heading?: string`                                   |
| `what_changed`      | Pages and lines added, removed or changed between two refreshes                      | `since?: string`, `query?: string`, `url?: string`, `docs?: string` |

## Project layout

```
cmd/pinax/        CLI entry point and argument parser
internal/buildinfo/ Version/User-Agent shared across CLI and MCP server
internal/godoc/     Go module docs from the pkg.go.dev API
internal/crawler/   Discovery: llms.txt probe, sitemap parser, BFS, platform detection
internal/extractor/ HTML/Markdown → clean Markdown
internal/manifest/  Atomic JSON manifests + title indexes in ~/.pinax/servers/
internal/pagefetch/ Fetches one page as Markdown, for indexing and get_page
internal/fulltext/  SQLite full-text index of page sections
internal/history/   What pages said at each refresh, for `pinax diff`
internal/catalog/   Built-in catalog of docs sites and their versions
internal/renderer/  Reads JavaScript-only pages through Jina Reader
internal/cache/     SQLite page cache (WAL, TTL applied at read time)
internal/logger/    SQLite tool-call log store and the HTML log viewer
internal/mcp/       Unified MCP server, transport (stdio + Streamable HTTP + SSE), tools, middleware
internal/preflight/ Content-density check that gates `pinax add`
internal/project/   Reads a project's dependencies and versions for `pinax init`
internal/clientconfig/ Adds Pinax to project MCP config files
internal/doctor/    Health diagnosis used by `pinax doctor`
```

## Development

```sh
make build           # build ./bin/pinax
make test            # go test -race ./...
make lint            # golangci-lint (requires Go 1.26+)
make vulncheck       # govulncheck
make vet             # go vet ./...
make fmt             # gofmt -s -w .
make test-integration # build-tag-gated network tests
```

To measure a change to search, see [eval/README.md](eval/README.md).

## Limitations

- JS-rendered sites without a usable `llms.txt`/sitemap need the renderer
  (see below). Pinax auto-detects and escalates; with `JINA_API_KEY` set,
  they work transparently.
- Search matches words, not meaning, so a question phrased very differently
  from the docs can miss.
- Sites added before v0.6 have no page text yet. The first agent search of one
  indexes it in the background. Sites that use a renderer need
  `pinax refresh <name>` instead.
- No scheduled re-crawl — use `pinax refresh <name>`, and `pinax doctor`
  to detect drift.
- No authentication for private docs.
- Go's standard library isn't covered, and pkg.go.dev has no docs for some
  untagged versions.
- `pinax init` reads the folder you run it in, not every package in a monorepo.
- Pinax doesn't read `robots.txt`. Check that a site allows crawling.

### JavaScript SPA support (renderer)

Many JavaScript docs sites work with no setup: Pinax asks for Markdown first,
and it can read the content that Next.js streams into the HTML. A few sites
only load their content in the browser — a plain HTTP fetch returns an empty
shell. Pinax detects this during `pinax add` and can route those pages
through a JS renderer instead of refusing.

The built-in renderer uses [**Jina Reader**](https://jina.ai/reader), which
returns clean Markdown for any URL. **You bring your own key** — Jina's
free tier gives every user their own 500 requests/minute quota, no billing
info required:

```bash
# One-time: get a free key and put it in your shell profile
export JINA_API_KEY=jina_...        # https://jina.ai/reader → "API Keys"

pinax add https://docs.example.com
```

Add the `export` line to `~/.zshrc` (or `~/.bashrc`) so it persists.

**Why BYO instead of a bundled key?** A shipped key would be extractable
from every binary, would share one 500 RPM bucket across all pinax users,
and would violate Jina's terms of service. Every serious CLI that touches a
paid API does BYO for the same reasons (`gh auth login`,
`OPENAI_API_KEY`, aws/gcloud/azure credentials, etc.).

The chosen renderer is written into the manifest, so `pinax serve` and the
MCP `get_page` tool route through it too — but the server also needs
`JINA_API_KEY` in **its** environment. For Claude Desktop, add it to your
`claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "pinax": {
      "command": "pinax",
      "args": ["serve"],
      "env": { "JINA_API_KEY": "jina_..." }
    }
  }
}
```

Flags on `pinax add`:

```
--renderer=auto|jina|off        default auto (escalate on shell detection)
--render-concurrency=N          default 8 workers
```

`pinax refresh <name>` re-checks the site and stops using the renderer once
pages can be read directly.

Use `--renderer=off` if you'd rather have pinax refuse SPA sites than send
any URL to a third-party service.

## Contributing

Pull requests are welcome. See [`CONTRIBUTING.md`](CONTRIBUTING.md) for setup,
coding conventions, and the PR checklist. By participating you agree to the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Security

Please report vulnerabilities through
[GitHub Security Advisories](https://github.com/desmondsanctity/pinax/security/advisories/new)
rather than a public issue. See [SECURITY.md](SECURITY.md) for the full policy.

## License

[MIT](LICENSE) © Pinax contributors
