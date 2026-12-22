# Security Policy

## Supported versions

Pinax is pre-1.0. Fixes go into the next release, so please use the latest one.

## Reporting a vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Use [GitHub's private vulnerability reporting](https://github.com/desmondsanctity/pinax/security/advisories/new)
for this repository and include:

- A description of the vulnerability
- Steps to reproduce (a minimal proof-of-concept is ideal)
- The version or commit SHA you tested against
- Your assessment of impact and any mitigations you can think of

You should receive an acknowledgement within 72 hours. We aim to ship a fix
within 14 days for high-severity issues. Once a fix is released we will
credit you in the release notes unless you prefer to remain anonymous.

## Scope

In scope:

- The `pinax` binary and everything under `internal/`
- The HTTP transport, log viewer, and tool middleware
- The on-disk format of `~/.pinax/` (manifests, search indexes, page history, page cache, log store)

Out of scope:

- Third-party documentation sites that Pinax crawls
- Misconfigurations of downstream MCP clients
- Vulnerabilities in pinned dependencies that do not affect Pinax's usage of
  them (please still report so we can update)

## Hardening notes for operators

- Pinax makes outbound HTTP requests to whatever URL you ask it to crawl.
  Treat `pinax add` like any other tool that performs URL fetches — do not
  hand it untrusted input on a host with privileged network access.
- The HTTP server (`pinax serve --http`) has no authentication. By default only
  your own computer can reach it, and it refuses requests from websites open in
  your browser. With `--host 0.0.0.0` or another shared address, anyone who can
  reach the port can search your docs, and read or clear the tool-call log. Put a
  reverse proxy with a login in front of it first.
- Up to v0.9.0, the HTTP server listened on every network interface. Upgrade, or
  block the port with a firewall.
- `pinax init` sends the names and versions of Go modules to pkg.go.dev after you
  agree. Modules covered by `GOPRIVATE` or `GONOPROXY` are never sent.
- With `JINA_API_KEY` set, the addresses of pages that need a renderer are sent to
  Jina Reader. Pass `--renderer=off` to `pinax add` to prevent that.
- Page text, its history and tool-call logs are written to `~/.pinax/`. If you run on
  a multi-user host, ensure the directory permissions are appropriate.
