# 0059. Media in the window through signed links

Status: accepted (widens 0022 and 0058)
Date: 2026-12-25

## Context

The File tab showed text only, sent through the API. Pictures, sound and video
an AI makes are too big for that, and a player needs to ask for the part of a
file it's at. A paired device has signed links for its browser; the desktop's
own window had none.

## Decision

- **The window uses the same signed links as a paired device**, answered inside
  the app (Wails' asset server) and not on the network, so they work with
  Remote access off. The File and Artifacts tabs show media the same way
  everywhere.
- **They're signed in the window too.** An artifact's HTML or a tool's view
  shown in the window can't make a link to a file.
- **The window gets at most 4 MB of a file at once** when a player asks for a
  part, since Wails holds each answer in memory whole. The player asks for the
  rest as it plays.
- **Only formats browsers play**, by extension. UNCLI converts nothing; any
  other format opens in its own app.

## Consequences

A link lasts 15 minutes, so the player renews one that ends while it plays. On
Linux the window's engine may refuse to play sound or video from the app's own
address; it then says so, and Open still works. That hasn't been tried.
