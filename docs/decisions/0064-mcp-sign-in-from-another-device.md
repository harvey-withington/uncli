# 0064. An MCP sign-in started on another device comes back to UNCLI there

Status: accepted
Date: 2027-01-02

Extends "Where the browser comes back to" in decision 0020, and decision
0048's sign-in, for a browser that isn't on UNCLI's machine.

## Context

Both decisions send the browser back to a loopback address: the CLI's own
listener or UNCLI's (`internal/oauthcatch`). With UNCLI open on a tablet,
that is the tablet's own loopback, where nothing listens. The page failed
to load, the code never arrived, and nothing said that pasting the address
would finish the sign-in.

Tried on Claude Code 2.1.358 against the fake OAuth server:

- It takes an https redirect on any host, and registers again when the
  redirect differs from the one it registered before.
- When the server refuses to register that redirect, it falls back to its
  own listener by itself (`redirectScheme` is then `localhost`).
- An address that carries an error and no code is taken for another
  sign-in's, and it goes on waiting.

## Decision

- **The request says where the browser is.** A sign-in asked for over
  Remote access at a name that isn't loopback is from another device
  (`session.MCPFrom`, made in `internal/remote`). That covers a browser, the
  Android app and another PC's UNCLI, none of which change. One from
  UNCLI's own window, or a browser on loopback, is local and works as it
  did, as do WSL and containers.
- **The browser comes back to `https://<the name it used>/mcp/callback`** on
  UNCLI's own listener, for a CLI that signs in itself and for one UNCLI
  signs in for alike. Only names UNCLI answers to get that far, so a request
  can't choose another.
- **The OAuth `state` finds the sign-in.** The page needs no token, as a
  browser sent there has none. The state works once, and stops on Cancel or
  after the ten minutes a sign-in waits. A HEAD is refused, so it can't use
  the code up. The path is the same for every sign-in, because a server takes
  only redirects that were registered.
- **The page says how it went.** It waits up to 15 seconds for the server to
  connect, then says signed in, still connecting, or what went wrong. A
  refusal is reported by UNCLI and not handed to the CLI, given the above.
- **When that redirect can't be used or registered**, the sign-in goes on
  with a loopback one, and the server's view has `pasteBack`: the plug menu
  says the page will probably fail to load, and has the box to paste its
  address ready.
- **Not logged.** The address is in no event. The page isn't cached and
  sends no referrer.

## Consequences

- The server must accept an https redirect. BRUV accepts https, loopback or
  an app's own scheme. The device must reach UNCLI over https, which Remote
  access always uses on the tailnet.
- A server that registers the redirect but refuses it on its approval page
  shows its own error there. UNCLI can't see that, so nothing says to paste.
- An app that embeds UNCLI gets the paste instructions, not the return: its
  server mounts UNCLI at a path and behind a sign-in UNCLI doesn't know.
- The page is in English only, like `oauthcatch`'s: it's served by Go, which
  has no locale files.
