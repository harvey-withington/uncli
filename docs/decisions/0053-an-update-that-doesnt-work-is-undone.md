# 0053. An update that doesn't work is undone

Status: accepted (extends 0024 and 0025)
Date: 2026-12-25

## Context

A paired phone can update UNCLI on the PC (0025). If the new version didn't
start, or started but couldn't be reached, nobody could put it right until
they were back at the PC, which can be weeks when working abroad. Harvey
needs the whole of UNCLI on the phone for that reason, and everything else
there depends on the PC staying reachable.

## Decision

- **A running UNCLI says it's up**, in
  `%LocalAppData%\UNCLI\update\ready.json`: its process id, and whether
  paired devices can reach it (Remote access is on over the tailnet, and its
  own server answers the phone's page). It's written once UNCLI has started
  and again when Remote access changes. A copy on a data folder of its own
  (`UNCLI_DATA_DIR`) writes nothing.
- **The install script waits for that.** Before installing it keeps the
  installed program (`update\previous\uncli.exe`) and notes whether it was
  reachable. The new one has 2 minutes to say it's up, and reachable if the
  old one was. A PC that wasn't reachable before isn't held to it.
- **If it doesn't, the script puts the previous one back** and starts it. The
  new one is asked to quit first, then stopped. Why goes in
  `update\went-back.json`: it quit by itself, it never said it was up, or
  devices couldn't reach it. UNCLI shows that, on the phone too
  (`UpdateStatus.wentBack`), and still offers the update.
- **Every install by the script is checked**, so test builds
  (`npm run install-build`) are as well as Update now. A build from before
  this can't say it's up, so it only has to keep running.
- **The data stays as it is.** The database isn't copied or put back, so
  nothing said in between is lost. For that to be safe, a change to the
  database only ever adds to it: the version before must be able to open it.

## Consequences

- Updating from the phone no longer risks losing the PC, short of the PC
  itself going off or losing its connection.
- An update can be undone because the network was down for those 2 minutes.
  It costs trying again.
- It checks that UNCLI starts and can be reached, not that every feature
  works. A version that's up but broken elsewhere stays.
- An installer run by hand isn't checked: someone is at the PC.
- Windows' list of installed apps shows the undone version's number until
  the next install.
