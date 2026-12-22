# 0049. A CLI binary is checked before it runs

Status: accepted
Date: 2026-12-22

## Context

UNCLI runs only its own pinned, checksum-verified copy of each CLI (the brief; decision 0012 for the Antigravity CLI, whose pin is chosen because it blocks a tool call when UNCLI's hook fails). The checksum was checked once, when the binary was downloaded. After that, a binary that was in the cache counted as installed.

On 2026-12-22 the cached Antigravity CLI 1.5.23 turned out to be 1.6.1. The CLI had updated itself in place, leaving the original beside it as `agy.exe.<time>.old`. UNCLI's own launches all set `AGY_CLI_DISABLE_AUTO_UPDATE`, and 1.5.23 respects it, so the update came from a run without it: most likely the CLI started by hand from UNCLI's cache. From then on UNCLI ran 1.6.1, which lets a tool call through when the hook fails, under the name 1.5.23.

## Decision

Each installer (Claude Code, the Antigravity CLI, plugins' CLIs) seals a binary when it installs it: its size, modification time and SHA-512 go in `<binary>.sealed` beside it (`internal/adapter/binseal`). Before a version counts as installed, and so before it runs, the seal is checked: a stat while the file is as sealed, its SHA-512 again when its size or time moved. A binary that no longer matches its seal isn't that version any more. It counts as not installed, and installing it fetches and checks it again, replacing the changed file.

A binary installed before seals existed has none. It is checked against the checksum UNCLI keeps for its version where there is one (the Antigravity CLI's pinned table), and sealed if it matches. Otherwise (Claude Code, whose checksums come from its release manifest online, and plugins' CLIs) it is sealed as it is, once.

## Consequences

- A CLI that updates itself, by whatever route, is caught before its next run instead of running as the pinned version.
- Hashing costs a moment (about a second for the Antigravity CLI's 325 MB) only when a binary's size or time changed, or once for a binary with no seal yet. Otherwise the check is a stat.
- Trusting an unsealed Claude Code or plugin binary once means one changed before this release isn't caught. The CLIs' own update switches (`DISABLE_AUTOUPDATER` for Claude Code) were set on every run before, and nothing had been seen to change them.
- A binary the user chose themselves (a custom path) is theirs, and isn't sealed or checked.
