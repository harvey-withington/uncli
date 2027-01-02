# UNCLI

**UNCLI is a provider-agnostic tool.** Every feature works on every AI CLI
(Claude Code, the Antigravity CLI, every provider plugin), never just on
Claude. Design for all of them first; a feature that works on one CLI is
unfinished. Never code to "the first provider", and never name a CLI in
shared code or copy. The rule in full, and the tests that enforce it, open
the `conventions` skill: read it before changing anything.

AI CLIs if you're not a CLI guy. Pronounced "un-clee". A desktop app
(Go, Wails, Svelte 5) that runs AI coding CLIs headlessly and gives them a
friendly UI: sessions, pages, approvals, artifacts.

## Layout

- `app/`: the Wails app. Go packages in `app/internal/` (core seams,
  adapters, runtimes, session, store, `app` service, `bridge`), the Svelte
  frontend in `app/frontend/` (the app in `src/`; the reusable packages
  in `packages/`, an npm workspace: `@goodegg/uncli-client` and `@goodegg/uncli-chat`,
  the chat's components and elements; decision 0026), built-in YAML in `app/config/defaults/`,
  recorded CLI streams in `app/testdata/streams/`.
- `android/`: the Android app (Kotlin, decision 0063). Its screens are
  `app/frontend/src/native`; `npm run build:android` in `app/frontend`
  builds them into it, then `./gradlew assembleDebug` in `android/`
  (`assembleRelease` where the release key is set up).
- `docs/`: `BRIEF.md` (the frozen design handover), `decisions/`
  (architecture decision records, extending the brief),
  `UI-CONVENTIONS.md` (the frontend contract), `PLUGINS.md` (the provider
  plugin reference), `EMBEDDING.md` (`<uncli-chat>` for host authors).
- `website/`: the landing page. `scripts/`: build, release and test
  helpers.
- `plan/`: a private scratchpad, its own private repo
  (`harvey-withington/uncli-plan`, cloned here as `plan/`), ignored here.

`npm run dev | build | check | test` are the entry points for every stack.

## Before working here

- Changing code, docs or plans, or writing a commit message: read the
  `conventions` skill (`.claude/skills/conventions/SKILL.md`).
- Seeing a UI change rendered: use the `run-app` skill.
- Requirements live on the UNCLI project on BRUV. Its ids, how Harvey
  works and the build routine are in `plan/CLAUDE.md` (private), imported
  below; nothing about working here relies on one machine's Claude memory.

@plan/CLAUDE.md
