# 0060. Quick tasks on every CLI

Status: accepted (widens 0013)
Date: 2026-12-26

## Context

Settings offered every provider for quick tasks (page summaries, judging a
command, Explain), but only the first could run them: it has a command for a
single answer (`core.TextTasker`), and the others were refused with an error.
Explain always ran on the first provider's CLI, whichever ran the session.

## Decision

- A CLI with no `TextTasker` runs a quick task as a conversation of one turn
  through its ordinary adapter (`internal/texttask`), then stops. It runs in
  the quick tasks' empty folder, isolated, without the user's MCP servers
  where the CLI can leave them out. Every tool call it asks about is refused.
- A schema goes in the instructions, and the answer is the last JSON object
  in the reply that has what the schema requires.
- A CLI whose approvals go through a hook can't run them: the hook answers to
  a session, and some CLIs run a call when their hook fails. No plugin in the
  hub works that way.
- The model may be left to the CLI's own default. A model the CLI doesn't
  switch to fails the task rather than answering on another.
- Explain runs on the session's own CLI.

## Consequences

- Every provider in the hub can take them, with no change to its manifest.
- It's slower than a command made for it, since the CLI starts a whole
  conversation, and the CLI may keep that conversation in its own state.
