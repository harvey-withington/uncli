# 0062. A host limits a CLI's own tools, and runs tasks without a page

Status: accepted (extends 0027, 0045, 0050, 0061)
Date: 2026-12-28

## Context

A host decides on its own servers' tools (`HostToolPolicy`), but had no say
over the CLI's: an agent its user meant to keep off the web still had web
search, which the chat type allows outright. And work with nobody watching
meant driving the page's API from Go: make a session, set it unattended,
send, poll its pages every few seconds, delete it.

## Decision

- **Limits are kinds of tool**, not names: web, shell, write, reading
  outside the session's folder, and agents. A host names what it means once,
  for every CLI. They only take away. `limitVerdict` runs before the prompt
  level, the safe list and the session type's allowlist, and nothing later
  can undo it.
- **They're kept in two places.** The CLI starts without the tools where it
  can (Claude Code's `--tools` and `--disallowedTools`), and UNCLI refuses
  each use it's asked about. A tool UNCLI can't place is refused too.
- **An adapter claims a limit only once the real CLI has been seen to keep
  it** (`core.ToolLimiter`, a manifest's `tools.limits`), by
  `TestToolLimitsOnRealCLIs`. That test found that the Antigravity CLI
  (1.6.4) starts a web search or a sub-agent without asking, and it has no
  permission for either. A `PreToolUse` hook in the session's own state
  folder refuses those. The CLI lets a call through when a hook fails, so
  the hook is only the shell's `echo` of a fixed answer.
- **A limit that can't be kept stops the session or task from starting**,
  and says so. A host that would rather have a best effort asks for one.
  The other way round, a host would believe in a limit that isn't there.
- **The shell can do what the other tools do.** The limits don't pretend
  otherwise: the documentation says to limit it too.
- **A task is a session that's never saved.** It runs through the same
  code, so approvals, the host's servers and policy, and limits are the same
  ones, on every CLI. It's in no list, and its folder and the CLI's record
  of it go when it ends.
- **UNCLI keeps the limits it can itself**: time, and the number of tool
  calls. Cost is the CLI's to keep, and only Claude Code can. There's none
  on tokens, since no CLI says how many it used until its turn ends. A
  number of turns isn't offered: what counts as one differs by CLI.
- **JSON answers are checked by UNCLI**, not left to a CLI's own schema
  option, so they mean the same everywhere.
- **A session keeps the host's word on what it's for** (`meta`) in its
  record, so a host needs no table of its own to find one thing's chats.
- **A deletion is an event** (`session:deleted`), so every page showing the
  session hears, whoever deleted it.

## Consequences

- None of the plugin hub's agents has been checked, so none claims a limit:
  a host that limits their tools must accept a best effort until each has
  been seen to keep them.
- A user's own MCP server can offer what a limit takes away. Limits don't
  reach MCP tools: whether a session has those servers is decided by what
  it shares.
- A session with a limit on the web or on agents runs the Antigravity CLI
  with a state folder of its own, as one with a host's servers does.
