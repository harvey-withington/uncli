# 0044. MCP tools show their results in views

Status: accepted (extends 0020, 0043)
Date: 2026-12-18

## Context

MCP Apps (the `io.modelcontextprotocol/ui` extension, SEP-1865, spec
2026-01-26) lets an MCP server's tool come with a view: a `ui://`
resource of HTML (`text/html;profile=mcp-app`) that shows the tool's
result, such as a card with buttons. The host renders it in a sandboxed
iframe and talks to it by postMessage in JSON-RPC: it hands it the call's
arguments and result, and carries out what it asks (calls to its
server's tools, a link to open, a message for the chat, context for the
model).

Claude Code 2.1.351 supports this when started with
`CLAUDE_CODE_MCP_APPS_HOST=1` (fixtures mcp-apps-view, mcp-apps-off).
With it, the CLI declares the extension to every server. Its
`mcp_status` gives each tool's `_meta.ui` (the view's `resourceUri` and
`visibility`), and it hides tools only views may call from the model.
Two control requests serve the host: `mcp_read_resource` reads a `ui://`
resource and refuses others, and `mcp_call` calls a tool for a view.
With `check_permissions`, `mcp_call` decides the call as it would the
model's (asking as `can_use_tool`) and keeps the result out of the
model's context. The CLI renders nothing itself. Harvey asked for this
on 2026-12-18. It is on by default, and the user can turn it off, so the
old flow stays available if something goes wrong.

## Decision

- **Core.**
  - An adapter that can do this has the `MCPApps` capability.
  - `LaunchSpec.MCPApps` asks it to offer views (Claude Code: the
    variable above).
  - `ToolHint` carries a tool's own name, its view, and whether only
    views or only the model may call it. `ToolFinished.Result` is an MCP
    tool's whole result as MCP's `CallToolResult`, capped at 1 MiB.
  - `CtlReadView` and `CtlCallViewTool` are answered by
    `EvControlAnswer`, matched by request id; Claude Code's adapter tags
    their ids `view.`.
  - The adapter turns the CLI's shapes into MCP's: a structured result's
    text content becomes blocks, and API image blocks become MCP's.
- **Session.**
  - A call of a tool with a view gets a `store.ToolView` on its trace
    item: the server, the `ui://` resource, the arguments and, once done,
    the result. This happens only when the CLI was launched offering
    views, since the CLI reports `_meta.ui` either way.
  - `ReadView` and `CallViewTool` start the CLI if it isn't running and
    wait for the server to connect.
  - A view may call only its own server's tools, by their names there,
    and not those whose visibility leaves out `app`.
  - The CLI may ask about a view's call between turns. That request is
    accepted while such a call waits, and answered like any approval;
    the session goes back to Idle after.
  - `SetViewContext` (MCP Apps' `ui/update-model-context`) keeps the
    view's latest word. It is sent with the next turn as a directive,
    once.
  - The setting is read at each launch. Changing it restarts the CLI
    with resume at the next message, as the cache lifetime does.
- **The setting.** `Preferences.MCPApps` is on to start with. It sits
  under Settings → AI Providers → MCP Apps. Off, the CLI isn't told,
  tool calls carry no view, and the view requests are refused.
- **The card** (`ToolViewCard`, under the answer for each tool call with
  a view, a denied one aside).
  - The view runs in an iframe with `sandbox="allow-scripts"` and no
    `allow-same-origin`, so it has an opaque origin. It can't reach
    UNCLI's page, storage, bridge or token.
  - Its policy is MCP Apps' restrictive default, widened only by the
    domains its server declared. Only well-formed https and wss origins
    count, each for what it was declared for (`lib/mcpapps`
    `viewCSP`).
  - UNCLI's scheme and style tokens, mapped to MCP Apps' standard
    variables, go first in its document. A view that doesn't apply the
    host's styles still matches light or dark.
  - `ViewBridge` speaks the protocol:
    - It answers `ui/initialize` with protocol 2026-01-26, the host's
      capabilities and context.
    - It sends the call's arguments, then its result, only after
      `ui/notifications/initialized`.
    - `tools/call` and `resources/read` go to the view's server.
    - `ui/open-link` opens web links only.
    - `ui/message` sends the text as the user's message, queued while
      the session answers.
    - `ui/update-model-context` is described above.
    - Only the inline display mode is offered.
    - Size changes set the frame's height, up to 640 px.
    - Changes of theme are passed on.
    - The view is asked to tear down as the card goes.
  - A view that can't be read says why, with Try again.
- **Phone.** The phone shows views too, since it's for prompting and
  views are part of answers.
  - Its page runs under a policy with no inline scripts, which any
    frame the page builds (srcdoc, data:, blob:) inherits, so the
    desktop's way can't work there.
  - The remote server serves MCP Apps' sandbox proxy at
    `/l/view-frame`: a page sandboxed by its own header, under the
    policy built from the server's declared domains (the same rules, in
    Go). It says `ui/notifications/sandbox-proxy-ready`, takes the view's
    HTML in `ui/notifications/sandbox-resource-ready`, and writes it in
    its own place.
  - `Backend.viewFrame` gives the page's address on a paired device, and
    nothing on the desktop, whose window has no policy of its own.
  - `ReadView`, `CallViewTool` and `SetViewContext` are on the remote
    allowlist.

## Consequences

- **The variable isn't documented** and could change with a later
  Claude Code. The fixtures and the integration test (`TestToolViews`)
  catch that when a new version is pinned, and the setting turns views
  off meanwhile.
- **Other CLIs** don't offer views yet. Their tools answer as before,
  and Settings says views apply to the first provider's sessions only.
- **The desktop frame and the spec.** The spec asks web hosts for a
  frame with a different origin and `allow-same-origin`. The desktop's
  opaque-origin frame is stricter: views that rely on storage or cookies
  of their own can't use them. The phone's proxy follows the spec's
  proxy messages.
- **A card loads when its page is shown.** It may start a session's CLI
  to read the view, which costs no model usage.
- **Display modes.** Fullscreen and picture-in-picture views, and
  sampling from views (in the spec's draft), aren't offered.
