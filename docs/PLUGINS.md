# Provider plugins

A provider plugin adds an AI CLI to UNCLI without Go code: a `provider.yaml`
that describes the CLI, run by UNCLI's generic adapter
(`app/internal/adapter/manifest`, decision 0013). UNCLI's built-in providers
(Claude Code, the Antigravity CLI) are Go adapters and don't use it.

A plugin suits a CLI that:

- runs headless and stays up for many turns, reading one JSON message a line
  on stdin and writing one JSON event a line on stdout;
- can be downloaded as a single binary, with a checksum;
- signs in through its own app or terminal (UNCLI checks the sign-in, it
  doesn't perform it).

A CLI that speaks **ACP** (the Agent Client Protocol) needs even less: see
"ACP plugins" below (decision 0014). A CLI that needs more (another control
protocol, one process per turn) needs a Go adapter for now.

## Where plugins live

```
<UNCLI config folder>/providers/<id>/provider.yaml
```

The config folder is `%APPDATA%\uncli` on Windows. The folder's name must be
the manifest's `id`, and the id can't be a built-in's (`claude`,
`antigravity`).

## Trust

A plugin does nothing until the user enables it in Settings → AI Providers.
Settings first shows:
- where its CLI is downloaded from;
- the command it runs;
- whether it switches off the CLI's own permission checks.

Enabling approves the manifest as it is: UNCLI keeps its SHA-256, and a
changed manifest has to be enabled again. A disabled plugin's CLI is never
downloaded or run, not even to check its sign-in.

## The manifest

`app/testdata/providers/antigravity/provider.yaml` is a complete,
working example: the Antigravity CLI as a plugin. The sections:

### Who it is

```yaml
id: example-cli          # lower-case letters, digits and dashes
name: Example CLI        # the CLI, in setup and settings ({cli} in UNCLI's text)
agent: Example           # who acts in a session ({agent})
account: Example         # the account it signs in with ({account})
signin: elsewhere        # its own app or terminal signs it in
```

### install

Builds are pinned: a version, and per platform (`goos/goarch`) an https URL
with a `sha512` or `sha256`. UNCLI downloads into its own cache, never the
user's install. `latest` optionally reads the newest build from a JSON
release manifest: `{platform}` in its URL becomes the name in `platforms`,
and `version`, `binary` and `sha512`/`sha256` name the fields to read.

```yaml
install:
  pinned: 1.2.0
  binary: example
  builds:
    1.2.0:
      windows/amd64: {url: https://…/example-1.2.0.exe, sha512: …}
  latest:
    url: https://…/manifests/{platform}.json
    platforms: {windows/amd64: windows_amd64}
    version: version
    binary: url
    sha512: sha512
```

A build can be an **archive** (zip or tar.gz) holding the program and its
files: say so with `archive`, or let the URL's `.zip`, `.tar.gz` or `.tgz`
say it, and name the program in it with `path` (forward slashes). The
archive is unpacked whole into UNCLI's cache.

```yaml
      windows/amd64:
        url: https://…/goose-x86_64-pc-windows-msvc.zip
        sha256: …
        path: goose-package/goose.exe
```

A CLI that ships only on **npm** names its package, the program in it, and
the sha256 of the plugin's `package-lock.json` (beside the manifest)
instead of `builds`. UNCLI installs the pinned version with `npm ci
--ignore-scripts` and runs the program with its own Node, so every package
is the one the lockfile pins and no install script runs. `status` and
`launch` arguments go to the program. `uncli-plugin lock <plugin folder>`
makes the lockfile and fills in `lock`.

```yaml
install:
  pinned: 2.14.0
  binary: codex-acp
  npm:
    package: "@agentclientprotocol/codex-acp"
    script: dist/index.js
    lock: b0801448…
```

### env, state

`env` is set for every run; use it to stop the CLI updating itself. `state:
true` gives the CLI a folder of UNCLI's, `{state}` in arguments.
`statePaths` are its bookkeeping folders in it: writing there isn't counted
as changing the user's files.

### launch

`args` always. The others are added when they apply, and can use `{state}`,
`{resume}`, `{id}`, `{model}` and `{effort}`:

```yaml
launch:
  args: ["--state={state}", "--input", "json", "--output", "json"]
  resume: ["--conversation", "{resume}"]   # resuming a conversation
  newId: ["--session-id", "{id}"]           # a new one, if the CLI takes UNCLI's id
  model: ["--model", "{model}"]
  effort: ["--effort", "{effort}"]
  plan: ["--mode", "plan"]                  # the plan permission mode
  approvals: ["--yes-to-all"]               # only with approvals.hook: see below
```

### turn

One line on stdin per message; `{text}` is the message (UNCLI's directives
first). Any JSON shape:

```yaml
turn:
  line: {event: user, message: {content: "{text}"}}
```

### status and models

`signin: device` runs `status.login` hidden and shows the link and code it
prints (Settings → AI Providers → Sign in, here or on a paired phone); it can
be approved on any device. `status.deviceUrl` and `status.deviceCode` are
patterns for the two; a CLI that prints a link with no code to compare says
`deviceCode: none`. The command must run without a terminal, and not open a
browser itself: UNCLI does. `status.args` runs the CLI to check its sign-in. `status.login` is how to
start it for the user to sign in: UNCLI opens it in a terminal window, or
draws its terminal on a paired phone
(Settings → AI Providers → Sign in in a terminal) and notices when the
sign-in lands. It's signed in when the
output matches `status.signedIn` (a pattern) or, without one, when it lists
models. `models.line` is a pattern for one model a line: its id, then
optionally its display name.

```yaml
status:
  args: ["models"]
  method: Google
models:
  line: '^([^\s:]+)\t(.+)$'
```

`models.light` names the CLI's light models, the quick and cheap ones, by a
part of their id or name, the best first: `light: [flash-lite, flash]`. An
app that embeds UNCLI runs its quick tasks on the first one the account has,
or on the CLI's default without one. UNCLI 0.32 and later read it; an
earlier one refuses the manifest.

A CLI with no command that says whether it's signed in can name the files
its sign-in leaves in its state folder, `status.signedInFiles`: it's signed
in only once one of them is there. An ACP agent that lists its models only
as a conversation starts needs no `models.line`: the models its sessions
report are kept and offered.

```yaml
status:
  args: ["--list-models"]
  signedInFiles: ["{state}/.gemini/oauth_creds.json", "{state}/.gemini/.env"]
```

### capabilities

What the CLI can do, as UNCLI's capability names: `partialStreaming`,
`resume`, `usageReporting`, `thinkingEvents`, and `images` and `documents`
(below). A line plugin can't do live model switches, interrupts or slash
commands; UNCLI stops the process to interrupt and starts it again for a
new model. An ACP plugin does all of these (below).

### attachments

The files the CLI takes, by exact media type. The file picker offers these,
a drop takes these, and anything else is refused with the reason before
it's sent:

```yaml
attachments: [image/png, image/jpeg, application/pdf, audio/mpeg]
```

UNCLI attaches `image/png`, `image/jpeg`, `image/gif`, `image/webp`;
`application/pdf`, `text/plain`; `audio/mpeg` (.mp3), `audio/wav`,
`audio/mp4` (.m4a), `audio/ogg` (.ogg, .opus), `audio/flac`; `video/mp4`,
`video/quicktime` (.mov) and `video/webm`. Any other type is an error, as is
the whole key to an UNCLI older than it (0.27.0-alpha and before). List a
type only once the CLI has been seen to read it.

Without `attachments`, `images: true` under `capabilities` stands for the
four image types and `documents: true` for PDF and text, and an ACP plugin
takes both. Text files are always taken: they go in the message.

A CLI whose turn line is text is sent its other files as paths to read:
each is saved in `{state}` and listed after the question, for the model to
read with its own tools. An ACP agent gets them as ACP's content blocks, or
as links to the saved files.

MCP sign-in (`mcpSignIn`, decision 0020) isn't open to manifests yet. A
CLI that can report its MCP servers and sign them in would add it through
its adapter or ACP driver: the `CtlMCPSignIn`, `CtlMCPCallback`,
`CtlMCPReconnect` and `CtlMCPSignOut` controls in, and `EvMCPServers` and
`EvMCPAuth` events out. Until then a plugin's sessions show no MCP servers.

A plugin that isn't ACP can't yet be given a session's MCP servers: the
manifest has no way to say how its CLI takes them.

### events

Every output line is matched against every rule in order. A rule applies
when every field in `when` holds (a value, or one of a list). Paths are
dotted (`step_update.tool_info.name`; a number indexes a list). A line no
rule matches is logged as unknown. What a rule can do, in this order:

| Part | What it does |
| --- | --- |
| `session: {id, model, tools, permissionMode}` | The conversation's id (what resume takes) and what the CLI says it runs with |
| `turnStarted: true` | A turn begins (the turn's usage starts from zero) |
| `text: {delta, block, done}` | Streamed text, gathered per `block` until `done` holds, then the block is complete; or `whole` for a complete block |
| `usage: {input, output, cacheRead, cacheWrite}` | Adds the line's tokens to the turn's (several paths are summed) |
| `tool: {id, name, input, done, ok, output, error, denied}` | A tool call: started the first time its `id` (a template, e.g. `"{session}:{step}"`) is seen, finished when `done` holds; `ok` says it worked; an `error` present means it failed, and `denied` is the words that mean it was refused |
| `result: {ok, text, error, errorCode, interrupted, durationSeconds or durationMs, durationTotal, usage, cost, costTotal, denials}` | The turn's end. `usage: turn` uses what the turn's lines added up to; `durationTotal` and `costTotal` mean the values are running totals for the process |

A rule with only `when` marks lines as known that need no event.

### tools

What each tool does, in UNCLI's action kinds (`shell`, `read`, `search`,
`write`, `edit`, `web`, `mcp`, `question`, `plan`, `agent`, `internal`,
`other`). UNCLI decides when to ask from these alone. A tool that isn't
listed is `other`, which asks.

```yaml
tools:
  shell: {dialect: {windows: powershell, other: bash}}
  kinds: {run_command: shell, view_file: read, write_to_file: write}
  prefixes: {"mcp_": mcp}
  command: [CommandLine]            # arguments holding a shell command
  path: [AbsolutePath, TargetFile]  # arguments holding a file
  mcp: {server: [ServerName], tool: [ToolName], args: [Arguments]}  # args: the tool's own arguments, if the call wraps them
  summary: [toolSummary, CommandLine]
  touched: {write_to_file: write}   # files the page lists as changed
  limits: [shell, write]            # kinds of tool it can be kept from
```

`limits` are the kinds of its own tools an app that embeds UNCLI can turn
off for it (decision 0062): `web`, `shell`, `write`, `read-outside` (reading
files outside the session's folder) and `agents`. List one only once the
real CLI has been seen to ask UNCLI before every use of such a tool, with
none let through by a setting of its own. UNCLI refuses them as it asks.
Without `limits`, a session with one doesn't start on the CLI unless the app
accepts a best effort.

An ACP agent that calls MCP tools through one tool of its own may also load
them up front, each under one flat name, `<prefix><server>_<tool>`. Say so
with `mcp.eager`, and both are the same tool to the safe list, a host's
policy and the card:

```yaml
  mcp:
    server: [ServerName]
    tool: [ToolName]
    args: [Arguments]
    eager:
      prefix: mcp_
      drop: [toolSummary]        # arguments the CLI adds to the tool's own
      title: "MCP Tool {tool}"   # the call's title, as the CLI writes it otherwise
```

The name is matched against the session's own servers, never split at its
underscores. One that fits none of them, or several, always asks.

### approvals

Without `approvals`, the CLI keeps its own permission checks, and in
headless mode usually refuses anything that needs permission.

With `approvals.hook`, UNCLI's hook decides every tool call: the same
cards, safe list, prompt levels and unattended mode as the built-in
providers (decision 0012). `files` are written into `{state}` before the
CLI starts; `{hook:<event>}` is the command that runs UNCLI's hook for that
event. `events` say how to read each call and write UNCLI's answers. One
`tool` event is required, and `instructions` optionally gives the session's
system prompt before each model call.

```yaml
approvals:
  hook:
    files:
      "{state}/config/hooks.json":
        uncli:
          PreToolUse:
            - matcher: "*"
              hooks: [{type: command, command: "{hook:pre-tool}", timeout: 86400}]
    events:
      pre-tool:
        kind: tool
        id: "{conversationId}:{stepIdx}"   # the same id as the stream's tool
        name: toolCall.name
        input: toolCall.args
        allow: {decision: allow}
        deny: {decision: deny, reason: "{reason}"}
```

`launch.approvals` (arguments that switch the CLI's own checks off) is only
allowed with a hook. Before relying on it, check against the real CLI that
every way the hook can fail (a crash, a timeout, output that isn't JSON, an
empty answer) refuses the call. `TestAntigravityHookFailsClosed` in
`app/internal/integration` shows how.

## ACP plugins

`protocol: acp` is for CLIs that speak the Agent Client Protocol (Grok
Build's `grok agent stdio`, and other ACP agents). The protocol defines
turns, events and approvals, so the manifest has no `events`, `turn`,
`launch.approvals` or hook:
- the agent asks before each tool call, and UNCLI answers with its "once"
  options (the safe list remembers what you teach it);
- Stop is a real cancel;
- resume is `session/load`;
- the model chosen in UNCLI is set with `session/set_model` (or the
  model option of `session/set_config_option`) when `session/new` offers
  a choice, as the session starts and whenever it's switched, so an agent
  that takes no `--model` gets it too. One that offers no choice is
  started again for a new model;
- attachments go as ACP content: an image as an image block, and any
  other file as an embedded resource, when `initialize`'s
  `promptCapabilities` says the agent takes them; otherwise the file is
  saved and sent as a `resource_link` to it.

UNCLI offers the agent no files or terminal, so it uses its own tools.
It does give it the session's MCP servers (a profile's, and an embedding
app's own, decision 0045) in `session/new` and `session/load`: those over
stdio always, and those over HTTP or SSE when the agent's `initialize`
says it takes them. A server it can't take is named in a message when the
session starts. An ACP plugin has the `hostTools` capability, which says
an app's own servers (always HTTP) reach it. An agent that takes no HTTP
servers says `capabilities: {hostTools: false}`.

What an ACP manifest adds:

```yaml
protocol: acp
signin: device                  # or elsewhere
files:                          # written into {state} before it starts
  "{state}/config.toml": |
    [cli]
    auto_update = false
settings:                       # merged into the CLI's own JSON settings in {state}
  "{state}/settings.json":      # these are set; the rest of the file is kept
    general: {enableAutoUpdate: false}
env: {GROK_HOME: "{state}"}     # {state} works in env values
launch:
  args: ["agent", "--no-leader"]
  model: ["--model", "{model}"]
  tail: ["stdio"]               # always last: the subcommand
status:
  args: ["models"]
  signedOut: "(?i)not authenticated"   # a pattern that means signed out
  login: ["login", "--device-auth"]    # prints a link and a code
  deviceUrl: 'https://accounts\.x\.ai/\S+'
  deviceCode: '\b[A-Z0-9]{4}-[A-Z0-9]{4}\b'
acp:
  usage:                        # paths into a prompt's result, if the agent reports usage
    input: _meta.usage.inputTokens
    output: _meta.usage.outputTokens
    cost: _meta.usage.costUsdTicks
    costScale: 0.0000000001
  # where session/new and session/load take the session's instructions
  # (the profile's system prompt and UNCLI's own), if the agent has a
  # field for them; without one they go with the first message;
  # the Antigravity CLI's is _meta.antigravity.systemPrompt.append
  instructions: _meta.myagent.instructions
  # set it if the agent isn't told why a call was refused and ends its turn
  # there with no reply: UNCLI then goes on with the turn, giving the reasons
  tellRefusals: true
```

### container

On Windows a session can run in a container, a Linux of UNCLI's own. An ACP
CLI with a Linux build runs there when its manifest has a `container:`
block (decision 0052):

```yaml
install:
  pinned: 1.2.0
  builds:
    1.2.0:
      windows/amd64: {url: …, sha256: …}
      linux/amd64: {url: …, sha256: …}        # Ubuntu containers (glibc)
      linux-musl/amd64: {url: …, sha256: …}   # Alpine ones, if there's a build
container:
  env: {XDG_DATA_HOME: "{state}/data"}        # what puts its state in {state} there, besides env
  signIn: ["{state}/data/mycli/auth.json"]    # the files its sign-in leaves
  signInOptional: true                        # it can be used signed out
```

In a container `{state}` is a folder of the session's own, whether or not
the manifest has `state: true`. The user signs in once for every container:
UNCLI runs `status.login` in one and gives each session a copy of the
`signIn` files. List every file the sign-in needs, and check that the CLI
keeps it in a file: a Linux keyring isn't there. An npm CLI can't run in a
container yet.

`app/testdata/providers/grok/provider.yaml` is the complete Grok Build
plugin. The plugin hub has it, so Settings installs it.

## The plugin hub

The hub ([uncli-cli-plugins](https://github.com/harvey-withington/uncli-cli-plugins),
decision 0039) is the community's plugins, which Settings → AI Providers
lists and installs. A plugin there is a folder named after its id: its
`provider.yaml`, a `plugin.json` (`description`, `homepage`, `maintainers`,
and `reports`, which the hub's bot keeps), and an npm plugin's
`package-lock.json`.

Its status comes from reports, for the manifest as it is (its hash):
**tested** once someone says it works, **broken** when the newest report
says it doesn't, **untested** until then.

To share a plugin, from UNCLI:

1. Put its folder in the config folder's `providers`, and press **Check for
   new plugins** in Settings → AI Providers.
2. Enable it and try a session.
3. Press **Share to the hub** under it. The hub's submission form opens on
   GitHub with the manifest filled in; say what the CLI is and submit it.

A bot checks the manifest as UNCLI would load it, makes an npm plugin's
lockfile, and opens a pull request for a maintainer, or comments with what
to fix. **It works** and **It doesn't work** open a report the same way.

`uncli-plugin` (`app/cmd/uncli-plugin`) is the hub's tooling, and works
locally too:

```
go run github.com/harvey-withington/uncli/app/cmd/uncli-plugin@main check <plugins folder>
go run github.com/harvey-withington/uncli/app/cmd/uncli-plugin@main lock <plugin folder>
```

## Testing a plugin

1. Record what the CLI prints for a few turns into
   `app/testdata/streams/<id>/<version>/`: plain turns, a resume, tool calls
   with the hook allowing and denying, a sub-agent, an error. For hooks, keep
   what the hook was sent too. `app/testdata/streams/README.md` describes
   the layout.
2. Load the manifest in a test with `manifest.Load` and feed it the fixtures:
   nothing should come out unknown, and the events should be what the
   recording shows. `app/internal/adapter/manifest/compare_test.go` does
   this for the Antigravity manifest, against UNCLI's own adapter.
3. Run it for real: put it in the config folder, enable it, and start a
   session (`TestAntigravityAsAPlugin` in `app/internal/integration`).
