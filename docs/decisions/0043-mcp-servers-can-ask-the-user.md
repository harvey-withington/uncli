# 0043. MCP servers can ask the user

Status: accepted (extends 0012, 0020)
Date: 2026-12-17

## Context

MCP elicitation lets a server ask the user something while one of its
tools runs. It can ask with a form to fill in, or with a link to open,
for a sign-in or a payment, say. The CLI is the MCP client, so it hands
the request to its host and waits for the answer. Claude Code does this
on its stream: it declares elicitation (forms and links) to every server,
then sends a `control_request` of subtype `elicitation` (fixtures
mcp-elicit-form, mcp-elicit-url, mcp-elicit-decline, CLI 2.1.351).

UNCLI didn't answer these. The tool waited for good, the turn with it,
and the session looked busy forever, with a tool shown as running.
Harvey asked for the whole of MCP to be supported (2026-12-17).
Elicitation is the only part of it the CLI passes to its host: the CLI
handles tools, resources, prompts and sign-ins itself.

## Decision

- **Core.** An adapter whose CLI passes requests on has the
  `Elicitation` capability. It reports each request as
  `EvElicitationAsked` (the server, its message, form or link, and the
  form's schema and order or the link) and answers with
  `CtlElicitation`: accept (with the form's values), decline or cancel.
  It reports a link's server saying the user finished there as
  `EvElicitationDone`, and a request the CLI no longer waits on as
  `EvRequestWithdrawn`: Claude Code sends `control_cancel_request` when
  the server withdraws it or when the call it was for ends (fixtures
  mcp-elicit-complete, mcp-elicit-decided, mcp-elicit-ends). Claude
  Code's adapter does all of it.
- **Forms.** `internal/elicit` reads the restricted JSON schema MCP
  allows: an object of flat fields of text (with the email, URI, date
  and date-time formats), numbers, whole numbers, yes/no, and choices
  (one, or any), titled or not. It also checks the answer, sending each
  value as its kind, within its bounds. A form with anything else, such
  as a nested object, isn't shown: its card says why, and it can only be
  declined. The card keeps Send off until the form would pass, but the
  check in Go is the one that counts.
- **Links.** The card shows the server, its message, the link's site
  plainly and the whole address under it, with nothing to expand. Open
  link opens it and answers accept, which in MCP means the user agreed to
  go there; it isn't called Approve, since what the link is for is
  decided on the site. The card then waits, asking nothing, with Open
  link again, until the server says the user finished there or the call
  ends. A link that isn't http or https is shown as one that can only be
  declined.
- **Answers.** Send or Open link is accept, Decline is decline, and the
  card's × (Dismiss) is cancel. A request is always answered, since an
  unanswered one holds its call for good, except one the CLI withdraws,
  whose card just goes.
- **Like an approval.** A request waits on a card above the page
  controls, after the tool-use cards, and the session is in Needs
  approval while it does. It counts in the attention dot, and an
  embedding host hears `uncli-needs-approval`. It's answerable from a
  paired phone (`AnswerElicitation` is on the remote allowlist): the
  phone is for prompting, and a tool waiting for an answer is part of
  that. It's asked at every prompt level, Never included: it isn't a
  tool use for the rules to settle. Stopping or restarting the turn
  cancels what's waiting, and so does Unattended mode, as a request
  comes or when it's turned on: nobody is there to answer, and decline
  would say the user chose to. A request still waiting as the turn ends (a
  background task's tool) stays, on the CLI's own page, as a background
  approval does.

## Consequences

- An MCP server that asks no longer hangs a session.
- The record of a turn doesn't say what was asked or answered: the
  server's tool result, which the model sees, usually does.
- A withdrawn approval loses its card the same way.
- Which call asked isn't in the request: UNCLI takes the call of that
  server's tools running on the page, to know when an opened link's call
  has ended. Failing that, the link waits until the turn ends.
- Antigravity and the ACP plugins don't pass elicitation on, so their
  sessions don't have the capability.
