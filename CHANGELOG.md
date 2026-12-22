# Changelog

What changed in each version of Pinax, newest first. Downloads are on the
[releases page](https://github.com/desmondsanctity/pinax/releases), and what's
planned next is in the [roadmap](ROADMAP.md).

Each section below is also published as that version's GitHub release notes.

## v0.9.1 (22 December 2026)

A security fix for `pinax serve --http`. Upgrade if you use it.

- **HTTP mode is now limited to your own computer.** Before, other devices on your network could search your docs, and read or clear the log of what your agents asked, without a login. The default mode, which Claude Code, Cursor and OpenCode use, was never affected.
- **Websites are refused too:** a page open in your browser can no longer talk to a local Pinax server.
- **To share it on purpose,** add `--host 0.0.0.0`. Pinax then warns that there is no login. If other computers use your server today, you need this to keep them connected.

## v0.9.0 (22 December 2026)

Go projects get the docs for every package they use.

- **`pinax init` for Go:** each module in `go.mod` now gets its reference and README from pkg.go.dev, at the exact version you use. Popular packages with their own guides, such as Gin and Cobra, still use those.
- **Add one yourself:** `pinax add https://pkg.go.dev/github.com/google/uuid@v1.6.0`.
- **One function at a time:** every function, method and type is its own section, so agents can read just the one they need.
- **Private modules stay private:** names covered by your `GOPRIVATE` or `GONOPROXY` setting are never sent to pkg.go.dev. Others are sent only after you agree to add the docs.
- **`replace` in `go.mod`:** a module replaced by a fork gets the fork's docs, and one replaced by a local folder is left out.
- **Better results when searching every site:** a word such as "uuid" used to count for almost nothing in the docs that are all about it, so other sites won. Across five sites, the right page is now in the top five for 45 of 50 test questions, up from 40.

## v0.8.0 (22 December 2026)

See what changed in the docs since you last read them.

- **`pinax diff <name>`:** shows the pages that were added, removed or changed since the previous `pinax refresh`, with the lines that differ. Use `--since 2w` or `--since 2026-12-01` to look further back.
- **`what_changed` for agents:** a new tool that gives your agent the same answer, so it can check what changed before an upgrade.
- **Only real changes:** formatting, link addresses and edits repeated across many pages, such as a new footer, are left out.
- **Fixed: adding some large sites never finished.** On a site without a page list and with more than about 1,000 links, `pinax add` could hang forever. `pinax init` and `pinax refresh` could too.
- **Fixed: stopping a refresh could lose pages.** Pressing Ctrl-C while Pinax followed a site's links saved the few pages found so far as if they were the whole site. It now leaves your saved site as it was.
- **Progress while following links:** Pinax now shows how many pages it has found, because this can take several minutes on a large site.
- **No more silent page limit:** when Pinax stops following links at its 2,000-page limit, it now says that some pages may be missing and shows the command that gets more.
- **Fixed: `pinax init` with no matches.** When none of a project's packages are in the catalog, it now says so and what to do next, instead of showing an empty list and an error.

**When you upgrade:** history starts the next time each site is read. Run `pinax refresh <name>` once now, and changes will show from the refresh after that. It adds roughly 15% to the space a site's text index takes, and keeps about 180 days.

## v0.7.0 (22 December 2026)

Docs for the versions your project uses, with one command.

- **`pinax init`:** run it in a project and it reads `package.json`, `go.mod` or `pyproject.toml`, finds the docs for the versions you use, asks before adding them, and connects Claude Code, Cursor and OpenCode in that folder.
- **Never the wrong version:** if the catalog only has docs for another version, `pinax init` says so and leaves them out.
- **Older versions by name:** `pinax add nextjs@14` works for every catalog entry with older docs.
- **Bigger catalog:** it now covers more popular packages, including Vue, Astro, Prisma, NumPy and Gin, and the older versions their sites still publish.
- **Stays in one version:** adding an address such as `https://nuxt.com/docs/3.x` could add pages from other versions, because many sites list only their newest ones. Pinax now adds only pages of that version, or tells you there are none.
- **More pages found:** on sites without a page list, Pinax sometimes stopped after one page. It now follows their links. It also tries a site's page list again when the server is briefly unavailable.
- **Serve several sites:** `pinax serve nextjs-14 react-18` serves just those.

## v0.6.2 (22 December 2026)

Agents read just the part of a page that answers the question.

- **Shorter reads:** search results now end with the exact `get_page` call for the best matching section, so agents read that part instead of the whole page.
- **Repeated headings:** when a page uses the same heading more than once, such as "Request", `get_page` returns every part with that heading instead of only the first.

## v0.6.1 (22 December 2026)

Older sites index themselves, and search results are easier to read.

- **Older sites index themselves:** when an agent searches a site that has no page text yet, Pinax answers from titles and indexes the text in the background. You no longer need to run `pinax refresh` on each one. Sites that use Jina still need it, so Pinax doesn't spend your quota without asking.
- **Recovers from a crash:** if Pinax was killed while indexing, search and `pinax refresh` could fail with "attempt to write a readonly database". Both now carry on from where it stopped.
- **One at a time:** two Pinax processes no longer index the same site at once.
- **More readable sites:** some sites answer "not found" when asked for Markdown. Pinax now asks them for the normal page instead.
- **Missing articles:** a page whose layout was labelled with a word such as "toc" could come out with only its title. Its text is now kept.
- **Links open the web page:** results from sites that list Markdown files now link to the normal page, when the site has one.
- **Cleaner snippets:** quote marks, card labels and link addresses no longer take up space in search results.
- **No more menu text:** menus and other sections repeated across a site are left out of search, and `get_page` skips menus that sit next to the article.
- **More useful sections:** a result now prefers the part that answers the question over a near-empty section or a background one such as "Prerequisites".
- **`pinax config claude`** now says that it only prints the settings, and shows the command that connects Claude Code.

**Upgrading**

- Page text from v0.6.0 is indexed again the first time an agent searches each site. For sites that use Jina, run `pinax refresh <name>` yourself.

## v0.6.0 (22 December 2026)

Search now looks inside pages, not just at their titles.

- **Full-text search:** `pinax add` downloads every page and indexes its text on your machine, so agents can find an error message, an option name or the answer to a question. On 50 test questions, the right page was in the top five 45 times, up from 18.
- **The part that matters:** each result can show the best matching heading, a link to it and a short snippet. `get_page` can return just that section instead of a long page.
- **Better cross-site search:** when you search all your docs at once, the best matches come first, whichever site they're from.
- **Pick up where you left off:** if `pinax add` is interrupted, `pinax refresh <name>` continues with the pages that are left.
- **`--titles-only`** skips downloading page text and searches titles and URLs, as before.
- **Fairer ranking:** common words no longer count for too much in title search.

**Upgrading**

- Run `pinax refresh <name>` for each site you've already added. Until then it's searched by title only, and `pinax list` marks it `titles only`.
- Adding or refreshing a site now reads every page. For sites that use Jina, this uses more of your quota.
- `search_pages` returns 20 results by default instead of 50, because each one is longer. Agents can still ask for more with `limit`.

## v0.5.1 (22 December 2026)

Next.js docs that looked empty now work without an API key.

- **Streamed pages:** Pinax now reads text that Next.js streams into the page. Sites such as `docs.mono.co` index directly, with no Jina key.
- **`pinax refresh` re-checks the renderer:** it stops using Jina once a site's pages can be read directly.
- **`--exclude` and `--max-pages` work everywhere:** `--exclude` previously had no effect, and `--max-pages` only applied to link-by-link crawls. `refresh` and `doctor` now reuse both.
- **Catalog fixes:** `pinax add openai`, `anthropic` and `kubernetes` point to the right docs again.
- **Security:** built with Go 1.26.12 and `golang.org/x/net` 0.64.0, which fix vulnerabilities in code Pinax uses.

**Upgrading**

- If you added a site through Jina, run `pinax refresh <name>` to check whether it still needs it.
- If you added a site with `--exclude` or `--max-pages`, add it again so those options are saved. You may see fewer pages, because both now take effect.
- Building from source now requires Go 1.26. Homebrew and pre-built binaries are unaffected.

## v0.5.0 (1 July 2026)

Docs sites that only load their content in the browser can now be indexed.

- **JavaScript sites:** when a site's pages come back nearly empty, `pinax add` tries again through [Jina Reader](https://jina.ai/reader), which runs the page's JavaScript. Pinax remembers the choice, so `get_page` uses it too.
- **Bring your own key:** this needs a free Jina key in `JINA_API_KEY`. If it's missing, Pinax shows the steps to get one, and agents see how to fix it too.
- **Stay first-party:** `--renderer=off` makes sure page URLs are never sent to Jina. `--render-concurrency` controls how many pages it reads at once.
- **`pinax doctor`** shows which sites use a renderer, and checks them through it.
- **Docs:** setup examples with the key for all six supported clients.

## v0.4.1 (29 June 2026)

Internal cleanup only: removed an unused function that was failing the lint check. Pinax behaves the same as v0.4.0.

## v0.4.0 (29 June 2026)

Pinax finds pages on more kinds of docs sites, and has a website: [pinax.dev](https://pinax.dev).

- **`docs-ai.json` support:** Pinax reads this page list when a site publishes one, and fetches each page's Markdown version when it's listed.
- **Relative links in `llms.txt`:** these were being skipped, so sites like Buffer's developer docs came back almost empty. Buffer now indexes 47 pages.
- **Embedded Markdown:** when a page carries its own Markdown copy inside the HTML, Pinax uses that for cleaner text.
- **`pinax doctor` explains itself:** it lists every way it tried to find pages, what came back, and which one it used.
- **Website:** a searchable catalog, full docs, and setup guides for Claude Desktop, Claude Code, Cursor, Windsurf, Cline and GitHub Copilot.

## v0.3.1 (25 June 2026)

- **No more blank titles:** pages found through a sitemap had no title, which left empty rows in search results. Pinax now makes a title from the page's URL.
- **README:** covers the catalog and searching across all your docs.

## v0.3.0 (16 June 2026)

Add popular docs by name, and search everything at once.

- **Catalog:** `pinax add stripe` works without knowing the URL, along with 14 other names. `pinax catalog list` shows them all, and `pinax catalog refresh` gets the latest list.
- **Search across all docs:** `search_pages` covers every site you've added unless you name one. Each result says which docs it came from.
- **`pinax config claude --project`** writes `.mcp.json` for you, and won't replace an existing file unless you pass `--force`.
- **Typos:** `pinax search` in the terminal now handles them the same way as the search tool agents use.
- **Clearer messages:** `pinax remove` confirms what it removed, and asking for an unknown section lists the ones that exist.

## v0.2.2 (7 June 2026)

- **Help for each command:** `pinax help <command>` now covers `refresh`, `search`, `doctor`, `config`, `list` and `remove`.
- **`pinax doctor --json`** always includes a `reasons` list, even when it's empty, so scripts can rely on it.

## v0.2.1 (7 June 2026)

- **`llms.txt` files with bullet lists:** Pinax skipped every link written as a list item, which is the standard format. Those sites fell back to a slower crawl that found fewer pages. Modal's docs went from 50 pages in 35 seconds to 175 pages in under 3.

## v0.2.0 (7 June 2026)

One server for all your docs, with better search and checks that catch broken sites early.

- **One server:** `pinax serve` with no name now serves every site you've added, so your client needs a single entry. A new `list_docs` tool shows agents what's available. `pinax serve <name>` still works.
- **Ranked search:** results are ordered by relevance (BM25) instead of simple text matching. Try it in the terminal with `pinax search <name> <query>`.
- **Quality check:** `pinax add` samples up to 20 pages and refuses a site whose pages come back nearly empty, showing what it found. `--no-preflight` skips the check.
- **`pinax doctor`:** crawls a site again and tells you if it has changed or stopped working. `--json` gives output for scripts and bug reports.
- **Weekly site checks:** an automated job tests well-known docs sites every week and opens an issue when one breaks.
- **Honest identity:** Pinax now identifies itself by name and version to the sites it reads.

## v0.1.0 (5 June 2026)

The first release: turn a documentation site into a local MCP server.

- **`pinax add <url>`** finds a site's pages through `llms.txt`, then its sitemap, then by following links.
- **Four tools for agents:** `list_sections`, `search_pages`, `get_section_pages` and `get_page`.
- **Live pages:** pages are fetched when an agent asks for them, cleaned up into Markdown, and cached for 24 hours.
- **Works with MCP clients** over stdio or HTTP.
- **Log viewer:** a local web page shows every tool call your agent makes.
- **Install** with Homebrew, `go install`, or a binary for macOS, Linux or Windows.
