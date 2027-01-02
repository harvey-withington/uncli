# Recorded CLI streams

Raw stdout from real CLI runs, one folder per provider and pinned version.
These are the contract the adapters are tested against: every file here must
parse without error, and unknown lines must come out as `EvUnknown`.

For each stream `<name>.jsonl` there may be:

- `<name>.in.jsonl`: the lines UNCLI wrote to stdin (turns, control requests
  and control responses), in order.
- `<name>.args.txt`: the CLI arguments after the binary.
- `<name>.stderr.txt`: what it printed on stderr, where that matters.

Paths, the account email and the org id are scrubbed (`C:\uncli-spike`,
`user@example.com`, a zero uuid). Signatures and ids are left as recorded.
Recordings from 2.1.322 on run in a config folder of their own on the
models-only token, so they carry nothing of the recorder's own setup (MCP
servers, claude.ai connectors, skills, commands).

**Moving to a new CLI version** (every release, `.claude/skills/conventions`):
`cd app && go run ./cmd/uncli-record [-cli antigravity] -version <new>`
replays each fixture's `.args.txt` and `.in.jsonl` against the new version
and writes its folder here: turns one at a time, interrupts once the answer
is streaming, the CLI's own requests answered as recorded (for the request
it actually made), the MCP sign-ins against `claude/mcp-oauth-server.mjs` in
a config folder of their own, and the import transcript under
`../transcripts`. It takes small real turns, on the models-only token for
containers (sign in for containers first) and Antigravity's own sign-in. Then
pass the tests, bump `PinnedVersion` and update the sections below. Tests
check what a recording says (its answers, costs and session ids), not one
version's wording. A resume's `.args.txt` is saved naming the session it
resumed in the new recording, so the next one finds it; check that each
resume fixture still remembers (a stale id starts a new conversation in
Antigravity, and fails at once in Claude Code).

## claude/2.1.358

Recorded with Claude Code 2.1.358 (`latest` on 2026-12-25) by
`uncli-record`, on Haiku 5.5 (`--model haiku`). The work folder was a git
repository holding `notes.txt` (the lines one to ten). `single-turn` was
given an input of its own (the 2.1.285 recording had none). The fixtures
below show the same as they did for 2.1.285, 2.1.322, 2.1.325, 2.1.332,
2.1.335, 2.1.337, 2.1.346, 2.1.351, 2.1.352 and 2.1.354, except where it says. Since 2.1.354 the tools include `SavePlugin`. Which windows
`single-turn`'s `rate_limit_event` lists depends on the account when it's
recorded. The slash commands no longer include `/design` (2.1.351 lists `/design-sync` instead). `perm-accept-edits-bash-allowlist` was recorded twice for 2.1.346 and 2.1.358: on
the first run the model stopped after the denied `git --version` and
never ran `git status`.

| Fixture | What it shows |
| --- | --- |
| `single-turn` | One turn, stdin closed after it; full `system/init` and `result` |
| `multi-turn-partial` | Three turns on one process with `--include-partial-messages`; `init` repeats every turn; cost is cumulative |
| `interrupt-then-continue` | `interrupt` control request mid-answer, `result/error_during_execution`, then a normal turn |
| `resume-partial` | `--resume <id>` of `multi-turn-partial`; same session id, remembers context |
| `set-model-live` | `set_model` control request switches haiku to sonnet without a respawn |
| `session-id-tool-use` | `--session-id <uuid>` chosen by the caller; Write and Read tool calls with results |
| `slash-commands` | `/cost`, `/context`, `/compact`, `/model`, `/help`, `/clear` sent as text; `compact_boundary`, `conversation_reset` |
| `perm-host-no-handler` | Default `--permission-prompts host` with no handler: tool silently denied |
| `perm-prompts-none` | `--permission-prompts none`: automatic denial, `system/permission_denied` |
| `perm-mode-dontask` | `--permission-mode dontAsk`: denial by mode |
| `perm-accept-edits-bash-allowlist` | Code profile shape: `acceptEdits` + `Bash(git status:*)`; Write allowed, other Bash denied |
| `perm-stdio-allow` | `initialize` handshake, then `--permission-prompt-tool stdio` `can_use_tool` request answered allow |
| `perm-stdio-deny` | Same without `initialize`, answered deny |
| `set-permission-mode-live` | `set_permission_mode` switches `acceptEdits` to `default` on a live process: the first Write runs unasked, the second is asked; MCP tools are asked about |
| `mcp-status-tool-hints` | `mcp_status` sent mid-turn returns each MCP tool with its annotations (`readOnly`, `destructive`, `openWorld`, true ones only); read and destructive tool calls both asked. The server is `claude/mcp-notes.mjs` (`claude/mcp.json`) |
| `subagent-background` | A sub-agent started in the background (`run_in_background`): `background_tasks_changed` and `task_started`, its own lines with `parent_tool_use_id`, `task_notification`; the turn ends (`result`) saying it launched the agent, then the CLI starts **a turn of its own** with no user message (`init`, `status: requesting`) and answers with the agent's result |
| `subagent-foreground` | A sub-agent the main agent waits for: one turn, the agent's lines with `parent_tool_use_id`, its hand-back as the Agent tool's result, one `result` |
| `edit-tool-result` | `acceptEdits` with Read and Edit allowed: an Edit's `tool_use_result` carries `structuredPatch` hunks (`newStart` plus context lines), from which the changed line is found; a Read's carries the file |
| `wsl-perm-stdio-allow` | Not in this folder (recorded by hand in a container, for 2.1.285; `uncli-record` leaves it out). The `linux-x64-musl` build in an UNCLI WSL distro (Alpine 3.24.2, user `uncli`), run through `wsl.exe -d <distro> --cd <dir> -- claude …` and signed in with `CLAUDE_CODE_OAUTH_TOKEN` passed through `WSLENV`: the same `initialize` handshake and `can_use_tool` request as `perm-stdio-allow`, with Linux paths; `initialize` reports the account only as `{"tokenSource":"CLAUDE_CODE_OAUTH_TOKEN"}` |
| `wsl-perm-stdio-deny` | Not in this folder either. Same, answered deny: nothing written, the answer is DENIED |
| `resume-lost` | `--resume` of a conversation the CLI no longer has (its files removed, as when a container is rebuilt): `No conversation found with session ID: <id>` on stderr, one `result` with `error_during_execution`, `num_turns: 0`, then exit 1 |
| `image-input` | Base64 PNG image content block on stream-json input |
| `append-system-prompt` | `--append-system-prompt` and `--disallowedTools Bash` |
| `chat-profile-minimal` | Chat profile flags: `--system-prompt`, `--tools`, `--strict-mcp-config`, `--setting-sources ""`, `--disable-slash-commands` |
| `system-prompt-snapshot-resume` | Resume with a different `--append-system-prompt`: the original prompt still applies |
| `error-bad-model` | Unknown model: `result` with `is_error`, assistant `error: model_not_found` |
| `error-not-logged-in` | No credentials: `result` with `is_error`, assistant `error: authentication_failed` |
| `error-token-rejected` | A token the API rejects (`CLAUDE_CODE_OAUTH_TOKEN`, from `.args.txt`'s `env:` line), standing in for an expired sign-in |
| `document-input` | A PDF as a base64 `document` content block |
| `text-between-tools` | Written for 2.1.346 on 2026-12-17 (no earlier version). A Bash call, a text block (a sentence with a link) as its own `assistant` line as soon as it's written, then two `sleep 15` calls (started together for 2.1.346, one after the other for 2.1.351): the text comes before the first sleep.s result, so UNCLI can show it while they run; then "Done." and `result` |
| `mcp-elicit-form` | Written for 2.1.351 on 2026-12-17 (no earlier version). An MCP tool (`book_room`, allowed by `--allowedTools`) asks with a form: a `control_request` of subtype `elicitation` with `mcp_server_name`, `message`, `mode` "form", `requested_schema` (text with a minimum length, a whole number with bounds and a default, yes/no, a titled choice; two required) and `property_order`. The answer is a `control_response` with `action` "accept" and `content`, which the server's tool returns. The server is `claude/mcp-elicit.mjs` (`claude/mcp-elicit.json`) |
| `mcp-elicit-decline` | As `mcp-elicit-form`, answered with `action` "decline" and no content |
| `mcp-elicit-url` | The `open_portal` tool asks with a link: `mode` "url", `url` and `elicitation_id`, no schema; answered `action` "accept" with no content |
| `mcp-elicit-complete` | `confirm_in_portal`'s link, accepted; its server then says the user finished there, which the CLI passes on as `system` `elicitation_complete` (`mcp_server_name`, `elicitation_id`) before the tool's result |
| `mcp-elicit-decided` | `portal_decided`'s link, left unanswered (`{"type":"control_response","unanswered":true}` in `in.jsonl` tells the recorder not to answer); its server withdraws it (`notifications/cancelled`), and the CLI sends `control_cancel_request` with the request's id |
| `mcp-elicit-ends` | `portal_ends`'s link, left unanswered; its tool returns with it still open, and the CLI sends `control_cancel_request` too |
| `mcp-apps-view` | Written for 2.1.351 on 2026-12-18 (no earlier version). MCP Apps, with `env: CLAUDE_CODE_MCP_APPS_HOST=1` in `args.txt`: the CLI declares `io.modelcontextprotocol/ui` (mime type `text/html;profile=mcp-app`) to the server. `mcp_status` gives each tool's `_meta.ui` (`resourceUri`, and `visibility` ["app"] for `refresh`, which init's tools leave out); `weather`'s result comes with `structuredContent` in `tool_use_result`, its text content replaced by the JSON. Then `mcp_read_resource` (`serverName`, `uri`) answers the view's `contents`; `mcp_call` (`serverName`, the CLI's tool name, `arguments`, `check_permissions`) asks with `can_use_tool` (`tool_use_id` `toolu_mcp_call_…`), allowed, and answers `{content, structuredContent}`; a non-`ui://` read is refused. The server is `claude/mcp-apps.mjs` (`claude/mcp-apps.json`) |
| `mcp-apps-off` | The same server without the variable: its `offered` tool says the client offered no extensions; `mcp_status` still gives `_meta.ui` |
| `ask-user-question` | The `AskUserQuestion` tool asked over stdio: two questions in one `can_use_tool`, answered |
| `exit-plan-mode` | `--permission-mode plan`: the plan presented with `ExitPlanMode` over stdio |
| `mcp-auth-local`, `mcp-auth-callback`, `mcp-auth-custom`, `mcp-auth-clear` | The MCP sign-in control requests against `claude/mcp-oauth-server.mjs` (`claude/mcp-oauth.json`), with no model turn, in a config folder of their own: through the CLI's own listener, by passing the redirect with `mcp_oauth_callback_url`, with a custom redirect, and clearing a sign-in |

The import transcript (`../transcripts/claude/2.1.358`) is a conversation as the CLI saved it: a write, a question, `/compact`, one more turn.

## antigravity/1.6.7

Recorded with the Antigravity CLI (`agy`) 1.6.7 on Windows on 2027-01-01, over ACP (`agy --gemini_dir=C:\uncli-agy --model gemini-4-hydrogen-low acp`, decision 0050), by `go run ./cmd/uncli-record -cli antigravity -version 1.6.7`. The recorder doesn't replay an older version's fixtures: it runs the fixtures `agyFixtures` in `cmd/uncli-record/agy.go` defines, through the built-in adapter (its command, state folders and the ask rules in `antigravity-cli/settings.json`) and UNCLI's own ACP driver, which sends each turn once the last one has ended and answers each `session/request_permission` (allowing all but the tools the fixture denies). Each `.jsonl` is everything agy printed; `.in.jsonl` is everything the driver wrote, which the adapter's tests check it still writes, line for line; `.args.txt` is agy's arguments. The work folder held a `note.txt` saying "The colour is teal."

session/new reports the account's default model (`currentModelId: gemini-4-neon-high`) whatever `--model` says, so the driver's `session/set_model` is what picks the model (a `config_option_update` follows). Every tool call the ask rules cover (`read_file`, `write_file`, `run_command`, `call_mcp_tool`, and the URLs it reads) comes as `session/request_permission` with the call as a `tool_call` (`name`, `args`, `rawInput`, `kind`, `title`) and options `allow` (`allow_once`) and `deny` (`reject_once`); `list_dir`, `grep_search` and `search_web` don't ask.

| Fixture | What it shows |
| --- | --- |
| `tools-allow` | `read_file` (`Path`), `write_file` and `run_command` (`CommandLine`, PowerShell), each asked about and allowed, as `tool_call` (`pending`, then `in_progress`) and `tool_call_update`s to `completed`; `usage_update`s, and the prompt's result with `usage` (`inputTokens`, `outputTokens`, `cachedReadTokens`, `cachedWriteTokens`, `thoughtTokens`) |
| `tools-deny` | A refused `run_command`: its `tool_call_update` ends `failed`, and the agent says it was denied |
| `mcp-tool` | The notes server (`../../claude/mcp-notes.mjs`) in the session's own state folder's `config/mcp_config.json` (decision 0045; session/new names no servers): the CLI reads each tool's schema (`read_file` of `antigravity-cli\mcp\<server>\<tool>.json`, asked about too), then calls it as `call_mcp_tool` (`ServerName`, `ToolName`, `Arguments`) with `kind: "execute"`; `delete_note` is refused |
| `multi-turn` | Two prompts in one session |
| `resume` | `session/load` of `multi-turn`'s session: the CLI replays it (`user_message_chunk`, `agent_message_chunk`) before its answer, then remembers the number |
| `instructions` | The session's instructions in session/new's `_meta.antigravity.systemPrompt.append`; the answer ends with them |
| `plan` | `session/set_mode` to `plan` (the CLI ignores `--mode` over ACP; session/new reports `default`), then `current_mode_update`; the CLI reads what it needs (asked about) and answers with the plan, writing nothing in the workspace (1.6.1 wrote it as `implementation_plan.md` in its brain folder) |
| `subagent` | `invoke_subagent` as a tool call of its own (`kind: "other"`, not asked about); the sub-agent's `read_file` asks as the session's own call, with nothing linking it to the sub-agent |
| `cancel` | `session/cancel` after three chunks: the prompt's result has `stopReason: "cancelled"` |
| `error-bad-model` | An unknown model: `session/set_model` fails (`-32602`, `Unknown model ID: no-such-model`), and the turn runs on the default |

## antigravity/1.5.23

The hook protocol's fixtures: the built-in provider used it until it moved to ACP (decision 0050), and a provider plugin can still use it (`app/testdata/providers/antigravity`).

Recorded with the Antigravity CLI (`agy`) 1.5.23 on Windows on 2026-12-03 (`mcp-tool-hook` on 2026-12-18), on Gemini 4 Hydrogen (Low) (`--model gemini-4-hydrogen-low`; the account's Gemini 3.8 models were gone that day, for 1.5.19 too), with `--gemini_dir=C:\uncli-agy` (decision 0012), by `go run ./cmd/uncli-record -cli antigravity`, which replays each fixture's `.args.txt` and `.in.jsonl` and answers the hook as UNCLI does. Turns are `{"event":"user","message":{"content":"…"}}` lines; each is sent after the previous turn's `result`. `<name>.hook.jsonl` holds what the `PreToolUse` hook was sent for each tool call, one JSON object a line. The work folder held a `note.txt` saying "The colour is teal."

| Fixture | What it shows |
| --- | --- |
| `multi-turn` | Two turns on one process: `init` once (with the model when `--model` is given), `step_update` per step (`user_input`, `agent_response` with `text_delta`), each answer step's own `usage` when it's `DONE`, and `result` per turn with cumulative `usage` and `num_turns` |
| `resume` | `--conversation <id>` of `multi-turn`: a `system_message` step, then it remembers the number |
| `error-bad-model` | An unknown `--model`: one `result` with `status: ERROR`, `finished_reason: error` and the available models in `error`, the same on stderr, exit 1 |
| `tools-hook-allow` | `--dangerously-skip-permissions` with UNCLI's hook allowing: `read_file` (`Path`), `write_file` (`Path`, `Content`) and `run_command` (PowerShell) as `tool` steps (`ACTIVE`, then `DONE` with `output`); `init` still lists the 1.3.1 names (`view_file`, `write_to_file`). The hook gets each call's full arguments, its `id`, `cwd`, `hookEventName` and `lastUserInput`, and a `stepIdx` equal to the step's `step_index`. From 1.5.19 the CLI may call `update_steps` (its own step list, `{"steps":[{"title","status"}]}`, not in `init`'s list) before and after each of the others, as a `tool` step and through the hook too: the 1.5.19 recording on Gemini 3.8 Flash did, this one on Gemini 4 Hydrogen doesn't |
| `tools-hook-deny` | The hook denying a `run_command`: the step ends `ERROR` with `tool call denied by pre-tool hook: <reason>`, and the agent says so |
| `mcp-tool-hook` | MCP servers given to a session (`mcp-tool-hook.mcp.json`, the notes server `../../claude/mcp-notes.mjs`), which the recorder puts in a state folder of the session's own as UNCLI does (decision 0045): the CLI first reads each tool's schema (`read_file` of `antigravity-cli\mcp\<server>\<tool>.json`), then calls it as `call_mcp_tool` (`ServerName`, `ToolName`, `Arguments`), through the hook like any tool; the hook denying `delete_note` blocks it (`ERROR`, `tool call denied by pre-tool hook`) |
| `subagent` | `invoke_subagent`: a `subagent` step (`ACTIVE`, then `DONE`) with `subagent_info` and no `tool_info`, the main agent's reply, a `system_message` step when the sub-agent's report comes back, and the final answer, all in one turn; the sub-agent's own tool calls (`read_file`, `send_message`) reach the hook under its conversation id |

## grok/1.0.50

Recorded with Grok Build (`grok`) 1.0.50 on Windows on 2026-10-09, over ACP
(`grok agent --no-leader stdio`, decision 0014), with a private `GROK_HOME`.
Each `.jsonl` is everything grok printed; `.in.jsonl` is what the client
sent, as UNCLI does: no files or terminal offered, permission requests
answered with the agent's `allow-once` or `reject-once`, any other agent
request refused. Paths are `C:\uncli-spike` (the work folder),
`C:\uncli-grok` (GROK_HOME) and `C:\Users\user`. The commands and skills
grok lists (`available_commands_update`) are emptied, since they include
the user's own.

| Fixture | What it shows |
| --- | --- |
| `initialize-signed-out` | `initialize` answered without a sign-in (capabilities, `_meta.modelState`), then `session/new` refused: `Authentication required` |
| `tools-allow` | A plain answer, then a turn with a PowerShell command, a file read (not asked about), a write (a diff with `oldText: ""`) and another command, each asked and allowed; the first `tool_call` names the tool only in its title and `_meta["x.ai/tool"]`, its kind comes in the next update; each prompt's result has the turn's usage and cost in `_meta.usage` (cost in 10^-10 US dollars) |
| `tools-deny` | A command refused (`reject-once`): the tool fails with "User rejected the execution…" and the turn ends `cancelled` |
| `cancel` | `session/cancel` while it thinks: `stopReason: cancelled`, then the same process answers the next prompt |
| `resume` | `session/load` of the `tools-allow` session: the whole conversation replayed as updates before the load's answer, then a prompt answered from it |

`models-signed-in.txt` and `models-signed-out.txt` are what `grok models`
prints in each state.
