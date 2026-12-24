# 0050. The Antigravity CLI runs over ACP

Status: accepted
Date: 2026-12-22

Supersedes the hook route of decision 0012 for the built-in Antigravity provider. The hook protocol stays for provider plugins that use it.

## Context

UNCLI ran the Antigravity CLI headless (`--output-format stream-json`) with `--dangerously-skip-permissions` and a `PreToolUse` hook that asked UNCLI about every tool call (decision 0012). That was allowed only because 1.5.23 blocks a call when the hook fails. From 1.5.30 (1.6.0 and 1.6.1 included) a hook that crashes, times out or answers nonsense lets the call through. So the pin stayed on 1.5.23 while the CLI moved on.

1.6.1 also speaks the Agent Client Protocol (`agy acp`), as Grok does (decision 0014). Checked on 2026-12-22:

- A call the CLI's ask rules cover waits on `session/request_permission`. A rejection, no answer at all (200 s), and a dropped connection (the CLI exits) all leave it not run. So it fails closed without a hook.
- By default the CLI doesn't ask about reads and writes inside the workspace. Ask rules (`{"permissions":{"ask":["read_file(*)","write_file(*)","command(*)","mcp(*)","url(*)"]}}`) make it ask. They are only read from `<gemini_dir>/antigravity-cli/settings.json`: `--settings` is ignored in ACP mode, and a bare `"*"` doesn't cover in-workspace writes.
- The session's instructions go in session/new's `_meta.antigravity.systemPrompt.append` (initialize advertises it). This replaces the hook's `PreInvocation` instructions.
- `--mode` and `--model` don't set the session's mode or model in ACP mode: session/new reports `default` and the account's default model. `session/set_mode` and `session/set_model` do.
- A sub-agent (`invoke_subagent`) is a tool call of its own, and its tools ask as the session's own calls, with nothing linking them to it.
- MCP servers in `<gemini_dir>/config/mcp_config.json` are loaded with `mcpServers: []`, so a session's state folder (decision 0045) still carries them. An MCP call arrives as `call_mcp_tool` with `ServerName`, `ToolName` and `Arguments`, and `kind: "execute"`.
- On Windows a finished call's file is given as a file URL's path (`/C:/dir/file`), though the call itself was asked about as `C:\dir\file`.
- It takes embedded files in a prompt (`embeddedContext`): images, a PDF, text, and every audio and video format UNCLI attaches (decision 0046) were read or heard by a Gemini model (checked 2026-12-24).

## Decision

The built-in Antigravity provider runs `agy --gemini_dir=<state> [--model m] [--effort e] acp` and speaks ACP through UNCLI's ACP driver (`internal/adapter/manifest`), with an embedded manifest (`internal/adapter/antigravity/acp.yaml`) for its tool names and usage. The adapter writes the ask rules into the shared `antigravity-cli/settings.json`, keeping the rest of the file, and removes the `config/hooks.json` an older UNCLI wrote. The hook adapter's parser, hook answers and instructions hook are gone. The pin moves to 1.6.1.

The ACP driver sets the agent's `plan` mode with `session/set_mode` for a session in plan mode, when the agent offers one. It never sets a mode that runs edits or commands without asking (`accept-edits`, `auto`), which would leave UNCLI's approvals out. It names an approval card's tool as its action does, so an MCP call is `mcp__<server>__<tool>` there too: the user's safe list and a host's tool policy see the same name for it as with Claude Code. It writes a `/C:/dir/file` path as `C:\dir\file`, so a file has one name on its card, on the page and in what changed.

Fixtures for 1.6.1 are recorded over ACP by `uncli-record -cli antigravity`, from the fixtures it defines (not replayed from 1.5.23's, whose protocol differs). The 1.5.23 hook fixtures stay as the plugin hook protocol's.

## Consequences

- The Antigravity CLI can follow its latest release again, as long as ACP keeps failing closed: the integration tests (`TestAntigravityFailsClosed`) check that a call waiting on its card doesn't run, nor after UNCLI quits with it unanswered.
- Tools the ask rules don't cover (`list_dir`, `grep_search`, `search_web`) run without a card. They only read, which "Prompt when unsafe" would run anyway, but "Always prompt me" can't stop them.
- The CLI's own permission modes (`default`, `accept-edits`, `auto`, `plan`) aren't used beyond plan: UNCLI answers each request itself.
