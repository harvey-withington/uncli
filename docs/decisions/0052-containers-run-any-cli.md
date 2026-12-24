# 0052. Containers run any CLI

Status: accepted (widens 0011 from the first provider to every one)
Date: 2026-12-25

## Context

0011 built containers around one provider: its CLI was installed into each
one, its token was the containers' sign-in, and a session on any other CLI
was refused. They were also Alpine only, which most CLIs have no build for:
theirs need glibc. The Antigravity CLI is one.

## Decision

- **A container has a system, Ubuntu or Alpine**, from its base. New ones
  start on Ubuntu 26.04. The built-in Sandbox and Isolated come in both; the
  Alpine ones keep their ids, so sessions made in them carry on as they
  were. Switching a container's Linux renames the packages UNCLI knows by
  another name there.
- **A provider says which systems its CLI runs on**, by the Linux builds it
  has: glibc for Ubuntu, musl for Alpine. New session lists every built
  container and disables one the chosen CLI can't run in, with the reason;
  the container's row and editor name the CLIs it can't run.
- **CLIs aren't part of a container.** Each one's Linux build is kept once,
  on Windows, and mounted read-only for the sessions that use it, so a new
  CLI version needs no rebuild and a container holds none it doesn't use. A
  missing one is fetched when a session is made or first needs it.
- **The adapter is told where it runs** (`core.GuestAdapter`): it writes to
  a folder on Windows and names the container's paths to the CLI. Each
  session has a state folder of its own, removed with the session.
- **Signing in once does for every container**, by the CLI's own sign-in run
  inside one, apart from this PC's. UNCLI keeps the files it leaves, copies
  them to each session's state as its CLI starts, and keeps a renewed one.
  A provider with a sign-in made for containers, such as Claude Code's token
  that only runs models, keeps that (`own`).
- **A plugin opts in** with a `container:` block beside its Linux build.
- **A container can be copied**, its packages, steps and shares with it.

## Consequences

- Anything in a container can use the sign-in its session was given, and for
  most CLIs that's the whole account. Settings says so before signing in.
  Two sessions renewing at once keep the first renewal; a provider that
  allows a refresh token one use may then ask to sign in again.
- An npm CLI, such as Codex's adapter, and one with no Linux build in its
  manifest can't run in a container yet, and UNCLI says so.
- A plugin with a `container:` block needs this UNCLI, so the hub's get
  theirs once it's released.
