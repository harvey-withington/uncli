# 0056. A terminal sign-in on any screen

Status: accepted (widens 0013, 0051 and 0055)
Date: 2026-12-25

## Context

Several CLIs sign in only in a terminal: a menu, then a link, a key or a
code. UNCLI opened one in a window on the PC, which nobody away from the PC
can use, and couldn't open one at all on macOS and Linux.

## Decision

- **The CLI runs in a terminal with no window** on the PC (ConPTY on
  Windows, a pty elsewhere), and the device that asked draws it (xterm.js)
  and types in it. On a Windows PC's own screen it's still a window.
- **For sign-ins only.** A device names a provider; UNCLI runs that
  provider's sign-in command. It can't ask for a shell or a command.
- **One device's alone.** What a sign-in draws can hold codes, so it isn't
  an event every device gets: the device reads what's new by the terminal's
  id, and no other device can read, type in or close it.
- **It survives a phone that drops off.** A read says where it starts from,
  so the phone carries on from there. One nobody has read for 15 minutes is
  ended.
- **A paired device's CLI is asked for a link, not a browser**
  (`NO_BROWSER`), and links on the terminal get a button.
- **The PC says who opened it.** A CLI's own check still says whether it's
  signed in.
- **Not for a host's own page** (0027).

## Consequences

- Every CLI can be signed in to from the phone, for the PC and for its
  containers.
- A CLI whose sign-in only finishes in a browser on the same PC (it waits
  at a localhost address) still can't be finished from a phone; its menu
  usually has a code or a key instead.
- Two more libraries: creack/pty and xterm.js, which loads when it's used.
