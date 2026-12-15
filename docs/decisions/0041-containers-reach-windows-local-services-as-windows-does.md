# 0041. Containers reach Windows' local services the way Windows does

Status: accepted (extends 0011)
Date: 2026-12-15

## Context

A service can run on Windows for Windows alone. For example, a reverse
proxy can serve `https://arc.example.com` with a certificate from its own
local authority, reached through a hosts-file line pointing that name at
`127.0.0.1`. Windows reaches it. A CLI in a container doesn't, in two ways:

- **The name.** WSL's DNS answers from Windows' hosts file, so the name
  gives `127.0.0.1`. In the container, that address is the container's
  own loopback, so the connection is refused. Windows is the distro's
  default gateway, whose address changes each time WSL restarts.
- **The certificate.** The local authority is trusted in Windows'
  certificate stores, not the distro's, and Node (Claude Code's runtime)
  trusts neither without `NODE_EXTRA_CA_CERTS`.

A container's setup steps could patch either by hand, but only with that
day's gateway, and only for whatever they named. This came up with an
HTTP MCP server on the work PC (2026-12-15).

## Decision

Each time a container's distro starts, before the first session runs
there, UNCLI gives it what Windows knows (`runtime/wsl/hostnet.go`):

- **Names.** Every name Windows' hosts file points at its loopback
  (`127.x`, `::1`), other than localhost's own, goes into a marked block
  of `/etc/hosts` at the distro's current default gateway.
  - `localhost` stays the container's own.
  - WSL writes `/etc/hosts` as the distro starts, so the block is written
    after that, on every start. That way it always has the current
    gateway.
  - `generateHosts` and `/etc/wsl.conf` stay as they are, so the lockdown
    and its checksum are unchanged and no container needs rebuilding.
- **Certificates.** The authorities in the current user's and the
  machine's Root stores are read on Windows and installed as root.
  - They go into `/usr/local/share/ca-certificates`, then
    `update-ca-certificates` runs. This happens only when the set has
    changed.
  - `NODE_EXTRA_CA_CERTS` points at the system bundle for every CLI UNCLI
    starts there, and through `/etc/profile.d` for login shells.
- **Every container.** This includes Isolated. The names and the
  authorities are the machine's, not the user's: Isolated keeps no
  memories, MCP servers or connectors, but it still trusts what the
  machine trusts.

Nothing on Windows is changed: not its hosts file, not its certificates,
not WSL's networking mode for the machine.

## Consequences

- A tool in a container reaches a Windows-local HTTPS service by its own
  name, with its certificate checked. It needs no setup step, no `-k`, no
  `--resolve`, and no step from the user.
- A service has to listen on an address the distro can reach, not only on
  `127.0.0.1`, and Windows' firewall has to let WSL in. As with any
  service reached from WSL, UNCLI doesn't change either.
- Chromium (as Playwright runs it) also resolves through `/etc/hosts`, so
  a setup step that maps these names for it alone is now redundant.
  Chromium keeps its own certificate store, so a step that trusts the
  certificates for it is still needed.
- A name blocked by pointing it at `127.0.0.1` points at Windows in the
  container. There it is refused or answered by whatever Windows serves,
  much as it is on Windows.
