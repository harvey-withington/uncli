# 0054. A paired device sets the CLIs up

Status: accepted (widens 0021, 0039 and 0051)
Date: 2026-12-25

## Context

Installing a CLI, changing its version, and everything about plugins stayed
at the PC: a phone was for prompting. Harvey works away from the PC for weeks
at a time, and on 2026-12-25 ruled that the phone does what the desktop does,
with safeguards rather than restrictions. When a CLI breaks, its version or
its plugin is usually what needs changing.

## Decision

- **On a paired device's list:** installing any provider's CLI, choosing its
  version, enabling, disabling, installing, updating and removing plugins,
  the hub, and its report and share forms.
- **The phone's Settings shows the desktop's own sections** for AI Providers
  and Plugins, not a shorter copy of them. What opens on the PC's screen (a
  CLI's folder) isn't there, and a CLI that signs in only in a terminal says
  so.
- **The PC says who changed what** ("Phone installed Codex 2.14.0 on this
  PC."), as it does for sign-ins.
- **A plugin still runs nothing until it's enabled**, by the hash of the
  manifest that was shown, after the same question, whichever device asks.
- **A download goes on if the phone goes to sleep.** It belongs to UNCLI, not
  to the request.
- **Every device sees a change at once:** `providers:changed` carries the
  providers whenever a plugin is added, removed, enabled or disabled.
- **A host's own page** (0027) still only installs the CLIs and signs in to
  them. Their versions and plugins are the host's to choose.

## Consequences

- A CLI that breaks while you're away can be put right from the phone.
- A lost phone that's still paired could enable a plugin. It could already
  run commands through a session, so revoking it stays the answer. Asking
  for the phone's screen lock before the risky changes comes with managing
  devices from the phone.
