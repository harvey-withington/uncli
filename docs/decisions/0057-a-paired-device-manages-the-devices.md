# 0057. A paired device manages the devices, once unlocked

Status: accepted (widens 0021, 0022 and 0054)
Date: 2026-12-25

## Context

Pairing a device, revoking one and turning Remote access off stayed at the
PC (0022). Someone away for weeks can't pair a new phone, or shut out one
they've lost. But these changes decide who can reach the PC, and a paired
phone picked up while open, or a copied token, shouldn't be able to make
them.

## Decision

- **On a paired device's list:** the devices, pairing another, revoking one,
  and turning Remote access off. Turning it on, and its port, stay at the PC:
  the first can't be reached, and the second would cut the phone off from the
  address it was paired at.
- **The device that shows a pairing code answers for it.** It's asked "Allow
  <name>?", and so is the PC; whichever answers first settles it. No other
  device is asked, or can answer.
- **These changes, and enabling a plugin, need the device's screen lock**:
  its owner's fingerprint, face or PIN, through WebAuthn. The server checks
  the signature against its own challenge, page and address, so the page
  can't skip it. An unlock lasts 5 minutes, for that device only. Looking,
  and refusing a device, need none.
- **The key is made the first time it's asked for**, and can't be replaced:
  a device that lost it pairs again. The PC and the other devices are told.
- **The verification is UNCLI's own**, on Go's standard library. It takes one
  kind of key from one kind of authenticator and asks for no attestation,
  which leaves little of WebAuthn to get wrong and no dependency to follow.
- **Each device records which one let it in.** Revoking one offers to revoke
  those it let in too, and those they let in, but never the device asking.
- **The PC says what was changed and by which device**, and so do the paired
  devices' notifications, since the PC's screen may be a long way away.
- **A host's own page** (0027) gets none of it.

## Consequences

- A new phone can be paired, and a lost one shut out, from anywhere.
- A phone without a screen lock, or a browser without WebAuthn, can't make
  these changes, and says why.
- A device whose screen lock was never set up could have it set up by
  whoever holds it. The notifications say so, and revoking it stays the
  answer.
- If the PC's Tailscale name changes, a device's key no longer fits, and it
  pairs again, as it has to anyway.
