# 0039. The plugin hub: community plugins, shared and reported through GitHub issues

Status: accepted (extends 0013 and 0014)
Date: 2026-12-12

## Context

Provider plugins (0013, 0014) add a CLI without Go code, but someone has
to write each one and copy its folder into UNCLI's config folder by hand.
The ask (2026-12-12): a public repository of plugins, filled with the most
popular CLIs, from which UNCLI installs them. Plugins that can't be tried
here are included, marked untested. Users help write and test them and
share them back, and UNCLI makes that easy, the way Port Authority's hub
does for its configurations.

Most popular CLIs speak ACP and publish an archive (zip, tar.gz) of their
program and its files. Several more ship only on npm. A plugin could only
name a bare binary until now.

## Decision

- **The hub is a repository**, `harvey-withington/uncli-cli-plugins`. Each
  plugin is a folder: its `provider.yaml`, a `plugin.json` (description,
  homepage, maintainers, reports), and an npm plugin's `package-lock.json`.
  Its Release workflow publishes `index.json`, every plugin with its files
  and status, as the asset of a rolling `latest` release. UNCLI reads it
  with an ETag, keeps the last good copy, and ships a copy for offline use
  (`internal/hub`). A bad or unreadable index never replaces a good one.
- **Status comes from reports, per manifest.** A report names the manifest
  it ran by hash. For the manifest as it is: broken if the newest report
  says it didn't work, tested if any says it did, else untested. A changed
  manifest starts untested again.
- **Sharing and reporting are GitHub issues**, filled in by UNCLI. Share
  to the hub opens the submission form with the manifest. It works and It
  doesn't work open the report form with the plugin, hash, versions and
  platform. UNCLI needs no GitHub account or token. The Submission workflow
  hands the issue's body to `uncli-plugin` (`app/cmd/uncli-plugin`), which
  reads it as data, changes the plugin's folder and opens a pull request
  for a maintainer to merge. Nothing in an issue is run. The hub's
  workflows run UNCLI's own tooling (`go run …/uncli-plugin@<ref>`), so the
  two can't disagree about a manifest.
- **Trust is review and the enable step, not signing.** A hub plugin
  installs disabled, like any plugin. Enabling approves its hash as it is
  now. An update replaces the folder and needs enabling again. A plugin
  edited here, or one of the same id that didn't come from the hub, is
  said so before it's replaced.
- **Archives and npm.** A build can be a zip or tar.gz (`archive`, or by
  its URL), unpacked whole into UNCLI's cache, with `path` naming the
  program in it. Zip-slip, links and size are guarded. An npm plugin
  (`install.npm`) names its package, the program in it and the sha256 of
  its `package-lock.json`. UNCLI runs `npm ci --ignore-scripts` with its
  own Node (a pinned, checksummed download into its cache), so every
  package is the one the lockfile pins and no install script runs. The
  Submission workflow makes the lockfile, since an issue can't carry one.
- **Plugins load without a restart.** Installing, removing and Check for
  new plugins (a folder added by hand) reload the plugins in place.
  Sessions on an unchanged plugin carry on.
- **The desktop's alone.** The hub is setup: it stays off the remote
  allowlist, shown disabled on a paired device.
- **ACP plugins may have no launch arguments** (codex-acp, vibe-acp take
  none).

## Consequences

- The hub started with ten plugins: Codex (through codex-acp), GitHub
  Copilot CLI, Gemini CLI, Grok Build, OpenCode, Kilo Code, goose, Cursor
  Agent, Qwen Code and Cline. Each was installed and its sign-in check run
  on Windows before publishing. All start untested until someone reports.
- Some CLIs have no command that says whether they're signed in (Copilot,
  Gemini, Qwen Code, Cline). A plugin can name the files a sign-in leaves
  (`status.signedInFiles`; Gemini's does). Otherwise it's taken as signed
  in, and a session that isn't says so.
- An agent that can't start a conversation (not signed in, say) is ended
  rather than left half-started: the session says why, and its next message
  starts the CLI afresh (2026-12-12, after Gemini sat at Starting).
- An ACP agent's models, as its session reports them, are kept per provider
  for New session and the model picker, for CLIs whose sign-in check
  doesn't list them.
- The hub has a Settings tab of its own (Plugins), so AI Providers stays
  about the providers (Harvey, 2026-12-12).
- The hub's workflows need `uncli-plugin` at the ref they name (the
  repository variable `UNCLI_REF`, else `main`).
- The shipped index (`internal/hub/shipped/index.json`) is rebuilt from the
  hub before a release.
