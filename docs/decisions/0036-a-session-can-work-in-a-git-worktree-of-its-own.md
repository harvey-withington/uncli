# 0036. A session can work in a git worktree of its own

Status: accepted (alongside 0011 and 0035)
Date: 2026-12-04

## Context

A session works in the folder it's given, so two sessions on one
repository share a checkout, and a session's work moves whatever the
repository's main folder has checked out. The ask (2026-12-04): for git
projects, create a worktree and set it as the project folder, with the
branch name the user's to choose, for sessions on this computer and in
containers alike.

A worktree and its repository name each other by full path: the worktree's
`.git` file names a folder in the repository's `.git/worktrees/`, and that
folder's `gitdir` file names the worktree back. In a container those
Windows paths don't exist (0011), and git there would find no repository.

## Decision

- **New session offers it** for any type that works in a folder, once the
  folder is in a repository: a tick and a branch name. The app looks at the
  folder with the user's git (`GitRepo`); it's shown disabled, saying why,
  for no folder, no repository or no git.
- **UNCLI makes the worktree** (`internal/worktree`, the app's
  `makeWorktree`) with `git worktree add`, on a new branch from what the
  repository has checked out, or on the branch if it exists already. It
  goes in UNCLI's data folder, `worktrees/<repository>-<hash>/<branch>`
  (Harvey's choice, over beside or inside the repository), and becomes the
  session's folder. The session keeps the repository and the branch
  (`sessions.worktree`). A branch that already has a worktree there, or a
  name git won't take, is refused and nothing is made.
- **Locked.** The worktree is locked (`git worktree add --lock`), so git
  never prunes it, wherever git runs.
- **In a container** the repository's `.git` folder is mounted too, to
  write to (commits go there), and the container shows its own versions of
  the two link files, with the container's paths, bound over the real ones
  from its own disk (`wsl.StartWith`'s files, kind `file` in the manifest).
  Windows' files are never changed, and git works on both sides. Only the
  repository's git data comes along, not its main folder.
- **Kept until asked.** Archiving or deleting the session leaves the
  worktree and its branch. Deleting asks, with a tick that's off, whether
  to remove the worktree too (`DeleteWith`); the branch always stays, and a
  worktree with uncommitted changes or untracked files is kept, with the
  session, saying so.
- **The model is told** its folder is a worktree, of which repository and
  on which branch, and to leave the worktree itself alone.
- **Paired devices can do it** (`GitRepo`, `DeleteWith` and the option on
  `CreateSessionWith` are on their list): it's a choice made when starting
  a session. Folders on network paths are refused as ever.
- New session remembers the repository, not the worktree, as the folder
  used last.

## Consequences

- A session's folder in the header is a path in UNCLI's data folder; the
  header says which repository it's a worktree of.
- A container's copy of a link file is the CLI's user's, so git may
  rewrite it there; that never reaches Windows.
- Worktrees UNCLI made are found with `git worktree list` in the
  repository; removing one by hand needs `git worktree unlock` first.
- Starting from a subfolder of a repository gives the worktree's top
  folder as the session's folder.
