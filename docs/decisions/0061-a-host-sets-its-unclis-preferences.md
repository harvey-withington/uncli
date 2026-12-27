# 0061. A host sets its UNCLI's preferences, and its CLIs follow the pins

Status: accepted (extends 0027, 0058, 0060)
Date: 2026-12-27

## Context

A host's UNCLI refused every change to its preferences, from pages rightly,
but the host had no other way to set them. So it was stuck with the desktop's
defaults, and the default for quick tasks is a model of the first provider,
which the host may not use or have set up. A host upgrade that moved a CLI's
pin left that CLI "not installed", as only the desktop app fetched new pins.
And a host couldn't tell whether restarting would cut a turn off.

## Decision

- The host gives its preferences in Go, at `Start` and through
  `SetPreferences`. They live in memory, not in UNCLI's database: the host
  has its own settings, and two records of one choice would drift. Pages
  still see them and can't change them.
- The public type is the host's own, not the desktop's: only what applies
  to a host, with a zero value that means UNCLI's defaults.
- A host's quick tasks, and the decision model that runs on them, use the
  CLI of the session they're for. An adapter or manifest names its light
  models (`core.LightModeler`, `models.light`); without one, the CLI's
  default runs. No task moves to another CLI by itself.
- A judgement of a command is shared by every session whichever CLI's light
  model gave it. Were they kept by CLI, sessions on two CLIs would each
  discard the other's and ask again.
- CLIs already set up follow the pins in a host's UNCLI too, unless
  `KeepCLIs`. Until the download ends the status says updating, set before
  `Start` returns so no page sees "not installed" first.
- Carrying on cut-off turns is a call, `ResumeCutOff`, not a preference.
  Those sessions ask for the host's MCP servers as they start, which the
  host can't answer until `Start` has returned and its server is up. Only
  the host knows when that is.

## Consequences

- A host that says nothing gets quick tasks on the session's CLI. On a CLI
  that names no light model they cost what its default model costs.
- The desktop app keeps its quick-task default.
- `uncli-core` takes the preferences only as it starts. Its key goes on every
  request a page makes, so a call to change them couldn't be told from a
  page's.
