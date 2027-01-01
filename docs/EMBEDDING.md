# Embedding UNCLI

Your app can run a UNCLI of its own and show its chat in your pages, so
you don't have to build an AI chat harness yourself (decisions 0026 and
0027). It comes in two parts:

- **The core**, UNCLI's Go side, which runs the CLIs. Your app runs it
  privately: in your Go program, or as the `uncli-core` program beside any
  other server. Nothing is shared with other apps or an installed UNCLI.
- **The elements**: `<uncli-chat>` and `<uncli-session-list>`, the same
  Svelte chat UNCLI's own app shows, shipped as standard custom elements,
  so they work in any stack.

Your server forwards a path, `/uncli/` say, to the core, and your pages
show `<uncli-chat src="/uncli">`. This page is for host authors. It covers
what exists today and says what doesn't yet.

## Status and getting it

| | |
|---|---|
| **Status** | Alpha, published to npm with each UNCLI release. Windows only, like UNCLI. |
| **The core, for Go** | `github.com/harvey-withington/uncli/app/uncli` (the `app/uncli` folder), in the Go module `github.com/harvey-withington/uncli/app`, versioned with UNCLI's releases (see "In a Go program" below). |
| **The core, for anything else** | `uncli-core.exe`: `go build ./cmd/uncli-core` in `app/`. Releases will carry it too, as `uncli-core-<version>-windows-x64.exe` with its checksum in `SHA256SUMS.txt`. |
| **Packages** | `@goodegg/uncli-chat` (`app/frontend/packages/chat`): the elements, built, as `@goodegg/uncli-chat/element`, with TypeScript types (`element.d.ts`), and the Svelte components as source. `@goodegg/uncli-client` (`app/frontend/packages/client`): the client underneath, and its mock as `@goodegg/uncli-client/mock`. |
| **Go dependencies** | Importing `app/uncli` needs Go 1.26, and brings UNCLI's own dependencies in as indirect ones, Tailscale's client among them, with newer `golang.org/x/*` than you may have. |
| **Getting them** | `npm install @goodegg/uncli-chat` (it brings `@goodegg/uncli-client`). Each UNCLI release publishes both at its version; use the same version as the core you run. To try a change before it's released, `npm --prefix app/frontend run pack:packages` builds them and packs them as tarballs into `app/frontend/dist-embed/packs/`, which a host installs the same way (`npm install <path>/goodegg-uncli-client-….tgz <path>/goodegg-uncli-chat-….tgz`). |
| **Samples** | `npm --prefix app/frontend run build:embed` builds a sample host page into `dist-embed/sample/`. On its own it runs on UNCLI's mock. Served by a host, opened with `?src=/uncli`, it uses that host's UNCLI: `app/cmd/uncli-sample-host` is one in Go, `app/frontend/embed-sample/node-host.mjs` one in Node. |

## Running your own UNCLI

**In a Go program:** add the module at a release's version:

```
go get github.com/harvey-withington/uncli/app@v0.22.0-alpha
```

- The Go module and the npm packages (`@goodegg/uncli-chat`, `@goodegg/uncli-client`) are versioned together: each UNCLI release publishes both at its version. Use the same version of each, and upgrade them together, since the elements expect the core of their own release.
- UNCLI's `go.mod` requires Go 1.26, so your module needs `go 1.26` or later.

```go
import "github.com/harvey-withington/uncli/app/uncli"

func main() {
	uncli.RunHook() // first thing, with Hooks: true (see below)
	core, err := uncli.Start(uncli.Options{
		DataDir: dataDir,                         // everything it keeps
		Origins: []string{"https://app.example"}, // your pages' origin
		Name:    "My app",                        // recorded on approvals your pages answer
		Hooks:   true,
	})
	if err != nil { log.Fatal(err) }
	defer core.Close()
	mux.Handle("/uncli/", http.StripPrefix("/uncli", requireSignIn(core.Handler())))
	…
}
```

**With any other server:** start `uncli-core` with a key you make, read the port it prints, and forward `/uncli/` to it, adding the key:

```
uncli-core --data <folder> --origin https://app.example --name "My app"   (the key in UNCLI_CORE_KEY, or --key-file)
→ {"port":51234}
```

- Give it a pipe on its standard input. It stops when that closes, so it ends with your server however your server ends.
- It listens on loopback only, and accepts only requests carrying the key.
- Your proxy must not buffer `/uncli/events`, a long-lived event stream. Node's `http` and Go's `httputil.ReverseProxy` pass it through as it comes; nginx-style proxies need buffering off.
- `node-host.mjs` is a whole host in about sixty lines, with no packages.

**Who can use it is your business.** Anyone you let reach `/uncli/` can make the CLIs run tools as your server's user, on its machine. Put your own sign-in in front of it. Approvals, prompt levels and the safe list apply as they do in UNCLI.

**Run as a person, not a service account.** The CLIs run tools as the account your server runs as. UNCLI refuses to start as one of Windows' service accounts (LocalSystem, LocalService, NetworkService): LocalSystem can do anything on the machine.
- If your server is a Windows service, set its *Log on as* to a person's account.
- Check your installer and updates keep that account. One that deletes and recreates the service puts it back on LocalSystem.
- `Start` then returns an error that `errors.Is(err, uncli.ErrServiceAccount)` finds; `errors.As` gives a `*uncli.ServiceAccountError` with the account's name, for your own message.
- `AllowServiceAccount` (`--allow-service-account`) overrides the refusal, if you really mean it.

**Your sign-in, cookie or token.** UNCLI sets no cookies and needs none.
- **Cookie sign-in:** the browser sends your cookie with the chat's requests by itself.
- **Token in a header:** give the chat a `host.headers` function (below), such as `() => ({ Authorization: 'Bearer ' + token })`. It's asked for on every request, so a renewed token is used at once. In Go, `Handler()` swaps in UNCLI's key after your middleware has checked yours. A proxy does the same.
- **Signed links:** links to artifacts and uploads open in a new tab, which can't send headers. They're signed by UNCLI, expire, and work only on their own route, so let `/uncli/l/` through your sign-in.

**Pages from another origin.** Your page may come from somewhere other than your server, such as a desktop app's webview (Wails serves from `http://wails.localhost:<port>`). Then:
- give `src` your server's full address, e.g. `src="https://app.example:9870/uncli"`;
- list the page's origin in `Origins`.

UNCLI answers the browser's preflight for those origins and lets them read its replies. It never allows credentials (cookies), so send your sign-in with `host.headers`. If your sign-in sits in front of `/uncli/`, let `OPTIONS` requests through to UNCLI, or answer CORS yourself. If you answer it yourself, allow the `Authorization`, `Content-Type` and `Last-Event-ID` headers: the event stream resumes with `Last-Event-ID`, so without it a reconnect fails its preflight.

**Other sites can't drive it.** A request a page sends from an origin not in `Origins` (`--origin`) is refused before it runs, so another site can't use your users' cookies for your app to reach it. Requests without an `Origin`, such as your server's own, pass. A server reached by several names (an address, a tailnet name, dev ports) can decide in Go with `AllowOrigin: func(origin string, r *http.Request) bool`, such as "the origin's host is the request's own, or a loopback dev port". Answer no to anything you don't recognise.

**What stays where.** Everything the core keeps lives in its data folder:
- its database and settings;
- the CLIs it downloads, and their session folders;
- the CLIs' own config: sign-in, transcripts, memory, skills, MCP servers.

Your users sign in to the CLIs once for your app, and your app doesn't see their personal CLI setup. Only the CLIs your UNCLI starts are told where that folder is: your process's environment is left alone, so a terminal, script or tool your app starts itself still uses the user's own CLI setup. `UserCLIConfig` (`--user-cli-config`) uses the user's own CLI config instead, shared with everything else on the machine that uses those CLIs.

**The data folder is your app's alone.**
- One UNCLI at a time: a second one started on the same folder is refused while the first runs, the desktop app included.
- The first start marks the folder with your app's `Name`. Another name is refused, so two apps can't share a folder by mistake. If your app is renamed, delete `uncli-owner.json` in the folder.
- UNCLI's own folders (`%AppData%\uncli`, `%LocalAppData%\uncli`, and anything inside them) are always refused.

These checks catch mistakes, not malice. Your UNCLI is as trusted as your app: a program running as your user can read any folder of that user's without UNCLI. So keep `--key-file` somewhere only your user can read, or pass the key in `UNCLI_CORE_KEY`.

**Setting up the CLI.** Until your UNCLI has its CLI downloaded and signed in, `<uncli-chat>` shows the steps in its place:
1. Download: UNCLI's pinned copy, checked against its published checksum, into your data folder.
2. Sign in: your user opens the sign-in page with a button (your `host.openLink` sees the link first, so a desktop app can open it in the system browser rather than its webview), signs in, and pastes back the code it shows.

Once both are done, the chat appears. Your page needs no code for this.

- **Which CLI.** The steps are for the one the shown session runs on. With no session shown, they're for the element's `provider`, or the first when it has none. A session whose own CLI is ready isn't held up by another's.
- **When it's done.** `uncli-set-up` (`detail: { session, provider }`) says that CLI is ready, so your page can start the chat it couldn't before.
- **Which computer.** If your pages are open on other computers or phones, give `ComputerName: "Home server"` (`--computer-name`), and the steps say that's where the CLI is set up.
- **A CLI that signs in only in a terminal** says so, with a button to check again. Your user signs in to it on that computer.

**Keeping the CLIs up to date.** Each UNCLI pins the CLI versions it was tested with, so a new version of your app can bring newer pins. The CLIs already set up here are then downloaded in the background as UNCLI starts, and your users stay signed in. Until a download is done, `<uncli-chat>` says that CLI is being updated, and `core.Providers()` gives `Updating` with the `Reason`. If it fails, the Download button is there as before.
- `KeepCLIs: true` (`--keep-clis`) turns this off: the CLIs wait for the user to click Download.
- `core.SetCLIVersion(ctx, "claude", "2.1.350")` runs a version of your choice, for getting past a problem with one. It stays, through updates too, until you set another; `""` goes back to the pinned one.

**What the core leaves to you:**
- notifications (listen for `uncli-needs-approval`);
- updates: the core is the version you ship.

Containers aren't available in a host's UNCLI yet.

**Hooks.** Some CLIs ask UNCLI about each tool call through a hook: a program they run (Antigravity, decision 0012). With `Hooks: true`, that program is yours, so call `uncli.RunHook()` first thing in `main`: it answers the hook and exits, and otherwise returns at once. Without it, those CLIs' sessions don't start. `uncli-core` does this itself.

Import the element once, anywhere in your app:

```js
import '@goodegg/uncli-chat/element' // registers <uncli-chat> and <uncli-session-list>
```

It's built already, Svelte inside, so your bundler needs nothing special and your stack can be anything. A Svelte host can also mount the components themselves (`@goodegg/uncli-chat/components/Chat.svelte` on a `ChatStore`), but then it styles and provides them like UNCLI's own app does. The element is the supported way in.

## Showing a chat

```html
<uncli-chat src="/uncli" session="…" scheme="dark" storage-key="card-chat"></uncli-chat>
<script type="module">
  import '@goodegg/uncli-chat/element' // registers <uncli-chat>
</script>
```

- **`src`** is the path your server forwards to your UNCLI. Every element with the same `src` shares one client: one event stream, one copy of the core's state. The page sends no key; your server adds it.
- **`backend`** (property) instead takes any object implementing `Backend`, such as `@goodegg/uncli-client/mock` to build against without a core.
- **`session`** (attribute or property) is the session to show. Changing it shows another.
- **`newSession(profile?, workdir?, model?, { meta?, provider?, title? })`** starts a session and shows it, returning its id. The profiles are `chat` (the default: a fresh folder each time), and `cowork` and `code`, which work in the `workdir` you give. `meta` is your own word on what the session is for, such as `card:42`. Your server reads it back with `core.SessionMeta(id)`, from the session's very first start, before you've recorded anything yourself; that's what `MCPServers` needs. It's kept with the session, through restarts.
- **`provider`** picks the CLI the session runs on, by its id from `core.Providers()` (see "Your providers and their models"); left out, the element's own `provider` attribute, else the first. New chat in the header uses the attribute too. If that CLI can't run now (an unknown id, not installed, signed out), the promise rejects with an `Error` whose message says why in words you can show, such as "can't start a session on Claude Code: Claude Code isn't signed in", and nothing is made. `model` is one of that provider's models; left out, its `DefaultModel`.
- **`title`** names the session from the start, in the header and in a session list. Its first question doesn't rename it: UNCLI names only a session that has no name. The user can still rename it in the chat's header. Left out or blank, the first question names it, as before.
- **`runsOn`** is the provider and model the shown session runs on, `{ provider, model }`, once known (`null` before), and `uncli-runs-on` says when it changes: when a session is shown, or the user switches its model.
- **When it connects.** A moment after it gets `src` or `backend`, so a `host` you set in the same go (with your sign-in headers) is in place for the first request.
- **The client** the elements use is exported from `@goodegg/uncli-chat/element` too (`chatClient`, `mountedBackend`). Import it from there, not from `@goodegg/uncli-client`, so your code shares the elements' connection rather than opening its own.
- **`scheme`** is `light` or `dark`. Leave it out to follow the system.
- **`compact`** shows the phone's compact layout, and `compact="false"` the desktop's. Leave it out and the element picks by its own width: compact below 720 px.
- **`storage-key`** remembers the user's layout and preferences under `uncli-layout:<key>` in the page's local storage. That's the only thing UNCLI ever writes to your storage, and only when you ask. It remembers:
  - the side panel: its width, its tab (yours included), and open or closed. Open or closed is restored only where the panel sits beside the conversation (the desktop layout). In the compact layout it covers the conversation, message box and all, so a chat there always opens on the conversation, and the panel closes when the session changes or the user picks a place in On this page;
  - the desktop header, collapsed or not;
  - the question header, collapsed or not;
  - the compact header's Options, open or closed;
  - the scope "This is safe" last applied to (this project, or all of them).

  Every chat on the page with the same key shares this memory. A change in one shows in the others at once, and a chat you mount later starts from it. So give all your chats one key, unless you want them to differ. It's read each time a chat mounts, so it survives your page remounting the element, and the switch between the compact and desktop layouts.

  Without a key, a chat remembers these only while it's mounted.

  The message box takes the focus as a chat opens, so the user can type at once, except on a touch screen, where that would bring up the keyboard unasked; there it waits for a tap. It never takes the focus while the side panel covers it.

  What belongs to one chat isn't remembered here: drafts, scroll positions and the File tab's file. Those stay in memory for as long as the page is open. MCP servers the user turns off aren't remembered here either: your UNCLI saves that choice itself, for every chat (see "Your own tools for the AI"). The side panel starts closed.

The element fills the box you give it, so give it a height. In a grid or flex layout, let its container shrink (`min-width: 0`).

## A list of sessions

`<uncli-session-list>` shows a server's sessions as UNCLI's sidebar does:
- drag or Alt+arrows to reorder;
- rename, archive and delete;
- the archived sessions apart.

Picking a session doesn't open it. The list sends `uncli-select` and your page decides what to show:

```js
list.setAttribute('src', '/uncli') // the chat's src: one client for both
list.addEventListener('uncli-select', e => {
  chat.session = e.detail.session
  list.selected = e.detail.session // marked as the one shown
})
```

**One thing's chats.** `meta="card:42"` lists only the sessions made with exactly that `meta`, archived ones too, and the user reorders them among themselves. Left out or empty, it lists them all.

Its attributes are `src`, `selected`, `meta` and `scheme`, and it takes a `backend` property as the chat does.

## Events

The element sends these events. They bubble and are composed, so you can listen on the element or the document. `detail` is `{ session }`.

| Event | When |
|---|---|
| `uncli-ready` | The chat has the server's state and shows its session (a list: has its sessions) |
| `uncli-select` | The user picked a session in a list |
| `uncli-busy` | The session started answering |
| `uncli-idle` | It finished |
| `uncli-needs-approval` | A tool call, or a review you raised, is waiting for the user |
| `uncli-missing` | The session you gave isn't on this UNCLI (deleted, say): start a new one |
| `uncli-deleted` | The chat shown was deleted: from its header, on another page, or by your server |
| `uncli-set-up` | The CLI the setup steps were for is ready; `detail` is `{ session, provider }` |
| `uncli-new-chat` | The user chose New chat in its header. Cancelable: cancel it and call `newSession` yourself, with your `meta`; otherwise the chat starts a new session of the same type itself |
| `uncli-new-session` | It started that new session and shows it; `detail` is `{ session, previous }` |
| `uncli-runs-on` | What the shown session runs on is known or changed; `detail` is `{ session, provider, model }` |
| `uncli-side-tab` | One of your own side panel tabs shows; `detail` is `{ session, tab }` |

In a host's page, the chat's header has **New chat** and **Delete chat**, since your page may show no session list. Delete asks first.

With TypeScript, `@goodegg/uncli-chat/element`'s types name each event in `HTMLElementEventMap`, so `addEventListener('uncli-new-session', e => e.detail.previous)` is typed.

## Looking like your app

The chat lives in a shadow root:
- Your page's styles don't reach it, and its styles don't reach your page.
- Two names can still be the same (`--bg`, `.btn`) without clashing.

You theme it through UNCLI's public tokens (decision 0010):
- Set any `--uncli-*` custom property on the element, usually as a reference to your own tokens: `uncli-chat { --uncli-accent: var(--brand); }`. Your tokens may share UNCLI's working names (`--uncli-accent: var(--accent)` is fine).
- When you set `--uncli-accent`, set `--uncli-accent-text` too: the colour of text and icons on it, such as the Send arrow. UNCLI's own is near-black on its light accent, which is unreadable on a dark one.
- The list of tokens is in `docs/UI-CONVENTIONS.md`.

**Fonts.**
- The chat uses your page's font, and the system monospace for code.
- To use UNCLI's own fonts (Inter and JetBrains Mono), load them in your page and set `--uncli-font` and `--uncli-mono`. Screenplays use `--uncli-screenplay` (Courier Prime if the page has it, else Courier New).
- The element doesn't load fonts or write anything into your document.

**Overlays.** Toasts and confirm dialogs stay inside the element.

## Size

The element is one ES module, with Svelte and UNCLI's client inside it. Code highlighting's languages load separately, only when a code block needs one.

- **Measured size** (2026-11-03): about 218 KB gzipped as built, and about 184 KB once your bundler minifies it.
- **Load it lazily:** a dynamic `import()` when a chat first opens.

## Your own tools for the AI

Give your sessions your app's own tools, so the AI can work on your things, such as cards on a board. Serve them as an MCP server over HTTP (your server's own route is fine) and name them in `MCPServers`:

```go
core, err := uncli.Start(uncli.Options{
	…
	MCPServers: func(session string) map[string]uncli.MCPServer {
		board := boardOf(session) // which of your things this session is about
		return map[string]uncli.MCPServer{
			"board": {URL: "http://127.0.0.1:9870/repos/" + board + "/mcp", Headers: map[string]string{"Authorization": "Bearer " + tokenFor(board)}},
		}
	},
})
```

- **When it's asked.** Each time a session's CLI starts, with the session's id (what `newSession()` returned). So each session can have the servers for what it's about, with a token that's current then.
- **Every session type.** It works for chats, cowork and code sessions alike, beside whatever servers the session type shares of the user's own.
- **Loaded from the first turn.** Your servers' tools are always there in full. A session that shares the user's own MCP servers or connectors has the CLI's tool search on, so the model looks those up only when it needs them, but never yours: your tools are the point of your sessions, so the model never has to search for them.
- **What the session is for.** For a session made with `newSession(…, { meta })`, `core.SessionMeta(session)` tells you, from its very first start.
- **Servers the user turns off.** The CLI may load MCP servers that aren't yours, such as the claude.ai connectors of the account it's signed in with. One that needs signing in shows the attention dot. The user can choose **Turn off** for it in the MCP servers list. Your UNCLI saves that in its data folder, for every chat, and turns the server off again each time a CLI starts. It shows as "off", with **Turn on** to bring it back.
- **Your server, once.** Your user may have added your server to their own CLI too, so a session would have your tools twice: once as yours, and once as theirs, without the session's token or your policy. Say which of their servers yours replaces with `Replaces`, deciding by the server's URL (its name is the user's choice), and what the user is told, with `ReplacedReason` in their language:

  ```go
  "bruv": {URL: url, Headers: headers,
  	Replaces: func(u uncli.UserMCPServer) bool { return u.Transport == "http" && isOurBoard(u.URL) },
  	ReplacedReason: "Left out: BRUV gives this chat its own board tools"},
  ```

  It's asked about each of the user's servers the session would be given, read from their CLI's config: Claude Code's (user scope, and for a session in a folder, its project's and `.mcp.json`) and the Antigravity CLI's. One at your server's own URL is replaced without asking. A replaced server is left out of that session only; the user's own setup and saved choices are untouched. The session's MCP servers list shows it greyed out with your reason. A plugin agent's own servers can't be read, so they can't be replaced (decision 0047).
- **Your servers are yours.** In the MCP servers list, your servers say "from this chat's app" and offer no Turn off, Sign in or Sign out, so a user can't take your tools out of every chat with one click. `Reconnect: true` offers Reconnect. A Turn off the user saved before for a server of the same name doesn't apply to yours. `host: true` marks them in the session's `mcp` list, if your page draws its own.
- **Approvals.** By default, calls to your tools are approved like any MCP server's. A tool marked read-only in its MCP annotations (`readOnlyHint`) runs without asking under the default prompt level; others ask in the chat, where your user can allow them once or always.
- **Servers with similar names.** The Antigravity CLI sometimes names a tool `mcp_<server>_<tool>`, which can fit two servers, such as `board` and `board_two`. List each server's tools in `Tools` and UNCLI can tell them apart. Without the list, a call that could be either's always asks the user, and is refused if your policy would refuse either one.
- **Which CLIs.** Claude Code, the Antigravity CLI and the plugin hub's agents get your servers, each session only its own (decision 0045). Cline is the exception: it takes no servers over HTTP. A provider's `capabilities.hostTools` says whether it gets them, so your app can say when one can't use your tools.
- **Not yet in `uncli-core`.** For now, `MCPServers` is only available to Go hosts.

**Your own approvals for your own tools.** `HostToolPolicy` lets your app decide instead, such as a Chat / Suggest / Edit mode of its own. It's asked at each call, with the call's arguments, so a mode switch takes effect at once and you can say what this particular call does:

```go
HostToolPolicy: func(call uncli.HostToolCall) uncli.HostDecision {
	// call.Session, call.Server, call.Tool, and call.Args (the arguments, as a map)
	if !writes(call.Tool) {
		return uncli.HostDecision{} // UNCLI's own rules
	}
	switch modeOf(call.Session) {
	case "chat":
		return uncli.HostDecision{Decision: uncli.PolicyDeny, Reason: "Chat mode: the board can't be changed."}
	case "suggest":
		return uncli.HostDecision{Decision: uncli.PolicyAsk, Reason: "Suggest mode", Prompt: &uncli.HostPrompt{
			Title:  fmt.Sprintf("Update checklist '%v'", call.Args["checklist"]),
			Detail: describeChanges(call.Args), // "Adds: Passport\nTicks: Book taxi"
		}}
	}
	return uncli.HostDecision{Decision: uncli.PolicyAllow, Reason: "Edit mode"}
},
```

- **`PolicyAllow`** runs the tool without asking, even at the strictest prompt level.
- **`PolicyDeny`** refuses it, and the model is told your `Reason`.
- **`PolicyAsk`** asks the user on UNCLI's approval card, even where UNCLI wouldn't. With a `Prompt`, the card shows your `Title` in place of the tool's name and arguments, and your `Detail` under it (plain text, line breaks kept). Without one, it shows the tool as UNCLI would.
- **`""`** leaves it to UNCLI's rules.

**Your prompt on the card.** It's an approval like any other:
- It shows in both layouts.
- It sends `uncli-needs-approval`, and counts towards the folded header's attention dot.
- Allow once runs the tool, and Deny refuses it.
- "This is safe" remembers the tool, in UNCLI's scope (this project or all of them). From then on the tool runs without you being asked, since the user chose "always". `PolicyDeny` still wins.

**One review for a batch of changes.** Asking on each call means a turn that makes twenty changes asks twenty times. To ask once instead, let the calls through and keep the changes aside yourself (your tool answers `{"status":"staged"}` so the model knows nothing has changed yet). When the turn ends (`uncli-idle`), raise one card with the element's `review()`:

```js
chat.addEventListener('uncli-idle', async () => {
  const staged = await myStagedChanges(chat.session)
  if (!staged.length) return
  const { action, items } = await chat.review({
    title: `Apply ${staged.length} suggested changes?`,
    detail: 'From this turn.',
    items: staged.map(c => ({ id: c.id, label: c.summary, detail: c.more })),
  })
  if (action === 'apply') await applyStaged(items) // the ids still ticked
  else if (action === 'discard') await discardStaged()
})
```

The card sits where approval cards do, in UNCLI's look, in both layouts. Each item starts ticked; the user can untick some, or use All and None. Apply waits for at least one tick. Pass `actions` (`{ id, label, tone }`, tone `primary`, `danger` or `neutral`) for your own buttons in place of Apply and Discard; leave out `items` for an all-or-nothing card. The promise resolves with the button's `id` and the ticked items' ids (all of them for a card without items). The card sends `uncli-needs-approval` and counts towards the folded header's attention dot. It belongs to the session shown when you raised it (or `{ session }` in the second argument), and stays until it's answered, even if the user moves to another chat and back. Pass `{ signal }` (an `AbortSignal`) to withdraw it: the promise then resolves with `action: 'dismissed'`.

Only your own servers' tools are asked about: those `MCPServers` gave the session. The CLI's own tools and the user's own MCP servers keep UNCLI's rules, so your app can't loosen their safety. It can tighten it: see "Limiting the CLI's own tools". The chat's trace shows "allowed by the app", with your reason.

## Limiting the CLI's own tools

A CLI has tools of its own: it searches the web, runs commands, edits files. `ToolLimits` turns kinds of them off for a session, whatever the prompt level, the user's safe list or the session type would allow:

```go
ToolLimits: func(session string) uncli.ToolLimits {
	if mayUseTheWeb(core.SessionMeta(session)) {
		return uncli.ToolLimits{}
	}
	return uncli.ToolLimits{No: []uncli.ToolKind{uncli.ToolWeb, uncli.ToolShell}}
},
```

| Kind | What it turns off |
|---|---|
| `ToolWeb` | Searching the web and reading pages |
| `ToolShell` | Running commands |
| `ToolWrite` | Creating, changing and deleting files |
| `ToolReadOutside` | Reading files outside the session's folder |
| `ToolAgents` | Starting agents of the CLI's own |

- **Limit the shell too.** A command can fetch a page, write a file or read one anywhere, so the other limits hold only together with `ToolShell`.
- **They only tighten.** Nothing here lets a tool run that wouldn't have.
- **When it's asked.** At the start of each turn. When the answer changes, the CLI is started again on the same conversation.
- **What the user sees.** The model is told the tool is off and that the user can't turn it on, and the trace says your app turned it off.
- **A tool UNCLI can't place** is refused while any limit is on.
- **Which CLIs keep them.** A provider's `CanLimit` lists the kinds it has been seen to keep. Claude Code and the Antigravity CLI keep all five. None of the plugin hub's agents has been checked yet. A session on a CLI that isn't known to keep a limit doesn't start, and says why. `BestEffort: true` starts it anyway: UNCLI still refuses what that CLI asks about, but it may use such a tool without asking.
- **MCP servers aren't covered.** Yours answer to `HostToolPolicy`. The user's own reach a session only if the session shares them, but one that does could offer a web search of its own.
- **Not yet in `uncli-core`.**

## Your providers and their models

Your settings can offer the CLIs and models your UNCLI has ("Claude Code · Sonnet") without any page open:

```go
for _, p := range core.Providers(ctx) {
	// p.ID ("claude"), p.Name ("Claude Code"), p.Ready, p.Reason (why not),
	// p.Models ([]uncli.Model{ID: "sonnet", Label: "Sonnet"}, …), p.DefaultModel
}
```

- **Ready** says a session can start on it now. When it can't, **Reason** says why in a sentence you can show: "Claude Code isn't installed in this UNCLI yet", "Claude Code isn't signed in".
- **Models** are the IDs `newSession`'s `model` takes. The first provider lists the ones its CLI reported, or its stable aliases (Opus, Sonnet, Haiku) until it has run once. Other CLIs list what their sign-in check reports, which may be none: then the CLI picks.
- **DefaultModel** is what a new session starts on when you give no model: the `chat` profile's model on the first provider, or "" where the CLI picks. Other profiles start on their own model.
- The first call checks each CLI's sign-in, which can take a few seconds; the answer is kept for half a minute.

Pass the ID to `newSession(…, { provider })`.

A provider also says its CLI's `Version`, whether it's `Updating`, and `HostTools`: whether its sessions get your `MCPServers`, `CanLimit` (see "Limiting the CLI's own tools") and `CostLimit` (see "Running a task without a page"). A model marked `Light` is a quick, cheap one, for small jobs; a CLI may have none marked.

## Your preferences

What a UNCLI user chooses in Settings, your app chooses for its UNCLI: as it starts, and while it runs. Pages show the result at once and can't change it.

```go
core, err := uncli.Start(uncli.Options{
	…
	Preferences: uncli.Preferences{AutoSummary: uncli.SummaryLong, PromptCache: uncli.CacheLong},
})

p := core.Preferences() // later, from your own settings
p.UnknownCommands = uncli.CommandsAsked
err = core.SetPreferences(p)
```

| Preference | What it sets | Left out |
|---|---|---|
| `QuickTasks` | The CLI and model for small jobs around a chat: summaries, and saying whether a command is safe | The light model of the session's own CLI, or that CLI's default if it has none |
| `Decisions` | A decision service of its own (SystemOne's API) that says whether a command is safe, with its key | The quick-task model says |
| `UnknownCommands` | What happens to a command UNCLI doesn't recognise: `CommandsJudged`, `CommandsInside` (runs if it stays in the session's folder) or `CommandsAsked` | `CommandsJudged` |
| `NeverAllowsWaiting` | Switching a chat to the prompt level Never also allows what's already waiting for an answer | It goes on waiting; only the next ones run |
| `PromptCache` | How long a conversation stays cached: `CacheAuto`, `CacheShort` or `CacheLong` | `CacheAuto`: the CLI decides |
| `AutoSummary` | Which answers summarise themselves: `SummaryOff`, `SummaryLong` or `SummaryAlways` | `SummaryOff` |
| `SmartBookmark` | Whether answers worth keeping bookmark themselves, and which `BookmarkKinds()` | Off |
| `NoMCPApps` | Stops MCP servers' own views being shown | They're shown |

- **They're yours to keep.** UNCLI doesn't save them, so give them each time you start it.
- **`SetPreferences` sets them all.** Start from `core.Preferences()` to change one. A value UNCLI doesn't know, or a CLI it doesn't have, is an error and changes nothing. At `Start`, a CLI that's no longer there isn't an error, so an old choice can't stop your app: the tasks say what's wrong.
- **No CLI you don't use.** Quick tasks never go to another CLI than the session's unless you name one.
- **The decision service's key** stays in memory, and no page can read it.
- **`uncli-core`** takes them as it starts, from a JSON file: `--preferences prefs.json`, with the names above in camel case (`{"autoSummary": "long"}`).

## Your sessions from your server

```go
for _, s := range core.Sessions(uncli.SessionFilter{Meta: "card:42"}) {
	// s.ID, s.Title, s.Provider, s.Model, s.Archived, s.Busy, s.Created, s.LastMessage
}
err := core.DeleteSession(ctx, id) // the card's gone, say
```

- An empty filter lists them all, archived ones too.
- Deleting one stops it if it's running. A page showing it hears `uncli-deleted`. Its folder stays, as when the user deletes it.

## Running a task without a page

`core.RunTask` gives a CLI one prompt and returns its answer, with no page and nobody to ask:

```go
r, err := core.RunTask(ctx, uncli.Task{
	Provider: "claude", Model: "haiku",
	System:   "You sort support emails.",
	Prompt:   email,
	Schema:   json.RawMessage(`{"type":"object","properties":{"urgent":{"type":"boolean"}},"required":["urgent"]}`),
	Meta:     "card:42",
	Tools:    uncli.ToolLimits{No: []uncli.ToolKind{uncli.ToolWeb, uncli.ToolShell}},
	Limits:   uncli.TaskLimits{Time: 2 * time.Minute, ToolCalls: 20},
})
if err != nil { … } // it never started: r is empty
if r.Status == uncli.TaskDone { use(r.Structured) } else { log(r.Status, r.Reason) }
```

- **An error** means it never started: the CLI isn't ready, or can't keep a limit. Once started, `Status` says how it ended (`TaskDone`, `TaskStopped`, `TaskFailed` or `TaskLimited`) and `Reason` why, in English.
- **The result** has the `Answer`, the `Model` it ran on, and the `Usage`: tokens, and `CostUSD` where the CLI gives one (0 where it doesn't).
- **`Schema`** asks for JSON. UNCLI checks the answer against it on every CLI, and sends it back once with what's wrong. It understands `type`, `properties`, `required`, `items`, `enum`, `const`, `anyOf` and `additionalProperties`, and ignores the rest.
- **Nobody is asked.** What would need the user's approval is refused, a `PolicyAsk` of yours too, and the model is told.
- **`HostTools: true`** gives it your `MCPServers`, asked for with the task's id. `core.SessionMeta(id)` gives its `Meta` while it runs. The user's own servers are never given.
- **Nothing is kept.** It shows in no list, and its folder goes when it ends. Cancel `ctx` to stop it.
- **At once.** Tasks run side by side, each a CLI process of its own, so limit how many you start.
- **Not yet in `uncli-core`.**

What each limit rests on:

| Limit | Kept by | On which CLIs |
|---|---|---|
| `Time` | UNCLI, which stops the CLI | Every one |
| `ToolCalls` | UNCLI, which counts them and stops the CLI | Every one. A call the CLI doesn't ask about may have run by then |
| `CostUSD` | The CLI, which checks between its calls to the model, so it can go over by one | Those with `CostLimit`: Claude Code. On another, the task doesn't start |
| Tokens | | None: a CLI says how many it used only as its turn ends |

## Restarting your app

`core.Busy()` lists the sessions with something in progress, so your app can wait before it restarts or updates itself:

```go
for _, s := range core.Busy() {
	// s.ID, s.Meta, s.Title, s.Task (from RunTask, not a chat), and s.State:
	//   uncli.Working     a turn is running
	//   uncli.Waiting     its turn waits for the user, which can last for days
	//   uncli.Background  no turn, but a command or agent it started still runs
}
```

An empty list means closing cuts nothing off. A turn can start just after you look, so you may also want to carry on what a restart did cut off: call `core.ResumeCutOff()` once, when your server is ready to answer for those sessions (`MCPServers` is asked about them, and their CLIs connect to your servers). Each is told it was interrupted, and carries on. It costs a turn each, so ask your users if they want it. Archived sessions are left alone.

## Hearing when a session waits

Your page hears `uncli-needs-approval` and `uncli-idle`, but only while it's open. To alert the user elsewhere, such as a push to their phone, have your server hear it too:

```go
core, err := uncli.Start(uncli.Options{
	…
	OnNeedsApproval: func(session string, prompt uncli.HostPrompt) {
		// "Your chat on “Trip” is waiting for your OK": prompt.Title, prompt.Detail
	},
	OnIdle: func(session string) { … },
	OnTurnEnd: func(t uncli.Turn) {
		// t.Session, t.Meta, t.Provider, t.Model, t.Status, t.Usage, t.Started, t.Ended
	},
})
```

- **`OnNeedsApproval`** is called each time a session starts waiting for the user on a card: a tool UNCLI asks about (your `PolicyAsk` among them), a question the model asks, or a plan to approve. It's called once a card is the user's to answer: one the decision model settles by itself never comes. `prompt` is your own words when you asked; otherwise UNCLI's, in English: what the CLI said it would do as the title, and the command or file as the detail.
- **`OnIdle`** is called each time a session's turn ends: the answer finished, was stopped, or failed.
- **`OnTurnEnd`** is called once for each turn as it ends, with what it used: tokens, and the cost where the CLI gives one. `Status` is `TurnDone`, `TurnStopped` or `TurnFailed` (with `Error`). A turn the CLI starts by itself counts too. Tasks don't: `RunTask` returns what they used.
- They're called whether or not any page is open, off your own goroutines, one at a time and in the order things happened. Map the session to your own things with `core.SessionMeta` or your own record.

## Your links, strings, mentions and context, and your keys

The `host` property is what your page does for the chat:

```js
chat.setAttribute('link-schemes', 'bruv') // keep bruv:… links in answers
chat.host = {
  // Every link clicked in an answer comes here first: true when you took it.
  openLink: href => href.startsWith('bruv:') && (openCard(href), true),
  // Your text for one of UNCLI's strings (keys as in its en.json), or
  // nothing to keep UNCLI's.
  t: (key, params) => myStrings[key],
  // @mentions: what matches the word typed after an @. Picking one puts
  // its insert in the message.
  complete: async query => (await searchCards(query)).map(c => ({ label: c.title, detail: 'card', insert: `[${c.title}](bruv:card:${c.id})` })),
  // What the user has in front of them now, asked for as each turn is sent.
  turnContext: () => describeOpenCard(),
  // Your own sign-in, sent with every request to src, when it's a token
  // rather than a cookie.
  headers: () => ({ Authorization: `Bearer ${myToken()}` }),
  // What Enter does in the message box, to match your own chat: "send"
  // (Shift+Enter for a new line) or "newline" (Ctrl+Enter sends). Left out:
  // the viewer's choice, or a new line on touch screens.
  enter: "newline",
  // Your own controls in the message box, drawn by UNCLI (below).
  composerControls: [/* … */],
}
```

**Your controls in the message box.** `composerControls` puts controls of your own in the message box's right-hand column, above Attach and Send, so the text keeps its full height. They're drawn in UNCLI's style so they fit it on a phone and the desktop alike:

```js
chat.host = {
  …,
  composerControls: [
    // Pick one of several: a drop-down showing the current one.
    { id: 'mode', label: 'Mode', value: mode, onChange: setMode, options: [
      { id: 'chat',    label: 'Chat',    icon: 'message-circle', tone: 'success', hint: "Can't change the board" },
      { id: 'suggest', label: 'Suggest', icon: 'list-checks',    tone: 'warning', hint: 'Changes wait for your review' },
      { id: 'edit',    label: 'Edit',    icon: 'pencil-line',    tone: 'danger',  hint: 'Changes apply at once' },
    ] },
    // A toggle: each click moves to the next state (Shift+click back); two states are on/off.
    { kind: 'toggle', id: 'length', label: 'Answers', value: length, onChange: setLength, states: [
      { id: 'brief', label: 'Brief', icon: 'shrink' },
      { id: 'full',  label: 'In full', icon: 'list-checks', tone: 'accent' },
    ] },
    // A single click: an action (or an options list of one).
    { id: 'review', label: 'Review edits', icon: 'list-checks', onClick: openReview },
  ],
}
```

- **Each item:** a `label`, an `icon` (a Lucide name from UNCLI's set; unknown names show a neutral icon), a `tone` (`accent`, `success`, `warning`, `danger` or `muted`, from the colours you theme) and a `hint`, shown as the tooltip.
- **Kind:** several `options` make a drop-down and one makes a plain button; `kind: 'toggle'` makes a toggle.
- **Values are yours.** `onChange` tells you what was picked. Set `host` again with the new `value` to show it, or don't, to refuse.
- **Narrow boxes:** in a message box below about 300 px, buttons and drop-downs show their icons only, with the label still as their name and tooltip.
- **Anything else** goes in the `composer-controls` slot, in the same place, with your own markup and styles.

- **Link schemes.** Links in answers keep only `http(s)`, `mailto`, `tel` and `file` targets unless `link-schemes` names your own. Schemes that can run code or carry content (`javascript`, `data` and the like) are never kept.
- **Links you don't take.** They open as in UNCLI: web links in the browser, and file links at the server's screen.
- **Mentions.** `complete` may answer at once or with a promise. While the user types an `@` and a word, the menu shows up to eight matches; Up, Down, Tab or Enter, and Escape work as in the slash-command menu.
- **Turn context.** `turnContext` is told to the model with that turn only, among the instructions the chat hides, quoted as what your app says the user has in front of them. The model weighs it as context, not as the user's request. Up to 8,000 characters are kept.
- **One host per page.** The schemes, strings and headers apply to every chat on the page. A page with only a `<uncli-session-list>` sets its headers with `setHostHeaders(fn)`, exported from `@goodegg/uncli-chat/element`.

**Keys.** Before the chat acts on Escape, or on Ctrl+Enter (Cmd+Enter), it sends `uncli-escape` or `uncli-submit`. They're cancelable: cancel one (`event.preventDefault()`) and the chat leaves that key alone, so layered dialogs of your own can decide first.

Your own single-key shortcuts need care, because the chat lives in a shadow root. While the user types in the message box, `document.activeElement` is the `<uncli-chat>` element itself, not the text box. A check like "is an input focused?" then says no, and your shortcut takes the keystroke. Look inside the element too:

```js
function typing() {
  let el = document.activeElement
  while (el?.shadowRoot?.activeElement) el = el.shadowRoot.activeElement
  return el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el?.isContentEditable
}
```

Or, inside a key handler, check where the key came from: `event.composedPath()[0]` is the text box.

## The side panel's tabs

The side panel beside the answer has UNCLI's tabs: **On this page** (`outline`: the answer's sections and summaries), **Artifacts** (`artifacts`: only for session types that keep them) and **File** (`file`: a file of the session's folder, watched). Choose which show, in which order, and add your own, with `host.sideTabs`:

```js
chat.host = {
  …
  sideTabs: [{ id: 'card', label: 'Card', icon: 'list-checks' }, 'outline'],
}
```

```html
<uncli-chat src="/uncli" session="…">
  <section slot="side-tab-card">…the card this chat is about…</section>
</uncli-chat>
```

- **Left out,** an embedded chat shows On this page and Artifacts. File is left out: a host's chat usually runs in a fresh folder with nothing to watch. With File left out, the eye buttons on an answer's changed files go too; with Artifacts left out, so do its view buttons.
- **`[]`** means no side panel at all, and no button for it in the header.
- **Your own tab** is `{ id, label, icon? }`, `icon` being one of UNCLI's icon names (a panel icon when left out). UNCLI draws the tab; its content is yours, in the slot `side-tab-<id>`: your page's own HTML, components and CSS. It fills the panel's height and scrolls within it.
- **`uncli-side-tab`** (`detail: { session, tab }`) comes when your tab shows: when the user picks it, opens the panel on it, or the chat moves to another session while it's showing. Fill it for that session then.
- **Remembered** with the layout (`storage-key`), your tabs included: the panel opens on the tab the user last chose, or the first of yours if it's gone.
- Set `host` again with a new `sideTabs` to change them.

## Walking through a page's changes

When a turn changes files, **Walk through** by its changed files plays the changes as slides, one changed place a slide (decisions 0029 and 0030). It costs nothing: the changes were recorded as the turn ran. **Explain** in the slides asks a model to explain them, in a call of its own (not the session), with the page's question and answer, and earlier pages if the user chooses; that costs a little. In a dialog, the walkthrough stays inside the element's box.

To leave Explain out, so your users can't spend on it, set `host.explain` to `false`. The walkthrough stays. Experimental, as its options may change.

## Your own controls, and restyling parts

**Slots.** Put your own controls inside the chat by giving the element children with a `slot` attribute. They stay in your page's DOM and get your page's styles.

| Slot | Where |
|---|---|
| `header-start` | At the start of the header's top line |
| `header-end` | At the end of the header's top line (your close button, say), so your header and the chat's can be one |
| `header-extra` | Under the chat's header (a pending-edits banner, say) |
| `composer-controls` | Inside the message box, above Attach and Send, after any `composerControls` |
| `below-composer` | Under the message box |
| `side-tab-<id>` | The content of your own side panel tab `<id>` (see "The side panel's tabs") |

```html
<uncli-chat session="s-code">
  <button slot="header-extra">3 edits waiting for review</button>
</uncli-chat>
```

**Parts.** Beyond the `--uncli-*` tokens, these parts can be restyled with `::part()`, for example `uncli-chat::part(composer) { border-top: 2px solid var(--brand); }`. Both layouts have the same parts.

| Element | Parts |
|---|---|
| `<uncli-chat>` | `header`, `page`, `approvals`, `navbar`, `composer`, `side-panel` |
| `<uncli-session-list>` | `list`, `item`, plus `item-current` on the one shown |

The part names are part of the contract; the structure inside them isn't.

## What's not there yet

- **Provider plugins, and signing in to a CLI that needs a terminal,** from your page.
- **Remote access for your own phone app,** switched on for your UNCLI.
- **Containers** in a host's UNCLI.
- **React, Vue and Angular wrappers,** generated from a Custom Elements Manifest.
