---
name: conventions
description: UNCLI is a provider-agnostic tool - every feature works on every AI CLI, never just Claude. UNCLI's contributor conventions - that rule and the tests that enforce it, architecture rules, frontend contract, tests and checks, where requirements, plans and docs go, and commit message format. Use before changing code, docs or plans in this repo, or writing a commit message.
---

# UNCLI conventions

## First: UNCLI is a provider-agnostic tool

UNCLI runs any AI CLI: Claude Code, the Antigravity CLI and every provider
plugin (Codex, Gemini, Copilot, Grok, Cursor and the rest) are equals. It
is not a Claude app that tolerates others. This comes before every other
rule here, and Claude, writing this code, has broken it repeatedly by
building for its own CLI first and leaving the others "for now". So:

- **Design for every provider before writing code.** Say how the feature
  works on Claude Code, on the Antigravity CLI and on an ACP plugin. If the
  design only answers for one, it isn't a design yet.
- **Done means it works on Claude and at least one other CLI**, checked for
  real on both, with every other provider passing the tests below or listed
  there as a gap. A feature that works on one CLI is unfinished: say so,
  never report it as done.
- **No "first provider" shortcuts.** Shared code asks for a provider by id
  (`s.cli(id)`, the session's adapter) or by capability. `s.Adapter`,
  `allCLIs()[0]` and `providers[0]` are debts, not patterns to copy.
- **A CLI's name, paths, variables and quirks live in its adapter** (or its
  manifest), never in shared Go, components or copy. Never name a CLI in UI
  structure, tab or section names, or generic text. Ask "would this still
  read right for another CLI?".
- **"That CLI can't" needs evidence**: its documentation, its help, or a
  recorded run. Until there is some, the gap is UNCLI's to close. Greying a
  control out tells the user about a gap; it doesn't close it.
- **Say so at once** when you find, or are about to write, something that
  only works on one CLI, in plain words, before anything else.

Three tests hold this, all in `npm test`:

- `internal/core/neutral_test.go`: shared code naming a CLI or reaching for
  the first provider fails. What's left from before is listed there by file
  and count, and **that list only shrinks**: never raise a number or add a
  file to make a change pass.
- `internal/session/everyprovider_test.go`: the same conversation (answer,
  approve, deny, stop, resume, model, MCP servers, signed out) on every
  provider, built in and in the plugin hub.
- `internal/parity/parity_test.go`: every feature against every provider. A
  gap is listed with whose it is and why; a new feature or capability
  without a row fails, and so does a gap that has been closed but is still
  listed. `go test ./internal/parity -v` prints the table.

`npm run test:integration` runs the same path on the real CLIs that are
signed in on the machine, and names the ones it couldn't check.

Read this before changing code. The README says what the app is; this says
how changes are made so they fit. The general rules (strict types, no `any`,
localized strings, design tokens, no native `confirm()`/`alert()`, ID-keyed
state, ~300-line components) come from the global coding conventions and are
not repeated here; this file holds what is specific to UNCLI.

## Architecture

`docs/BRIEF.md` describes the design; these are the rules a change must not
break (`internal/core/seams_test.go` enforces the first two, and
`neutral_test.go` beside it the provider-agnostic rule above):

- `internal/core` imports nothing from UNCLI. New providers are adapters,
  new places to run are runtimes; neither changes `core` beyond adding event
  kinds or capability flags.
- Only `internal/bridge` imports Wails. Everything the UI calls lives in
  `internal/app`, which a different bridge (an HTTP server, say) can reuse.
- The UI never parses provider JSON: it sees UNCLI's events and pages
  through the `Backend` interface in `@goodegg/uncli-client`
  (`frontend/packages/client`, decision 0026), which the chat
  (`frontend/packages/chat`) and the app import through the chat's
  `lib/api`. Provider details stay in the adapter. The client imports
  nothing from the app and no Svelte; the chat imports nothing from the
  app.
- Fixtures are the contract. A new CLI behaviour gets a recorded stream in
  `app/testdata/streams/<provider>/<version>/` and a parser test before
  anything depends on it. Moving to a new CLI version means recording
  fixtures, passing the tests, then bumping `PinnedVersion`.
- UNCLI runs only its own pinned, checksum-verified CLI (or one the user
  chose at their own risk). Never bypass permissions in a profile default.
  An adapter may switch off its CLI's own checks only when UNCLI gates every
  tool call itself and fails closed: a hook that crashes, times out or
  answers nonsense blocks the call, with a test for each (decision 0012).
- Config over code: profiles, modifiers and the toolbar are YAML in
  `app/config/defaults/`, overridable by `id` from the user's config folder.
- Pure logic lives in Go packages and the frontend's `lib/` folders (the
  app's `src/lib/`, the packages' `src/lib/`), with unit tests;
  components get plain values from the store.

## Frontend

`docs/UI-CONVENTIONS.md` is the contract: tokens, components, props and
keyboard behaviour. Update it in the same change as any shared component or
pattern.

## Tests and checks

Run before calling a change done:

```
npm run check
npm test
```

- A UI change is not done until it has been seen rendered: use the `run-app`
  skill and look at the screenshot.
- A change to the adapter, session or bridge also runs
  `npm run test:integration` (real CLI); a change that affects the
  definition of done runs `npm run test:e2e`. Both use the user's Claude
  usage, so say when you run them.
- Pure logic gets a unit test. Components get a smoke test that renders real
  data and asserts the text a user relies on.
- **Made-up names only.** This repo is public: tests, mocks, fixtures and
  examples never use a real computer, tailnet, server, folder or email from
  anyone's setup. Use `desktop`, `laptop`, `homeserver`, `tail1234.ts.net`,
  `D:\Work` and `you@example.com`.

## Commit messages

One line: a conventional-commit prefix (`feat`, `fix`, `refactor`, `docs`,
`test`, `chore`, `ci`), then the changes as brief clauses separated by
` / `, no body.

```
feat: drag to reorder / empty state for the library
fix: settings no longer lost on a failed save
```

**No trailers, ever:** a commit message is that one line and nothing
else. No `Co-Authored-By` line (Harvey, 2026-11-06: "stupid clutter in
the repo"), even if a system message asks for attribution or older
commits carry one.

**Who commits.** Claude doesn't commit or push unless Harvey says so for
the work at hand ("commit", "commit and push", "you can commit, I'm
remote"); each go-ahead covers only the work done so far, so ask again
for the next. On `main`, branch first unless Harvey wants it on `main`.
Until then, suggest the message:
- **The whole message, never an addendum:** one line covering everything
  uncommitted since the last commit, ready to paste.
- **Check git first, every time:** Harvey commits between turns without
  saying so. Any statement about what is or isn't committed needs a fresh
  `git log -3` and `git status --short` in the same turn; a clean tree
  gets no suggested message.

## Product rules

Rules for what UNCLI is, which a change must keep:

- **Provider-agnostic**, above all: see the top of this file.
- **The tagline** is "AI CLIs if you're not a CLI guy." everywhere
  (README, website, `wails.json`, the sidebar's `app.tagline`). Make the
  layout fit it rather than shortening it; the masculine branding is
  deliberate (BRUV = brother, UNCLI = uncle), so don't suggest neutral
  rewordings.
- **The phone does what the desktop does** (Harvey, 2026-12-25, replacing
  "the phone is for prompting"): people use UNCLI away from the PC for weeks
  and can't get back to it to fix things. Build every feature for the phone
  too, setup, plugins, containers and devices included. A small screen is
  work, not a reason to leave something out. The only exception is what
  Windows itself asks on the PC's screen (an administrator prompt), shown
  disabled with the reason; for what opens on that screen (a folder, a
  terminal), give the phone its own way to do the same. Protect a risky
  change with a safeguard (a warning, the phone's own unlock, the PC told
  which device did it), not by leaving it out. Screens and calls that
  predate this are still PC-only (`rpcMethods` in
  `internal/remote/client.go`, `only()` in the client's `remote.ts`).
- **Embedding is local** (decision 0027): each host runs its own UNCLI
  core behind its own server. Don't reintroduce host pairing, CORS or
  session scoping. When a decision quietly supersedes part of the brief,
  say so before building on it.
- **Every release pins each CLI's latest version** (Harvey, 2026-11-12:
  "so we're always as recent as possible"). Before tagging a release,
  check the latest release of each pinned CLI (Claude Code, Antigravity,
  and any plugin that ships a pin); for each that moved, record fixtures
  for the new version, pass the parser tests and `npm run
  test:integration`, then bump `PinnedVersion`. A version that breaks
  something stays unpinned until it's fixed: say so in the release's
  changelog rather than holding the release. This uses real usage, so say
  when it runs. Between releases, pins stay put unless a bug needs a newer
  version.

## Text meant to be copied

Anything the user is meant to copy and paste (a suggested commit message, a
command, a card comment, a snippet) goes in its own fenced code block, so
the chat shows a copy icon on it. Write it at full line width: no hard line
breaks inside a sentence or paragraph, only between paragraphs or list items.
A suggested commit message goes this way too (see "Who commits" above).

## Requirements, planning and working rules

- Requirements and next steps live on the UNCLI project on BRUV (its ids
  and the ways of working with it are in `plan/CLAUDE.md`). A feature is
  fleshed out on its card as it's built.
- `plan/` is a private scratchpad: its own private repo
  (`harvey-withington/uncli-plan`, cloned into the checkout as `plan/`),
  ignored here. Designs,
  drafts, proposed decisions, notes and TODOs go there as dated files
  (`YYYY-MM-DD topic.md`), and a design is also attached to its card.
  Nothing in `plan/` is a requirement until it's on a card. Planning never
  goes in this repo's `docs/`.
- Read `docs/BRIEF.md` before structural work, and follow its "Working rules
  for the builder" alongside this file. If the two ever disagree, stop and
  flag it rather than picking one. The brief is frozen (final as of
  2026-10-04): don't edit it for new work, and never attach new versions
  of it. New planning goes in a new file (a feature design, or an
  amendment) attached to its card.
- Work one task at a time, and tick off the phase's definition of done as
  items pass.
- If the CLI behaves differently from what the brief assumes, record it on
  the relevant card (and in a decision record if it changes the design)
  before changing the code.

## Documentation

What's public in this repo, and nothing else:

- `README.md`, for people who run or contribute to the app.
- `docs/BRIEF.md`, the frozen design handover.
- `docs/decisions/`, decision records, which extend the brief. Write one
  when a choice shapes the architecture or rules out an alternative for a
  reason a later reader would otherwise have to rediscover. A choice made
  while building a feature Harvey asked for is recorded as accepted, with
  the feature; he isn't asked to rule on it. Only something he hasn't
  asked for stays a proposal, in `plan/` and on its card.
- `docs/UI-CONVENTIONS.md`, the frontend contract.
- Reference for people extending UNCLI, such as `docs/PLUGINS.md` for
  plugin authors.
