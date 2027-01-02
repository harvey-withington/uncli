# Changelog

What changed in each release of UNCLI, newest first. The release workflow
publishes a version's section as its release notes, so each heading is
`## <version>` exactly as tagged, without the v.

## Unreleased

- **Sign in to an MCP server from your phone or tablet.** The browser used to end on a page that couldn't load, and the server stayed signed out. Now it comes back to UNCLI on your PC, which finishes the sign-in and says so. Where a server doesn't allow that, the MCP servers list tells you to copy the page's address and has the box to paste it ready.
- **Sign out no longer does nothing.** For an MCP server that has no sign-in (a program on your PC, or one reached with a fixed key), Sign out is now greyed out and says why.

## 0.34.0-alpha

All your PCs in one Android app.

- **An Android app for all your PCs.** Pair it with each PC and every session is in one list, with notifications that open the right one. Pairing a device or enabling a plugin asks for the phone's fingerprint, face or PIN. It says when there's a newer version. The web apps stay as they were.
  - **To install it,** open this page on your phone, download `uncli-android-0.34.0-alpha.apk` and open it. It needs Android 10 or newer (11 for changes that ask for the phone's unlock), with Google Play services.
  - **It's an early version**, and not from the Play Store, so Google Play Protect may offer to scan it first.
- **Session names and dates are readable on a phone.** Rename, Archive and Delete covered them in the list. They're now behind a ⋯ on each session.
- **Unpairing a phone takes it off the PC's list too.** The PC used to keep listing it until you revoked it there.

## 0.33.0-alpha

Notifications that reach your phone, and downloads of any file your sessions make.

- **Download any file from a session's folder.** The File tab finds files of every kind, not only those it can show, and a search also looks in build folders. So you can build an Android app on your PC, then find it on your phone (search "apk"), download it and install it.
- **Notifications reach your phone when you've left UNCLI open on a PC.** A session left showing in front counted as being read, even with the screen locked or from another PC's window, so nothing was sent when it finished. Now UNCLI counts you as away after two minutes without using its window, or as soon as it's not in front.
- **No more "constraint failed (1555)".** With UNCLI open in several places, each summarised an answer as it finished, and saving them at the same moment failed. Now they share one summary, which also uses less of your plan.
- **Two sessions can start at the same moment.** On a CLI that keeps its settings in a file UNCLI writes (Gemini and Grok among them), one of the two could fail because the other had the file open.
- **Right-click to cut, copy and paste.** Right-click selected text or a text box in the desktop app for a small menu. Before, nothing opened.
- **Each PC's app has its own icon on your phone.** UNCLI installed from several PCs looked the same on the home screen. Now each has a colour and the PC's initial, and its notifications show them too. Choose the colour in Settings → Remote access. An app already on your phone may need removing and installing again to show it.
- **Go straight to the prompt level you want.** An arrow beside "Prompt me" lists Always, When unsafe and Never. Clicking the button still moves to the next.
- **Switching to Never no longer allows what's already waiting.** You could allow a command just by clicking past Never on the way to Always. Now it stays until you answer it, and only the next ones run by themselves. To have it as it was, turn on "Switching to Never also allows what's waiting" in Settings → Safe and unsafe. Apps that embed UNCLI have `Preferences.NeverAllowsWaiting`.
- **Messages fit a phone's screen.** A long one ran to the left edge; it now has the same margin on both sides.
- **Newer CLIs.** The Antigravity CLI 1.6.7 (Claude Code 2.1.358 is still the latest), and in the plugin hub Codex 2.18.0, Copilot 1.0.129, Cursor 2026.12.29, Gemini 0.74.1, goose 1.64.0, Grok 1.0.122, Kilo 7.11.3, OpenCode 2.7.0, Qwen Code 0.36.0 and Cline 3.0.77. Of the plugins, Copilot and OpenCode were tried in real chats; the others were only checked to download, start and say they're signed out.

## 0.32.0-alpha

Questions you can fold away, and one set of controls for apps that embed UNCLI.

- **Fold a question away to read the page behind it.** Click the top line of a question, plan, approval or other request to shrink it to that line; click again and it's back, with whatever you'd filled in.
- **"Updating", not "not installed",** while UNCLI downloads a CLI's new version after an update of its own.
- **For apps that embed UNCLI:**
  - **Preferences from the app.** `Options.Preferences` and `core.SetPreferences` set the quick-task and decision models, what happens to unknown commands, the prompt cache, automatic summaries, Smart Bookmark and MCP apps. Pages still can't change them.
  - **Quick tasks follow the session.** They run on its own CLI, on a light model where it has one. They used to run on Claude Code, even where it wasn't set up.
  - **CLIs update with the app.** A new version of the app that pins newer CLIs downloads the ones already set up, unless `KeepCLIs` is set. `core.SetCLIVersion` chooses a version.
  - **Knowing when to restart.** `core.Busy()` lists the sessions working or waiting for the user, and `core.ResumeCutOff()` carries on what a restart cut off.
  - `core.Providers()` says which models are light, each CLI's version, and whether its sessions get the app's own tools.
  - **Tasks without a page.** `core.RunTask` gives a CLI a prompt and returns its answer, or JSON that fits a schema, with the model, tokens and cost. Limit its time, its tool calls and, on Claude Code, its cost.
  - **Turn off a CLI's own tools.** `Options.ToolLimits`, or a task's `Tools`, keeps a session from the web, the shell, changing files, reading outside its folder, or starting agents, whatever the user has allowed. Claude Code and the Antigravity CLI keep all five; on a CLI not known to keep one, the session doesn't start unless the app accepts a best effort.
  - **One thing's chats.** What a session is for (`meta`) is kept through restarts. `core.Sessions` lists by it, `core.DeleteSession` deletes, and `<uncli-session-list meta="…">` shows only those.
  - **What each turn used.** `Options.OnTurnEnd` gives each turn's model, tokens, cost and how it ended.
  - **Setup for the right CLI.** `<uncli-chat>` shows the setup steps for the CLI its session runs on, or its new `provider` attribute asks for, and says when it's ready (`uncli-set-up`). They used to be for Claude Code only, and to hold up chats on other CLIs. `ComputerName` says which computer is being set up.
- **A session deleted on one device goes from the others at once.** It used to stay in their lists until they reconnected.

## 0.31.0-alpha

Settings that fold, the files with changes a click away, and quick tasks on any CLI.

- **Settings at a glance.** Each section in Settings folds to one line saying what's set, on the PC and the phone; click it to open it. Buttons that stay at the top expand or collapse them all, and choose whether one section is open at a time or as many as you like, which UNCLI remembers. One at a time, each tab starts with its first section open.
- **Open or copy a session's folder from its header.** Click the path under the title to open the folder, or the button beside it to copy the path. Open folder also says when the folder is gone, where Windows opened a different one.
- **An update no longer stops when its log is in use** by another program, such as a virus scanner.
- **See which files have changes.** The count of uncommitted files beside the branch drops down a list of them, each marked new, edited or deleted, with buttons to watch it, open it or show it in its folder (on the phone, download it). It names the first 20.
- **Quick tasks on any CLI.** Page summaries and command checks can run on the Antigravity CLI and every plugin; choosing anything but Claude Code gave an error. The model list now shows the chosen CLI's own models.
- **Explain uses the session's own CLI,** with that CLI's models to choose from. It used to run on Claude Code whichever CLI the session was on.
- **Preferences save again after a CLI is uninstalled.** They didn't when quick tasks had been set to use it.
- **On the phone, what opens from a session's header stays on the screen.** It could run off the right edge.

## 0.30.0-alpha

Uninstall plugins, an easier phone, and an app's own rules always applied with the Antigravity CLI.

- **An app's own tools are always recognised with the Antigravity CLI.** It sometimes gives a tool a different name, and UNCLI then didn't know whose it was, so the app's rules weren't applied and you could be asked to approve a call the app would have refused. Both names now count as the same tool. One UNCLI can't place for certain always asks you, even when you've chosen never to be prompted.
- **The Antigravity CLI says why a call was refused.** Its reply could be blank after you or the app refused something. The model is now told the reason and answers.
- **For apps that embed UNCLI:** `MCPServer.Tools` (optional) lists a server's tools, to tell servers with similar names apart.
- **Uninstall a plugin where you installed it.** Settings → Plugins has an Uninstall button on each installed plugin, on the PC and the phone; before, there was only a faint Remove at the bottom of the plugin's own section. It now deletes the CLI the plugin downloaded too. Its sessions keep their pages, and its sign-in is left as it is.
- **Settings from anywhere on the phone.** A session's header has a Settings button, so you no longer leave the chat to get there, and Back returns you to it.
- **More room for a session's title on the phone.** The header's buttons sit closer together.
- **Readable approvals on the phone.** Settings → Approvals shows each command or tool's name in full, on its own line above its choices.
- **One button for the phone's side panel.** The panel opens under the header, so the button that opens it stays in its place and closes it too, as on the desktop.

## 0.29.0-alpha

The whole of UNCLI on your phone, any CLI in containers, signing in to every CLI from anywhere, and pictures, sound and video in the File tab.

- **Pictures, sound and video play in UNCLI.** The File tab now shows them beside your text files, so when the AI makes or downloads an image, a song or a clip into the session's folder, you can see or hear it there: PNG, JPEG, GIF, WebP, AVIF, MP3, WAV, M4A, AAC, Ogg, Opus, FLAC, MP4, WebM and MOV. The Artifacts tab plays sound and video too. Files of any size work, on the PC, the phone and a paired server's sessions, and one that changes is shown again. Clicking one in a page's file list opens it on the File tab, no longer in your code editor.
- **Zoom into a picture.** Pinch or double-tap it on a phone; on the PC, use the wheel, double-click or the + and - keys. Drag to move around, and use the buttons to fit it, see it at its actual size or give it the whole screen. The page itself no longer zooms instead.
- **Turning the phone keeps what's open.** Held sideways, a large phone gets the tablet layout, and the open session was built again: a full-screen video closed. It now plays on.
- **An update that doesn't work is undone.** After an update, UNCLI has to show that it's running, and that your paired devices can reach it if they could before. If it can't within 2 minutes, the PC goes back to the version before by itself and tells you why, so updating from your phone no longer risks losing the PC.
- **Fix a CLI or a plugin from your phone.** The phone's Settings now has the PC's AI Providers and Plugins: install a CLI, change its version or go back to the tested one, and install, update, enable and remove plugins from the hub. The PC says which device made each change, and a download carries on if the phone goes to sleep.
- **Containers on your phone.** The phone's Settings has the PC's Containers tab: build, rebuild, edit, copy, remove and stop containers, or import a project's, and sign each CLI in for them under AI Providers. New session on the phone offers a project's containers too. The PC says which device did what. Only turning on WSL is still done at the PC, since Windows asks for administrator rights there.
- **Sign in to any CLI from your phone.** Gemini, goose, Cline, Kilo, OpenCode and Qwen sign in only in a terminal, which used to mean going to the PC. Their terminal now shows on the phone, with buttons for the keys a phone lacks and for the link to open. Only the phone that opened it can see it. On macOS and Linux, UNCLI's own window shows it too.
- **Manage your devices from your phone.** The phone's Settings → Remote access has the PC's list of paired devices. Pair another by showing its code on the phone, revoke one (and the devices it let in), or turn Remote access off. These, and enabling a plugin, ask for the phone's fingerprint, face or PIN first, and the PC and your other devices say what was changed.
- **All of the PC's settings on your phone.** The phone's Settings now has every tab the desktop has. New there: Approvals (the safe list and the decision model), the editor, quick tasks, the PC's notifications and start-up, the conversation cache, and the servers the PC is paired with. Changing the editor's command, the decision model or its key, or pairing the PC with a server asks for the phone's screen lock first, and the PC says which device changed what.
- **Open and download a session's files from your phone.** Tap a file an answer changed or links to: text shows on the File tab, and pictures, PDFs and the rest open in the browser. Any of them can be downloaded, and Open folder lists the session's files. It works the same on the desktop for a paired server's sessions.
- **Gemini says why it won't start, instead of asking you to sign in again.** Google no longer lets personal accounts use the Gemini CLI: it accepts the sign-in, then refuses it. The chat now gives a CLI's own reason when a sign-in that's there is refused. The Gemini CLI still works with a Gemini API key or a Google Cloud project; for a personal account, use the Antigravity CLI.
- **Gemini, Qwen and Cline no longer update themselves.** UNCLI runs the version it has checked, but signing in to Gemini in a terminal also installed the newest one for the whole PC. Update the plugins under Settings → Plugins.
- **Browse for a container's folder.** The container editor has a button to choose a folder to share, instead of only typing its path.
- **The phone shows a session's git branch**, beside the time under its title, as the desktop does after its folder.
- **Uncommitted changes show beside the branch.** A session's header says how many files in its repository have changes that aren't committed ("3 changed"), on the PC and the phone. It's counted while you have the session open.
- **The latest Antigravity CLI.** UNCLI was stuck on the Antigravity CLI 1.5.23, since newer ones let a tool call run when UNCLI's check of it failed. UNCLI now talks to it the way it talks to Grok (the Agent Client Protocol), where a call waits for your answer and runs only if you allow it, so it moves to 1.6.4. Sessions work as before: approvals, MCP servers, instructions, plan mode, attachments and resuming.
- **Choosing a file in an artifact no longer closes UNCLI.** An artifact or a tool's view can have a button that picks a file. On Windows, closing that file dialog, with a file or without, could end UNCLI without a word. New Session's folder dialog wasn't affected.
- **A CLI that isn't signed in says where to sign in.** With a CLI UNCLI took for signed in, such as an older Gemini CLI plugin's, a chat failed with no way on and Settings showed no way to sign in. The chat now has a button to its sign-in in Settings, and Settings → AI Providers always offers signing in, again too.
- **Plugin updates show with the plugin.** A provider plugin with a newer version in the hub says so in its own section under AI Providers, with an Update button, not only in the hub's list.
- **OpenCode asks before it acts.** The OpenCode plugin wrote files and ran commands without asking, whatever the session's prompt level. It now asks UNCLI about each one. If you use it, update it under Settings → Plugins.
- **Antigravity, Codex, Copilot, Cursor and Grok sign in inside UNCLI, from your phone too.** Settings only offered them a terminal, and a phone could sign in to nothing but Claude Code. Each now shows its link, with a code to paste back or to approve, in Settings, on a chat that failed on its sign-in, and in the phone's Settings → AI Providers. The PC says which device signed in. Gemini, goose, Cline, Kilo, OpenCode and Qwen need a terminal (see below). Codex also couldn't start on a PC where it had never run.
- **Every CLI gets its session's instructions.** A Chat or Co-work session on a plugin's CLI was never told how to behave in one, such as where to put the documents it makes. It's now told with the first message.
- **goose says when it needs setting up**, with the way to its sign-in, instead of an internal error.
- **A CLI that never answers is checked.** Signed out, Kilo Code says nothing at all, so a chat waited for good. When a CLI is silent for a minute, UNCLI checks that it's signed in, and if not, ends the turn with the way to sign in.
- **Containers run any CLI.** They only ran Claude Code. The Antigravity CLI runs in them now too, and so can any plugin whose CLI has a Linux build and says it can. Each signs in once for every container, under Settings → AI Providers, apart from its sign-in on the PC. New session lists your containers whichever CLI you choose, and says why when one can't run it.
- **Ubuntu containers.** Most CLIs have no build for Alpine Linux, so there's now a Sandbox and an Isolated on Ubuntu 26.04, and new containers start on it. The Alpine ones are still there, marked as such, and their sessions carry on unchanged. Each container names the CLIs it can't run.
- **Copy a container.** The copy button beside a container starts a new one with the same packages, setup steps and shares. Choose another Linux and UNCLI renames the packages it knows by another name there.
- **A new CLI version needs no container rebuild.** Every container shares one copy of each CLI, kept outside them, and older Linux copies are removed.
- **Claude Code 2.1.358** (was 2.1.354).

## 0.28.0-alpha

Audio and video attachments on the Antigravity CLI, files dropped anywhere on a chat, and each CLI offered only the files it takes.

- **Audio and video attachments on the Antigravity CLI.** Attach an mp3, wav, m4a, ogg, opus or flac recording, or an mp4, mov or webm video, up to 32 MB, and the model listens to it or watches it. Google's models take them; the CLI's Claude models can't, and say so. Claude Code takes neither, so there the file is refused with the reason.
- **Each CLI says exactly which files it takes.** The file picker, a drop and a paste go by the session's CLI, and a file it can't take is refused with the reason before you send, not after. A plugin lists its types under `attachments` in its manifest; `images` and `documents` still work as shorthand.
- **Drop files anywhere on a chat in a browser or an embedding app.** Dropping a file there opened it in the browser instead; now it attaches, wherever on the chat it lands. The file picker offers the types the session's CLI takes, and a file that can't be attached no longer says its path was added when it wasn't.

## 0.27.0-alpha

MCP servers' tools can show their results as cards, the Antigravity CLI signs in to MCP servers, and a newer Claude Code.

- **MCP Apps: tools can show their results as cards.** An MCP server's tool can come with a view of its result, such as a weather card with a Refresh button, as the MCP Apps extension allows. UNCLI now shows it under the answer, on the phone too. The view runs sandboxed, so it can't reach UNCLI or your files, and it can only reach the web where its server says it needs to. Its buttons call its own server's tools through the same approvals as the model's tool calls, and it can open a web link or ask a follow-up in the chat. It matches UNCLI's light or dark theme. It works with Claude Code; other CLIs' tools answer as before. If a view misbehaves, Settings → AI Providers → MCP Apps turns views off, and tools answer as they did before.
- **Antigravity sessions can sign in to MCP servers.** The Antigravity CLI only signs in to an MCP server in its own window, so a server that needs it (BRUV's board tools, say) was left out of its sessions without a word. UNCLI now does the sign-in for it: an Antigravity session's MCP servers are listed with their status, Sign in opens the server's page in your browser and comes back to UNCLI, and the CLI gets the token with your next message. Nothing secret goes in its config, and the sign-in is renewed before it runs out. Sign out, Reconnect and Turn off work too.
- **Antigravity Chats get your MCP servers.** A Chat on the Antigravity CLI left out the MCP servers you added to it, though a Chat on Claude Code shares yours by default. It now shares them too, and its "Can use of yours" choice offers them.
- **A session whose folder has gone says so.** Starting one whose folder was moved, renamed or deleted (or is on another PC) failed with "fork/exec …: The directory name is invalid", which named the CLI; it now names the folder.
- **Each background task says what it's doing.** With more than one task running in the background (sub-agents, shells), the session only said how many. Its header now lists each by what it's doing, and the badge in the session list says how many, with the list on hover.
- **Every note can be closed.** A note holding a long path or link, such as that one, pushed its close button off the window; the text now wraps.
- **When each session was last messaged.** The session list and the session's header show the time of its last message: the time today, the weekday this week, then the date, with the full date and time on hover.
- **A paired server's sessions show after a restart.** When UNCLI started while a paired server was still connecting, or the server was slow to answer, its sessions could be missing from the list until UNCLI was restarted again. Now the list is fetched again as soon as the server is reachable.
- **A CLI that changed itself isn't run.** UNCLI now checks each CLI's binary against the checksum it recorded when it installed it, before running it. One that has changed, such as a CLI that updated itself, isn't run as the pinned version: UNCLI downloads the pinned one again. An Antigravity CLI that had updated itself to 1.6.1, which lets tool calls past a failed approval check, was found running as 1.5.23.
- **CLI versions.** UNCLI now runs Claude Code 2.1.354 (was 2.1.352). The Antigravity CLI stays at 1.5.23: 1.6.1, its latest, still lets a tool call through when UNCLI's hook fails.

## 0.26.0-alpha

Every CLI takes attachments, plugin providers use the model you pick, and an app's own MCP servers come once and stay the app's.

- **Plugin providers say they take an app's own tools.** The plugin hub's providers all talk to UNCLI over ACP, which already gave them a session's MCP servers as it starts. Each now says so in its capabilities (`hostTools`), so an app that embeds UNCLI can offer its own tools on them. Cline doesn't take MCP servers over HTTP, as an app's are, and says so.
- **The Antigravity CLI and plugin providers take attachments.** Images and PDFs reach the Antigravity CLI, whose input takes only text, as files it reads itself: UNCLI saves each in the session's folder and lists them after the question, and the model reads them with its own tools (a name with spaces too). Plugin providers that talk ACP get images as image blocks and other files as embedded documents where the agent takes them, and a link to the saved file where it doesn't (Grok, which takes no images). A text file still goes in the message.
- **An app's own MCP server comes once, and stays the app's.** When the user has added an embedding app's MCP server to their own CLI too, the app's sessions leave the user's copy out, so the model doesn't see the same tools twice, and the copy with the session's token and the app's approval policy is the one used. The app decides which of the user's servers its own replace, by URL (`MCPServer.Replaces`), and the MCP servers list shows the user's copy greyed out with the app's reason (`ReplacedReason`). The app's own servers say "from this chat's app" and can't be turned off or signed out of there (Reconnect where the app allows it), and a Turn off saved for that name no longer applies to them.
- **Plugin providers use the model you pick.** Agents that take no `--model` (Codex, goose, Kilo, OpenCode, Cline) ignored the model chosen in UNCLI. It's now set over ACP as the session starts, and a switch mid-session happens without restarting the agent, for every agent that offers a choice of models.
- **CLI versions.** Claude Code stays at 2.1.352, its latest. The Antigravity CLI stays at 1.5.23: 1.6.0, still its latest, lets a tool call through when UNCLI's hook fails.

## 0.25.0-alpha

Apps that embed UNCLI can give their tools to the Antigravity CLI too, and a newer Claude Code.

- **Claude Code 2.1.352.** UNCLI now runs Claude Code 2.1.352. The Antigravity CLI stays at 1.5.23: 1.6.0, its latest, lets a tool call through when UNCLI's hook fails, as 1.5.32 did.
- **Apps that embed UNCLI can give their tools to the Antigravity CLI too.** An app's own MCP servers (BRUV's board tools, say) reached only Claude Code. They now reach the Antigravity CLI too, each session getting only its own servers and token, and the app's approvals for its tools apply as they do for Claude Code. A profile's MCP servers reach it as well, and ACP agents get a session's servers when they say they take them. Each provider's capabilities say whether it gets them (`hostTools`). Cards for the Antigravity CLI's MCP tools now name the tool and show its arguments, as Claude Code's do.
- **`@goodegg/uncli-client` runs under Node.** Its built files named their imports without `.js`, so they loaded through a bundler but failed under Node's own ES modules, such as a host's server or its tests under vitest. They now name them in full.
- **The Settings button shows UNCLI's version.** The bottom of the sidebar showed the Claude Code version beside the Settings button, which made little sense for an app that runs several CLIs. It now shows UNCLI's own version. Each CLI's version is still under Settings → AI Providers.

## 0.24.0-alpha

MCP servers that ask you things while their tools run.

- **MCP servers can ask you things.** An MCP server's tool can now ask you for something while it runs, as MCP allows: a form to fill in (text, numbers, yes or no, choices) or a link to open, to sign in or confirm something, say. It shows as a card like an approval, on the phone too, at every prompt level, and the tool carries on with your answer once you Send, Open link, Decline or dismiss it. Once you open a link, the card says it's waiting for you to finish there, and goes when the server says you have. A card goes by itself when the server no longer needs the answer, for example if you decided on its site instead. Before, UNCLI never answered, so the tool and the turn waited forever, with the tool shown as still running. Stopping the turn, or Unattended, cancels what's asked.

## 0.23.0-alpha

Background tasks that wait for your approval come back, a collapsed header that says when work goes on in the background, and a newer Claude Code.

- **UNCLI's core for Go, by version.** A Go program that embeds UNCLI can now add it at a release's version, `go get github.com/harvey-withington/uncli/app@v0.23.0-alpha`, rather than a commit's pseudo-version. Each release tags the Go module at the same version as the npm packages, so upgrade them together. See [Embedding UNCLI](docs/EMBEDDING.md).
- **Fixed: a background task that needed your approval could wait forever.** If an agent working in the background asked to run something just before the turn that started it ended, its approval card disappeared with the turn, and nothing ever answered it. The session then looked finished while the task waited for good, and the agent never came back. Now the card stays, the session shows it's waiting for you, and your answer lets the task carry on.
- **A collapsed header still says when work goes on in the background.** With the header (or, on the phone, the question) collapsed, the line saying a task is still running was hidden, so on the phone you had to go back to the session list to see it. Now "in the background", with a spinner, shows beside the session's status in the header, as it does in the list.
- **A tool call that ran as "only reads" says whose word that is.** An MCP tool that UNCLI let run because its server marks it read-only now says "ran: its server says it only reads", and one the decision model judged says which model judged it. "Ran: only reads" is kept for what UNCLI itself knows only reads. A tool whose server says nothing about it is still never taken as only reading.
- **Newer Claude Code.** UNCLI now runs Claude Code 2.1.351 (was 2.1.346), downloaded and checked as before. The Antigravity CLI stays at 1.5.23: 1.5.32 is out, but like 1.5.30 it lets a tool call go ahead when UNCLI's approval check fails (crashes, takes too long or answers nonsense), where 1.5.23 blocks it. It stays unpinned until that's fixed.

## 0.22.0-alpha

Containers that reach Windows' own HTTPS services, and containers kept to the internet.

- **Containers reach Windows' local HTTPS services.** Some services, often behind a local proxy such as Caddy, are reached on Windows through a hosts-file name and a locally trusted certificate. A container's tools now reach them by the same name, with the certificate checked, Claude Code's HTTP MCP servers included. Each time a container starts, UNCLI points those names at Windows (wherever WSL has put it that time) and adds the authorities Windows trusts. Nothing on Windows is changed, no container needs rebuilding, and there's nothing to set up. Before, the connection was refused, or the certificate wasn't trusted. The service must listen on more than 127.0.0.1, and Windows' firewall must let WSL in.
- **Restrict a container's network to the internet only.** A new option in Settings → Containers, under Network. It blocks this PC and your local network (home, office, Tailscale) for that container's CLI and everything it runs, so a CLI that's been tricked by something it read can't reach your other services. Installs, web fetches and cloud services still work. It applies from the container's next session, with no rebuild. If the restriction can't be put in place, the session doesn't start rather than run open. Other WSL distros and your other containers aren't affected. The built-in Isolated container now has it on.

## 0.21.0-alpha

The plugin hub, screenplays, UNCLI's chat on npm for your own web apps, and a newer Claude Code.

- **Make a session's folder while choosing it.** New session's Choose… now opens UNCLI's own folder browser on the desktop too, as on the phone. There, New folder makes an empty folder and opens it. A folder set up as a folder template (Folder Templates 2.0, as BRUV uses) has Apply template beside its name. It asks for the template's values (a project's name, say), makes the new folder and opens it, ready to use.
- **The plugin hub.** Settings → Plugins lists the community's provider plugins from [uncli-cli-plugins](https://github.com/harvey-withington/uncli-cli-plugins). Each shows whether people have reported it working, and installs with one click, disabled until you enable it. Ten to start: Codex, GitHub Copilot CLI, Gemini CLI, Grok Build, OpenCode, Kilo Code, goose, Cursor Agent, Qwen Code and Cline. Check for new plugins finds one you added by hand, without restarting. Each installed plugin, in its section under AI Providers, has It works and It doesn't work to report how it went, Share to the hub to send it in, and Remove.
- **Plugins can install from archives and npm.** A plugin's CLI can come as a zip or tar.gz, or as an npm package run with UNCLI's own Node, every package pinned by a lockfile, with no install scripts.
- **A plugin's models can be chosen** when its CLI lists them only as a conversation starts: the models a session reports are kept for New session and the model picker.
- **Fixed: a session whose CLI couldn't start a conversation no longer sits at Starting**, refusing every message. A provider that isn't signed in says so and how to sign in, and the next message starts its CLI afresh.
- **Screenplays.** A Fountain file (`.fountain`) shows as a formatted screenplay: in the File tab, in the Artifacts tab, and wherever a reply or a Markdown file holds a `fountain` code block. That means the title page, scene headings, characters, parentheticals and dialogue at their usual indents, transitions, dual dialogue side by side, and your sections, synopses and notes shown faintly. A button shows the Fountain source instead.
- **UNCLI's chat on npm.** The packages for showing UNCLI's chat in your own web app are now on npm, renamed `@goodegg/uncli-chat` and `@goodegg/uncli-client` (they were `@uncli/…`, only as tarballs). `npm install @goodegg/uncli-chat` gives you the `<uncli-chat>` and `<uncli-session-list>` elements for any stack, and each release publishes them at its version. See [Embedding UNCLI](docs/EMBEDDING.md).
- **Newer Claude Code.** UNCLI now runs Claude Code 2.1.346 (was 2.1.337), downloaded and checked as before. The Antigravity CLI stays at 1.5.23: 1.5.30 is out, but it lets a tool call go ahead when UNCLI's approval check fails (crashes, takes too long or answers nonsense), where 1.5.23 blocks it. It stays unpinned until that's fixed.

## 0.20.0-alpha

Long sessions load on the phone again, a session says when its pages are still loading, and a newer Claude Code.

- **A long session's history loads on the phone again.** A session whose turns use a lot of tools could show nothing on the phone (or another PC) while it worked: every tool it used sent its whole page again, megabytes for a long turn, and the phone fell further behind each time. A page now sends only the part of its trace that changed, the history comes compressed (about a quarter of the size), and opening a session that was busy elsewhere loads all its pages, not just the one in progress. While the pages load, the session (on the phone and the desktop) says "Loading this session's pages…" with a spinner instead of looking empty, as if it had been deleted, and if they can't load it says why, with Try again.
- **Newer Claude Code.** UNCLI now runs Claude Code 2.1.337 (was 2.1.335), downloaded and checked as before. The Antigravity CLI stays at 1.5.23 for this release: 1.5.25 is out, and moves in the next release once its recordings are made.

## 0.19.0-alpha

Sessions in containers get more room to work: more folders, a fresh copy of the container to themselves, and, for any session in a git repository, a worktree of its own.

- **A fresh copy of a container for a session.** Sessions in one container share it: what one installs, and the folders one is given, the others have too. New session now offers "Give it a fresh copy of the container" under Run in: the session gets a copy of the container to itself, made when it first starts (about ten seconds), so what it installs or changes there and the folders it's given are its own. The copy lasts until the session is archived or deleted; a restored session starts from a fresh one, with its conversation kept. Building a container now ends by keeping a snapshot to copy from (one built earlier gets its snapshot the first time a copy is wanted), and Settings → Containers says how many sessions have a copy and the disk they take.
- **Work in a git worktree.** New session can give a session a checkout of its own: once the folder is in a git repository, tick "Work in a new git worktree" and name a branch. UNCLI makes the worktree in its data folder (on a new branch from what's checked out, or on the branch if it exists) and starts the session there, so your own checkout stays as it is and two sessions can work on one repository without getting in each other's way. It works on this computer and in containers. The session's header says which repository it's a worktree of. Deleting the session keeps the worktree unless you tick "Also remove its git worktree"; the branch is always kept, and a worktree with uncommitted changes isn't removed.
- **More folders for a session in a container.** A container sees only the folders it's given, so working across two projects (rebuilding an app with the old one open for reference, say) used to mean a container of its own that listed the other folder. New session now has More folders under Run in: add any folders the session should see beside its own, each read-only unless you set it to Read and write. The AI is told where they are, and the session's header says how many it has, with the list on hover. Folders that would undo a container's isolation (a whole drive, your user profile, where sign-ins are kept) are refused, as they are in a container's own settings.

## 0.18.0-alpha

Containers can no longer put windows on your desktop, and signing in for containers waits for a build to finish. Rebuild your containers after updating (Settings → Containers).

- **Containers can't put windows on your desktop.** WSL gives every Linux it runs a bridge to the Windows desktop and the PC's sound, and UNCLI's containers had it too: a program in a container could open a window on your screen, as a browser did when signing in for containers on a container that had one. Containers now remove that bridge as they start, and a build fails if it's still there. Settings → Containers asks you to rebuild each container; until you do, UNCLI removes the bridge whenever it starts a session or a sign-in there. Your own WSL distros are untouched.
- **Sign in for containers waits for a build.** Signing in while a container was being rebuilt failed with "The CLI didn't offer a sign-in link", because the container existed before the CLI was in it. The sign-in buttons are now disabled until a container is ready, saying which one they wait for, and a sign-in uses a container that isn't being built.

## 0.17.0-alpha

New CLI versions download by themselves after an update, Antigravity sessions survive Google retiring their model, Sign in for containers works again, and newer CLIs.

- **An update that moves to a new CLI version downloads it by itself.** UNCLI used to restart after such an update and wait for someone at the PC to click Download, so an update made from the phone left UNCLI unusable until you were back. Now, if you'd already set that CLI up, UNCLI downloads the new version as it starts, checked against its published checksum as before, and keeps your sign-in. A CLI you pinned to another version yourself, or run from your own copy, is left alone.
- **Updating from the phone says what could go wrong.** Update now's question on the phone (or another PC) now adds that if anything at the PC waits for you (Windows asking for permission, a sign-in that has expired), UNCLI can't be used remotely until you're back.
- Selected text is much easier to see, in the message box, answers and everywhere else, in both light and dark.
- Sign out on a claude.ai connector (Gmail, Google Drive and the like) failed with "Cannot clear auth for server type "claudeai-proxy"": those are signed in and out in your Claude account's settings, not by the CLI. Their Sign out is now greyed out, saying where to disconnect them; Turn off still works.
- Signing in for containers (Settings → AI Providers) failed with "The CLI didn't offer a sign-in link" since 0.15.0-alpha: Claude Code 2.1.332 links to its sign-in page on claude.ai rather than claude.com, which UNCLI didn't look for. Both are found now.
- **Antigravity sessions on a retired model work again.** Google replaced the Antigravity CLI's Gemini 3.8 and 3.1 models with Gemini 4 (Neon, Carbon, Hydrogen), so a session started on one failed every turn with "model … is not recognized as a known model". A session whose model the CLI no longer offers now starts on the CLI's default; pick another from the toolbar's model list as usual.
- **Newer CLIs.** UNCLI now runs Claude Code 2.1.335 (was 2.1.332) and the Antigravity CLI 1.5.23 (was 1.5.19), downloaded and checked as before; with the change above, an update downloads them by itself.

## 0.16.0-alpha

Smart Bookmark, the phone's Settings in tabs, an Application tab in Settings, and smaller pastes as placeholders.

- **Smart Bookmark.** UNCLI can bookmark answers worth coming back to as they finish, so you don't have to page back for them later. Switch it on in Settings → General and tick what to look for: numbered steps, commands to run, tables and long explanations to start with, plus code snippets, links and sources, plans, and how-to questions. Short answers, and ones reporting work the AI has just finished, are left alone. A page it bookmarked says "Smart Bookmark", and its tooltip says why; your own bookmarks work as before, and removing one it made sticks.
- **The phone's Settings in tabs.** The phone's Settings has the desktop's tabs (General, Application, AI Providers, Remote access) instead of one long list, and can now change summaries and Smart Bookmark on the PC, as well as carrying on cut-off answers. The PC's other preferences stay the PC's to change.
- **Settings has an Application tab.** Notifications, Tray and startup, and Updates moved there from General, which keeps Appearance, Editor and Quick tasks.
- A smaller paste now shows as a placeholder in the message box: 5 lines or 500 characters (it was 20 lines or 2,000 characters).
- With the Antigravity CLI, the page's list of tool calls sometimes didn't say who allowed a tool or why ("allowed by you" on its card, or by a rule, the session type or Full mode): the answer could come before the CLI reported the tool, and was lost. It's kept until the tool shows up now.

## 0.15.0-alpha

Large pastes as placeholders, paste as an attachment, recent folders in New session, a more compact question card, clearer container errors, and newer CLIs.

- **No prompt-level line under the header.** The line saying when the AI prompts you (and the one for Unattended) repeated the buttons right beside it. The buttons' tooltips say what they do; on the phone, Options says it in a line under the switch, and while Options is closed its button carries a small ⚡ for Never and ☕ for Unattended.
- **Large pastes show as a placeholder.** Pasting a big block of text (a log, a stack trace, a data file: 20 lines or 2,000 characters) puts "[Pasted text #1 · 240 lines]" in the message box instead of the text, and the page shows "Pasted text · 240 lines", which opens to the text. The message still carries the text where you pasted it, marked as pasted for the AI. The placeholder in the box is one block: deleting into it deletes the whole paste, and typing inside it types after it. Ctrl+Shift+V pastes it as text, as before. On the phone too.
- **Paste as an attachment: Ctrl+Alt+V.** Attaches the clipboard's text as a text document instead. With a CLI that can't take documents (Antigravity, the plugin CLIs), its text goes at the end of the message, and dropped text files now work with those CLIs too.
- **Recent folders in New session.** Above the folder and Choose…, the folders you used last on that PC (up to five, by name; hover for the full path). One click chooses one.
- **A more compact question card.** When the AI asks you questions, the card uses smaller type, puts "Other" beside the options instead of on a row of its own, and ticks each question once it's answered.
- A container WSL no longer has (a rebuild that stopped between removing the old distro and importing the new one, say) says so and to build it in Settings → Containers, instead of WSL's generic "If this error was unexpected…" line; other WSL errors show what WSL said went wrong rather than only that line. Removing such a container works too.
- Rebuilding a container asks first, saying it stops the container's sessions and removes it before building it again (a few minutes; quitting UNCLI meanwhile leaves it unbuilt). A session started while its container is being built says so, rather than failing with WSL's error.
- Quitting UNCLI from the tray while a container is being built asks first, since it stops the build and leaves the container unbuilt. Each build's steps and outcome are written to `logs\containers.log` in UNCLI's folder (`%AppData%\uncli`), and why the last build failed, including UNCLI quitting in the middle of it, still shows in Settings → Containers after UNCLI restarts.
- **Newer CLIs.** UNCLI now runs Claude Code 2.1.332 (was 2.1.325) and the Antigravity CLI 1.5.19 (was 1.5.9), downloaded and checked as before. Antigravity 1.5.19 keeps a step list of its own as it works; updating it never asks for approval.

## 0.14.0-alpha

Updating and installing on locked-down work PCs: UNCLI says when updating from it can't work and why, and warns when it or its installer runs as administrator.

- The installer asks before going on when it's run as administrator, which UNCLI doesn't need: run that way, it can install UNCLI for another account (the administrator's) and starts UNCLI with administrator rights. UNCLI says so too when it's running as administrator, with how to start it normally.
- Where Update now can't work on a PC (UNCLI running as administrator, or a policy that stops PowerShell running UNCLI's install script), UNCLI says why when it finds a newer release and offers its release page to download the installer instead. The README lists what Update now needs.

## 0.13.0-alpha

Import a project's containers on a paired UNCLI, sign Claude Code in again
from your phone, update on work PCs that block scheduled tasks, and run on
newer CLIs.

- **A project's containers on a paired UNCLI.** Starting a session on a
  paired UNCLI lists the containers that project suggests, as on this PC,
  and Import… imports (and builds) one there. Settings → Containers →
  Import from a project… asks which PC first, then browses its folders. The
  PC it's imported on shows a notification saying which device did it, and
  its Settings say where each imported container came from.
- **Sign in again away from the PC.** When Claude Code's sign-in expires,
  Sign in again on the failed turn now works from the phone and from
  another PC, signing in the PC the session runs on: open the sign-in page,
  sign in, paste the code. The phone's Settings shows the PC's account,
  with Sign in again. The PC shows a notification saying which device
  signed it in, and as which account.
- A failed sign-in is said once, in the turn's card, not also in the
  session's header.
- Subscription usage names the weekly window with extra usage ("This week
  (with extra usage)"), and gives any window it doesn't know yet a readable
  name instead of showing its key.
- Update now works on PCs that don't let a user create a scheduled task (a
  work PC's policy, say), where it failed with "Register-ScheduledTask :
  Access is denied": the update then starts without the task.
- A failed update says what went wrong in a line, with PowerShell's
  position and category lines left out (they're kept in `update.log`), and
  its notice above the sidebar's footer wraps a long error inside the box,
  scrolling past about ten lines, instead of running out of it.
- **Newer CLIs.** UNCLI now runs Claude Code 2.1.325 (was 2.1.322) and the
  Antigravity CLI 1.5.9 (was 1.5.6), downloaded and checked as before.

## 0.12.0-alpha

Carry a walkthrough into a new session, see Mermaid diagrams in your
Markdown files, import a project's container from Settings, and run on
newer CLIs.

- **A new session from a walkthrough.** New session in the walkthrough
  opens the new session dialog on the same folder, container and PC. Start
  it, and its first message is what the walkthrough shows: the request, the
  explanation if there is one, and each change with its note. It's a fresh
  session, not a copy of the conversation.
- **Mermaid diagrams in Markdown files.** The File tab draws a Markdown
  file's Mermaid blocks as diagrams, and so does a Markdown artifact. Code
  under each shows its source; one Mermaid can't read shows its source,
  with why.
- **Import a project's container from Settings.** Settings → Containers →
  Import from a project… asks for the project's folder, then lists the
  containers its repository suggests, with Import and Sync as in the new
  session dialog, and those you've already imported.
- **Newer CLIs.** UNCLI now runs Claude Code 2.1.322 (was 2.1.285) and the
  Antigravity CLI 1.5.6 (was 1.3.1), downloaded and checked as before. With
  Antigravity 1.5.6, reading and writing files are known for what they are
  again (the CLI renamed those tools), so a read doesn't ask and a write
  shows among the changed files.

## 0.11.0-alpha

A container can keep its own `node_modules`, so Windows and the container
stop breaking each other's installs.

- **A container's own copies.** A container can keep its own copy of paths
  in the project, such as `node_modules`, on its own disk: Settings →
  Containers → Edit, under Its own copies, or `local:` in
  `containers.yaml` and a repository's suggested containers. Windows keeps
  its own files at the same path and never sees the container's, so an
  install on one side no longer breaks the other's.

## 0.10.0-alpha

See another PC's sessions beside your own, and know which branch a
session is on.

- **Remote servers.** Pair this PC with UNCLI on another PC, the way a
  phone pairs: on that PC open Settings → Remote access → Pair a device,
  paste its link here in Settings → Remote access → Remote servers, and
  click Allow there. Its sessions show in the sidebar under its name, with
  a dot that says whether it's connected, and carry on through either PC
  restarting or updating. New session has a Where choice, to start a
  session on this PC or a paired server, with that server's providers,
  models and folders. A session on another PC works like your own: answer
  its approvals, attach files from this PC, and get a notification when it
  needs you or finishes. What only works on the session's own PC, such as
  opening its folder, is shown but disabled, saying why.
- **The sidebar groups sessions by PC.** This PC, then each paired server,
  each with its own Archived list. Fold a group away under its heading,
  and use the archive button at the heading's right to show or hide that
  group's archived sessions. UNCLI remembers how you left each group.
- **The branch in the header.** A session's header shows the git branch
  its folder is on, after the folder (or the commit, when it isn't on a
  branch), so you can see which branch an agent is working on without
  opening an editor.
- **The phone app is named for UNCLI and its PC.** It installs as "UNCLI -
  desktop", say, so it can't be mistaken for another app installed from
  the same PC. Remove the old one and add it to the home screen again to
  get the new name.
- What a session can use of yours (your MCP servers and connectors, your
  skills) now shows a padlock, so it no longer looks like the MCP servers'
  button.
- A browser with no push service behind it, such as the Meta Quest's, now
  says notifications aren't available there and why, instead of showing
  the browser's error.
- **For app developers.** A host hears of approval cards and turn ends in
  the order they happened.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.9.0-alpha

Walk through what a turn changed, have it explained, and share a
container with your team.

- **Walk through the changes.** A page that changed files has Walk through
  beside its changed files: a slide show of the changes, one changed place
  a slide, coloured, with line numbers and the added and removed lines
  marked. Swipe between slides on the phone, or use the arrow keys, and go
  full screen for more room. The code scrolls on its own under the file's
  name. Pages from before this release have no walkthrough, since their
  changes weren't recorded.
- **Explain.** In the walkthrough, Explain asks a model to explain the
  changes: a summary of the turn on the first slide, and a note above each
  change. It's a small call of its own, not a turn in the session, so it
  doesn't send the whole conversation again. The arrow beside it chooses
  the model, how much of the conversation it sees (this page, the pages
  before it, or the whole session) and how much it says, and shows roughly
  what that sends. The explanation is kept with the page. Fold the notes
  away to give the code the room.
- **Swipe between pages.** On the phone or a tablet, swipe sideways on an
  answer to move to the next or previous page. Code you're scrolling
  sideways and the screen's edges are left alone.
- **Containers for a team.** A repository can suggest containers in
  `.uncli/containers.yaml` (or `.yml`). Starting a session there lists them
  in the new session dialog with Import, which opens the container editor
  on the suggestion and says whether it reaches outside its container (your
  memories, MCP servers, connectors, secrets or folders, and setup steps
  that send data away or run code they fetch). Change what you like and
  save it as one of your own. When the repository's version changes, Sync
  imports it again.
- Dialogs no longer run off the screen of a phone turned sideways.
- **For app developers.** A host's chat has the walkthrough and Explain
  too; `explain: false` leaves Explain out.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.8.0-alpha

Queue your next message, answers that carry on after a restart, and more
for apps that embed UNCLI.

- **Queue a message while an answer runs.** Send, Enter or the new Queue
  button beside Stop puts your message in the session's queue, and it goes
  when the answer ends. Several queued messages go as one. The queue shows
  above the message box, where Edit takes a message back with its files.
  After Stop or an error it waits, with Send now. Every device sees the
  same queue.
- **Answers cut off by a restart can carry on.** Turn on "Carry on answers
  cut off by a restart" (Settings → Tray and startup, or Settings → Updates
  on the phone), and each answer an update, a restart or a crash cut off
  is asked to carry on where it left off when UNCLI starts again. An
  answer you stopped stays stopped.
- **Reorder sessions on the phone.** Hold a session still for a moment to
  lift it, then drag it elsewhere in the list.
- **Turn off an MCP server once.** Turning a server off now holds for
  every session of that CLI, new ones included, until you turn it on
  again.
- **Sign-in in a container.** When a turn fails because a container's
  sign-in has run out, the card now says so and opens the containers'
  sign-in (Settings → AI Providers → Containers), instead of offering this
  PC's, which changed nothing.
- **A container's instructions are read-only.** The copy of your
  instructions (CLAUDE.md) inside a container can't be edited there, so an
  edit fails out loud rather than being lost at the next start. Edit them
  on Windows.
- The message box shrinks back as soon as a message is sent.
- Spinning icons spin in place instead of swinging around.
- On the phone, the side panel no longer stays open over the conversation
  when you open a chat, and opening a chat no longer brings up the
  keyboard unasked.
- The header's Options stay open or closed as you left them when the
  window is resized.
- **For app developers.** A host can choose which CLI a session runs on,
  list the CLIs and their models, name the sessions it makes, choose the
  side panel's tabs and add its own, and hear on the server when a session
  waits for approval or finishes. A host's own MCP tools are always
  loaded. See `docs/EMBEDDING.md`.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.7.0-alpha

UNCLI's chat in other apps, and fixes from daily use.

- **Several screenshots attach at once.** Pasting more than one file could
  fail at Send with "it isn't there any more", when a screenshot tool keeps
  only its latest file. Each file is now copied as it's attached, so what
  you attached is what's sent.
- **Turn off an MCP server.** A server you won't sign in to can be turned
  off for the session from the plug button's list, so it stops asking and
  leaves the warning dot. Turn on brings it back.
- **A dot when something needs you.** With the header folded (Options
  closed on the phone, the header collapsed on the desktop), a warning dot
  says something inside wants you: an approval waiting, Unattended on, or
  an MCP server that needs signing in. With Options open, the MCP servers'
  button is there too.
- **Chats ask with question cards.** A chat could only ask its questions
  as a list in its answer; it now asks with the same cards as code and
  co-work sessions.
- **The phone names its PC.** Give the paired PC a nickname (Settings →
  Pairing) to show instead of its address, and the installed phone app is
  named for the PC it came from, so two PCs can be told apart.
- **For app developers: embedding.** Other apps can show UNCLI's chat
  with `<uncli-chat>` and run their own private UNCLI, in their own Go
  program or as `uncli-core`, now part of each release. See
  `docs/EMBEDDING.md`.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.6.2-alpha

The new face, tidied.

- **The icon fills its space.** On a dark taskbar the spiky hair vanished,
  so the face looked small and low. The hair is now combed back and a
  mid brown, and the face fills the icon, in the taskbar, the tray, the
  window and on the phone's home screen.
- **Shortcuts show the new icon.** After an update, the desktop and Start
  menu shortcuts could keep showing the old icon until Windows was
  restarted. The installer now tells Windows the icons changed.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.6.1-alpha

A new face.

- **A new icon.** UNCLI's icon is now its character's face: spiky hair
  and a handlebar moustache, in place of the orange cap and tilde. It's in
  the window, the taskbar, the tray, the installer and the phone app.
- On an Android phone, the home-screen icon changes once Chrome next
  checks the installed app, usually within a day of opening it. The app
  itself and its notifications show the new face straight away.

### Known issues

- The phone app still hasn't been tested on an iPhone. There, a
  home-screen icon never updates: remove it and add it again to get the
  new one.

## 0.6.0-alpha

The phone app on a tablet, renaming from the session itself, and a Back
button that doesn't lose your place.

- **On a tablet, side by side.** On a screen 900 px wide or more, the phone
  app shows the session list beside the open session, and the side panel
  beside the answer, as wide as you drag it. The message box lines up with
  the answer, as on the desktop. Below 1200 px, an open side panel takes
  the list's place. On a phone, nothing changes.
- **Rename a session from its header.** Click or tap the title at the top
  of a session to rename it there, on the desktop and the phone. Enter
  saves, and so does clicking away; Escape cancels.
- **Back cancels a rename.** On the phone, Back while you rename a session
  (the ← button, the back gesture or the phone's own Back) cancels the
  rename and leaves you where you were. Before, it saved the name and left
  the session.
- On the phone, the side panel button shows a panel, as on the desktop,
  rather than a list that looked too much like Options.
- On the phone, the side panel opens in a session with no answer yet, as
  on the desktop.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.5.0-alpha

Updating from the phone, and faster.

- **Check for updates from the phone.** The phone's Settings has Updates:
  the version the PC runs, Check now and Update now. You don't have to wait
  for the PC's next check.
- **Updates finish sooner.** Update now starts installing after a few
  seconds instead of twenty. After a drop, the phone tries to reconnect
  every few seconds, and asks for the update status again once it's back,
  so it shows the new version as soon as the PC is up.
- On the phone, a session's Options button shows sliders, leaving the cog
  for Settings.

### Known issues

- The phone app still hasn't been tested on an iPhone.

## 0.4.0-alpha

UNCLI updates itself, installs without an administrator, and the fixes
from the first days of using it from a phone.

### Updates

- **UNCLI updates itself.** It looks for a newer release when it starts
  and every few hours. When there is one, the sidebar (and the phone's
  session list) says "UNCLI <version> is available", with Update now and
  What's new. Update now downloads it, checks it against the release's
  SHA-256, then quits, installs and starts UNCLI again in under a minute.
  It asks first if an answer is in progress. Settings → Updates checks on
  demand, or turns the automatic checks off (decision 0025).
- **Start it from the phone, too.** Once the PC has updated, the phone
  offers Reload, so its app matches the PC without closing and reopening it.
- **Installs just for you.** UNCLI now installs in
  `%LocalAppData%\Programs\UNCLI` and never asks for an administrator. Run
  by hand over a copy in Program Files, the installer offers to remove it;
  Windows asks for permission once (decision 0024).
- Coming from 0.3.0-alpha, install this one by hand: 0.3.0-alpha can't tell
  it's out of date. Later releases come through Update now.

### Remote access

- A remote access button in the session header shows whether paired
  devices can reach this PC: green when they can, amber when only this PC
  can, red when it can't listen. It opens Settings → Remote access.
- On the phone, a session you're looking at no longer turns Unread when
  its answer finishes.
- Coming back to the phone app catches up even when the network isn't
  back yet, instead of showing "TypeError: Failed to fetch". "Couldn't
  reach the server" now fades by itself, and no message starts with an
  error's type name.

### Sessions

- MCP servers that need you are listed only in the plug button's drop-down,
  not as a line each under the header. The drop-down has Open the page
  again and Paste the address while a sign-in waits for the browser, and
  scrolls when there are many.
- When the agent switches branch (or pulls, merges or rebases), the files
  that changed with it fold into one line, "Switched from main to
  server-mode: 312 files differ", instead of being listed as the agent's
  own work.
- The side panel shows in a session with no answer yet, so its File tab is
  always there.
- Watch is greyed out, saying why, for a changed file outside the session
  folder.
- A file that can't be attached says why: it isn't there any more, or what
  Windows said when it couldn't be opened.

### Known issues

- The phone app still hasn't been tested on an iPhone.
- Attaching several files copied in Explorer failed once on one PC with
  "it can't be read". The message now says why, to find the cause.

## 0.3.0-alpha

Your sessions from your phone: UNCLI keeps running in the tray and, when
you switch Remote access on, serves them to the devices you pair, over
Tailscale only.

### Remote access

- **Settings → Remote access** serves this PC's sessions to paired
  devices. It's off until you switch it on, and then listens only on this
  PC and its Tailscale address, never your local network, with HTTPS from
  the machine's own tailnet certificate (decision 0021).
- **The phone app.** Open the address on a paired phone and add it to the
  home screen: the session list, each session's pages, approval cards and
  the message box, new sessions in any folder on the PC, and photos or
  files attached by sending them to the PC first. It reconnects by itself
  after the phone sleeps or the network drops, and catches up on what it
  missed. What only works at the PC (opening files and editors, setting up
  a CLI, containers) shows disabled, with why.
- **Pairing.** Pair a device shows a QR code with a code that lasts five
  minutes and works once. The device gives its name and waits; the PC asks
  "Allow <name>?" and says which machine on your tailnet is asking, and
  who's signed in there. Each device gets its own token, which never goes
  in a link, and Revoke shuts it out at once (decision 0022).
- **Notifications on the phone**, even with the app closed, when a
  session needs approval, finishes or fails. Each device picks all,
  approvals only or none, and tapping one opens its session.
- Approvals answered on a device say which device answered.

### The tray

- Closing the window keeps UNCLI running in the tray (Open UNCLI and Quit
  UNCLI on its menu). Settings → General can start it with Windows,
  minimised to the tray.
- `uncli.exe --quit` quits a running UNCLI as the tray's Quit does. The
  installer and uninstaller use it, so neither has to wait for you to
  close the app.

### Sessions

- **Restart** stops a session's CLI and starts it again on the same
  conversation: for a CLI that's stuck, or to pick up a container's
  changed folders. It's in the session header and the command palette,
  and in Options on the phone, and asks first if an answer is in progress.

### Known issues

- The phone app has been tested on Android. It hasn't been tested on an
  iPhone yet, where the keyboard may still push the session's header off
  the screen.

## 0.2.0-alpha

Signing in to MCP servers without leaving UNCLI, a live view of any file in
the session folder, slash commands, and answers to the agent's questions.

### Sessions

- **Watch a file.** The side panel's File tab (F) shows a file from the
  session's folder and updates as it changes: Markdown rendered, HTML and
  SVG as a page (sandboxed, with a button for the source), anything else as
  code. Find one by any part of its name, latest changed first
  ("todo" puts the newest TODO file on top); star the ones you come back
  to. Each page's changed files have a Watch button.
- **Slash commands.** Type / for a menu of the CLI's commands, Tab or Enter
  to complete; the command palette has them too. Commands that could switch
  prompting off are never offered or sent.
- **Questions and plans.** When the agent asks you something, answer on its
  card: its options, several picks, or your own words. Approve a plan, or
  keep planning with a note on what to change.
- **Efficient / Normal / Thorough** and **Prompt me** are one button each,
  which cycles on a click (Shift+click goes back), coloured by what it costs
  or risks. The status line and warnings sit in a strip under the header.
- Markdown in answers, artifacts and the File tab renders HTML (collapsible
  sections, key caps, images), cleaned of anything that could run, and
  task lists as checkboxes (decision 0019).
- Pages, watched files and artifacts remember where you were scrolled, also
  across restarts; a toggle under the scrollbar follows the end of an answer
  as it's written. What you type is kept per session through a restart,
  which reopens the session you had open.

### MCP servers and sign-in

- **Sign in to MCP servers from UNCLI.** A server that needs signing in says
  so; Sign in opens its page in your browser and its tools arrive without a
  restart, in your other sessions too. A plug button in the header lists
  every server, to sign in, reconnect or sign out; claude.ai connectors are
  signed in on claude.ai, then reconnected (decision 0020).
- **Chat can use your MCP servers, connectors and skills** while staying
  isolated from your CLI settings, chosen per chat (decisions 0015, 0016).
- Each session waits up to 15 s for its MCP servers to connect before the
  first message, so that message has all their tools.
- A turn whose sign-in failed or expired offers **Sign in again** and Send
  again, without restarting the app.

### Settings and containers

- **Conversation cache** (Settings → AI Providers): how long a session's
  conversation stays cached after its last message, with what each choice
  costs.
- Containers can share your secrets folder read-only at `~/.secrets` and
  mount folders of their own; read-only mounts really are read-only
  (decision 0017).

### Fixes

- Sending while offline fails at once with "not connected to the internet",
  instead of thinking for a long time and then blaming the sign-in.
- Clicking a notification, or launching UNCLI again, brings the window to the
  front without un-maximizing it.
- A background sub-agent's tool request is shown, not refused.
- UNCLI no longer keeps MCP servers' settings in its event log. The CLI's
  status replies include them, request headers and any tokens in them too.
  Those an earlier version kept are deleted when UNCLI starts; if one of your
  MCP servers uses a token in its headers, consider replacing it.
- Quitting UNCLI stops quick tasks in flight (safety judgements, page
  summaries) instead of leaving them running for a while after.

## 0.1.0-alpha

The first public alpha. UNCLI runs AI coding CLIs in a desktop app, so you can
work with them without a terminal. Windows 10 and 11 (x64).

### Sessions

- Chat, Co-work on a folder, or Code on a repository, several side by side.
- Each question and its answer is a page: page through them, bookmark them,
  pin the ones you want at hand, and copy any paragraph or code block.
- Switch model mid-conversation, toggle modifiers such as Efficiency Mode,
  and compact or inspect the context from the toolbar.
- Each page lists the files the agent changed; in Code sessions Open takes
  you to the line in your editor. Links to files in answers open them.
- Chat and Co-work keep artifacts (HTML, SVG, Mermaid, Markdown, images)
  version by version.
- Background work and sub-agents show on their session, and a turn the CLI
  starts on its own gets a page of its own.
- Import a conversation the CLI saved in the terminal and carry on in UNCLI.
- Archive finished sessions, see cost and usage over time, and find any
  action in the command palette (Ctrl+Shift+P). ? lists every shortcut.

### Approvals

- Prompt me (Always, When unsafe or Never) decides when the agent stops to
  ask before using a tool. Cards say what it wants to do; "This is safe"
  teaches UNCLI for next time.
- MCP tools are judged per server, and again when the server's version
  changes.
- No profile ever bypasses approvals. Where a CLI can't ask, UNCLI approves
  every tool call itself through a hook, and refuses the call if the hook
  fails.

### AI providers

- Claude Code and the Antigravity CLI built in. UNCLI downloads its own
  pinned, checksum-verified copy of each and never touches one you already
  have installed.
- Provider plugins add more CLIs with a `provider.yaml` and no code,
  including CLIs that speak ACP (the Agent Client Protocol). Grok Build is
  the first. A plugin does nothing until you enable it, after seeing what
  it would download and run.

### Containers

- Run a session in a locked-down Linux (WSL) that UNCLI builds and owns:
  only the session's folder is shared, with no Windows drives or programs.
- Built-in Sandbox (shares your memories, skills, MCP servers and, if you
  choose, connectors) and Isolated (shares nothing); edit them or add your
  own in Settings → Containers.

### Look and feel

- Light and dark themes, a `theme.yaml` to restyle UNCLI, and desktop
  notifications when a session you aren't looking at finishes or needs you.
