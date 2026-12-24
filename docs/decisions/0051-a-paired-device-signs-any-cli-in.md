# 0051. A paired device signs any CLI in

Status: accepted (widens 0034 from the first provider to every one)
Date: 2026-12-25

## Context

0034 let a paired device sign the first provider's CLI in again. The others'
sign-ins stayed at the PC, so on the phone only Claude Code could be signed
in, though Codex, Copilot and Grok already signed in on the PC with a link
that can be approved anywhere. UNCLI also had two sign-ins in its code, one
for the first provider and one for plugins, and the Antigravity CLI had
neither. Harvey ruled on 2026-12-25 that a paired phone may start any CLI's
sign-in, with the PC showing who signed in.

## Decision

- **One sign-in for every provider:** `StartSignIn`, `FinishSignIn`,
  `SignInProgress` and `StopSignIn` take a provider. Its CLI either takes
  back the code its page shows (`signin: link`) or waits for the page to be
  approved (`signin: device`, with or without a code to compare).
- **On a paired device's list:** all four. `SignIn`, `SubmitLoginCode` and
  `CancelSignIn` stay for an older UNCLI paired with this one. Installing a
  CLI, its version, plugins and terminal sign-ins stay at the PC.
- **The PC is told**, as in 0034, whichever way the sign-in ends: the
  device's name, the CLI, and the account when the CLI says it. Only a
  sign-in that worked is announced.
- **The Antigravity CLI** signs in with `login --no-browser`, which prints a
  link and takes the code back. **Cursor** prints a link and waits.
- **Still at the PC:** Gemini (0.73.0 asks for its code only in a real
  terminal) and Cline, goose, Kilo, OpenCode and Qwen Code (they ask for a
  model provider and its key). The phone lists them and says so.

## Consequences

- A paired device can sign any CLI on the PC in to another account. It could
  already run anything there through a session (0034); the notification is
  how the user sees it.
- `deviceCode: none` in a manifest needs this UNCLI. An earlier one loads it
  but never finds a code, so the hub's Cursor plugin changes only once a
  release has this.
