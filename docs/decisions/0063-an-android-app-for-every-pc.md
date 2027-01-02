# 0063. An Android app that holds every paired PC

Status: accepted
Date: 2027-01-01

## Context

Each UNCLI serves its own web app (decision 0021). Someone with several PCs
has several apps on their phone, and checks each to follow their work. A
web app can't hold them all: a server only answers its own pages (decision
0022), and a page can't keep a token from its own scripts.

## Decision

- **A native Android app with UNCLI's phone screens inside it** (`android/`,
  Kotlin; its pages are `frontend/src/native`, built into its assets). The
  web apps stay as they are.
- **Android's own code is the paired device**, as the desktop's Go side is
  (decision 0031). It pairs, keeps each token under a key in Android's
  keystore, and makes every request. The pages name a PC and a path, never
  an address, and never see a token. Its requests carry no Origin, so the
  server doesn't change.
- **Each PC has its own store and connection**, side by side in one list,
  rather than one combined backend. There is no "this PC" on a phone, and a
  PC's settings, CLIs, plugins and new sessions are simply that PC's.
- **The pages get the bridge through a WebMessageListener** for the app's
  own origin and main frame only, so an artifact or a tool's view in a frame
  never has it. Their content security policy allows pictures, media and
  frames from the paired PCs and nothing else.
- **Notifications are the same Web Push** the browsers get (decision 0021),
  received through Google Play services with the UnifiedPush libraries: a
  registration per PC, made with that PC's own VAPID key. No Firebase
  project, no relay, no connection kept open.

## Consequences

- The app carries its own copy of the screens, so the app and a PC can be
  on different versions; the protocol check (`/version`) says when they
  don't match.
- Notifications need Google Play services on the phone.
- The app carries UNCLI's version and comes with its releases, as
  `uncli-android-<version>.apk`. It looks there for a newer one and offers
  it; the phone's browser downloads it and Android installs it.
- Releases are signed with one permanent key, kept out of the repo
  (`android/app/build.gradle.kts` says where it's read from). Losing it
  would mean every phone reinstalling and pairing again.
- A change that needs the phone unlocked (decision 0057) uses WebAuthn,
  which is tied to the PC's own address and doesn't work from the app's
  pages. Android's side answers instead (`ScreenLock.kt`): a key for each
  pairing in Android's keystore, which signs once per fingerprint, face or
  PIN, for that PC's address only. The server checks it as it does a
  browser's. It needs Android 11.

## Alternatives

- **A web view per PC.** Less work, but still one app per PC inside another,
  with no single list, and web views have no Web Push.
- **A connection kept open for notifications.** Android stops it in the
  background, and it costs battery.
