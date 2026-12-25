# 0058. The PC's settings and files on a paired device

Status: accepted (widens 0021, 0031, 0054 and 0057)
Date: 2026-12-25

## Context

After 0054 to 0057, three things still stopped at the PC for someone away
from it: most of its preferences and the Approvals settings, the servers it's
paired with, and anything that opens on its screen (a file, a folder, an
artifact on the disk).

## Decision

- **A paired device has every Settings tab**, made of the desktop's own
  sections. What stays the device's own is its look and its notifications.
  Turning WSL on, and Remote access on, stay at the PC: Windows asks for the
  first on the PC's screen, and the second can't be reached.
- **What could turn a changed setting against the user needs the screen
  lock** (0057): the editor's command, which runs a program on the PC; the
  decision model's address and key, since the key goes to the address; and
  pairing the PC with another server, whose sessions its window then shows.
  The rest don't, as the device can already start sessions and answer
  approvals.
- **Preferences are saved over the PC's, not in their place**, so an older
  app on a device keeps what it doesn't know of. Every window and device is
  told when they change, so one doesn't put back what another changed.
- **The PC says which device changed its settings.**
- **A file opens on the device that asks for it**: text from the session's
  folder on the File tab, anything else in its browser through a signed link
  (0022), and any of them can be downloaded. In place of opening the folder,
  the File tab lists its files.
- **A link is made only for a session's own files**: in its folders, or
  listed by its pages as changed, with links on the disk followed and checked
  again when it's opened. They're served sandboxed, code as plain text, and
  an HTML file's scripts don't run. A PDF isn't sandboxed, since browsers
  won't show one that is.
- **The desktop does the same for a paired server's sessions**, whose files
  were as far away.
- **A host's own page** (0027) gets the files, and none of the settings.

## Consequences

- Nothing in day-to-day use needs the PC's own screen but what Windows asks
  there.
- A file outside a session's folders that no page lists can't be opened from
  a device; the session can be asked about it.
- A PC running an older UNCLI refuses file links to a newer desktop paired
  with it, saying so.
