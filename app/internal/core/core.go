package core

import (
	"context"
	"encoding/json"
	"io"
	"slices"
)

// Adapter: one per CLI provider. Phase 1: claude.
type Adapter interface {
	ID() string
	Capabilities() Capabilities
	Installer() Installer
	BuildCommand(bin string, spec LaunchSpec) (Command, error) // args, env
	AuthStatusCommand(bin string) Command                      // e.g. claude auth status
	ParseAuthStatus(out []byte) (AuthInfo, error)
	LoginCommand(bin string) Command        // the provider's browser sign-in; reads a pasted code on stdin
	LoginURL(output []byte) (string, bool)  // the sign-in link the login command printed, once it has
	EncodeTurn(t UserTurn) ([]byte, error)  // one stdin line
	EncodeControl(c Control) ([]byte, bool) // false = unsupported
	NewParser() Parser                      // stateful, one per process
}

type Parser interface {
	// Feed parses one stdout line. Unknown types become EvUnknown, never an
	// error; a line the adapter knows but has nothing to report yields no events.
	Feed(line []byte) ([]Event, error)
}

// Installer: UNCLI downloads and pins each CLI itself, so a CLI update
// on the user's machine never breaks UNCLI.
type Installer interface {
	Pinned() string                                                                               // version this build is tested with
	Installed() ([]string, error)                                                                 // versions in UNCLI's own cache
	Path(version string) (bin string, ok bool)                                                    // installed binary, if present
	Ensure(ctx context.Context, version string, progress func(done, total int64)) (string, error) // download if needed
	Channels(ctx context.Context) (map[string]string, error)                                      // e.g. stable, latest -> version
}

// Runtime: where the process lives. Phase 1: local. Phase 5: container.
type Runtime interface {
	ID() string
	Start(ctx context.Context, cmd Command, workdir string) (Proc, error)
}

type Proc interface {
	Stdin() io.Writer
	Stdout() io.Reader
	Stderr() io.Reader
	Wait() error
	Kill() error
}

// Command is what an adapter asks a runtime to run.
type Command struct {
	Path    string            `json:"path"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`     // added or overridden
	EnvDrop []string          `json:"envDrop,omitempty"` // prefixes removed from the inherited environment
}

// LaunchSpec: everything resolved from profile + model + system-scope modifiers.
type LaunchSpec struct {
	SessionID       string              // provider session id chosen by UNCLI for a new conversation
	Session         string              // UNCLI's own session id, new or resumed: for what a CLI keeps per session on disk
	ResumeID        string              // provider session id to resume; empty = new
	Model           string              //
	Effort          string              // low | medium | high | xhigh | max; empty = CLI default
	Workdir         string              //
	SystemPrompt    string              // replace (chat profile)
	AppendPrompt    string              // append (code, co-work)
	Tools           []string            // tools that exist at all; empty = CLI default set
	AllowedTools    []string            // tools pre-approved without a prompt
	DisallowedTools []string            //
	PermissionMode  string              // default | acceptEdits | dontAsk | plan; never bypass
	Approvals       bool                // phase 2: route prompts to UNCLI; false = deny automatically
	Isolated        bool                // ignore user settings, MCP servers and skills (chat)
	MCPConfig       []string            // MCP server config files to load, besides the user's own
	HideMCP         []string            // the user's own MCP servers to leave out, by name: a host's server replaces them (decision 0047)
	MCPTools        map[string][]string // the tools of the servers whose tools are known (a host's), by server name: tells apart servers with similar names
	MCPTokens       map[string]string   // MCPOwnAuth: access tokens UNCLI signed in with, by server address, for servers that bring none of their own (decision 0048)
	ShareMCP        bool                // with Isolated: the user's own MCP servers all the same
	ShareConnectors bool                // with Isolated: the account's connectors all the same
	ShareSkills     bool                // with Isolated: the user's own skills all the same
	PromptCache     string              // how long the conversation stays cached: "" = provider default, "5m" or "1h"
	MCPApps         bool                // with Capabilities.MCPApps: offer MCP servers that UNCLI shows their views (decision 0044)
	Limits          []string            // the CLI's own tools it does without (LimitWeb and the others): leave them out where the CLI can, UNCLI refuses the rest as it asks
	MaxCostUSD      float64             // with Capabilities.CostLimit: the CLI stops once it has spent this; 0 = no limit
	Ephemeral       bool                // nothing to resume later: keep no conversation where the CLI can do without
	Env             map[string]string   //
}

type UserTurn struct {
	Text        string       // as typed
	Directives  string       // rendered turn-scope modifiers, hidden in the UI
	Attachments []Attachment // files sent with the turn (Capabilities.Attachments)
}

// Attachment is a file sent with a turn. The adapter picks the provider's
// form from the media type, one of its Capabilities.Attachments. An adapter
// that doesn't list text/plain never sees text: the
// session puts it at the end of the message instead (session/inline.go).
type Attachment struct {
	Name      string `json:"name"`           // shown to the model as the document title
	Path      string `json:"path,omitempty"` // where it came from; empty for pasted data
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}

type ControlKind string

const (
	CtlInitialize ControlKind = "initialize"
	CtlInterrupt  ControlKind = "interrupt"
	CtlSetModel   ControlKind = "set_model"
	CtlApprove    ControlKind = "approve" // answer to EvApprovalAsked (phase 2)
	// CtlSetPermissionMode changes the CLI's own permission mode on the
	// running process (LivePermissionMode).
	CtlSetPermissionMode ControlKind = "set_permission_mode"
	// CtlToolHints asks for the MCP tools' annotations; the answer comes
	// back as EvToolHints (ToolHints).
	CtlToolHints ControlKind = "tool_hints"
	// MCP sign-in (MCPSignIn; decision 0020). CtlMCPSignIn starts signing
	// in to Server (URL: where the browser should come back to, empty for
	// the CLI's own listener); the answer is an EvMCPAuth. CtlMCPCallback
	// hands the CLI the address the browser came back to (URL);
	// CtlMCPReconnect connects Server again (after signing in elsewhere);
	// CtlMCPSignOut forgets its sign-in; CtlMCPToggle turns Server off or
	// on again (Enabled). Server status comes with the answer to
	// CtlToolHints, as EvMCPServers.
	CtlMCPSignIn    ControlKind = "mcp_sign_in"
	CtlMCPCallback  ControlKind = "mcp_callback"
	CtlMCPReconnect ControlKind = "mcp_reconnect"
	CtlMCPSignOut   ControlKind = "mcp_sign_out"
	CtlMCPToggle    ControlKind = "mcp_toggle"
	// CtlElicitation answers an EvElicitationAsked: Answer is ElicitAccept,
	// ElicitDecline or ElicitCancel, Content the form's values (accept only).
	CtlElicitation ControlKind = "elicitation"
	// CtlReadView reads an MCP server's view (Server, URI: a ui:// resource),
	// and CtlCallViewTool calls a server's tool for its view (Server, Tool:
	// the CLI's name for it, Arguments). Each is answered by an
	// EvControlAnswer with the request's RequestID (decision 0044).
	CtlReadView     ControlKind = "read_view"
	CtlCallViewTool ControlKind = "call_view_tool"
)

type Control struct {
	Kind         ControlKind
	RequestID    string          // for CtlApprove: the request being answered
	Model        string          // CtlSetModel
	Mode         string          // CtlSetPermissionMode: default | acceptEdits | dontAsk | plan; never bypass
	Allow        bool            // CtlApprove
	Message      string          // CtlApprove deny reason
	UpdatedInput json.RawMessage // CtlApprove allow
	Server       string          // the CtlMCP* controls: the MCP server, by the name the CLI reports
	Enabled      bool            // CtlMCPToggle: on (true) or off
	URL          string          // CtlMCPSignIn: the redirect to use (optional); CtlMCPCallback: where the browser came back to
	Answer       string          // CtlElicitation: accept | decline | cancel
	Content      map[string]any  // CtlElicitation accept: the form's values, by field
	URI          string          // CtlReadView: the ui:// resource
	Tool         string          // CtlCallViewTool: the tool, by the CLI's name for it
	Arguments    json.RawMessage // CtlCallViewTool: its arguments (an object)
}

type AuthInfo struct {
	LoggedIn     bool   `json:"loggedIn"`
	Method       string `json:"method,omitempty"`
	Email        string `json:"email,omitempty"`
	Subscription string `json:"subscription,omitempty"`
}

// Capabilities: the UI hides or greys out controls the adapter can't back.
type Capabilities struct {
	PartialStreaming bool `json:"partialStreaming"` // token deltas
	Resume           bool `json:"resume"`
	LiveModelSwitch  bool `json:"liveModelSwitch"` // control message instead of respawn
	Interrupt        bool `json:"interrupt"`
	Approvals        bool `json:"approvals"` // permission prompt routing
	// HookApprovals: the CLI asks through a hook UNCLI supplies, not on its
	// output; the adapter is a HookAdapter (decision 0012).
	HookApprovals bool `json:"hookApprovals"`
	// LivePermissionMode: the CLI's permission mode can change without a
	// respawn (CtlSetPermissionMode).
	LivePermissionMode bool `json:"livePermissionMode"`
	// ToolHints: the CLI reports its MCP tools' annotations (CtlToolHints).
	ToolHints bool `json:"toolHints"`
	// MCPSignIn: the CLI reports its MCP servers' status (EvMCPServers, with
	// the CtlToolHints answer) and signs them in, reconnects and signs them
	// out (the CtlMCP* controls, EvMCPAuth). Decision 0020.
	MCPSignIn bool `json:"mcpSignIn"`
	// MCPOwnAuth: with MCPSignIn, UNCLI does it all instead, for a CLI
	// that neither reports its servers nor can sign them in while it runs
	// headless: UNCLI lists them (MCPLister), asks each how it is, signs
	// in to it itself (internal/mcpauth) and gives the CLI the token
	// (LaunchSpec.MCPTokens). Decision 0048.
	MCPOwnAuth bool `json:"mcpOwnAuth"`
	// Elicitation: the CLI passes its MCP servers' requests for the user's
	// input on (EvElicitationAsked, CtlElicitation). Decision 0043.
	Elicitation bool `json:"elicitation"`
	// MCPApps: the CLI can offer its MCP servers that UNCLI shows their
	// views (LaunchSpec.MCPApps), reports which tools have one
	// (ToolHint.View) and their full results (ToolFinished.Result), and
	// reads views and calls tools for them (CtlReadView, CtlCallViewTool).
	// Decision 0044.
	MCPApps bool `json:"mcpApps"`
	// Attachments are the media types of the files a turn can carry, exactly
	// (attach.Types has all there are): what the file picker offers, a drop
	// takes and a turn is checked against. text/plain says text files go as
	// files of their own; without it they go in the message, so text is
	// always taken.
	Attachments      []string `json:"attachments"`
	UsageReporting   bool     `json:"usageReporting"`
	ThinkingEvents   bool     `json:"thinkingEvents"`
	SlashPassthrough bool     `json:"slashPassthrough"`
	// Import: the adapter is a TranscriptReader (saved conversations can be imported).
	Import bool `json:"import"`
	// SharedTools and SharedSkills: an isolated session can still be given
	// the user's own MCP servers and connectors, and their skills
	// (LaunchSpec.ShareMCP, ShareConnectors, ShareSkills).
	SharedTools  bool `json:"sharedTools"`
	SharedSkills bool `json:"sharedSkills"`
	// HostTools: a session's CLI gets the MCP servers UNCLI gives it
	// (LaunchSpec.MCPConfig: a profile's, an embedding host's own).
	HostTools bool `json:"hostTools"`
	// CostLimit: the CLI can be told what it may spend
	// (LaunchSpec.MaxCostUSD) and stops there, saying ErrCostLimit.
	CostLimit bool `json:"costLimit"`
}

// Takes reports whether a turn can carry a file of this media type.
func (c Capabilities) Takes(mediaType string) bool {
	return mediaType == "text/plain" || slices.Contains(c.Attachments, mediaType)
}

// QuestionAnswerer is an adapter whose CLI takes the user's answers to the
// model's questions (ActQuestion) with the allow: WithAnswers puts them,
// by question, into the tool's input. Optional; without it a question can
// only be allowed or denied.
type QuestionAnswerer interface {
	WithAnswers(input json.RawMessage, answers map[string]string) (json.RawMessage, error)
}

// GuestAdapter is an adapter whose CLI can run in a container (decision
// 0052): its own Linux build, given to the container from UNCLI's cache.
// Optional; without it the provider's sessions run on this computer only.
type GuestAdapter interface {
	// GuestInstaller fetches the CLI's build for a container's Linux system
	// (GuestUbuntu, GuestAlpine), or says why there's none.
	GuestInstaller(system string) (Installer, error)
	// GuestSignIn says how the CLI is signed in there.
	GuestSignIn() GuestSignIn
	// InGuest is the adapter for one CLI at that place: it writes the CLI's
	// files on this computer and gives the CLI its own paths.
	InGuest(p GuestPlace) Adapter
}

// The Linux systems a container can run.
const (
	GuestUbuntu = "ubuntu"
	GuestAlpine = "alpine"
)

// GuestSignIn: how a CLI is signed in in a container. One that keeps its
// state in a folder of UNCLI's (OwnState) is signed in once for all of
// them: Files are what its sign-in leaves there (relative, with forward
// slashes), and it starts without them only when Optional. Any other is the
// app's to sign in, in its own way: with a token in TokenEnv, say.
type GuestSignIn struct {
	TokenEnv string
	OwnState bool
	Files    []string
	Optional bool
}

// GuestPlace is where a CLI runs in a container.
type GuestPlace struct {
	State      string // the CLI's state folder, on this computer
	GuestState string // the same folder, where the CLI sees it
	Workdir    string // the session's folder, where the CLI sees it
	ShareMCP   bool   // the container has the user's own MCP servers that can run there
}

// StatePather is an adapter whose CLI keeps files of its own outside the
// session folder (plans, memory, todo lists): writing there is the CLI's
// bookkeeping, not a change to the user's files. Optional.
type StatePather interface {
	StatePaths() []string // absolute folders
}

// DriverAdapter is an adapter whose CLI holds a conversation with UNCLI (a
// protocol with requests both ways, such as ACP) instead of taking one line
// per turn: each process gets a Driver of its own (decision 0014). The
// session then uses the driver in place of the parser and encoders.
type DriverAdapter interface {
	NewDriver(spec LaunchSpec) Driver // nil: none, the parser and encoders as usual
}

// Driver speaks to one CLI process.
type Driver interface {
	// Start is what to write when the process starts (a handshake).
	Start() [][]byte
	// Feed reads one output line: the events in it, and lines to write back
	// (answers to the CLI's requests, a turn that was waiting for the
	// session to be ready).
	Feed(line []byte) (events []Event, replies [][]byte)
	// Turn encodes a user turn; nil with no error means it waits, and Feed
	// writes it once it can go.
	Turn(t UserTurn) ([]byte, error)
	// Control encodes a control; false when the CLI can't take it.
	Control(c Control) ([]byte, bool)
}

// HookAdapter is an adapter whose CLI asks about each tool call by running a
// hook UNCLI supplies (HookApprovals), and calls it before each model call
// for the session's instructions, since it has no system prompt of its own.
// The adapter reads the hook's calls and writes UNCLI's answers in the
// CLI's terms; anything but an allow must refuse the call.
type HookAdapter interface {
	ReadHook(event string, payload []byte) (HookCall, error)
	AnswerHook(call HookCall, a HookAnswer) ([]byte, error)
}

// Kinds of hook call.
const (
	HookTool         = "tool"         // a tool call to approve
	HookInstructions = "instructions" // the session's instructions, before a model call
)

type HookCall struct {
	Kind     string
	Approval ApprovalAsked // HookTool: what it asks
}

type HookAnswer struct {
	Allow        bool   // HookTool
	Reason       string // HookTool: why it was refused, for the model
	Instructions string // HookInstructions: the session's system prompt
}

// TextTasker is an adapter that can run one-off text tasks (page summaries,
// commit messages) outside any session: no tools, no history, a single
// answer. The user picks one provider and model for all such tasks.
type TextTasker interface {
	TextTaskCommand(bin string, t TextTask) Command // the prompt goes on stdin
	ParseTextTask(out []byte) (TextResult, error)
}

type TextTask struct {
	Model  string
	System string
	Prompt string
	Schema json.RawMessage // optional JSON Schema for a structured answer
}

type TextResult struct {
	Text       string          `json:"text"`
	Structured json.RawMessage `json:"structured,omitempty"`
	Usage      Usage           `json:"usage"`
	CostUSD    float64         `json:"costUsd"`
}

// MCPSharer is an adapter that can say which of the user's own MCP
// servers a session would be given (SharedMCP), read from the CLI's
// config, so an embedding host can replace them with its own; it leaves
// out those named in LaunchSpec.HideMCP (decision 0047). Optional: a CLI
// whose config UNCLI can't read (an ACP agent's) has none to replace.
type MCPSharer interface {
	SharedMCP(LaunchSpec) []UserMCPServer
}

// LightModeler is an adapter that can say which of its CLI's models are
// light: quick and cheap enough for quick tasks. LightModels are parts of
// their names, the best first. Optional; without it, or when the account has
// none of them, a quick task runs on the CLI's own default.
type LightModeler interface {
	LightModels() []string
}

// ModelAliaser is an adapter whose CLI takes names that always stand for one
// of its models, for offering before it has said which it has. Optional.
type ModelAliaser interface {
	ModelAliases() []ModelInfo
}

// Light picks a provider's light model among those it has: the first one
// that fits the adapter's best name; "" when none does.
func Light(ad Adapter, models []ModelInfo) string {
	l, ok := ad.(LightModeler)
	if !ok {
		return ""
	}
	for _, name := range l.LightModels() {
		for _, m := range models {
			if m.named(name) {
				return m.Value
			}
		}
	}
	return ""
}

// IsLight reports whether a model is one of its provider's light ones.
func IsLight(ad Adapter, m ModelInfo) bool {
	l, ok := ad.(LightModeler)
	return ok && slices.ContainsFunc(l.LightModels(), m.named)
}

// MCPLister is an adapter (MCPOwnAuth) that can say which MCP servers a
// session's CLI is given, for UNCLI to show and sign in to (decision 0048).
type MCPLister interface {
	MCPServersOf(LaunchSpec) []ListedMCPServer
}

// ListedMCPServer is one of a session's MCP servers: where it is, whether
// its config turns it off, and how many tools the CLI last found on it
// (0 when it hasn't said).
type ListedMCPServer struct {
	UserMCPServer
	Disabled bool
	Tools    int
}

// UserMCPServer is one of the user's own MCP servers, as the CLI's config
// has it: an endpoint (http, sse) or a command (stdio).
type UserMCPServer struct {
	Name      string
	Transport string // stdio | http | sse
	URL       string
	Command   string
	Args      []string
}

// TranscriptReader is an adapter that can list the conversations its CLI
// has saved and turn one into UNCLI's terms, so a conversation from the
// terminal (or a deleted UNCLI session) can be opened and continued.
// Optional; adapters that have it set the Import capability. The format is
// the CLI's own and undocumented, so a reader skips what it doesn't know.
type TranscriptReader interface {
	ListTranscripts(loc TranscriptLocation) ([]TranscriptInfo, error)
	ReadTranscript(loc TranscriptLocation, id string) (Transcript, error)
}

// TranscriptLocation says where to look: the runtime knows (the user's
// home locally, a volume in a container), so the reader never assumes.
type TranscriptLocation struct {
	Home      string // the home folder the CLI keeps its state under
	ConfigDir string // the CLI's own state folder, when set apart from Home (Claude: CLAUDE_CONFIG_DIR)
}

// TranscriptInfo describes a saved conversation without reading it all.
type TranscriptInfo struct {
	ID            string `json:"id"`      // the provider's session id: what --resume takes
	Workdir       string `json:"workdir"` // the folder it ran in
	Started       int64  `json:"started"` // ms
	Updated       int64  `json:"updated"` // ms
	FirstQuestion string `json:"firstQuestion"`
	Turns         int    `json:"turns"`
	CLIVersion    string `json:"cliVersion,omitempty"`
}

// Transcript is a saved conversation as UNCLI pages it.
type Transcript struct {
	Info  TranscriptInfo   `json:"info"`
	Turns []TranscriptTurn `json:"turns"`
}

// TranscriptTurn is one question and what came of it.
type TranscriptTurn struct {
	Question   string           `json:"question"`
	Answer     string           `json:"answer"`
	Model      string           `json:"model,omitempty"` // as the provider names it (a full model id)
	Usage      Usage            `json:"usage"`
	StartedAt  int64            `json:"startedAt"`
	FinishedAt int64            `json:"finishedAt"`
	Tools      []TranscriptTool `json:"tools"`
	Files      []FileTouched    `json:"files"`
	Command    bool             `json:"command,omitempty"` // a slash command (/compact), not a question
	// Origin "cli": the CLI started the turn by itself (a background task
	// finished), so it has no question.
	Origin string `json:"origin,omitempty"`
	Error  bool   `json:"error,omitempty"` // the turn ended in an error
}

// TranscriptTool is a tool use in a turn.
type TranscriptTool struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Done    bool   `json:"done"`
	OK      bool   `json:"ok"`
	Output  string `json:"output,omitempty"`
}
