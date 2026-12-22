# 0048. UNCLI signs in to MCP servers for a CLI that can't

Status: accepted
Date: 2026-12-22

## Context

An MCP server can ask its clients to sign in with OAuth (the MCP authorization spec). Claude Code does it while it runs headless and reports each server's status, so UNCLI shows the servers and their Sign in buttons (decision 0020).

The Antigravity CLI (1.5.23) does the sign-in only in its own window. Asked to sign in, it registers itself with Google's page as the redirect (`https://antigravity.google/oauth-callback`), which shows a code to paste back into that window. UNCLI runs it headless, so there is nowhere to paste it: the CLI leaves the server out, logs nothing, and reports none of its servers' status. A server that signs its clients in, such as BRUV's board tools (BRUV decision 0013), was unreachable from an Antigravity session.

## Decision

- A CLI that can't do this says so: `MCPOwnAuth` (with `MCPSignIn`). The Antigravity CLI does; Claude Code doesn't.
- For such a CLI, UNCLI does what the CLI would:
  - It lists the servers the session's CLI is given (`core.MCPLister`): the user's own, the host's and a profile's, less those left out. Each comes with whether its config turns it off, and how many tools the CLI last found on it (the Antigravity CLI keeps a file for each).
  - It asks each server reached over the web how it is: an MCP `initialize`, with UNCLI's token for it if it has one. A 401 asking for a bearer token is "needs signing in". A command server is taken as connected.
  - The result is shown as a CLI's report is, in the same MCP list, with the same Sign in, Sign out, Reconnect and Turn off. It is there as soon as the session is shown (asked again at most every 30 seconds) and as its CLI starts: the CLI isn't needed to list them.
- Sign in is UNCLI's own OAuth client (`internal/mcpauth`). It follows the spec:
  - It reads the protected-resource metadata the 401 names (RFC 9728), then the authorization server's (RFC 8414, then OpenID's).
  - It registers as "UNCLI" (RFC 7591), with a loopback redirect of its own (`oauthcatch`).
  - It sends the browser there with PKCE (S256), the server's address as the `resource` (RFC 8707), and the scope the 401 asks for.
  - The code comes back to UNCLI, or is pasted, and is exchanged for tokens.
- The tokens are UNCLI's, kept in its settings by the server's address (`mcp.auth`), and shared by every session. They are renewed about ten minutes before they run out. One that won't renew is dropped, and its server asks to be signed in to again. Sign out forgets it.
- The CLI gets the access token at launch (`LaunchSpec.MCPTokens`), as an `Authorization` header in the session's own config folder, so the user's `mcp_config.json` never holds it. A server with an `Authorization` header of its own keeps it.
- A server the user turns off is left out of the launch (`HideMCP`).
- A new or renewed token, a sign-out or a server turned off changes what the CLI is launched with. So, as with a change in what a session shares, the next message starts the CLI again on its conversation.

## Consequences

- An Antigravity session can use a server that signs its clients in, with nothing secret in the user's config, as a Claude Code session can.
- The sign-in is UNCLI's, not the CLI's: the Antigravity CLI's own window doesn't see it, and the server lists UNCLI as the client.
- A sign-in reaches a running CLI with its next message, not at once: the CLI only reads its servers' headers as it starts.
- Status is UNCLI's view, not the CLI's: a server UNCLI can reach is shown connected even if the CLI hasn't connected yet. Its tool count is the CLI's last ("connected" alone until the CLI has listed them).
- Any CLI with the same gap can take part by setting `MCPOwnAuth`, implementing `MCPLister` and putting `MCPTokens` where its servers' headers go. ACP agents are the next candidates.
