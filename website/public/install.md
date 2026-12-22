# Install Pinax

These steps are for a coding agent. Pinax turns documentation sites into a local
MCP server, so you can search the docs a project uses and read only the part you
need. It is an open source command-line tool: https://github.com/desmondsanctity/pinax

Work through the steps in order. If one fails, show the user the error instead of
working around it. Don't use `sudo`.

## 1. Install the command

Check whether it is already there:

```sh
pinax --version
```

If it prints 0.9.1 or newer, go to step 2. If it prints an older version that came
from Homebrew, run `brew update && brew upgrade pinax`.

With Homebrew, on macOS or Linux:

```sh
brew install desmondsanctity/tap/pinax
```

Without Homebrew, or if Homebrew fails, this downloads the latest release, checks
it, and puts it in `~/.local/bin`:

```sh
(
  set -e
  cd "$(mktemp -d)"
  repo=https://github.com/desmondsanctity/pinax/releases
  latest=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$repo/latest")
  version=${latest##*/v}
  arch=$(uname -m)
  if [ "$arch" = aarch64 ]; then arch=arm64; fi
  file="pinax_${version}_$(uname -s)_${arch}.tar.gz"
  curl -fsSLO "$repo/download/v$version/$file"
  curl -fsSLO "$repo/download/v$version/checksums.txt"
  grep " $file\$" checksums.txt > expected.txt
  if command -v shasum > /dev/null; then shasum -a 256 -c expected.txt; else sha256sum -c expected.txt; fi
  tar -xzf "$file" pinax
  mkdir -p ~/.local/bin
  mv pinax ~/.local/bin/pinax
  ~/.local/bin/pinax --version
)
```

If `pinax` isn't found afterwards, `~/.local/bin` isn't on the PATH. Use
`~/.local/bin/pinax` in the steps below, and tell the user.

On Windows, download the file ending in `Windows_x86_64.zip` from
https://github.com/desmondsanctity/pinax/releases/latest, check it against
`checksums.txt`, and put `pinax.exe` in a folder on the user's PATH.

## 2. Add the docs and connect

Run this in the project's folder, where its `package.json`, `go.mod` or
`pyproject.toml` is. It adds nothing yet. It lists the docs that match the versions
the project uses:

```sh
pinax init --dry-run
```

`pinax init` always connects Claude Code. It connects these two only if the project
already has their config, so if you are one of them, create it first when it's missing:

- OpenCode: a file named `opencode.json` containing `{}`
- Cursor: a folder named `.cursor`

Then add the docs and connect:

```sh
pinax init --yes
```

This can take a few minutes, so allow up to 10. Once it prints "Ready to use", the
docs are added and it is safe to stop.

If there is no such file, or it finds no matching docs, ask the user which docs they
want. Add each by catalog name or address, for example `pinax add stripe` or
`pinax add https://docs.convex.dev`. Then connect yourself with your guide in step 3.

## 3. Connect any other agent

Skip this if step 2 connected you. Otherwise follow the guide for the agent you are:

- Claude Code: https://pinax.dev/docs/clients/claude-code
- Claude Desktop: https://pinax.dev/docs/clients/claude-desktop
- Cursor: https://pinax.dev/docs/clients/cursor
- OpenCode: https://pinax.dev/docs/clients/opencode
- Windsurf: https://pinax.dev/docs/clients/windsurf
- Cline: https://pinax.dev/docs/clients/cline
- GitHub Copilot: https://pinax.dev/docs/clients/copilot

For another MCP client, the command is `pinax` with the argument `serve`, over stdio.

## 4. Tell the user

Check that the docs are there:

```sh
pinax list
```

Then tell the user, briefly:

- which docs were added, and anything that was skipped or left out
- which files you created or changed
- to restart you, or start a new session, so the Pinax tools load. Claude Code asks
  them to approve the server the first time.
- a question to try that fits their project, such as "Use pinax to find how to
  verify a Stripe webhook signature."
