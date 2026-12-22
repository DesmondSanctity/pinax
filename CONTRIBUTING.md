# Contributing to Pinax

Thanks for your interest in contributing. This document covers what you need
to know to get a patch merged.

## Code of Conduct

This project adheres to the [Contributor Covenant](CODE_OF_CONDUCT.md). By
participating you are expected to uphold it. Report unacceptable behaviour by
opening a private discussion on the repository or messaging a maintainer
directly.

## Ground rules

- **Open an issue first** for anything beyond a small fix. A 5-line discussion
  on the issue tracker saves a 500-line PR going in the wrong direction.
- **One logical change per PR.** Refactors, formatting sweeps, and feature
  work go in separate PRs.
- **No new dependencies without justification.** Pinax is deliberately small;
  every dependency is a long-term maintenance commitment.
- **Keep the scope tight.** Pinax is intentionally a small local CLI. For
  anything beyond a bug fix or a focused improvement, open an issue first so
  we can confirm it fits before you spend time on a PR.

## Development setup

Requires Go 1.26 or newer. macOS, Linux, and WSL are supported.

```sh
git clone https://github.com/desmondsanctity/pinax.git
cd pinax
make build
make test
```

### Useful commands

| Command          | What it does                              |
| ---------------- | ----------------------------------------- |
| `make build`     | Build the `pinax` binary to `./bin/pinax` |
| `make test`      | Unit tests with `-race`, 120 s timeout    |
| `make lint`      | `golangci-lint run`                       |
| `make vulncheck` | `govulncheck`                             |
| `make vet`       | `go vet ./...`                            |
| `make fmt`       | `gofmt -s -w .`                           |
| `make tidy`      | `go mod tidy`                             |

### Running it end-to-end locally

```sh
./bin/pinax add https://docs.convex.dev --name convex
./bin/pinax serve convex --http --port 8423
# Open http://localhost:8423/ for the log viewer
```

## Coding conventions

- **Format with `gofmt -s`.** CI rejects unformatted code.
- **Errors are values.** Wrap with `fmt.Errorf("operation: %w", err)`; do not
  swallow.
- **Comments go above declarations only**: functions, types, constants and
  variables. Don't put them inside functions, between struct fields or at the end
  of a line. Prefer clear names, and explain why rather than what.
- **No `panic` in library code.** `cmd/pinax` may exit; `internal/*` returns
  errors.
- **Validate at boundaries only.** Don't re-validate args between internal
  functions; trust the type system.
- **Public surface stays small.** If a symbol doesn't need to be exported,
  don't export it.
- **No global state.** Pass dependencies through constructors (`tools.New`,
  `cache.Open`, `manifest.Store`, etc.).
- **Tests live next to the code** in `_test.go` files, in the `_test` package
  where practical, to enforce the public-API contract.

## Tests

Every behaviour change ships with a test. We use the standard library
`testing` package; no external test framework.

- **Unit tests** (`make test`) must pass with `-race` and complete in
  under 120 s. Use `httptest.NewServer` for HTTP behaviour; do not hit the
  network.
- **Real sites** are checked by the weekly canary, in
  `.github/workflows/canary.yml`. To add one, edit `.github/canary-sites.yml`.
  Run it on a branch with `gh workflow run canary --ref <branch>`.
- **Changes to search** need the scores from [eval/README.md](eval/README.md)
  before and after.
- **Bug fixes ship with a regression test** that fails before the fix and
  passes after. Reference the issue in the test name when relevant.

Run a single package:

```sh
go test ./internal/mcp/tools -run TestSearchPages -count=1 -v
```

## Commit messages

We use [Conventional Commits](https://www.conventionalcommits.org/):

```
feat(crawler): filter sitemap URLs by base path
fix(tools): tokenize natural-language queries
docs: explain how sections are chosen
test(cache): cover sub-second TTLs
chore: bump golang.org/x/net to v0.64.0
```

Scopes match the top-level `internal/*` package or `cmd/pinax`.

Sign off every commit with `git commit -s`. It adds a `Signed-off-by` line, which
says you have the right to submit the code
([Developer Certificate of Origin](https://developercertificate.org/)). The DCO
check fails without it.

## Pull request checklist

Before opening a PR, make sure:

- [ ] `make fmt vet test lint` passes locally
- [ ] Every commit is signed off (`git commit -s`)
- [ ] New behaviour has a test; bug fixes have a regression test
- [ ] No new dependencies, or justification in the PR description
- [ ] No changes to `go.mod` other than what your code requires
- [ ] `README.md`, the matching page in `website/src/content/docs/`, and
      `CHANGELOG.md` (under `## Unreleased`) updated if users will notice
- [ ] Commit messages follow Conventional Commits
- [ ] PR description explains the _why_, not just the _what_

## Releasing

For maintainers:

1. In `CHANGELOG.md`, rename `## Unreleased` to `## vX.Y.Z (D Month YYYY)`. The
   release fails if the tag has no section.
2. Merge it once every check passes. This also publishes the website.
3. Tag the merge commit on `main`, for example
   `git tag -a v1.2.3 -m "v1.2.3: ..."`, and push the tag.

GitHub Actions then builds the binaries, publishes the release with that section as
its notes, and updates the Homebrew formula.

## Reporting bugs

Open an issue with:

1. Pinax version (`pinax --version`)
2. Your OS and version
3. The exact command and the docs URL involved
4. Expected vs actual behaviour
5. Relevant lines from `~/.pinax/calls.db` (visible in the log UI) or the
   server's stderr

## Security

Do not report vulnerabilities via public issues. Use
[GitHub Security Advisories](https://github.com/desmondsanctity/pinax/security/advisories/new).
See [SECURITY.md](SECURITY.md) for the full policy.

## License

By contributing, you agree that your contributions will be licensed under the
[MIT License](LICENSE).
