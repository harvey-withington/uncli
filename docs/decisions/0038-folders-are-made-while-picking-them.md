# 0038. Folders are made while picking them, empty or from a folder template

Status: accepted (alongside 0021)
Date: 2026-12-12

## Context

New session picked a folder with the OS folder dialog on this PC, and with
UNCLI's own browser (`ListFolder`) from a phone or for a paired server,
which can't open the server's dialog (0021). The ask (2026-12-12): while
browsing, make a new folder, and apply a folder template to a folder set
up as one, with a button beside its name.

Folder templates are Folder Templates 2.0's (BRUV uses them too). A
template is a folder holding `.ft/template.json`. Applying one copies the
folder into its target (the template's parent unless it names another),
renaming its files and folders and filling in `.ft$` files from the values
it asks for.

## Decision

- **UNCLI's browser everywhere.** New session's folders (its own and "More
  folders") always open `FolderBrowser`, on this PC too. Windows' dialog
  can make a folder but knows nothing of templates, so keeping it on the
  desktop would hide templates exactly where most sessions start.
- **New folder** makes one empty folder in the folder shown (`MakeFolder`)
  and opens it. A name that isn't one folder, or that Windows can't make,
  is refused. So is a folder that's already there.
- **Templates through the engine itself.** UNCLI imports Folder Templates
  2.0's Go engine (`github.com/harvey-withington/folder-templates-2.0/engine`,
  public, at a pinned commit). It uses the engine's own loading, validation
  and generation, so templates behave as they do in its app and in BRUV.
  `ListFolder` marks template folders. `FolderTemplate` gives the values a
  template asks for, leaving out internal values and renaming rules. These
  take their defaults. `ApplyFolderTemplate` makes the copy in the
  template's target and never writes into a folder that's already there.
- **Paired devices can use them**, phone included. Making a session's
  folder is part of starting a session, not setup. As with `ListFolder`,
  a network path is refused, and so is a template whose target is one.

## Consequences

- The desktop no longer offers Windows' dialog in New session. Other
  places that pick a folder on this PC (a project's suggested containers)
  keep it.
- A new engine version is taken by moving the pinned commit, as with any
  module.
