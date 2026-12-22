# 0047. A host's MCP servers replace the user's copies, and stay the host's

Status: accepted (extends 0020, 0027, 0045)
Date: 2026-12-18

## Context

An embedding host gives its sessions its own MCP server (`MCPServers`,
decision 0027). BRUV gives each chat its board tools, scoped to the
chat's card, with every call going to its approval policy
(`HostToolPolicy`), which is how its Suggest mode holds changes for an
approval card.

The user's own MCP servers load too: in sessions that read their
settings, in isolated ones that share them (the default chat profile
does), and always in an ACP agent. A user who has also added BRUV to their
CLI (`bruv-home`, over Tailscale) gets every board tool twice. The copy
under the user's name skips BRUV's policy, and so Suggest mode, and runs
as the device the CLI paired as, not as the chat.

The host's own server also appeared in the session's MCP list like any
other, with Reconnect, Sign out and Turn off. Turn off is saved for every
chat (decision 0020), so one click took BRUV's tools out of all of them.

## Decision

- **The host decides which of the user's servers its own replace.** Each
  adapter that can read its CLI's config (`core.MCPSharer`) reports the
  user's servers a session would be given: Claude Code's user scope (and,
  for a session that reads the user's settings, the project's and
  `.mcp.json`), and the Antigravity CLI's `mcp_config.json`. For each one,
  the host's `MCPServer.Replaces` is asked with its name, transport, and
  URL or command and arguments. The host decides by the URL, since the
  name is the user's choice. A server at the host server's own URL is
  replaced without asking.
- **A replaced server isn't given to the session.** Claude Code: left out
  of the shared config UNCLI builds, and its tools refused as a whole
  with `--disallowedTools mcp__<server>` in case the CLI loads it from the
  user's settings. Its tools then aren't offered to the model (2.1.352,
  checked by hand). The Antigravity CLI: left out of the session's own
  config (decision 0045). The session also refuses any call to its tools,
  as a backstop. This is for that session only: the user's setup and
  saved choices are untouched.
- **The user sees why.** The MCP list shows a replaced server greyed out,
  with the host's `ReplacedReason` (else UNCLI's words), and no actions.
- **The host's servers are the host's.** They're marked `host` in
  `EvMCPServers` and the view. The list says "from this chat's app" and
  offers no Turn off, Sign in or Sign out. It offers Reconnect only when
  the host allows it (`MCPServer.Reconnect`), and UNCLI's backend refuses
  the other actions too. A saved Turn off for a server of that name is
  ignored and not sent to the CLI.

## Alternatives

- **Matching the user's server by name:** the name is the user's choice.
- **Matching by address only, inside UNCLI:** this misses the same server
  reached another way (over a VPN, by another of its addresses), which
  only the host can recognise.
- **Turning the copy off with `mcp_toggle`:** that toggle is the user's
  own choice, saved for every chat.
- **ACP agents:** their own servers can't be read or removed over ACP, so
  a host can't replace them.
