# 0040. The packages are published to npm, as @goodegg/uncli-client and @goodegg/uncli-chat

Status: accepted (amends 0026)
Date: 2026-12-13

## Context

Decision 0026 made UNCLI's chat two packages, `@uncli/client` and
`@uncli/chat`, and left them unpublished: hosts installed tarballs until
the contract settled. It has settled enough for hosts other than BRUV,
so the packages go to npm (Harvey, 2026-12-13).

The `uncli` organisation on npm, and so the `@uncli` scope, is taken.
The client also shipped its TypeScript source as its entry points. That
works only for hosts whose bundler compiles TypeScript, so a published
package has to ship JavaScript.

## Decision

- **Names.** The packages publish under Good Egg Software's `@goodegg`
  scope as `@goodegg/uncli-client` and `@goodegg/uncli-chat`. Wrappers
  for other frameworks, when they come, follow as `@goodegg/uncli-react`
  and so on. The unscoped names (`uncli-chat` and the rest) were free, but
  each would have to be claimed one by one; a scope holds them all.
- **What ships.** `@goodegg/uncli-chat` is unchanged: the element built into one
  ES module with its types, and the Svelte components as source for
  Svelte apps. `@goodegg/uncli-client` is built with `tsc` into `dist/` (ES modules,
  declarations and source maps) for bundlers, with its source beside it
  for the maps.
- **The workspace reads the source.** The app, the phone app, the element
  build, the sample and the tests alias both packages to their source
  (`vite.aliases.ts`, and `paths` in `tsconfig.json`), as the chat already
  was. So nothing in UNCLI needs the packages built first.
- **Publishing.** Each `v*` tag's release workflow publishes both packages
  after the app's release has built, at the version the release checked
  they carry (`npm run set-version`), with npm provenance, from the
  `NPM_TOKEN` secret. They're tagged `latest` while every release is an
  alpha, so a plain `npm install` finds them. CI packs them on every push,
  so a change that breaks them shows before a release.

## Consequences

- A host installs `@goodegg/uncli-chat` from npm. Tarballs
  (`npm run pack:packages`) stay the way to try a change before it's
  released.
- BRUV moves from the tarballs to npm when it next updates UNCLI.
- `@goodegg/uncli-client`'s published JavaScript keeps extensionless relative
  imports, as the source has, so it's for bundlers, not for Node to import
  directly. The client is for browsers anyway.
- The names in decisions before this one (`@uncli/…`) are left as they
  were written.
