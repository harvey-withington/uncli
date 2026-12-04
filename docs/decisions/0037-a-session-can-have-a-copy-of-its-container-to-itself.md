# 0037. A session can have a copy of its container to itself

Status: accepted (alongside 0011 and 0035)
Date: 2026-12-04

## Context

A container is one WSL distro, shared by every session that runs in it
(0011): what one session installs, changes or is given to see (0035), the
others have too. The ask (2026-12-04): let a session start in a new copy of
a container instead, made on demand from an existing configuration, so the
user chooses between the built container with what its sessions share and a
temporary one of the session's own. Harvey chose copies over isolating
sessions inside one distro, and their lifetime: until the session is
archived; restoring it copies from the image again, and what the container
held is lost.

## Decision

- **A built container keeps a snapshot**: WSL's own export of it, a tar
  file in UNCLI's data folder (`wsl-snapshots/<id>.tar`), taken as the last
  step of a build ("Keeping a snapshot…") and replaced by the next. A
  container built before this gets one the first time a copy is wanted,
  which stops it, so it waits until none of its sessions is answering.
- **New session offers it** under Run in, once a container is chosen: "Give
  it a fresh copy of the container" (`CreateOptions.OwnCopy`, kept as
  `sessions.own_copy`). The session still names its container's profile
  (`RuntimeRef`); what it shares, its sign-in and its conversations
  (`wsl-data/<id>`) are the profile's.
- **The copy is a distro of its own**, `uncli-<id>.<hash of the session>`
  (a profile id has no dot, so the names never meet), imported from the
  snapshot into `wsl-copies/<distro>` when the session's CLI first starts
  (`wsl.Runtime.Ensure`), about ten seconds. The snapshot holds the
  lockdown, so a copy is never started unlocked.
- **It lasts until the session is archived or deleted**, when it's removed
  with all it held. A restored session gets a new copy, from the snapshot
  as it is then, at its next start; the conversation resumes, since that
  was never in the container.
- **Rebuilding or stopping the container leaves the copies alone**, and
  their sessions running: a copy is brought up to date by archiving and
  restoring its session. Stop UNCLI's containers stops the copies too.
- **Leftovers are swept** when UNCLI starts: a copy in its own
  `wsl-copies` that no unarchived session has. Another UNCLI on the PC (a
  development build) has its own folder and is never touched.
- **Settings → Containers** says how many sessions have a copy of each
  container and the disk they take.

## Why not the disk

Copying the built distro's disk file and registering the copy in place is
quicker (about three seconds). But WSL keeps a distro's disk to itself long
after the distro stops, for as long as its virtual machine runs: a copy
taken by hand right after a build was caught half written (a corrupt
filesystem in the copy), and WSL refuses to export a disk in that state
(`ERROR_SHARING_VIOLATION`). UNCLI never shuts WSL down (0011), so it can't
wait that out. The tar export works at once and is WSL's own.

## Consequences

- Each built container takes a few hundred megabytes more for its
  snapshot, and each copy its own disk.
- Paths a container keeps on its own disk (0032, `node_modules`) are the
  copy's, and go with it.
- A copy made before a rebuild runs the old build until its session is
  archived and restored.
