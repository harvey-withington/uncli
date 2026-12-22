# 0045. Every CLI gets a session's MCP servers

Status: accepted (extends 0012, 0013, 0014, 0027)
Date: 2026-12-18

## Context

A session can be given MCP servers: a profile's (`mcp_config`) and an
embedding host's own (`MCPServers`, decision 0027: BRUV's board tools).
UNCLI hands them to the adapter as `LaunchSpec.MCPConfig`, in Claude
Code's `--mcp-config` form. Only Claude Code's adapter read them. The
Antigravity CLI and the ACP agents got none, so BRUV's board tools never
reached a chat on Antigravity.

The Antigravity CLI (1.5.23) reads its MCP servers only from
`<state>/config/mcp_config.json` (`--gemini_dir`). `--settings` refuses
them, a workspace's `mcp.json` is read only for plugins, and the CLI
expands no variables in the file. That file belongs to the whole state
folder, which all of UNCLI's Antigravity sessions share. The CLI also
picks up changes to the file while it runs. Two sessions with different
servers, or different tokens, can't share it.

## Decision

- **Core.** `LaunchSpec.Session` is UNCLI's own session id, new or
  resumed, for what a CLI keeps per session on disk. The capability
  `HostTools` says a session's CLI gets the servers UNCLI gives it.
  Claude Code's and Antigravity's adapters have it, and the client shows
  it on each provider's capabilities, so a host can say when a provider
  can't use its tools.
- **One reader.** `internal/adapter/mcpconfig` reads the configs, inline
  or from a file (relative to the session's folder), into one set by
  name. A later server of the same name wins, as with later
  `--mcp-config` values.
- **Antigravity.** A session whose servers differ from the shared ones
  runs with a state folder of its own, `sessions/<id>`. These are
  sessions that are given servers, and isolated sessions that leave the
  user's own out. Its config is its own: its servers in the CLI's form
  (`command`/`args`/`env`, or `serverUrl` with `headers`) beside the
  user's own unless it's isolated (as Claude Code's are), and UNCLI's
  hooks. The file may hold a host's token, so only the user can read
  it. It is written again at each start, so a token stays current. Its
  `antigravity-cli` folder is a link to the shared one (a junction on
  Windows, which needs no administrator), so its conversations are the
  shared ones and it resumes like any session. The shared config's
  other folders are linked and its files copied. Other sessions keep
  the shared folder.
- **Approvals.** The CLI calls every MCP tool through `call_mcp_tool`,
  which goes through UNCLI's hook like any tool. A refusal blocks it
  (fixture mcp-tool-hook). Its approval is named
  `mcp__<server>__<tool>`, with the tool's own arguments, as other CLIs'
  are (`core.MCPNamed`), so the safe list, a host's `HostToolPolicy` and
  the card all see the same tool and arguments for every CLI. A manifest
  says where a wrapped call keeps the arguments (`tools.mcp.args`).
- **ACP.** `session/new` and `session/load` carry the servers in ACP's
  form. Servers over stdio go to every agent. Servers over HTTP or SSE
  go only to an agent whose `initialize` says it takes them
  (`mcpCapabilities`). Any server left out is named in a message, not
  dropped silently. An ACP plugin has `HostTools`. Every agent in the
  plugin hub said in its `initialize` that it takes HTTP servers
  (2026-12-18), except Cline 3.0.76, which declares no transports, so its
  manifest says `hostTools: false`. A manifest's own word wins.

## Consequences

- BRUV's tools work on Antigravity. Each session sees only its own
  servers, with its own token, and the host's policy decides as it
  does for Claude Code.
- Session folders under the Antigravity state folder stay after their
  session is deleted. They are small: a config and links.
- The CLI caches each server's tool schemas in the shared folder by
  server name. Sessions whose servers share a name share that cache.
- A manifest can't yet give its CLI a session's servers outside ACP. Every
  plugin in the hub is ACP, so none needs it yet. The manifest check
  (decision 0013) leaves `HostTools` and the session folders out of the
  comparison.
