package claude

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// maxToolOutput caps tool output kept in events; the trace strip only
// needs enough to show what happened.
const maxToolOutput = 2000

// parser turns Claude Code stream-json lines into normalized events. It is
// stateful: system/init repeats every turn and is reported only on change,
// and a permission denial and the tool result that follows it are reported once.
// A file a tool writes is reported once the tool has succeeded, not when
// it is asked for, so a denied or failed write isn't a touched file.
type parser struct {
	sid, model  string
	denied      map[string]bool
	touching    map[string]core.FileTouched // tool use id -> the file it will write
	errorCode   string                      // from a synthetic assistant message, folded into the result
	interrupted bool
	// The commands the handshake reported, and those init says only work
	// in the CLI's terminal (fixture ask-user-question, CLI 2.1.285).
	commands []core.CommandInfo
	terminal map[string]bool
	mcpCalls map[string]bool // tool use ids of MCP tools, whose whole result is kept for their views
}

func newParser() *parser {
	return &parser{denied: map[string]bool{}, touching: map[string]core.FileTouched{}, mcpCalls: map[string]bool{}}
}

type line struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	SessionID       string  `json:"session_id"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	Error           string  `json:"error"`

	// system/init
	Model          string   `json:"model"`
	Tools          []string `json:"tools"`
	PermissionMode string   `json:"permissionMode"`
	Version        string   `json:"claude_code_version"`
	TerminalSlash  []string `json:"terminal_slash_commands"`

	// system/status
	Status *string `json:"status"`

	// system/thinking_tokens
	EstimatedTokens int `json:"estimated_tokens"`

	// system/permission_denied
	ToolUseID string          `json:"tool_use_id"`
	Message   json.RawMessage `json:"message"`

	// stream_event
	Event *struct {
		Type  string `json:"type"`
		Index int    `json:"index"`
		Delta *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`

	// result
	IsError        bool              `json:"is_error"`
	Result         string            `json:"result"`
	TotalCostUSD   float64           `json:"total_cost_usd"`
	DurationMS     int               `json:"duration_ms"`
	Usage          *resultUsage      `json:"usage"`
	Denials        []json.RawMessage `json:"permission_denials"`
	TerminalReason string            `json:"terminal_reason"`

	// rate_limit_event
	RateLimitInfo *struct {
		Status         string `json:"status"`
		UnifiedWindows map[string]struct {
			Utilization float64 `json:"utilization"`
			ResetsAt    int64   `json:"resetsAt"`
		} `json:"unifiedWindows"`
	} `json:"rate_limit_info"`

	// control_request / control_response
	RequestID string          `json:"request_id"`
	Request   json.RawMessage `json:"request"`
	Response  json.RawMessage `json:"response"`

	// system elicitation_complete (fixture mcp-elicit-complete)
	MCPServer     string `json:"mcp_server_name"`
	ElicitationID string `json:"elicitation_id"`

	IsSynthetic bool `json:"isSynthetic"`

	// user: what a tool reported beyond its text (an edit's patch)
	ToolUseResult json.RawMessage `json:"tool_use_result"`
}

type resultUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	CacheRead    int `json:"cache_read_input_tokens"`
	CacheWrite   int `json:"cache_creation_input_tokens"`
}

type message struct {
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

func (p *parser) Feed(raw []byte) ([]core.Event, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}
	raw = bytes.Clone(raw)
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		return []core.Event{core.NewEvent(core.EvUnknown, core.Unknown{}, raw)}, nil
	}
	ev := func(kind core.EventKind, payload any) core.Event { return core.NewEvent(kind, payload, raw) }
	unknown := func() []core.Event {
		t := l.Type
		if l.Subtype != "" {
			t += "/" + l.Subtype
		}
		return []core.Event{ev(core.EvUnknown, core.Unknown{Type: t})}
	}

	// Subagent traffic is out of scope for phase 1; keep it in the log only.
	if l.ParentToolUseID != nil && *l.ParentToolUseID != "" && (l.Type == "assistant" || l.Type == "user" || l.Type == "stream_event") {
		return unknown(), nil
	}

	switch l.Type {
	case "system":
		switch l.Subtype {
		case "init":
			var out []core.Event
			if p.terminal == nil && l.TerminalSlash != nil {
				p.terminal = map[string]bool{}
				for _, n := range l.TerminalSlash {
					p.terminal[n] = true
				}
				if p.commands != nil {
					out = append(out, ev(core.EvCommands, p.commandList()))
				}
			}
			if l.SessionID == p.sid && l.Model == p.model {
				return out, nil
			}
			p.sid, p.model = l.SessionID, l.Model
			return append([]core.Event{ev(core.EvSessionReady, core.SessionReady{
				ProviderSID: l.SessionID, Model: l.Model, CLIVersion: l.Version,
				Tools: l.Tools, PermissionMode: l.PermissionMode,
			})}, out...), nil
		case "status":
			switch {
			case l.Status != nil && *l.Status == "requesting": // repeats per API call within a turn
				return []core.Event{ev(core.EvTurnStarted, nil)}, nil
			case l.Status != nil && *l.Status == "compacting":
				return []core.Event{ev(core.EvNotice, core.Notice{Kind: core.NoticeCompacting})}, nil
			}
			return nil, nil
		case "thinking_tokens":
			return []core.Event{ev(core.EvThinking, core.Thinking{EstimatedTokens: l.EstimatedTokens})}, nil
		case "background_tasks_changed":
			var b struct {
				Tasks []struct {
					ID          string `json:"task_id"`
					Kind        string `json:"task_type"`
					Description string `json:"description"`
				} `json:"tasks"`
			}
			_ = json.Unmarshal(raw, &b)
			out := core.BackgroundTasks{Tasks: []core.BackgroundTask{}}
			for _, t := range b.Tasks {
				out.Tasks = append(out.Tasks, core.BackgroundTask{ID: t.ID, Kind: t.Kind, Description: t.Description})
			}
			return []core.Event{ev(core.EvBackground, out)}, nil
		case "task_started", "task_updated", "task_notification":
			// Known; background_tasks_changed says what runs, and a finished
			// task's result reaches the answer through the turn the CLI then
			// starts on its own (or the tool result, in the foreground).
			return nil, nil
		case "compact_boundary":
			return []core.Event{ev(core.EvNotice, core.Notice{Kind: core.NoticeCompacted})}, nil
		case "elicitation_complete":
			return []core.Event{ev(core.EvElicitationDone, core.ElicitationDone{Server: l.MCPServer, ElicitationID: l.ElicitationID})}, nil
		case "permission_denied":
			p.denied[l.ToolUseID] = true
			delete(p.touching, l.ToolUseID)
			return []core.Event{ev(core.EvToolFinished, core.ToolFinished{
				ID: l.ToolUseID, Denied: true, Output: truncate(rawString(l.Message)),
			})}, nil
		}
		return unknown(), nil

	case "stream_event":
		if l.Event != nil && l.Event.Type == "content_block_delta" && l.Event.Delta != nil && l.Event.Delta.Type == "text_delta" {
			return []core.Event{ev(core.EvTextDelta, core.TextDelta{Index: l.Event.Index, Text: l.Event.Delta.Text})}, nil
		}
		return nil, nil

	case "assistant":
		var m message
		_ = json.Unmarshal(fieldOf(raw, "message"), &m)
		if l.Error != "" {
			p.errorCode = l.Error
		}
		synthetic := m.Model == "<synthetic>"
		var out []core.Event
		for _, b := range blocks(m.Content) {
			switch b.Type {
			case "text":
				out = append(out, ev(core.EvTextBlock, core.TextBlock{Text: b.Text, Synthetic: synthetic}))
			case "tool_use":
				out = append(out, ev(core.EvToolStarted, core.ToolStarted{
					ID: b.ID, Name: b.Name, Input: b.Input, Summary: toolSummary(b.Name, b.Input),
				}))
				if ft, ok := fileTouched(b.Name, b.Input); ok {
					p.touching[b.ID] = ft
				}
				if strings.HasPrefix(b.Name, "mcp__") {
					p.mcpCalls[b.ID] = true
				}
			}
		}
		return out, nil

	case "user":
		var m message
		_ = json.Unmarshal(fieldOf(raw, "message"), &m)
		if l.IsSynthetic { // compaction summary and similar: the CLI talking to itself
			return nil, nil
		}
		var s string
		if json.Unmarshal(m.Content, &s) == nil {
			return p.userText(s, ev), nil
		}
		var out []core.Event
		bs := blocks(m.Content)
		for _, b := range bs {
			switch b.Type {
			case "tool_result":
				ft, touches := p.touching[b.ToolUseID]
				delete(p.touching, b.ToolUseID)
				mcpCall := p.mcpCalls[b.ToolUseID]
				delete(p.mcpCalls, b.ToolUseID)
				if p.denied[b.ToolUseID] {
					delete(p.denied, b.ToolUseID)
					continue
				}
				done := core.ToolFinished{ID: b.ToolUseID, OK: !b.IsError, Output: truncate(resultText(b.Content))}
				if mcpCall {
					var whole json.RawMessage
					if len(bs) == 1 { // the line's tool_use_result is this tool's
						whole = l.ToolUseResult
					}
					done.Result = mcpResult(b.IsError, b.Content, whole)
				}
				out = append(out, ev(core.EvToolFinished, done))
				if touches && !b.IsError {
					if len(bs) == 1 { // the line's tool_use_result is this tool's
						ft.Line, ft.Added, ft.Removed, ft.Hunks = patchStats(l.ToolUseResult)
					}
					out = append(out, ev(core.EvFileTouched, ft))
				}
			case "text":
				out = append(out, p.userText(b.Text, ev)...)
			}
		}
		return out, nil

	case "result":
		r := core.TurnResult{
			IsError: l.IsError, ErrorCode: p.errorCode, Text: l.Result,
			TotalCost: l.TotalCostUSD, CostIsTotal: true, DurationMS: l.DurationMS,
			Denials:     len(l.Denials),
			Interrupted: p.interrupted || l.TerminalReason == "aborted_streaming" || l.TerminalReason == "aborted_tools",
		}
		if l.Usage != nil {
			r.Usage = core.Usage{InputTokens: l.Usage.InputTokens, OutputTokens: l.Usage.OutputTokens,
				CacheRead: l.Usage.CacheRead, CacheWrite: l.Usage.CacheWrite}
		}
		if r.Interrupted {
			r.IsError = false
		}
		if l.Subtype == "error_max_budget_usd" {
			r.IsError, r.ErrorCode = true, core.ErrCostLimit
		}
		p.errorCode, p.interrupted = "", false
		return []core.Event{ev(core.EvTurnResult, r)}, nil

	case "rate_limit_event":
		if l.RateLimitInfo == nil {
			return unknown(), nil
		}
		u := core.UsageLimit{Status: l.RateLimitInfo.Status, Windows: map[string]core.UsageWindow{}}
		for k, w := range l.RateLimitInfo.UnifiedWindows {
			u.Windows[k] = core.UsageWindow{Utilization: w.Utilization, ResetsAt: w.ResetsAt}
		}
		return []core.Event{ev(core.EvUsageLimit, u)}, nil

	case "conversation_reset":
		p.sid = ""
		return []core.Event{ev(core.EvNotice, core.Notice{Kind: core.NoticeConversationReset})}, nil

	case "control_request":
		var req struct {
			Subtype     string          `json:"subtype"`
			ToolName    string          `json:"tool_name"`
			Input       json.RawMessage `json:"input"`
			Description string          `json:"description"`
			ToolUseID   string          `json:"tool_use_id"`
			// elicitation (fixtures mcp-elicit-form, mcp-elicit-url)
			Server        string          `json:"mcp_server_name"`
			Message       string          `json:"message"`
			Mode          string          `json:"mode"`
			Schema        json.RawMessage `json:"requested_schema"`
			Order         []string        `json:"property_order"`
			URL           string          `json:"url"`
			ElicitationID string          `json:"elicitation_id"`
		}
		_ = json.Unmarshal(l.Request, &req)
		switch req.Subtype {
		case "can_use_tool":
			return []core.Event{ev(core.EvApprovalAsked, core.ApprovalAsked{
				RequestID: l.RequestID, Tool: req.ToolName, Input: req.Input, Description: req.Description, ToolUseID: req.ToolUseID,
				Action: ActionOf(req.ToolName, req.Input),
			})}, nil
		case "elicitation":
			mode := req.Mode
			if mode == "" {
				mode = core.ElicitForm // MCP's default
			}
			return []core.Event{ev(core.EvElicitationAsked, core.ElicitationAsked{
				RequestID: l.RequestID, Server: req.Server, Message: req.Message, Mode: mode,
				Schema: req.Schema, Order: req.Order, URL: req.URL, ElicitationID: req.ElicitationID,
			})}, nil
		}
		return unknown(), nil

	case "control_cancel_request":
		// The CLI withdrew a request of its own: its server cancelled it, or
		// the call it was for ended (fixtures mcp-elicit-decided, mcp-elicit-ends).
		if l.RequestID == "" {
			return unknown(), nil
		}
		return []core.Event{ev(core.EvRequestWithdrawn, core.RequestWithdrawn{RequestID: l.RequestID})}, nil

	case "control_response":
		var resp struct {
			Subtype   string `json:"subtype"`
			RequestID string `json:"request_id"`
			Error     string `json:"error"`
			Response  *struct {
				Models  []initModel `json:"models"`
				Account *struct {
					SubscriptionType string `json:"subscriptionType"`
				} `json:"account"`
				MCPServers []mcpServer `json:"mcpServers"`
				Commands   []struct {
					Name         string `json:"name"`
					Description  string `json:"description"`
					ArgumentHint string `json:"argumentHint"`
				} `json:"commands"`
			} `json:"response"`
		}
		_ = json.Unmarshal(l.Response, &resp)
		if id, ok := strings.CutPrefix(resp.RequestID, viewRequestPrefix); ok {
			a := core.ControlAnswer{RequestID: id}
			if resp.Subtype == "error" {
				a.Error = resp.Error
				if a.Error == "" {
					a.Error = "the CLI refused"
				}
			} else {
				a.Result = viewAnswer(fieldOf(l.Response, "response"))
			}
			return []core.Event{ev(core.EvControlAnswer, a)}, nil
		}
		if step, server, ok := mcpRequest(resp.RequestID); ok {
			return []core.Event{ev(core.EvMCPAuth, mcpAuth(step, server, resp.Subtype, resp.Error, l.Response))}, nil
		}
		if resp.Subtype == "error" {
			return []core.Event{ev(core.EvError, core.ErrorInfo{Message: resp.Error})}, nil
		}
		if resp.Response != nil && resp.Response.MCPServers != nil {
			return []core.Event{
				ev(core.EvToolHints, toolHints(resp.Response.MCPServers)),
				ev(core.EvMCPServers, mcpServers(resp.Response.MCPServers)),
			}, nil
		}
		if resp.Response != nil && len(resp.Response.Models) > 0 {
			a := core.Account{}
			for _, m := range resp.Response.Models {
				a.Models = append(a.Models, core.ModelInfo{Value: m.Value, Resolved: m.ResolvedModel,
					DisplayName: m.DisplayName, Description: m.Description, EffortLevels: m.SupportedEffortLevels})
			}
			if resp.Response.Account != nil {
				a.Subscription = resp.Response.Account.SubscriptionType
			}
			out := []core.Event{ev(core.EvAccount, a)}
			if resp.Response.Commands != nil {
				p.commands = []core.CommandInfo{}
				for _, c := range resp.Response.Commands {
					p.commands = append(p.commands, core.CommandInfo{Name: c.Name, Description: c.Description, Hint: c.ArgumentHint})
				}
				out = append(out, ev(core.EvCommands, p.commandList()))
			}
			return out, nil
		}
		return nil, nil
	}
	return unknown(), nil
}

// commandList is the commands the handshake reported, less those that only
// work in the CLI's own terminal.
func (p *parser) commandList() core.Commands {
	out := core.Commands{List: []core.CommandInfo{}}
	for _, c := range p.commands {
		if !p.terminal[c.Name] {
			out.List = append(out.List, c)
		}
	}
	return out
}

type initModel struct {
	Value                 string   `json:"value"`
	ResolvedModel         string   `json:"resolvedModel"`
	DisplayName           string   `json:"displayName"`
	Description           string   `json:"description"`
	SupportedEffortLevels []string `json:"supportedEffortLevels"`
}

// mcpServer is one server in the answer to mcp_status. The CLI reports
// each tool's annotations without the "Hint" suffix and leaves out the
// false ones.
type mcpServer struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	ServerInfo struct {
		Version string `json:"version"`
	} `json:"serverInfo"`
	Config struct {
		Type    string                     `json:"type"` // stdio, http, sse…, or claudeai-proxy for a claude.ai connector
		Headers map[string]json.RawMessage `json:"headers"`
	} `json:"config"`
	Tools []struct {
		Name        string `json:"name"`
		Annotations struct {
			ReadOnly    bool `json:"readOnly"`
			Destructive bool `json:"destructive"`
			OpenWorld   bool `json:"openWorld"`
		} `json:"annotations"`
		// The MCP Apps members of the tool's _meta, from a CLI that says
		// mcp_tool_ui_meta_v1 (fixture mcp-apps-host): ui {resourceUri,
		// visibility}, and the older flat ui/resourceUri.
		Meta struct {
			UI *struct {
				ResourceURI string    `json:"resourceUri"`
				Visibility  *[]string `json:"visibility"`
			} `json:"ui"`
			FlatURI string `json:"ui/resourceUri"`
		} `json:"_meta"`
	} `json:"tools"`
}

// claudeAIProxy is the config type of a claude.ai connector (seen in
// 2.1.332's mcp_status). The CLI refuses mcp_clear_auth for one: "Cannot
// clear auth for server type \"claudeai-proxy\"".
const claudeAIProxy = "claudeai-proxy"

// noSignIn: a command, or a server given an Authorization header of its own.
// The CLI answers mcp_clear_auth with success for either, and changes
// nothing (tried on 2.1.358).
func (s mcpServer) noSignIn() bool {
	if s.Config.Type == "stdio" {
		return true
	}
	for name := range s.Config.Headers {
		if strings.EqualFold(name, "Authorization") {
			return true
		}
	}
	return false
}

// mcpServers is each server's status, in the CLI's words where they're
// UNCLI's own (core.MCPConnected…); anything else counts as failed.
func mcpServers(servers []mcpServer) core.MCPServers {
	out := core.MCPServers{List: []core.MCPServer{}}
	for _, s := range servers {
		status := s.Status
		switch status {
		case core.MCPConnected, core.MCPNeedsAuth, core.MCPPending, core.MCPFailed, core.MCPDisabled:
		default:
			status = core.MCPFailed
		}
		out.List = append(out.List, core.MCPServer{Name: s.Name, Status: status, Tools: len(s.Tools), Connector: s.Config.Type == claudeAIProxy, NoSignIn: s.noSignIn()})
	}
	return out
}

// mcpAuth reads the answer to an MCP sign-in request (fixtures mcp-auth-*):
// mcp_authenticate's {authUrl, requiresUserAction, callbackExpected,
// redirectScheme, callbackPort}; the others answer only success or error.
func mcpAuth(step, server, subtype, errText string, raw json.RawMessage) core.MCPAuth {
	a := core.MCPAuth{Server: server, Step: step}
	if subtype == "error" {
		a.Error = errText
		if a.Error == "" {
			a.Error = "the CLI refused"
		}
		return a
	}
	if step != "sign_in" {
		return a
	}
	var r struct {
		Response struct {
			AuthURL            string `json:"authUrl"`
			RequiresUserAction bool   `json:"requiresUserAction"`
			CallbackExpected   bool   `json:"callbackExpected"`
			RedirectScheme     string `json:"redirectScheme"`
			CallbackPort       int    `json:"callbackPort"`
		} `json:"response"`
	}
	_ = json.Unmarshal(raw, &r)
	a.URL, a.Callback, a.Custom, a.Port = r.Response.AuthURL, r.Response.CallbackExpected, r.Response.RedirectScheme == "custom", r.Response.CallbackPort
	a.Done = !r.Response.RequiresUserAction && a.URL == ""
	return a
}

// mcpUnsafe is what the CLI replaces in a server or tool name to build
// the tool's name ("mcp__<server>__<tool>").
var mcpUnsafe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func toolHints(servers []mcpServer) core.ToolHints {
	out := core.ToolHints{Tools: map[string]core.ToolHint{}}
	for _, s := range servers {
		for _, t := range s.Tools {
			name := "mcp__" + mcpUnsafe.ReplaceAllString(s.Name, "_") + "__" + mcpUnsafe.ReplaceAllString(t.Name, "_")
			a := t.Annotations
			h := core.ToolHint{ReadOnly: a.ReadOnly, Destructive: a.Destructive, OpenWorld: a.OpenWorld,
				Server: s.Name, ServerVersion: s.ServerInfo.Version, Name: t.Name}
			h.View = t.Meta.FlatURI
			if ui := t.Meta.UI; ui != nil {
				if ui.ResourceURI != "" {
					h.View = ui.ResourceURI
				}
				// Unset, both the model and the views may call it.
				if ui.Visibility != nil {
					h.AppOnly = !slices.Contains(*ui.Visibility, "model")
					h.ViewHidden = !slices.Contains(*ui.Visibility, "app")
				}
			}
			if !strings.HasPrefix(h.View, "ui://") {
				h.View = ""
			}
			out.Tools[name] = h
		}
	}
	return out
}

var localStdout = regexp.MustCompile(`(?s)^<local-command-stdout>(.*)</local-command-stdout>$`)

func (p *parser) userText(s string, ev func(core.EventKind, any) core.Event) []core.Event {
	s = strings.TrimSpace(s)
	if m := localStdout.FindStringSubmatch(s); m != nil {
		text := strings.TrimSpace(m[1])
		kind := core.NoticeCommandOutput
		if strings.HasPrefix(text, "Set model to") {
			kind = core.NoticeModelChanged
		}
		return []core.Event{ev(core.EvNotice, core.Notice{Kind: kind, Text: text})}
	}
	if strings.HasPrefix(s, "[Request interrupted by user") {
		p.interrupted = true
		return []core.Event{ev(core.EvNotice, core.Notice{Kind: core.NoticeInterrupted})}
	}
	return nil
}

func fieldOf(raw []byte, name string) json.RawMessage {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	return m[name]
}

func blocks(content json.RawMessage) []block {
	var bs []block
	_ = json.Unmarshal(content, &bs)
	return bs
}

func resultText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var parts []string
	for _, b := range blocks(content) {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// maxViewResult caps an MCP tool's result kept for its view.
const maxViewResult = 1 << 20

// mcpResult is an MCP tool's result as MCP's CallToolResult, for its view
// (fixtures mcp-apps-*, CLI 2.1.351). The line's tool_use_result is the
// server's content blocks, or, when the server sent structuredContent,
// {content, structuredContent} with content its text. The tool_result's
// own content stands in when there's no tool_use_result. Images come as
// the API's blocks and go back to MCP's. Nil when it would be too large.
func mcpResult(isError bool, content, whole json.RawMessage) json.RawMessage {
	out := map[string]any{"content": mcpContent(content)}
	var obj struct {
		Content           json.RawMessage `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		Meta              json.RawMessage `json:"_meta"`
	}
	switch {
	case len(whole) > 0 && whole[0] == '[':
		out["content"] = mcpContent(whole)
	case len(whole) > 0 && whole[0] == '{' && json.Unmarshal(whole, &obj) == nil && len(obj.StructuredContent) > 0:
		if len(obj.Content) > 0 {
			out["content"] = mcpContent(obj.Content)
		}
		out["structuredContent"] = obj.StructuredContent
		if len(obj.Meta) > 0 {
			out["_meta"] = obj.Meta
		}
	}
	if isError {
		out["isError"] = true
	}
	b, err := json.Marshal(out)
	if err != nil || len(b) > maxViewResult {
		return nil
	}
	return b
}

// viewAnswer is the CLI's answer for a view as MCP's: mcp_call's result
// gives its content as text when the server sent structuredContent
// (fixture mcp-apps-view), and MCP's is blocks. Other answers pass as they are.
func viewAnswer(raw json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m["content"] == nil {
		return raw
	}
	b, err := json.Marshal(mcpContent(m["content"]))
	if err != nil {
		return raw
	}
	m["content"] = b
	if out, err := json.Marshal(m); err == nil {
		return out
	}
	return raw
}

// mcpContent is content blocks as MCP's: a string is one text block, and
// the API's image block ({source: {data, media_type}}) is MCP's ({data,
// mimeType}). Others pass as they are.
func mcpContent(content json.RawMessage) []json.RawMessage {
	var s string
	if json.Unmarshal(content, &s) == nil {
		b, _ := json.Marshal(map[string]string{"type": "text", "text": s})
		return []json.RawMessage{b}
	}
	var raw []json.RawMessage
	_ = json.Unmarshal(content, &raw)
	out := []json.RawMessage{}
	for _, r := range raw {
		var img struct {
			Type   string `json:"type"`
			Source *struct {
				Data      string `json:"data"`
				MediaType string `json:"media_type"`
			} `json:"source"`
		}
		if json.Unmarshal(r, &img) == nil && img.Type == "image" && img.Source != nil {
			r, _ = json.Marshal(map[string]string{"type": "image", "data": img.Source.Data, "mimeType": img.Source.MediaType})
		}
		out = append(out, r)
	}
	return out
}

func rawString(r json.RawMessage) string {
	var s string
	if json.Unmarshal(r, &s) == nil {
		return s
	}
	return string(r)
}

func truncate(s string) string {
	if len(s) <= maxToolOutput {
		return s
	}
	cut := maxToolOutput
	for cut > 0 && s[cut-1]&0xC0 == 0x80 { // don't split a UTF-8 sequence
		cut--
	}
	if cut > 0 && s[cut-1] >= 0xC0 {
		cut--
	}
	return s[:cut] + "…"
}

type toolInput struct {
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Command      string `json:"command"`
	Pattern      string `json:"pattern"`
	URL          string `json:"url"`
	Query        string `json:"query"`
	Description  string `json:"description"`
	Prompt       string `json:"prompt"`
}

func toolSummary(name string, input json.RawMessage) string {
	var in toolInput
	_ = json.Unmarshal(input, &in)
	arg := ""
	switch {
	case in.Command != "":
		arg = in.Command
	case in.FilePath != "":
		arg = filepath.Base(in.FilePath)
	case in.NotebookPath != "":
		arg = filepath.Base(in.NotebookPath)
	case in.Pattern != "":
		arg = in.Pattern
	case in.URL != "":
		arg = in.URL
	case in.Query != "":
		arg = in.Query
	case in.Description != "":
		arg = in.Description
	}
	arg = strings.Join(strings.Fields(arg), " ")
	if r := []rune(arg); len(r) > 80 {
		arg = string(r[:79]) + "…"
	}
	if arg == "" {
		return name
	}
	return name + " " + arg
}

// patchStats reads what a tool that wrote a file reports: the first
// changed line in the new file, the lines added and removed, and the hunks
// themselves (decision 0029), from its structuredPatch (a hunk starts at
// oldStart / newStart and leads with context lines, " ", then the change,
// "-" / "+"). A file the tool created has no patch: every line of its
// content is added, as one hunk. Zeros and no hunks when it says neither.
func patchStats(result json.RawMessage) (line, added, removed int, hunks []core.Hunk) {
	var r struct {
		Type            string `json:"type"`
		Content         string `json:"content"`
		StructuredPatch []struct {
			OldStart int      `json:"oldStart"`
			NewStart int      `json:"newStart"`
			Lines    []string `json:"lines"`
		} `json:"structuredPatch"`
	}
	if json.Unmarshal(result, &r) != nil {
		return 0, 0, 0, nil
	}
	if len(r.StructuredPatch) == 0 {
		if r.Type == "create" {
			n := lineCount(r.Content)
			if n == 0 {
				return 0, 0, 0, nil
			}
			lines := strings.Split(strings.TrimSuffix(r.Content, "\n"), "\n")
			for i, l := range lines {
				lines[i] = "+" + strings.TrimSuffix(l, "\r")
			}
			return 0, n, 0, []core.Hunk{{OldStart: 0, NewStart: 1, Lines: lines}}
		}
		return 0, 0, 0, nil
	}
	for i, h := range r.StructuredPatch {
		hunks = append(hunks, core.Hunk{OldStart: h.OldStart, NewStart: h.NewStart, Lines: h.Lines})
		at := h.NewStart
		for _, l := range h.Lines {
			switch {
			case strings.HasPrefix(l, "+"):
				added++
			case strings.HasPrefix(l, "-"):
				removed++
			default:
				at++
				continue
			}
			if i == 0 && line == 0 {
				line = at
			}
		}
	}
	if line == 0 {
		line = r.StructuredPatch[0].NewStart
	}
	return line, added, removed, hunks
}

// lineCount counts the lines in a file's content.
func lineCount(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func fileTouched(name string, input json.RawMessage) (core.FileTouched, bool) {
	var in toolInput
	_ = json.Unmarshal(input, &in)
	path := in.FilePath
	if path == "" {
		path = in.NotebookPath
	}
	if path == "" {
		return core.FileTouched{}, false
	}
	switch name {
	case "Write":
		return core.FileTouched{Path: path, How: "write"}, true
	case "Edit", "MultiEdit", "NotebookEdit":
		return core.FileTouched{Path: path, How: "edit"}, true
	}
	return core.FileTouched{}, false
}
