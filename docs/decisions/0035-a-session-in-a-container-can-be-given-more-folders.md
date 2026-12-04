# 0035. A session in a container can be given more folders

Status: accepted (alongside 0011 and 0017)
Date: 2026-12-04

## Context

A container sees only the folders UNCLI mounts in it (0011): the session's own folder, what its shares give, and the folders its profile lists (0017). Working across two projects, such as rebuilding an app with the old one open for reference, meant a container profile of its own that listed the other folder, one per combination. The ask (2026-12-04): add folder mounts when the session is created.

A profile's folders are in fact mounted at each session start, not at build, so no rebuild was needed; but they belong to the profile, so every session in that container gets them.

## Decision

- **A session keeps its own list of folders** (`sessions.folders`, `store.Folder`: path and access), chosen in New session under Run in ("More folders") and sent with `CreateSessionWith`'s options. Up to eight, each read-only unless set to read and write.
- **Only where the session sees only what it's given.** A session on this computer can reach other folders already (with the usual approvals), so folders there are refused, and the field is shown disabled saying so. The session package asks the runtime (`StartWith`), not whether it's WSL, so another isolating runtime can offer the same.
- **Mounted like the session's own folder**: at `/workspace/<name>-<hash>` (`wsl.MountPoint`), kind `session` in the manifest, before the profile's shares and the manifest are written. No arbitrary Linux targets, as in 0017.
- **The same guards as a profile's folders** (0017): no whole drive, nothing that is or contains the user profile, AppData, Windows or Program Files, nothing in a folder that holds sign-ins. Checked when the session is created and again at each start; a folder that has gone or is no longer allowed is left out and the session starts without it. Network paths are refused from a paired device, as the session's own folder is.
- **The model is told**, in the same directive as the container's brief: each folder's path in the container, the Windows folder it is, and whether it can be written to.
- **A container's mounts are shared by its sessions** (they always were: every session's own folder is visible to the others in the same container). So a folder that is already mounted to write to, because it's another session's own folder or another session may write to it, stays writable rather than being made read-only under that session. Session folders stay mounted until the container stops.
- **Approvals are unchanged.** Reading never asks; a write outside the session's own folder is asked about as before, including in a folder given to write to.
- **The phone and paired PCs can do it too.** It's a choice made when starting a session, like its folder, not setup, so `CreateSessionWith` joins the methods a paired device may call (it was a host's alone, for its meta; a title from a walkthrough's New session needed it as well and was being dropped).

## Consequences

- Read-only is honest only until another session in the same container is given the same folder to write to; the manifest shows the access as it is.
- A session's folders are fixed when it's created. Changing them later (and showing them somewhere better than the header's tooltip) is a later step.
- Sessions on this computer get nothing new.
- Not remembered for the next New session: the folders are for the task, not the session type.
