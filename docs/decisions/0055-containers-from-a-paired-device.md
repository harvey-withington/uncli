# 0055. Containers from a paired device

Status: accepted (widens 0011, 0021, 0033 and 0052)
Date: 2026-12-25

## Context

A paired device could import and build a project's containers (0033), but
its screens offered none of it, and editing, removing, stopping and signing
containers in stayed at the PC. The phone does what the desktop does, with
safeguards rather than restrictions (0054).

## Decision

- **On a paired device's list:** saving, removing, resetting and stopping
  containers, and every CLI's sign-in for them, its own kind included.
- **The phone's Settings has the desktop's Containers tab**, on a Windows PC,
  and the sign-ins for containers under AI Providers. New session's ways to
  them, and a project's suggested containers, work there too.
- **Turning WSL on stays at the PC.** Windows asks for administrator rights
  on its own screen. The phone shows the button, disabled, and says so.
- **A CLI that signs in only in a terminal** says to do it at the PC, until
  0056.
- **The PC says who did what** to which container, as it does for a CLI or a
  plugin.
- **A container's folders are on this PC's drives**, never a network path,
  whichever device saves it. A folder can be browsed for as well as typed.
- **A host's own page** (0027) gets none of it: containers belong to the
  whole Windows user.

## Consequences

- A container that stops working while you're away can be rebuilt, changed
  or signed in again from the phone.
- A paired phone can now share more of the PC with a container, such as a
  folder or the secrets. It could already read files through a session, so
  revoking a lost phone stays the answer.
