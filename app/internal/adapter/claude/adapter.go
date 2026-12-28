// Package claude is the Claude Code CLI adapter: installer, command
// builder, stdin encoders and the stream-json parser. Behaviour is pinned by
// the recorded streams in testdata/streams/claude/<version>/.
package claude

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/harvey-withington/uncli/app/internal/attach"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// PinnedVersion is the Claude Code release this build of UNCLI is tested with.
const PinnedVersion = "2.1.358"

type Adapter struct {
	installer *Installer
	// userConfig stands in for ~/.claude.json in tests; nil reads the file.
	userConfig func() []byte
	// skillsDir is the folder of the plugin that gives isolated sessions
	// the user's skills (skills.go); empty: they can't have them.
	skillsDir string
	skillsMu  sync.Mutex
	// configDir is the CLI's config folder when UNCLI keeps one of its own
	// (a host's UNCLI, decision 0027): given to the CLIs it starts and used
	// to read their config, never set in UNCLI's own environment, so other
	// programs its host starts keep the user's. Empty: the user's.
	configDir string
}

// WithConfigDir keeps the CLI's config (sign-in, transcripts, memory,
// skills, MCP servers) in dir instead of the user's.
func (a *Adapter) WithConfigDir(dir string) *Adapter {
	a.configDir = dir
	return a
}

// ConfigDir is the CLI's config folder: UNCLI's own (WithConfigDir), else
// CLAUDE_CONFIG_DIR, else ~/.claude.
func (a *Adapter) ConfigDir() (string, error) {
	if a.configDir != "" {
		return a.configDir, nil
	}
	return configDir()
}

// ConfigDirSet is the CLI's config folder when it's set apart from the
// home folder (UNCLI's own, or CLAUDE_CONFIG_DIR); empty otherwise.
func (a *Adapter) ConfigDirSet() string {
	if a.configDir != "" {
		return a.configDir
	}
	return os.Getenv("CLAUDE_CONFIG_DIR")
}

func New(installer *Installer) *Adapter { return &Adapter{installer: installer} }

// WithSkills keeps the plugin of the user's skills in dir, a folder of
// UNCLI's own.
func (a *Adapter) WithSkills(dir string) *Adapter {
	a.skillsDir = dir
	return a
}

func (a *Adapter) ID() string { return "claude" }

func (a *Adapter) LightModels() []string { return []string{"haiku"} }

func (a *Adapter) ModelAliases() []core.ModelInfo {
	return []core.ModelInfo{
		{Value: "opus", DisplayName: "Opus"},
		{Value: "sonnet", DisplayName: "Sonnet"},
		{Value: "haiku", DisplayName: "Haiku"},
	}
}

func (a *Adapter) Installer() core.Installer { return a.installer }

// StatePaths are the folders the CLI keeps its own files in (plans,
// per-project memory and transcripts, todo lists): writing there is its
// bookkeeping. Its settings and credentials are not among them.
func (a *Adapter) StatePaths() []string {
	dir, err := a.ConfigDir()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(dir, "plans"), filepath.Join(dir, "projects"), filepath.Join(dir, "todos")}
}

func (a *Adapter) Capabilities() core.Capabilities {
	return core.Capabilities{
		PartialStreaming: true, Resume: true, LiveModelSwitch: true, Interrupt: true,
		Approvals: true, LivePermissionMode: true, ToolHints: true, MCPSignIn: true, Elicitation: true, MCPApps: true,
		Attachments: slices.Concat(attach.ImageTypes(), attach.DocumentTypes()), UsageReporting: true, ThinkingEvents: true, SlashPassthrough: true,
		Import: true, SharedTools: true, SharedSkills: true, HostTools: true, CostLimit: true,
	}
}

// childEnv is applied to every CLI process. UNCLI may itself be launched
// from a Claude session, whose variables (session ids, effort, entrypoint)
// would leak into the child, and the pinned binary must never update itself.
// The CLI runs on a JavaScript runtime, so debugger settings meant for Node
// break it too: VS Code's auto-attach puts NODE_OPTIONS=--require
// bootloader.js into every terminal, and with it the CLI exits 1 and prints
// nothing. CLAUDE_CONFIG_DIR and API keys are the user's choice and pass through.
func (a *Adapter) childEnv(extra map[string]string) (map[string]string, []string) {
	env, drop := childEnv(extra)
	if a.configDir != "" {
		env["CLAUDE_CONFIG_DIR"] = a.configDir
	}
	return env, drop
}

func childEnv(extra map[string]string) (map[string]string, []string) {
	env := map[string]string{"DISABLE_AUTOUPDATER": "1"}
	for k, v := range extra {
		env[k] = v
	}
	return env, []string{"CLAUDE_CODE_", "CLAUDECODE", "CLAUDE_EFFORT", "CLAUDE_PID", "CLAUDE_AGENT_SDK",
		"NODE_OPTIONS", "NODE_INSPECT", "VSCODE_INSPECTOR_OPTIONS", "BUN_INSPECT"}
}

var permissionModes = map[string]bool{"": true, "default": true, "manual": true, "acceptEdits": true, "dontAsk": true, "plan": true}

func (a *Adapter) BuildCommand(bin string, s core.LaunchSpec) (core.Command, error) {
	if !permissionModes[s.PermissionMode] {
		return core.Command{}, errors.New("unsupported permission mode: " + s.PermissionMode)
	}
	plugin := "" // the user's skills, for an isolated session that shares them
	if s.Isolated && s.ShareSkills {
		var err error
		if plugin, err = a.skillsPlugin(); err != nil {
			return core.Command{}, fmt.Errorf("giving the session your skills: %w", err)
		}
	}
	args := []string{"-p",
		"--input-format", "stream-json", "--output-format", "stream-json",
		"--verbose", "--include-partial-messages"}
	switch {
	case s.ResumeID != "":
		args = append(args, "--resume", s.ResumeID)
	case s.SessionID != "":
		args = append(args, "--session-id", s.SessionID)
	}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	if s.Effort != "" {
		args = append(args, "--effort", s.Effort)
	}
	if s.SystemPrompt != "" {
		args = append(args, "--system-prompt", s.SystemPrompt)
	}
	if s.AppendPrompt != "" {
		args = append(args, "--append-system-prompt", s.AppendPrompt)
	}
	limited := limitedTools(s.Limits)
	if len(s.Tools) > 0 {
		tools := slices.DeleteFunc(slices.Clone(s.Tools), func(t string) bool { return slices.Contains(limited, t) })
		// Skills are run with Skill and read their own files with Read.
		// With ToolSearch the CLI sends MCP tools' descriptions only when a
		// turn looks them up: ~4k tokens a Sonnet turn for 70 tools instead
		// of ~39k (Haiku doesn't use it).
		if plugin != "" {
			tools = addTools(tools, "Skill", "Read")
		}
		if s.Isolated && (s.ShareMCP || s.ShareConnectors) {
			tools = addTools(tools, "ToolSearch")
		}
		args = append(args, "--tools", strings.Join(tools, ","))
	}
	// Patterns such as "Bash(git status:*)" contain spaces, so each one is
	// its own argument and the list always ends before another flag.
	if len(s.AllowedTools) > 0 {
		args = append(append(args, "--allowedTools"), s.AllowedTools...)
	}
	// A replaced server the CLI loads from the user's settings anyway (a
	// session that isn't isolated): "mcp__<server>" refuses all its tools,
	// which the CLI then never offers the model (2.1.352; the server still
	// connects).
	disallowed := addTools(slices.Clone(s.DisallowedTools), limited...)
	for _, name := range s.HideMCP {
		disallowed = append(disallowed, "mcp__"+core.MCPServerToolName(name))
	}
	if len(disallowed) > 0 {
		args = append(append(args, "--disallowedTools"), disallowed...)
	}
	if s.MaxCostUSD > 0 {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(s.MaxCostUSD, 'f', -1, 64))
	}
	if s.Ephemeral {
		args = append(args, "--no-session-persistence")
	}
	if s.PermissionMode != "" {
		args = append(args, "--permission-mode", s.PermissionMode)
	}
	if s.Approvals {
		args = append(args, "--permission-prompt-tool", "stdio")
	} else {
		args = append(args, "--permission-prompts", "none")
	}
	for _, c := range s.MCPConfig {
		args = append(args, "--mcp-config", c)
	}
	if s.Isolated {
		// With no setting sources the CLI drops the user's MCP servers but
		// keeps the account's connectors; --strict-mcp-config drops those
		// too, keeping only the servers given here (CLI 2.1.285).
		if s.ShareMCP {
			// Those a host's server replaces aren't given (decision 0047).
			servers := maps.Clone(UserMCP(a.claudeJSON()))
			for _, name := range s.HideMCP {
				delete(servers, name)
			}
			if len(servers) > 0 {
				b, err := json.Marshal(map[string]any{"mcpServers": servers})
				if err != nil {
					return core.Command{}, err
				}
				args = append(args, "--mcp-config", string(b))
			}
		}
		if !s.ShareConnectors {
			args = append(args, "--strict-mcp-config")
		}
		args = append(args, "--setting-sources", "")
		if plugin == "" {
			args = append(args, "--disable-slash-commands") // which also turns skills off
		} else {
			// The CLI's own skills are for coding; the user's are wanted.
			args = append(args, "--plugin-dir", plugin)
			extra := map[string]string{"CLAUDE_CODE_DISABLE_BUNDLED_SKILLS": "1"}
			for k, v := range s.Env {
				extra[k] = v
			}
			s.Env = extra
		}
	}
	wait := mcpWaitEnv()
	for k, v := range s.Env {
		wait[k] = v
	}
	env, drop := a.childEnv(wait)
	// The main conversation's cache lifetime (CLI 2.1.242+). Unset, the CLI
	// picks: an hour on a subscription within its plan, five minutes on an
	// API key or once drawing on usage credits. Subagents keep their own.
	if s.PromptCache == "5m" || s.PromptCache == "1h" {
		env["CLAUDE_CODE_PROMPT_CACHE_TTL"] = s.PromptCache
	}
	// MCP Apps: with this the CLI tells its MCP servers that the host shows
	// their views (the io.modelcontextprotocol/ui extension, mime type
	// text/html;profile=mcp-app), and passes on what the views need
	// (fixtures mcp-apps-*, CLI 2.1.351). Without it servers aren't told.
	if s.MCPApps {
		env["CLAUDE_CODE_MCP_APPS_HOST"] = "1"
	}
	return core.Command{Path: bin, Args: args, Env: env, EnvDrop: drop}, nil
}

func addTools(tools []string, add ...string) []string {
	for _, t := range add {
		if !slices.Contains(tools, t) {
			tools = append(tools, t)
		}
	}
	return tools
}

func (a *Adapter) AuthStatusCommand(bin string) core.Command {
	env, drop := a.childEnv(nil)
	return core.Command{Path: bin, Args: []string{"auth", "status"}, Env: env, EnvDrop: drop}
}

func (a *Adapter) LoginCommand(bin string) core.Command {
	env, drop := a.childEnv(nil)
	return core.Command{Path: bin, Args: []string{"auth", "login", "--claudeai"}, Env: env, EnvDrop: drop}
}

var loginURLRe = regexp.MustCompile(`https://\S+/oauth/authorize\?\S+`)

// LoginURL finds the sign-in link in what "claude auth login" printed.
// Without a terminal the CLI can't reliably open the browser itself, so
// UNCLI opens this link and passes back the code the page shows.
func (a *Adapter) LoginURL(output []byte) (string, bool) {
	u := loginURLRe.Find(output)
	return string(u), u != nil
}

func (a *Adapter) ParseAuthStatus(out []byte) (core.AuthInfo, error) {
	var s struct {
		LoggedIn         bool   `json:"loggedIn"`
		AuthMethod       string `json:"authMethod"`
		Email            string `json:"email"`
		SubscriptionType string `json:"subscriptionType"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		return core.AuthInfo{}, err
	}
	return core.AuthInfo{LoggedIn: s.LoggedIn, Method: s.AuthMethod, Email: s.Email, Subscription: s.SubscriptionType}, nil
}

// EncodeTurn writes one user message. Directives go first, so the model
// reads them before the question; the UI shows only the question.
func (a *Adapter) EncodeTurn(t core.UserTurn) ([]byte, error) {
	text := t.Text
	if t.Directives != "" {
		text = strings.TrimSpace(t.Directives + "\n\n" + t.Text)
	}
	var content any = text
	if len(t.Attachments) > 0 {
		// Attachments first, then the text (a text block can't be empty).
		parts := []map[string]any{}
		for _, at := range t.Attachments {
			block, err := attachmentBlock(at)
			if err != nil {
				return nil, err
			}
			parts = append(parts, block)
		}
		if text != "" {
			parts = append(parts, map[string]any{"type": "text", "text": text})
		}
		content = parts
	}
	return marshalLine(map[string]any{
		"type":               "user",
		"message":            map[string]any{"role": "user", "content": content},
		"parent_tool_use_id": nil,
		"session_id":         "",
	})
}

// attachmentBlock is a file as a content block: images as image blocks,
// PDFs and text as documents titled with the file name (recorded in
// image-input and document-input).
func attachmentBlock(at core.Attachment) (map[string]any, error) {
	b64 := func() string { return base64.StdEncoding.EncodeToString(at.Data) }
	switch {
	case strings.HasPrefix(at.MediaType, "image/"):
		return map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": at.MediaType, "data": b64()}}, nil
	case at.MediaType == "application/pdf":
		return map[string]any{"type": "document", "title": at.Name, "source": map[string]any{"type": "base64", "media_type": at.MediaType, "data": b64()}}, nil
	case at.MediaType == "text/plain":
		return map[string]any{"type": "document", "title": at.Name, "source": map[string]any{"type": "text", "media_type": at.MediaType, "data": string(at.Data)}}, nil
	}
	return nil, fmt.Errorf("can't send %s: %s attachments aren't supported", at.Name, at.MediaType)
}

func (a *Adapter) EncodeControl(c core.Control) ([]byte, bool) {
	var req map[string]any
	switch c.Kind {
	case core.CtlInitialize:
		req = map[string]any{"subtype": "initialize", "hooks": nil}
	case core.CtlInterrupt:
		req = map[string]any{"subtype": "interrupt"}
	case core.CtlSetModel:
		req = map[string]any{"subtype": "set_model", "model": c.Model}
	case core.CtlSetPermissionMode:
		if !permissionModes[c.Mode] || c.Mode == "" {
			return nil, false
		}
		req = map[string]any{"subtype": "set_permission_mode", "mode": c.Mode}
	case core.CtlToolHints:
		req = map[string]any{"subtype": "mcp_status"}
	case core.CtlMCPSignIn, core.CtlMCPCallback, core.CtlMCPReconnect, core.CtlMCPSignOut, core.CtlMCPToggle:
		if c.Server == "" {
			return nil, false
		}
		step := mcpSteps[c.Kind]
		req = map[string]any{"subtype": step.subtype, "serverName": c.Server}
		switch {
		case c.Kind == core.CtlMCPSignIn && c.URL != "":
			req["redirectUri"] = c.URL
		case c.Kind == core.CtlMCPCallback:
			if c.URL == "" {
				return nil, false
			}
			req["callbackUrl"] = c.URL
		case c.Kind == core.CtlMCPToggle:
			req["enabled"] = c.Enabled
		}
		// The answer carries the request id back: it says which server and
		// step it answers (mcpRequestID).
		b, err := marshalLine(map[string]any{"type": "control_request", "request_id": mcpRequestID(step.name, c.Server), "request": req})
		return b, err == nil
	case core.CtlApprove:
		resp := map[string]any{"behavior": "deny", "message": c.Message}
		if c.Allow {
			input := c.UpdatedInput
			if input == nil {
				input = json.RawMessage("{}")
			}
			resp = map[string]any{"behavior": "allow", "updatedInput": input}
		}
		b, err := marshalLine(map[string]any{"type": "control_response", "response": map[string]any{
			"subtype": "success", "request_id": c.RequestID, "response": resp,
		}})
		return b, err == nil
	case core.CtlElicitation:
		// Fixtures mcp-elicit-form, mcp-elicit-decline and mcp-elicit-url.
		if c.RequestID == "" {
			return nil, false
		}
		resp := map[string]any{"action": c.Answer}
		switch c.Answer {
		case core.ElicitAccept:
			if c.Content != nil {
				resp["content"] = c.Content
			}
		case core.ElicitDecline, core.ElicitCancel:
		default:
			return nil, false
		}
		b, err := marshalLine(map[string]any{"type": "control_response", "response": map[string]any{
			"subtype": "success", "request_id": c.RequestID, "response": resp,
		}})
		return b, err == nil
	case core.CtlReadView:
		// Only ui:// resources (fixture mcp-apps-host).
		if c.RequestID == "" || c.Server == "" || !strings.HasPrefix(c.URI, "ui://") {
			return nil, false
		}
		b, err := marshalLine(map[string]any{"type": "control_request", "request_id": viewRequestPrefix + c.RequestID,
			"request": map[string]any{"subtype": "mcp_read_resource", "serverName": c.Server, "uri": c.URI}})
		return b, err == nil
	case core.CtlCallViewTool:
		// The CLI decides the call as it would the model's (permission rules,
		// hooks, an ask as can_use_tool) when check_permissions is set, and
		// keeps the result out of the model's context (fixture mcp-apps-host).
		if c.RequestID == "" || c.Server == "" || !strings.HasPrefix(c.Tool, "mcp__") {
			return nil, false
		}
		args := c.Arguments
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		b, err := marshalLine(map[string]any{"type": "control_request", "request_id": viewRequestPrefix + c.RequestID,
			"request": map[string]any{"subtype": "mcp_call", "serverName": c.Server, "tool": c.Tool, "arguments": args, "check_permissions": true}})
		return b, err == nil
	default:
		return nil, false
	}
	id := c.RequestID
	if id == "" {
		id = newRequestID()
	}
	b, err := marshalLine(map[string]any{"type": "control_request", "request_id": id, "request": req})
	return b, err == nil
}

// WithAnswers gives AskUserQuestion the user's answers: its input as asked,
// plus "answers" by question text; several picks are one answer, joined
// with ", " (fixture ask-user-question, CLI 2.1.285).
func (a *Adapter) WithAnswers(input json.RawMessage, answers map[string]string) (json.RawMessage, error) {
	doc := map[string]json.RawMessage{}
	if len(input) > 0 {
		if err := json.Unmarshal(input, &doc); err != nil {
			return nil, err
		}
	}
	b, err := json.Marshal(answers)
	if err != nil {
		return nil, err
	}
	doc["answers"] = b
	return json.Marshal(doc)
}

func (a *Adapter) NewParser() core.Parser { return newParser() }

func marshalLine(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// The MCP sign-in requests (CLI 2.1.285, fixtures mcp-auth-*), by control,
// with the step name UNCLI reports them under (core.MCPAuth.Step).
var mcpSteps = map[core.ControlKind]struct{ subtype, name string }{
	core.CtlMCPSignIn:    {"mcp_authenticate", "sign_in"},
	core.CtlMCPCallback:  {"mcp_oauth_callback_url", "callback"},
	core.CtlMCPReconnect: {"mcp_reconnect", "reconnect"},
	core.CtlMCPSignOut:   {"mcp_clear_auth", "sign_out"},
	core.CtlMCPToggle:    {"mcp_toggle", "toggle"}, // {serverName, enabled} (CLI 2.1.285)
}

// mcpRequestID tags a request with its step and server ("mcp.<step>.<random>.<server>"),
// so its answer, errors included, can be told apart from the others.
func mcpRequestID(step, server string) string {
	return "mcp." + step + "." + strings.TrimPrefix(newRequestID(), "uncli_") + "." + server
}

// mcpRequest reads a tag back: the step and server, or ok false.
func mcpRequest(id string) (step, server string, ok bool) {
	parts := strings.SplitN(id, ".", 4)
	if len(parts) != 4 || parts[0] != "mcp" {
		return "", "", false
	}
	return parts[1], parts[3], true
}

// viewRequestPrefix tags the requests made for MCP servers' views, so their
// answers come back as EvControlAnswer with the caller's id.
const viewRequestPrefix = "view."

func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "uncli_" + hex.EncodeToString(b[:])
}

// LostConversation reports whether the CLI, asked to resume a conversation,
// said it no longer has it (CLI 2.1.285: "No conversation found with session
// ID: <id>" on stderr, an error result with no turns, exit 1). Its files
// were removed: deleted, or with a container that was rebuilt.
func (a *Adapter) LostConversation(stderr string) bool {
	return strings.Contains(stderr, "No conversation found with session ID")
}
