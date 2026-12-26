package manifest

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/harvey-withington/uncli/app/internal/adapter/mcpconfig"
	"github.com/harvey-withington/uncli/app/internal/attach"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// The Agent Client Protocol (decision 0014): JSON-RPC 2.0 over stdio, with
// requests both ways. UNCLI is the client:
//
//	initialize → session/new (or session/load, whose replay is ignored)
//	session/prompt per turn, answered when the turn ends (stopReason)
//	session/update notifications: message chunks, tool calls, diffs
//	session/request_permission from the agent → an approval card, answered
//	  with the agent's allow_once or reject_once option
//	session/cancel to stop a turn
//	session/set_model or session/set_config_option to change the model,
//	  when session/new offered a choice of them
//	session/set_mode for plan mode, when the agent has one
//
// UNCLI offers the agent no files or terminal: it uses its own tools, and
// UNCLI's approvals decide what runs. Any other request from the agent is
// answered "method not found", so it never waits on UNCLI.

const acpVersion = 1

type acp struct {
	untold   string // instructions still to go with the first message, for an agent with no field for them
	a        *Adapter
	spec     core.LaunchSpec
	nextID   int
	pending  map[string]string // our requests' ids → their methods
	session  string
	ready    bool // the session exists: prompts can go
	loading  bool // session/load is replaying the conversation
	failed   error
	queued   []core.UserTurn // turns sent before the session was ready
	perms    map[string]acpPerm
	denied   map[string]bool     // tool calls the user refused
	tools    map[string]*acpTool // tool calls seen, by id
	text     strings.Builder
	block    int
	promptAt time.Time
	model    string
	prompts  acpPrompts // what the agent's prompts take besides text
	models   acpModelSwitch
	servers  []string // the session's MCP servers, by name
	refusals refusals
}

// acpModelSwitch is how the agent's model is changed, from what
// session/new (or session/load) offered: session/set_model for a model
// state, session/set_config_option for a config option of the model
// category; neither when it offered no choice.
type acpModelSwitch struct {
	method string // "session/set_model" | "session/set_config_option" | ""
	config string // the config option's id
}

// setModel is the request that changes the agent's model, if it can be.
func (d *acp) setModel(model string) ([]byte, bool) {
	switch {
	case d.session == "" || model == "":
		return nil, false
	case d.models.method == "session/set_model":
		return d.request(d.models.method, map[string]any{"sessionId": d.session, "modelId": model}), true
	case d.models.method == "session/set_config_option":
		return d.request(d.models.method, map[string]any{"sessionId": d.session, "configId": d.models.config, "value": model}), true
	}
	return nil, false
}

// acpModes are the agent's modes UNCLI may put a session in, by UNCLI's
// permission mode (LaunchSpec.PermissionMode). Only plan: an agent's modes
// that run edits or commands without asking (accept-edits, auto) would
// leave UNCLI's approvals out.
var acpModes = map[string]string{"plan": "plan"}

// setMode is session/set_mode for the session's permission mode, when the
// agent offers it (session/new's modes) and didn't start in it.
func (d *acp) setMode(modes any) ([]byte, bool) {
	want := acpModes[d.spec.PermissionMode]
	if want == "" || d.session == "" || str(modes, "currentModeId") == want {
		return nil, false
	}
	list, _ := get(modes, "availableModes").([]any)
	for _, m := range list {
		if str(m, "id") == want {
			return d.request("session/set_mode", map[string]any{"sessionId": d.session, "modeId": want}), true
		}
	}
	return nil, false
}

// acpPrompts is initialize's promptCapabilities.
type acpPrompts struct{ image, embedded bool }

type acpPerm struct {
	id       json.RawMessage // the agent's request id, answered as it was
	options  []acpOption
	toolCall string
}

type acpOption struct {
	OptionID string `json:"optionId"`
	Kind     string `json:"kind"`
}

type acpTool struct {
	name, kind, title string
	input             json.RawMessage
	locations         []acpLocation
	done              bool
	mcp               *eagerTool // an MCP tool called by its flat name
}

type acpLocation struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

type rpc struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    any    `json:"data"`
	} `json:"error"`
}

func newACP(a *Adapter, spec core.LaunchSpec, servers []string) *acp {
	return &acp{a: a, spec: spec, servers: servers, pending: map[string]string{}, perms: map[string]acpPerm{},
		denied: map[string]bool{}, tools: map[string]*acpTool{}, model: spec.Model}
}

func line(v any) []byte {
	b, _ := json.Marshal(v)
	return append(b, '\n')
}

func (d *acp) request(method string, params any) []byte {
	d.nextID++
	d.pending[strconv.Itoa(d.nextID)] = method
	return line(map[string]any{"jsonrpc": "2.0", "id": d.nextID, "method": method, "params": params})
}

func idKey(id json.RawMessage) string { return strings.Trim(string(id), `"`) }

func (d *acp) Start() [][]byte {
	return [][]byte{d.request("initialize", map[string]any{
		"protocolVersion":    acpVersion,
		"clientCapabilities": map[string]any{"fs": map[string]bool{"readTextFile": false, "writeTextFile": false}, "terminal": false},
		"clientInfo":         map[string]string{"name": "uncli", "version": "1"},
	})}
}

func (d *acp) Feed(raw []byte) ([]core.Event, [][]byte) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 {
		return nil, nil
	}
	var m rpc
	if err := json.Unmarshal(raw, &m); err != nil {
		return []core.Event{core.NewEvent(core.EvUnknown, core.Unknown{}, raw)}, nil
	}
	hasID := len(m.ID) > 0 && string(m.ID) != "null"
	switch {
	case m.Method == "" && hasID:
		return d.response(m, raw)
	case m.Method != "" && hasID:
		return d.agentRequest(m, raw)
	case m.Method != "":
		return d.notification(m, raw), nil
	}
	return []core.Event{core.NewEvent(core.EvUnknown, core.Unknown{}, raw)}, nil
}

func (d *acp) response(m rpc, raw []byte) ([]core.Event, [][]byte) {
	key := idKey(m.ID)
	method := d.pending[key]
	delete(d.pending, key)
	if m.Error != nil {
		msg := m.Error.Message
		if s, ok := m.Error.Data.(string); ok && s != "" {
			msg += " (" + s + ")"
		}
		authCode := ""
		if signedOut(m.Error.Code, msg) {
			authCode = core.ErrAuthFailed
			msg = d.a.signInRefused(strings.TrimSpace(m.Error.Message))
		}
		switch method {
		case "initialize", "session/new", "session/load":
			// No conversation: the CLI can't go on. A waiting turn fails, then
			// the session ends the CLI (Fatal, last, since it stops reading).
			d.failed = errors.New(msg)
			var evs []core.Event
			if len(d.queued) > 0 {
				d.queued = nil
				evs = append(evs, core.NewEvent(core.EvTurnResult, core.TurnResult{IsError: true, ErrorCode: firstNonEmpty(authCode, "not_ready"), Text: msg}, nil))
			}
			return append(evs, core.NewEvent(core.EvError, core.ErrorInfo{Message: msg, Fatal: true, Code: authCode}, raw)), nil
		case "session/prompt":
			evs := d.flushText()
			return append(evs, core.NewEvent(core.EvTurnResult, d.refusals.total(core.TurnResult{IsError: true, ErrorCode: authCode, Text: msg, DurationMS: d.elapsed()}), raw)), nil
		case "session/set_model", "session/set_config_option":
			return []core.Event{core.NewEvent(core.EvError, core.ErrorInfo{Message: d.a.M.Name + " didn't switch models: " + msg}, raw)}, nil
		case "session/set_mode":
			return []core.Event{core.NewEvent(core.EvError, core.ErrorInfo{Message: d.a.M.Name + " didn't switch to " + d.spec.PermissionMode + " mode: " + msg}, raw)}, nil
		}
		return nil, nil
	}
	var res any
	_ = json.Unmarshal(m.Result, &res)
	switch method {
	case "initialize":
		var evs []core.Event
		// Grok lists its commands here, ahead of ACP's update (fixture tools-allow, 1.0.50).
		if c, ok := acpCommands(get(res, "_meta.availableCommands")); ok {
			evs = append(evs, core.NewEvent(core.EvCommands, c, nil))
		}
		if ms, cur := acpModels(get(res, "_meta.modelState")); len(ms) > 0 {
			evs = append(evs, core.NewEvent(core.EvAccount, core.Account{Models: ms}, nil))
			if d.model == "" {
				d.model = cur
			}
		}
		pc := get(res, "agentCapabilities.promptCapabilities")
		d.prompts.image, _ = get(pc, "image").(bool)
		d.prompts.embedded, _ = get(pc, "embeddedContext").(bool)
		servers, err := d.mcpServers(get(res, "agentCapabilities.mcpCapabilities"))
		if err != nil {
			evs = append(evs, core.NewEvent(core.EvError, core.ErrorInfo{Message: err.Error()}, nil))
		}
		params := map[string]any{"cwd": d.workdir(), "mcpServers": servers}
		if ins := strings.TrimSpace(d.spec.SystemPrompt + "\n\n" + d.spec.AppendPrompt); ins != "" {
			if at := d.a.M.ACP.Instructions; at != "" {
				setPath(params, at, ins)
			} else if d.spec.ResumeID == "" { // a resumed conversation has them
				d.untold = ins
			}
		}
		if d.spec.ResumeID != "" {
			d.loading = true
			params["sessionId"] = d.spec.ResumeID
			return evs, [][]byte{d.request("session/load", params)}
		}
		return evs, [][]byte{d.request("session/new", params)}
	case "session/new", "session/load":
		if id := str(res, "sessionId"); id != "" {
			d.session = id
		} else if method == "session/load" {
			d.session = d.spec.ResumeID
		}
		d.ready, d.loading = true, false
		var evs []core.Event
		ms, cur := acpModels(get(res, "models"))
		if len(ms) > 0 {
			d.models.method = "session/set_model"
		} else if id, cms, ccur := acpModelOption(get(res, "configOptions")); id != "" {
			ms, cur, d.models = cms, ccur, acpModelSwitch{method: "session/set_config_option", config: id}
		}
		if len(ms) > 0 {
			evs = append(evs, core.NewEvent(core.EvAccount, core.Account{Models: ms}, nil))
		}
		var out [][]byte
		// The model chosen in UNCLI, when the agent didn't start on it (an
		// agent that takes no --model, as Codex's): set before any prompt.
		if d.spec.Model != "" && cur != "" && d.spec.Model != cur {
			if b, ok := d.setModel(d.spec.Model); ok {
				out = append(out, b)
			}
		}
		if b, ok := d.setMode(get(res, "modes")); ok {
			out = append(out, b)
		}
		if d.model == "" {
			d.model = cur
		}
		evs = append(evs, core.NewEvent(core.EvSessionReady, core.SessionReady{ProviderSID: d.session, Model: d.model}, raw))
		for _, t := range d.queued {
			if b, err := d.prompt(t); err == nil {
				out = append(out, b)
			}
		}
		d.queued = nil
		return evs, out
	case "session/prompt":
		stop := str(res, "stopReason")
		evs := d.flushText()
		tr := core.TurnResult{Interrupted: stop == "cancelled", DurationMS: d.elapsed(), Usage: d.usage(res)}
		if u := d.a.M.ACP.Usage; u.Cost != "" {
			scale := u.CostScale
			if scale == 0 {
				scale = 1
			}
			tr.TotalCost = num(res, u.Cost) * scale
		}
		switch stop {
		case "end_turn", "cancelled", "":
		default: // max_tokens, max_turn_requests, refusal
			tr.IsError, tr.ErrorCode, tr.Text = true, stop, "The turn ended: "+strings.ReplaceAll(stop, "_", " ")
		}
		if note := d.refusals.next(stop); note != "" {
			d.refusals.carry(tr)
			return evs, [][]byte{d.say(note)}
		}
		return append(evs, core.NewEvent(core.EvTurnResult, d.refusals.total(tr), raw)), nil
	}
	return nil, nil
}

// acpAuthRequired is ACP's error code for "authenticate first".
const acpAuthRequired = -32000

// signInRefused is what a sign-in error means to the user. A CLI whose
// sign-in is there was refused with it: it has expired, or the account may
// not use this CLI (Google's personal accounts and the Gemini CLI), which
// signing in again doesn't change, so the reason comes first.
func (a *Adapter) signInRefused(why string) string {
	if len(a.M.Status.SignedInFiles) > 0 && a.anyFile(a.M.Status.SignedInFiles) {
		return a.M.Name + " is signed in, but its sign-in was refused: " + strings.TrimSuffix(why, ".") + ". If it has only expired, sign in again under Settings → AI Providers."
	}
	return a.M.Name + " isn't signed in: sign in under Settings → AI Providers. (" + why + ")"
}

// signedOut says whether an agent's error means it isn't signed in: ACP's
// code for it, or words that say so (Gemini: "Gemini API key is missing or
// not configured"; goose, which signs in to a model provider: "Failed to
// resolve provider and model").
func signedOut(code int, msg string) bool {
	m := strings.ToLower(msg)
	return code == acpAuthRequired || strings.Contains(m, "auth") || strings.Contains(m, "api key") ||
		strings.Contains(m, "not signed in") || strings.Contains(m, "not logged in") ||
		strings.Contains(m, "failed to resolve provider")
}

// usage is the turn's tokens, where the manifest says the agent puts them.
func (d *acp) usage(res any) core.Usage {
	u := d.a.M.ACP.Usage
	return core.Usage{InputTokens: sum(res, u.Input), OutputTokens: sum(res, u.Output),
		CacheRead: sum(res, u.CacheRead), CacheWrite: sum(res, u.CacheWrite)}
}

func (d *acp) elapsed() int {
	if d.promptAt.IsZero() {
		return 0
	}
	return int(time.Since(d.promptAt).Milliseconds())
}

// acpModels reads a model state ({currentModelId, availableModels}).
func acpModels(v any) ([]core.ModelInfo, string) {
	list, _ := get(v, "availableModels").([]any)
	var ms []core.ModelInfo
	for _, x := range list {
		id := str(x, "modelId")
		if id == "" {
			continue
		}
		m := core.ModelInfo{Value: id, Resolved: id, DisplayName: str(x, "name"), Description: str(x, "description")}
		if efforts, ok := get(x, "_meta.reasoningEfforts").([]any); ok {
			for _, e := range efforts {
				if v := str(e, "value"); v != "" {
					m.EffortLevels = append(m.EffortLevels, v)
				}
			}
		}
		ms = append(ms, m)
	}
	return ms, str(v, "currentModelId")
}

// acpModelOption reads configOptions' model option (category "model"):
// its id, its choices and its current value.
func acpModelOption(v any) (string, []core.ModelInfo, string) {
	list, _ := v.([]any)
	for _, o := range list {
		if str(o, "category") != "model" || str(o, "id") == "" {
			continue
		}
		var ms []core.ModelInfo
		opts, _ := get(o, "options").([]any)
		for _, x := range opts {
			// Options may come in groups ({group, name, options}).
			inner, grouped := get(x, "options").([]any)
			if !grouped {
				inner = []any{x}
			}
			for _, y := range inner {
				if id := str(y, "value"); id != "" {
					ms = append(ms, core.ModelInfo{Value: id, Resolved: id, DisplayName: str(y, "name"), Description: str(y, "description")})
				}
			}
		}
		return str(o, "id"), ms, str(o, "currentValue")
	}
	return "", nil, ""
}

func (d *acp) agentRequest(m rpc, raw []byte) ([]core.Event, [][]byte) {
	if m.Method != "session/request_permission" {
		return nil, [][]byte{line(map[string]any{"jsonrpc": "2.0", "id": m.ID,
			"error": map[string]any{"code": -32601, "message": "UNCLI doesn't offer " + m.Method}})}
	}
	var p struct {
		ToolCall json.RawMessage `json:"toolCall"`
		Options  []acpOption     `json:"options"`
	}
	_ = json.Unmarshal(m.Params, &p)
	var call any
	_ = json.Unmarshal(p.ToolCall, &call)
	t := d.tool(call)
	req := "acp-" + idKey(m.ID)
	d.perms[req] = acpPerm{id: m.ID, options: p.Options, toolCall: str(call, "toolCallId")}
	// The card names the tool as the action does: an MCP tool by its
	// server and name (mcp__<server>__<tool>), not the agent's one tool
	// for calling them (Antigravity's call_mcp_tool).
	act := d.a.acpAction(t)
	act.Path = d.path(act.Path)
	return []core.Event{core.NewEvent(core.EvApprovalAsked, core.MCPNamed(core.ApprovalAsked{
		RequestID: req, Tool: act.Tool, Input: t.input, Description: firstLine(t.title), ToolUseID: str(call, "toolCallId"),
		Action: act,
	}), raw)}, nil
}

// tool records what a tool call (or an update of one) says about it.
func (d *acp) tool(u any) *acpTool {
	id := str(u, "toolCallId")
	t := d.tools[id]
	if t == nil {
		t = &acpTool{}
		d.tools[id] = t
	}
	if s := str(u, "name"); s != "" {
		t.name = s
	} else if s, k := metaTool(u); s != "" && t.name == "" {
		// Agents describe their own tools in _meta (Grok: "x.ai/tool").
		t.name = s
		if t.kind == "" {
			t.kind = k
		}
	}
	if s := str(u, "kind"); s != "" {
		t.kind = s
	}
	if s := str(u, "title"); s != "" {
		t.title = s
	}
	if v := get(u, "rawInput"); v != nil {
		t.input, _ = json.Marshal(v)
	}
	if v := get(u, "locations"); v != nil {
		b, _ := json.Marshal(v)
		t.locations = nil
		_ = json.Unmarshal(b, &t.locations)
		for i := range t.locations {
			t.locations[i].Path = d.path(t.locations[i].Path)
		}
	}
	d.nameEager(t)
	return t
}

// workdir is the session's folder as the agent sees it.
func (d *acp) workdir() string {
	if d.a.guest != nil {
		return d.a.guest.Workdir
	}
	return d.spec.Workdir
}

// path is a file an agent named, in full: some repeat the model's own path
// (OpenCode's diffs), which may be relative to the session's folder.
func (d *acp) path(p string) string {
	p = nativePath(p)
	dir := d.workdir()
	if p == "" || dir == "" || strings.ContainsAny(p[:1], `/\\~`) || filepath.IsAbs(p) {
		return p
	}
	if d.a.guest != nil {
		return path.Join(dir, p)
	}
	return filepath.Join(dir, filepath.FromSlash(p))
}

// nativePath is a path an agent gave, as Windows writes it when it's a file
// URL's path (the Antigravity CLI 1.6.1 reports /C:/dir/file once a call is
// done, and C:\dir\file before): one file must have one name.
func nativePath(p string) string {
	if len(p) > 3 && p[0] == '/' && p[2] == ':' && p[3] == '/' && (p[1]|0x20 >= 'a' && p[1]|0x20 <= 'z') {
		return strings.ReplaceAll(p[1:], "/", `\`)
	}
	return p
}

// metaTool finds an agent's description of its own tool in _meta: an
// object there with a name (and maybe a kind).
func metaTool(u any) (name, kind string) {
	meta, _ := get(u, "_meta").(map[string]any)
	for _, v := range meta {
		if m, ok := v.(map[string]any); ok {
			if n, _ := m["name"].(string); n != "" {
				k, _ := m["kind"].(string)
				return n, k
			}
		}
	}
	return "", ""
}

// summary is the trace's one line: the command or file, else the title.
func (t *acpTool) summary() string {
	var in any
	_ = json.Unmarshal(t.input, &in)
	for _, k := range []string{"command", "cmd", "file_path", "target_file", "path", "description"} {
		if s := str(in, k); s != "" {
			return firstLine(s)
		}
	}
	return firstLine(firstNonEmpty(t.title, t.identity()))
}

// identity is the tool's name for the safe list: its name, else its kind.
func (t *acpTool) identity() string {
	switch {
	case t.mcp != nil && t.mcp.tool != "":
		return t.mcp.tool
	case t.name != "":
		return t.name
	case t.kind != "":
		return t.kind
	}
	return "tool"
}

func (d *acp) notification(m rpc, raw []byte) []core.Event {
	if m.Method != "session/update" {
		return nil // the agent's own notifications (_x.ai/…): nothing for UNCLI
	}
	if d.loading {
		return nil // the conversation replayed by session/load
	}
	var p struct {
		Update json.RawMessage `json:"update"`
	}
	_ = json.Unmarshal(m.Params, &p)
	var u any
	_ = json.Unmarshal(p.Update, &u)
	switch str(u, "sessionUpdate") {
	case "agent_message_chunk":
		if s := str(u, "content.text"); s != "" {
			d.text.WriteString(s)
			d.refusals.heard(s)
			return []core.Event{core.NewEvent(core.EvTextDelta, core.TextDelta{Index: d.block, Text: s}, raw)}
		}
		return nil
	case "agent_thought_chunk":
		return []core.Event{core.NewEvent(core.EvThinking, core.Thinking{}, raw)}
	case "tool_call", "tool_call_update":
		evs := d.flushText()
		id := str(u, "toolCallId")
		_, seen := d.tools[id]
		t := d.tool(u)
		if !seen {
			evs = append(evs, core.NewEvent(core.EvToolStarted, core.ToolStarted{ID: id, Name: t.identity(), Input: t.input,
				Summary: t.summary()}, raw))
		}
		if st := str(u, "status"); (st == "completed" || st == "failed") && !t.done {
			t.done = true
			evs = append(evs, d.finish(id, t, st == "completed", u, raw)...)
		}
		return evs
	case "available_commands_update":
		// Grok follows its list with empty ones whose _meta still counts
		// them (fixture tools-allow, 1.0.50): an empty list keeps the last.
		if c, ok := acpCommands(get(u, "availableCommands")); ok {
			return []core.Event{core.NewEvent(core.EvCommands, c, raw)}
		}
		return nil
	case "plan", "current_mode_update", "config_option_update", "session_info_update", "usage_update", "user_message_chunk":
		return nil
	}
	return []core.Event{core.NewEvent(core.EvUnknown, core.Unknown{Type: str(u, "sessionUpdate")}, raw)}
}

// acpCommands reads an ACP command list (name, description, an input
// hint); false when it holds none.
func acpCommands(v any) (core.Commands, bool) {
	var list []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Input       *struct {
			Hint string `json:"hint"`
		} `json:"input"`
	}
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &list)
	out := core.Commands{List: []core.CommandInfo{}}
	for _, x := range list {
		if x.Name == "" {
			continue
		}
		ci := core.CommandInfo{Name: x.Name, Description: x.Description}
		if x.Input != nil {
			ci.Hint = x.Input.Hint
		}
		out.List = append(out.List, ci)
	}
	return out, len(out.List) > 0
}

func (d *acp) finish(id string, t *acpTool, ok bool, u any, raw []byte) []core.Event {
	fin := core.ToolFinished{ID: id, OK: ok, Denied: d.denied[id]}
	var out []string
	var files []core.Event
	content, _ := get(u, "content").([]any)
	for _, c := range content {
		switch str(c, "type") {
		case "content":
			if s := str(c, "content.text"); s != "" {
				out = append(out, s)
			}
		case "diff":
			if path := d.path(str(c, "path")); ok && path != "" {
				f := core.FileTouched{Path: path, How: "edit"}
				if old := get(c, "oldText"); old == nil || old == "" {
					f.How = "write" // a new file (null, or empty as Grok sends it)
				}
				for _, l := range t.locations {
					if l.Path == f.Path && l.Line > 0 {
						f.Line = l.Line
					}
				}
				files = append(files, core.NewEvent(core.EvFileTouched, f, nil))
			}
		}
	}
	if len(out) == 0 {
		if v := get(u, "rawOutput"); v != nil {
			out = append(out, text(v))
		}
	}
	fin.Output = truncate(strings.Join(out, "\n"))
	return append([]core.Event{core.NewEvent(core.EvToolFinished, fin, raw)}, files...)
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// flushText ends the answer's current block: text after a tool call is a
// block of its own.
func (d *acp) flushText() []core.Event {
	if d.text.Len() == 0 {
		return nil
	}
	s := strings.TrimSpace(d.text.String())
	d.text.Reset()
	d.block++
	if s == "" {
		return nil
	}
	return []core.Event{core.NewEvent(core.EvTextBlock, core.TextBlock{Text: s}, nil)}
}

func (d *acp) Turn(t core.UserTurn) ([]byte, error) {
	if d.failed != nil {
		return nil, d.failed
	}
	if !d.ready {
		d.queued = append(d.queued, t)
		return nil, nil
	}
	return d.prompt(t)
}

// say sends a prompt of UNCLI's own, within the user's turn.
func (d *acp) say(text string) []byte {
	return d.request("session/prompt", map[string]any{"sessionId": d.session, "prompt": []any{map[string]string{"type": "text", "text": text}}})
}

func (d *acp) prompt(t core.UserTurn) ([]byte, error) {
	msg := t.Text
	if t.Directives != "" {
		msg = strings.TrimSpace(t.Directives + "\n\n" + t.Text)
	}
	// ACP has no field for instructions: an agent whose manifest names none
	// of its own is told with the first message (a slash command must stay
	// first in its message, so it waits for the next).
	if d.untold != "" && !strings.HasPrefix(msg, "/") {
		msg, d.untold = d.untold+"\n\n"+msg, ""
	}
	blocks := []any{map[string]string{"type": "text", "text": msg}}
	files, err := d.files(t.Attachments)
	if err != nil {
		return nil, err
	}
	d.promptAt = time.Now()
	d.block = 0
	d.refusals = refusals{on: d.a.M.ACP.TellRefusals}
	return d.request("session/prompt", map[string]any{"sessionId": d.session, "prompt": append(blocks, files...)}), nil
}

// files are a turn's attachments as ACP content blocks: an image as an
// image when the agent takes them, any other file as an embedded resource
// when it takes those (initialize's promptCapabilities), and otherwise a
// link to the file, saved for it, which every agent takes and reads with
// its own tools.
func (d *acp) files(atts []core.Attachment) ([]any, error) {
	var out []any
	for _, f := range atts {
		image := strings.HasPrefix(f.MediaType, "image/")
		switch {
		case image && d.prompts.image:
			out = append(out, map[string]any{"type": "image", "mimeType": f.MediaType, "data": base64.StdEncoding.EncodeToString(f.Data)})
		case !image && d.prompts.embedded:
			res := map[string]any{"uri": "file:///" + url.PathEscape(f.Name), "mimeType": f.MediaType}
			if strings.HasPrefix(f.MediaType, "text/") && utf8.Valid(f.Data) {
				res["text"] = string(f.Data)
			} else {
				res["blob"] = base64.StdEncoding.EncodeToString(f.Data)
			}
			out = append(out, map[string]any{"type": "resource", "resource": res})
		default:
			paths, err := attach.Save(d.a.attachDir(), []core.Attachment{f})
			if err != nil {
				return nil, err
			}
			u := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(d.a.seen(paths[0])), "/")}
			out = append(out, map[string]any{"type": "resource_link", "uri": u.String(), "name": f.Name, "mimeType": f.MediaType, "size": len(f.Data)})
		}
	}
	return out, nil
}

func (d *acp) Control(c core.Control) ([]byte, bool) {
	switch c.Kind {
	case core.CtlApprove:
		p, ok := d.perms[c.RequestID]
		if !ok {
			return nil, false
		}
		delete(d.perms, c.RequestID)
		if !c.Allow {
			d.denied[p.toolCall] = true
			d.refusals.add(d.tools[p.toolCall], c.Message)
		}
		outcome := map[string]any{"outcome": "cancelled"}
		if id := chooseOption(p.options, c.Allow); id != "" {
			outcome = map[string]any{"outcome": "selected", "optionId": id}
		}
		return line(map[string]any{"jsonrpc": "2.0", "id": p.id, "result": map[string]any{"outcome": outcome}}), true
	case core.CtlSetModel:
		b, ok := d.setModel(c.Model)
		if ok {
			d.model = c.Model
		}
		return b, ok
	case core.CtlInterrupt:
		if d.session == "" {
			return nil, false
		}
		d.refusals.on = false // the user stopped the turn: nothing follows
		return line(map[string]any{"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]string{"sessionId": d.session}}), true
	}
	return nil, false
}

// chooseOption picks the agent's option for UNCLI's answer: once, never
// "always" (UNCLI's safe list remembers what the user teaches it).
func chooseOption(opts []acpOption, allow bool) string {
	want, also := "reject_once", "reject_always"
	if allow {
		want, also = "allow_once", ""
	}
	for _, k := range []string{want, also} {
		for _, o := range opts {
			if k != "" && o.Kind == k {
				return o.OptionID
			}
		}
	}
	return ""
}

// acpKinds maps ACP's tool kinds to UNCLI's action kinds.
var acpKinds = map[string]string{
	"execute": core.ActShell, "read": core.ActRead, "edit": core.ActEdit, "search": core.ActSearch,
	"fetch": core.ActWeb, "think": core.ActInternal, "switch_mode": core.ActPlan,
	"write":  core.ActWrite, // not ACP's, but agents' own metadata says it (Grok)
	"delete": core.ActOther, "move": core.ActOther, "other": core.ActOther,
}

// acpAction says what an ACP tool call does, in UNCLI's terms: the
// manifest's kinds by name first, then ACP's own kind.
func (a *Adapter) acpAction(t *acpTool) core.ToolAction {
	if t.mcp != nil {
		return t.mcp.action(t)
	}
	tl := a.M.Tools
	name := t.identity()
	act := core.ToolAction{Kind: tl.Kinds[name], Tool: name, Input: t.input}
	if act.Kind == "" {
		for prefix, k := range tl.Prefixes {
			if strings.HasPrefix(name, prefix) {
				act.Kind = k
			}
		}
	}
	if act.Kind == "" {
		act.Kind = acpKinds[t.kind]
	}
	if act.Kind == "" {
		act.Kind = core.ActOther
	}
	var in any
	_ = json.Unmarshal(t.input, &in)
	switch act.Kind {
	case core.ActShell:
		keys := tl.Command
		if len(keys) == 0 {
			keys = Paths{"command", "cmd", "commandLine", "CommandLine"}
		}
		for _, k := range keys {
			switch v := get(in, k).(type) {
			case string:
				act.Command = v
			case []any:
				parts := make([]string, 0, len(v))
				for _, p := range v {
					parts = append(parts, text(p))
				}
				act.Command = strings.Join(parts, " ")
			}
			if act.Command != "" {
				break
			}
		}
		if act.Command == "" {
			act.Command = t.title
		}
		act.Dialect = tl.Shell.Dialect[a.goos()]
		if act.Dialect == "" {
			act.Dialect = tl.Shell.Dialect["other"]
		}
		if act.Dialect == "" {
			act.Dialect = "bash"
		}
	case core.ActRead, core.ActWrite, core.ActEdit, core.ActSearch:
		if len(t.locations) > 0 {
			act.Path = t.locations[0].Path
		}
		if act.Path == "" {
			keys := tl.Path
			if len(keys) == 0 {
				keys = Paths{"path", "file_path", "filePath", "absolute_path", "target_file"}
			}
			act.Path = first(in, keys)
		}
	case core.ActMCP:
		if s, n := first(in, tl.MCP.Server), first(in, tl.MCP.Tool); s != "" && n != "" {
			act.Tool = "mcp__" + s + "__" + n
		}
		if raw := firstRaw(in, tl.MCP.Args); raw != nil {
			act.Input = raw
		}
	}
	return act
}

// mcpServers are the session's MCP servers (LaunchSpec.MCPConfig) in
// ACP's form, for session/new and session/load: those over stdio, which
// every agent takes, and those over HTTP or SSE when the agent says it
// takes them (initialize's mcpCapabilities). The agent's own servers are
// its own config's.
func (d *acp) mcpServers(caps any) ([]any, error) {
	servers, err := mcpconfig.Load(d.spec.MCPConfig, d.spec.Workdir)
	out := []any{}
	var skipped, notHere []string
	if d.a.guest != nil {
		servers, notHere = mcpconfig.LinuxOnly(servers)
	}
	for _, name := range sortedKeys(servers) {
		s := servers[name]
		switch t := s.Transport(); t {
		case "stdio":
			out = append(out, map[string]any{"name": name, "command": s.Command, "args": nonNil(s.Args), "env": acpPairs(s.Env)})
		case "http", "sse":
			if b, _ := get(caps, t).(bool); !b {
				skipped = append(skipped, name)
				continue
			}
			out = append(out, map[string]any{"type": t, "name": name, "url": s.URL, "headers": acpPairs(s.Headers)})
		default:
			skipped = append(skipped, name)
		}
	}
	if err == nil && len(skipped) > 0 {
		err = fmt.Errorf("%s can't be given the MCP servers %s: it doesn't take their transport", d.a.M.Name, strings.Join(skipped, ", "))
	}
	if err == nil && len(notHere) > 0 {
		slices.Sort(notHere)
		err = fmt.Errorf("the MCP servers %s can't run in a container", strings.Join(notHere, ", "))
	}
	return out, err
}

// setPath puts v at a dotted path in m, making the objects on the way.
func setPath(m map[string]any, path string, v any) {
	keys := strings.Split(path, ".")
	for _, k := range keys[:len(keys)-1] {
		next, ok := m[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[k] = next
		}
		m = next
	}
	m[keys[len(keys)-1]] = v
}

// acpPairs is a map as ACP's [{name, value}], in name order.
func acpPairs(m map[string]string) []any {
	out := []any{}
	for _, k := range sortedKeys(m) {
		out = append(out, map[string]any{"name": k, "value": m[k]})
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
