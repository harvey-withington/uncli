# 0042. A container can be restricted to the internet

Status: accepted (extends 0011, 0041)
Date: 2026-12-15

## Context

A container keeps the CLI away from the user's files, Windows programs
and sign-ins. It doesn't keep the CLI off the network. Through WSL, the
CLI reaches everything Windows does:

- **This PC's own services**, such as dev servers, databases and admin
  pages, wherever they accept connections from WSL. These often have no
  login, because only the user is expected to reach them.
- **The local network:** the router, a NAS, other machines, and Tailscale
  peers.

The realistic danger is prompt injection. The CLI reads a page, an issue
or a file with hidden instructions and acts on them. Decision 0041 made
Windows' local services easier to reach, which raised the question (Harvey,
2026-12-15). He asked for a simple option, named "Restrict network to
internet only".

WSL's distros all share one network stack. They have the same address,
the same network namespace and the same firewall. A plain firewall rule
set in a container would cut off every distro on the PC, including
Ubuntu, Docker's and other tools'.

## Decision

- **The setting.** A container profile has `network: internet` or `full`,
  the default. Settings → Containers shows it as a Network row with
  "Restrict network to internet only". Isolated ships with it on, and
  Sandbox with it off.
- **What's refused.** A restricted container's CLI, and everything it
  runs, can't reach:
  - this PC;
  - private networks: 10/8, 172.16/12 and 192.168/16;
  - shared addresses, 100.64/10, which Tailscale uses;
  - link-local addresses, multicast and the other reserved ranges, with
    their IPv6 counterparts.

  It keeps the internet, DNS to the distro's name servers, and its own
  loopback, so its own servers still work.
- **Scoped by group.** The rules are in UNCLI's own iptables chain, and
  `OUTPUT` sends to that chain only the traffic of processes in UNCLI's
  group (`uncli-net`, gid 61190, matched with `--suppl-groups`). The
  container's `uncli` user joins the group when the container is
  restricted, and leaves it when it isn't.
  - The CLI isn't root, so it can't leave the group, and a user namespace
    keeps the group too.
  - Every process the CLI starts inherits the group.
  - Other distros, and unrestricted containers, have no member in the
    group, so they're untouched.
- **At every start.** Before each CLI start, root in the container does
  three things. It installs iptables the first time. It replaces the
  chain in one step, so the rules are never missing while it does. It
  makes sure `OUTPUT` sends the group through the chain. Only then does
  the user join the group.
  - Running at every start puts right a changed setting, a WSL restart
    or another tool's flushed firewall at the next session.
  - It applies from the next session, like the share settings, and needs
    no rebuild.
- **It fails closed.** If the restriction can't be set up, the session
  doesn't start.
- **Decision 0041 adjusts.** A restricted container gets the
  authorities Windows trusts, but not Windows' loopback names, which
  would point at a refused address.
- **The model is told.** The session's briefing says the network reaches
  the internet only, so the CLI doesn't keep trying.

## Consequences

- A tricked CLI in a restricted container can't reach this PC's services
  or the local network, while installs, web fetches and cloud APIs still
  work.
- The CLI's approvals and the container's mounts are unaffected: they go
  through wsl.exe's own channels, not the network.
- The rules stay in WSL's shared firewall until WSL restarts. They match
  only UNCLI's group, so they don't affect anything else.
- An MCP server on the local network, or a service on Windows, isn't
  reachable from a restricted container. That's the point; such a
  container shouldn't be restricted.
- With WSL's mirrored networking, a machine-wide setting UNCLI doesn't
  change, the loopback is Windows' own. Services Windows keeps on
  `127.0.0.1` would then stay reachable. In WSL's default NAT mode they
  aren't.
