// Package core holds UNCLI's interfaces and normalized event model. It
// imports nothing else from UNCLI: adapters, runtimes, the session layer
// and the bridge all depend on it, never the other way round.
package core

import (
	"encoding/json"
	"strings"
	"time"
)

type EventKind string

const (
	EvSessionReady  EventKind = "session_ready"  // provider session id, model, tools (also when the id changes)
	EvAccount       EventKind = "account"        // models and account from the provider's handshake
	EvTurnStarted   EventKind = "turn_started"   //
	EvThinking      EventKind = "thinking"       // estimated tokens; text only if the provider exposes it
	EvTextDelta     EventKind = "text_delta"     //
	EvTextBlock     EventKind = "text_block"     // a completed assistant text block
	EvToolStarted   EventKind = "tool_started"   // id, name, input
	EvToolFinished  EventKind = "tool_finished"  // id, ok, denied, output (truncated)
	EvFileTouched   EventKind = "file_touched"   // path, line, how (edit/write), once the tool has succeeded
	EvApprovalAsked EventKind = "approval_asked" // request id, tool, input (phase 2)
	EvToolHints     EventKind = "tool_hints"     // what the MCP servers say about their tools
	// EvElicitationAsked: an MCP server asks the user for something, through
	// the CLI (ElicitationAsked; answered with CtlElicitation).
	EvElicitationAsked EventKind = "elicitation_asked"
	// EvElicitationDone: a link's server says the user has finished there
	// (ElicitationDone).
	EvElicitationDone EventKind = "elicitation_done"
	// EvRequestWithdrawn: the CLI no longer waits for the answer to one of
	// its requests, an approval's or an elicitation's (RequestWithdrawn): its
	// server withdrew it, or the call it was for ended.
	EvRequestWithdrawn EventKind = "request_withdrawn"
	// EvControlAnswer: the CLI's answer to a request UNCLI made for an MCP
	// server's view (CtlReadView, CtlCallViewTool).
	EvControlAnswer EventKind = "control_answer"
	// EvBackground: the tasks running in the background now (sub-agents,
	// shells), all of them each time. When one finishes the CLI may start a
	// turn of its own to carry on, with no user message.
	EvBackground EventKind = "background_tasks"
	EvNotice     EventKind = "notice"      // model changed, compacted, conversation reset, command output
	EvUsageLimit EventKind = "usage_limit" // subscription window utilisation and reset times
	EvTurnResult EventKind = "turn_result" // usage, cost, duration, is_error, error code
	EvError      EventKind = "error"       //
	EvExited     EventKind = "exited"      // exit code
	EvUnknown    EventKind = "unknown"     // raw line kept, never dropped
	EvCommands   EventKind = "commands"    // the slash commands the CLI takes, as it reports them
	EvMCPServers EventKind = "mcp_servers" // each MCP server's status (MCPServers)
	EvMCPAuth    EventKind = "mcp_auth"    // a sign-in started or failed (MCPAuth)
)

type Event struct {
	Kind    EventKind       `json:"kind"`
	TurnSeq int             `json:"turnSeq"` // page number within the session; set by the session
	At      time.Time       `json:"at"`
	Data    json.RawMessage `json:"data,omitempty"` // kind-specific payload
	Raw     json.RawMessage `json:"-"`              // original provider line, for the log and fixtures
}

// NewEvent builds an event with its payload marshalled into Data.
func NewEvent(kind EventKind, payload any, raw []byte) Event {
	ev := Event{Kind: kind, At: time.Now(), Raw: raw}
	if payload != nil {
		ev.Data, _ = json.Marshal(payload)
	}
	return ev
}

// Decode unmarshals an event's payload into T.
func Decode[T any](ev Event) (T, error) {
	var v T
	if len(ev.Data) == 0 {
		return v, nil
	}
	err := json.Unmarshal(ev.Data, &v)
	return v, err
}

type SessionReady struct {
	ProviderSID    string   `json:"providerSid"`
	Model          string   `json:"model"`
	CLIVersion     string   `json:"cliVersion,omitempty"`
	Tools          []string `json:"tools,omitempty"`
	PermissionMode string   `json:"permissionMode,omitempty"`
}

type ModelInfo struct {
	Value        string   `json:"value"`        // what to pass to --model or set_model
	Resolved     string   `json:"resolved"`     // full model id
	DisplayName  string   `json:"displayName"`  //
	Description  string   `json:"description"`  //
	EffortLevels []string `json:"effortLevels"` // empty = effort not supported
}

// named reports whether part is in the model's id or name.
func (m ModelInfo) named(part string) bool {
	part = strings.ToLower(part)
	return part != "" && (strings.Contains(strings.ToLower(m.Value), part) || strings.Contains(strings.ToLower(m.DisplayName), part))
}

type Account struct {
	Models       []ModelInfo `json:"models"`
	Subscription string      `json:"subscription,omitempty"`
}

type Thinking struct {
	EstimatedTokens int    `json:"estimatedTokens,omitempty"`
	Text            string `json:"text,omitempty"`
}

type TextDelta struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

type TextBlock struct {
	Text      string `json:"text"`
	Synthetic bool   `json:"synthetic,omitempty"` // produced by the CLI itself (slash command output, errors)
}

type ToolStarted struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input,omitempty"`
	Summary string          `json:"summary"` // one line for the trace strip
}

type ToolFinished struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Denied bool   `json:"denied,omitempty"`
	Output string `json:"output,omitempty"` // truncated
	// Result is an MCP tool's whole result, as MCP's CallToolResult
	// (content, structuredContent, isError), for its view; only from an
	// adapter with Capabilities.MCPApps, and left out when too large.
	Result json.RawMessage `json:"result,omitempty"`
}

type FileTouched struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
	How  string `json:"how"` // write | edit (UNCLI adds command and deleted for changes it finds itself)
	// Lines the tool added and removed, when it says (its patch, or a new
	// file's content); zero for both when it doesn't.
	Added   int `json:"added,omitempty"`
	Removed int `json:"removed,omitempty"`
	// Hunks are the change itself, when the tool says (its patch, or a new
	// file's content as one hunk of added lines), for the walkthrough
	// (decision 0029).
	Hunks []Hunk `json:"hunks,omitempty"`
}

// Hunk is one changed place in a file, as a unified diff's: its first line
// in the old and new file, and its lines, each starting with "+" (added),
// "-" (removed) or " " (unchanged, around the change).
type Hunk struct {
	OldStart int      `json:"oldStart"`
	NewStart int      `json:"newStart"`
	Lines    []string `json:"lines"`
}

// MCPNamed names a request for an MCP tool as UNCLI does everywhere,
// mcp__<server>__<tool>, with the tool's own arguments, for a CLI that
// calls every MCP tool through one tool of its own (the Antigravity CLI's
// call_mcp_tool): the card says which tool it is, and what it's given.
func MCPNamed(a ApprovalAsked) ApprovalAsked {
	if a.Action.Kind == ActMCP && strings.HasPrefix(a.Action.Tool, "mcp__") {
		a.Tool, a.Input = a.Action.Tool, a.Action.Input
	}
	return a
}

// MCPServerToolName is a server's name as its tools' names have it, in
// mcp__<server>__<tool>: what isn't a letter, digit, _ or - becomes _
// (Claude Code 2.1.352: "my dup.srv"'s tools are mcp__my_dup_srv__…).
func MCPServerToolName(server string) string {
	return strings.Map(func(r rune) rune {
		if r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, server)
}

type ApprovalAsked struct {
	RequestID   string          `json:"requestId"`
	Tool        string          `json:"tool"`
	Input       json.RawMessage `json:"input,omitempty"`
	Description string          `json:"description,omitempty"`
	ToolUseID   string          `json:"toolUseId,omitempty"` // the tool call it is for, as in EvToolStarted
	Action      ToolAction      `json:"action"`              // what it does, in provider-neutral terms
}

// ElicitationAsked is an MCP server asking the user for something while a
// tool of its runs (MCP elicitation, decision 0043): a form to fill in
// (ElicitForm, Schema the restricted JSON schema MCP allows, Order its
// fields in the order to show them) or a link to open (ElicitURL).
type ElicitationAsked struct {
	RequestID     string          `json:"requestId"`
	Server        string          `json:"server"` // the MCP server, by the name the CLI reports
	Message       string          `json:"message"`
	Mode          string          `json:"mode"` // ElicitForm or ElicitURL
	Schema        json.RawMessage `json:"schema,omitempty"`
	Order         []string        `json:"order,omitempty"`
	URL           string          `json:"url,omitempty"`
	ElicitationID string          `json:"elicitationId,omitempty"`
}

// ElicitationDone is a link's server saying the user has finished there.
type ElicitationDone struct {
	Server        string `json:"server"`
	ElicitationID string `json:"elicitationId"`
}

// RequestWithdrawn is a request of the CLI's it no longer waits on.
type RequestWithdrawn struct {
	RequestID string `json:"requestId"`
}

// Modes of elicitation, and the answers to one (CtlElicitation): accept
// (with the form's content), decline, or cancel (dismissed, nothing chosen).
const (
	ElicitForm    = "form"
	ElicitURL     = "url"
	ElicitAccept  = "accept"
	ElicitDecline = "decline"
	ElicitCancel  = "cancel"
)

// ToolAction is what a tool use does, in terms that don't depend on the
// provider: the adapter maps its CLI's tools onto these kinds, and UNCLI
// decides when to prompt from them alone.
type ToolAction struct {
	Kind    string          `json:"kind"`              // one of the Act… kinds
	Tool    string          `json:"tool"`              // the provider's own name for the tool (an identity, e.g. for the safe list)
	Dialect string          `json:"dialect,omitempty"` // shell: bash | powershell
	Command string          `json:"command,omitempty"` // shell: the command line
	Path    string          `json:"path,omitempty"`    // read, write, edit: the file
	Input   json.RawMessage `json:"input,omitempty"`   // as the provider gave it (for showing it, or for a model to read)
	// Unresolved: the CLI named an MCP tool in a way that doesn't say for
	// certain whose it is (Tool is its name as given). MayBe are the tools it
	// could be, as mcp__<server>__<tool>. It never runs without the user.
	Unresolved bool     `json:"unresolved,omitempty"`
	MayBe      []string `json:"mayBe,omitempty"`
}

// Kinds of tool action.
const (
	ActShell    = "shell"    // runs a command line
	ActRead     = "read"     // reads a file
	ActSearch   = "search"   // searches or lists files
	ActWrite    = "write"    // writes a file
	ActEdit     = "edit"     // edits a file
	ActWeb      = "web"      // searches or fetches from the web
	ActMCP      = "mcp"      // an MCP server's tool (its annotations are in EvToolHints)
	ActQuestion = "question" // asks the user something
	ActPlan     = "plan"     // asks the user to approve a plan
	ActAgent    = "agent"    // starts a sub-agent (its own tool uses are asked about one by one)
	ActInternal = "internal" // the CLI's own bookkeeping (to-do lists, tool search, messages between agents)
	ActOther    = "other"    // anything else
)

// ToolHint is what a tool's server says about it (the MCP tool
// annotations). They are hints, not guarantees: the server may be wrong.
type ToolHint struct {
	ReadOnly    bool `json:"readOnly,omitempty"`    // doesn't change anything
	Destructive bool `json:"destructive,omitempty"` // may delete or overwrite
	OpenWorld   bool `json:"openWorld,omitempty"`   // reaches outside this computer (web, email, other services)
	// The server that has the tool, and its version as it reports it: a
	// judgement of the tool holds for that version only.
	Server        string `json:"server,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
	// Name is the tool's own name on its server. View is the ui:// resource
	// that shows its results (MCP Apps), if it has one; AppOnly: only its
	// views may call it, not the model; ViewHidden: its views may not call it.
	Name       string `json:"name,omitempty"`
	View       string `json:"view,omitempty"`
	AppOnly    bool   `json:"appOnly,omitempty"`
	ViewHidden bool   `json:"viewHidden,omitempty"`
}

// ToolHints maps the CLI's tool names (as in EvApprovalAsked) to their
// hints, for every tool of every connected MCP server.
type ToolHints struct {
	Tools map[string]ToolHint `json:"tools"`
}

// ControlAnswer is the CLI's answer to a request UNCLI made: Error when it
// refused, otherwise its Result as the CLI gave it.
type ControlAnswer struct {
	RequestID string          `json:"requestId"`
	Error     string          `json:"error,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
}

// BackgroundTasks lists what runs in the background now.
type BackgroundTasks struct {
	Tasks []BackgroundTask `json:"tasks"`
}

type BackgroundTask struct {
	ID          string `json:"id"`
	Kind        string `json:"kind,omitempty"` // the provider's (local_agent, local_bash…)
	Description string `json:"description"`
}

// Notice kinds.
const (
	NoticeModelChanged      = "model_changed"
	NoticeCompacting        = "compacting"
	NoticeCompacted         = "compacted"
	NoticeConversationReset = "conversation_reset"
	NoticeCommandOutput     = "command_output"
	NoticeInterrupted       = "interrupted"
)

type Notice struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
}

type UsageWindow struct {
	Utilization float64 `json:"utilization"` // 0..1
	ResetsAt    int64   `json:"resetsAt"`    // unix seconds
}

type UsageLimit struct {
	Status  string                 `json:"status"`
	Windows map[string]UsageWindow `json:"windows"` // e.g. five_hour, seven_day
}

type Usage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
	CacheRead    int `json:"cacheRead"`
	CacheWrite   int `json:"cacheWrite"`
}

// Plus adds two parts of a turn's usage.
func (u Usage) Plus(o Usage) Usage {
	return Usage{InputTokens: u.InputTokens + o.InputTokens, OutputTokens: u.OutputTokens + o.OutputTokens,
		CacheRead: u.CacheRead + o.CacheRead, CacheWrite: u.CacheWrite + o.CacheWrite}
}

type TurnResult struct {
	IsError     bool    `json:"isError"`
	ErrorCode   string  `json:"errorCode,omitempty"` // e.g. authentication_failed, model_not_found
	Interrupted bool    `json:"interrupted,omitempty"`
	Text        string  `json:"text,omitempty"`
	Usage       Usage   `json:"usage"`
	TotalCost   float64 `json:"totalCost"` // as reported; may be cumulative for the process
	CostIsTotal bool    `json:"costIsTotal"`
	DurationMS  int     `json:"durationMs"`
	Denials     int     `json:"denials,omitempty"`
}

// Commands is the slash commands a CLI takes in this session (its skills,
// plugins' and the user's commands, and its own), as the CLI reports them;
// ones that only work in the CLI's own terminal are left out.
type Commands struct {
	List []CommandInfo `json:"list"`
}

// CommandInfo is one slash command: its name without the slash, what it
// does, and what it takes after it.
type CommandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

// MCPServers is the CLI's MCP servers, all of them each time.
type MCPServers struct {
	List []MCPServer `json:"list"`
}

// MCP server statuses: the CLI's words are mapped to these.
const (
	MCPConnected = "connected"
	MCPNeedsAuth = "needs-auth" // needs signing in
	MCPPending   = "pending"    // still connecting
	MCPFailed    = "failed"
	MCPDisabled  = "disabled"
)

type MCPServer struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Tools  int    `json:"tools"`
	// Connector: a connector of the provider's own account (claude.ai's),
	// signed in and out on its site, so the CLI can't sign out of it.
	Connector bool `json:"connector,omitempty"`
	// NoSignIn: reached without a sign-in (a command, or a fixed key in the
	// CLI's config), so there's nothing to sign out of.
	NoSignIn bool `json:"noSignIn,omitempty"`
	// Host: one of the embedding host's own servers (decision 0047), the
	// host's to manage: the user can't turn it off or sign out of it.
	Host bool `json:"host,omitempty"`
	// Uncounted: connected, but how many tools it has isn't known yet (a
	// server UNCLI asks itself, decision 0048, that the CLI hasn't listed).
	Uncounted bool `json:"uncounted,omitempty"`
}

// MCPAuth answers CtlMCPSignIn: where to sign in, or why it can't. With
// Callback, the browser comes back to the redirect asked for (or the CLI's
// own listener, Port) and the CLI finishes by itself; without it (a
// connector of the provider's own) the user signs in on the provider's
// site, then reconnects. Done: signed in with nothing to do (a token it
// already had). Error also reports a failed CtlMCPCallback, CtlMCPReconnect
// or CtlMCPSignOut, by Step.
type MCPAuth struct {
	Server   string `json:"server"`
	Step     string `json:"step"` // sign_in | callback | reconnect | sign_out
	URL      string `json:"url,omitempty"`
	Callback bool   `json:"callback,omitempty"`
	Custom   bool   `json:"custom,omitempty"` // the redirect asked for was taken (else the CLI's own listener)
	Port     int    `json:"port,omitempty"`
	Done     bool   `json:"done,omitempty"`
	Error    string `json:"error,omitempty"`
}

// ErrAuthFailed is the TurnResult.ErrorCode of a turn the provider refused
// because the CLI's sign-in failed or expired. Adapters report it in these
// words, so the session knows a new sign-in needs a new process.
const ErrAuthFailed = "authentication_failed"

type ErrorInfo struct {
	Message string `json:"message"`
	// Fatal: the CLI can't go on (it failed to start a conversation). The
	// session ends it, and its next message starts it afresh.
	Fatal bool `json:"fatal,omitempty"`
	// Code: ErrAuthFailed when it's the CLI's sign-in, for the UI to offer
	// signing in; empty for anything else.
	Code string `json:"code,omitempty"`
}

type Exited struct {
	Code   int    `json:"code"`
	Stderr string `json:"stderr,omitempty"` // tail, for diagnosis
}

type Unknown struct {
	Type string `json:"type,omitempty"`
}
