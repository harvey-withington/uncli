package claude

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

func TestEncodeTurnMatchesRecordedInput(t *testing.T) {
	a := New(nil)
	got, err := a.EncodeTurn(core.UserTurn{Text: "Say hello."})
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(fixtures, "system-prompt-snapshot-resume.in.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var g, w map[string]any
	_ = json.Unmarshal(got, &g)
	_ = json.Unmarshal(want, &w)
	if fmt.Sprint(g) != fmt.Sprint(w) {
		t.Errorf("turn = %s\nrecorded = %s", got, want)
	}
	if !bytes.HasSuffix(got, []byte("\n")) {
		t.Error("turn must be one newline-terminated line")
	}
}

// Attachments encode as recorded: documents titled with the file name,
// before the text.
func TestEncodeTurnMatchesRecordedDocuments(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(fixtures, "document-input.in.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Message struct {
			Content []struct {
				Title  string
				Text   string
				Source struct{ Data string }
			}
		}
	}
	if err := json.Unmarshal(want, &rec); err != nil {
		t.Fatal(err)
	}
	c := rec.Message.Content
	pdf, _ := base64.StdEncoding.DecodeString(c[0].Source.Data)
	got, err := New(nil).EncodeTurn(core.UserTurn{Text: c[2].Text, Attachments: []core.Attachment{
		{Name: c[0].Title, MediaType: "application/pdf", Data: pdf},
		{Name: c[1].Title, MediaType: "text/plain", Data: []byte(c[1].Source.Data)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var g, w map[string]any
	_ = json.Unmarshal(got, &g)
	_ = json.Unmarshal(want, &w)
	if fmt.Sprint(g) != fmt.Sprint(w) {
		t.Errorf("turn = %s\nrecorded = %s", got, want)
	}
	// Attachments alone: no empty text block; unknown types refused.
	only, _ := New(nil).EncodeTurn(core.UserTurn{Attachments: []core.Attachment{{Name: "a.png", MediaType: "image/png", Data: []byte{1}}}})
	if bytes.Contains(only, []byte(`"type":"text"`)) {
		t.Errorf("empty text block sent: %s", only)
	}
	if _, err := New(nil).EncodeTurn(core.UserTurn{Text: "x", Attachments: []core.Attachment{{Name: "a.exe", MediaType: "application/octet-stream"}}}); err == nil {
		t.Error("an unsupported attachment must be refused")
	}
}

func TestEncodeTurnPutsDirectivesFirst(t *testing.T) {
	b, _ := New(nil).EncodeTurn(core.UserTurn{Text: "Q", Directives: "<session_directives>\nBe brief.\n</session_directives>"})
	var m struct {
		Message struct{ Content string } `json:"message"`
	}
	_ = json.Unmarshal(b, &m)
	if m.Message.Content != "<session_directives>\nBe brief.\n</session_directives>\n\nQ" {
		t.Errorf("content = %q", m.Message.Content)
	}
}

func TestEncodeControl(t *testing.T) {
	a := New(nil)
	cases := map[core.ControlKind]string{
		core.CtlInterrupt:  `"subtype":"interrupt"`,
		core.CtlSetModel:   `"model":"sonnet","subtype":"set_model"`,
		core.CtlInitialize: `"subtype":"initialize"`,
	}
	for kind, want := range cases {
		b, ok := a.EncodeControl(core.Control{Kind: kind, Model: "sonnet"})
		if !ok || !strings.Contains(string(b), want) || !strings.Contains(string(b), `"type":"control_request"`) {
			t.Errorf("%s -> %s", kind, b)
		}
	}
	b, ok := a.EncodeControl(core.Control{Kind: core.CtlApprove, RequestID: "r1", Allow: true, UpdatedInput: json.RawMessage(`{"a":1}`)})
	if !ok || !strings.Contains(string(b), `"behavior":"allow"`) || !strings.Contains(string(b), `"request_id":"r1"`) {
		t.Errorf("approve -> %s", b)
	}
	b, ok = a.EncodeControl(core.Control{Kind: core.CtlSetPermissionMode, Mode: "default"})
	if !ok || !strings.Contains(string(b), `"mode":"default","subtype":"set_permission_mode"`) {
		t.Errorf("set_permission_mode -> %s", b)
	}
	for _, mode := range []string{"bypassPermissions", ""} {
		if _, ok := a.EncodeControl(core.Control{Kind: core.CtlSetPermissionMode, Mode: mode}); ok {
			t.Errorf("set_permission_mode %q should be refused", mode)
		}
	}
	if b, ok := a.EncodeControl(core.Control{Kind: core.CtlToolHints}); !ok || !strings.Contains(string(b), `"subtype":"mcp_status"`) {
		t.Errorf("tool hints -> %s", b)
	}
	if _, ok := a.EncodeControl(core.Control{Kind: "nope"}); ok {
		t.Error("unknown control should be unsupported")
	}
}

func TestBuildCommand(t *testing.T) {
	a := New(nil)
	cmd, err := a.BuildCommand("claude.exe", core.LaunchSpec{
		ResumeID: "abc", SessionID: "ignored-when-resuming", Model: "haiku", Effort: "high",
		SystemPrompt: "sys", Tools: []string{"WebSearch", "Write"},
		AllowedTools:   []string{"Write(./artifacts/**)", "Bash(git status:*)"},
		PermissionMode: "acceptEdits", Isolated: true, MCPConfig: []string{"mcp.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Join(cmd.Args, "|")
	for _, want := range []string{
		"-p|--input-format|stream-json|--output-format|stream-json|--verbose|--include-partial-messages",
		"--resume|abc", "--model|haiku", "--effort|high", "--system-prompt|sys", "--tools|WebSearch,Write",
		"--allowedTools|Write(./artifacts/**)|Bash(git status:*)|--permission-mode|acceptEdits",
		"--permission-prompts|none", "--mcp-config|mcp.json|--strict-mcp-config|--setting-sources||--disable-slash-commands",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q:\n%s", want, args)
		}
	}
	if strings.Contains(args, "--session-id") {
		t.Error("resume must not also pass --session-id")
	}
	if cmd.Env["DISABLE_AUTOUPDATER"] != "1" || !slices.Contains(cmd.EnvDrop, "CLAUDE_CODE_") || !slices.Contains(cmd.EnvDrop, "NODE_OPTIONS") {
		t.Errorf("env = %v drop = %v", cmd.Env, cmd.EnvDrop)
	}
	// No cache lifetime chosen: the CLI's own default (an hour on a plan).
	if _, set := cmd.Env["CLAUDE_CODE_PROMPT_CACHE_TTL"]; set {
		t.Errorf("cache ttl set without a choice: %v", cmd.Env)
	}
	for _, ttl := range []string{"5m", "1h"} {
		c, err := a.BuildCommand("x", core.LaunchSpec{PromptCache: ttl})
		if err != nil || c.Env["CLAUDE_CODE_PROMPT_CACHE_TTL"] != ttl {
			t.Errorf("PromptCache %s: env = %v, %v", ttl, c.Env, err)
		}
	}
	if _, err := a.BuildCommand("x", core.LaunchSpec{PermissionMode: "bypassPermissions"}); err == nil {
		t.Error("bypass mode must be refused")
	}
	cmd, _ = a.BuildCommand("x", core.LaunchSpec{SessionID: "new-id", Approvals: true})
	args = strings.Join(cmd.Args, "|")
	if !strings.Contains(args, "--session-id|new-id") || !strings.Contains(args, "--permission-prompt-tool|stdio") {
		t.Errorf("new session args = %s", args)
	}
}

// An isolated session can still have the user's own MCP servers (given
// with --mcp-config) and their connectors (no --strict-mcp-config); the
// user's settings stay out either way.
func TestBuildCommandSharesMCP(t *testing.T) {
	a := New(nil)
	a.userConfig = func() []byte {
		return []byte(`{"mcpServers":{"board":{"type":"http","url":"https://board.example/mcp","headers":{"Authorization":"Bearer x"}}},
			"projects":{"S:/elsewhere":{"mcpServers":{"local":{"command":"node"}}}}}`)
	}
	for name, tc := range map[string]struct {
		spec           core.LaunchSpec
		config, strict bool
	}{
		"servers only":           {core.LaunchSpec{Isolated: true, ShareMCP: true}, true, true},
		"connectors only":        {core.LaunchSpec{Isolated: true, ShareConnectors: true}, false, false},
		"both":                   {core.LaunchSpec{Isolated: true, ShareMCP: true, ShareConnectors: true}, true, false},
		"neither":                {core.LaunchSpec{Isolated: true}, false, true},
		"not isolated: settings": {core.LaunchSpec{ShareMCP: true, ShareConnectors: true}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			cmd, err := a.BuildCommand("x", tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.Index(cmd.Args, "--mcp-config")
			if (i >= 0) != tc.config {
				t.Fatalf("--mcp-config given = %v:\n%q", i >= 0, cmd.Args)
			}
			if i >= 0 {
				var got struct {
					MCPServers map[string]map[string]any `json:"mcpServers"`
				}
				if err := json.Unmarshal([]byte(cmd.Args[i+1]), &got); err != nil {
					t.Fatal(err)
				}
				if len(got.MCPServers) != 1 || got.MCPServers["board"]["url"] != "https://board.example/mcp" {
					t.Errorf("servers = %v (user scope only)", got.MCPServers)
				}
			}
			if slices.Contains(cmd.Args, "--strict-mcp-config") != tc.strict {
				t.Errorf("--strict-mcp-config = %v, want %v", !tc.strict, tc.strict)
			}
			if tc.spec.Isolated && !strings.Contains(strings.Join(cmd.Args, "|"), "--setting-sources||") {
				t.Errorf("isolated without --setting-sources \"\": %q", cmd.Args)
			}
		})
	}
	a.userConfig = func() []byte { return nil }
	cmd, _ := a.BuildCommand("x", core.LaunchSpec{Isolated: true, ShareMCP: true})
	if slices.Contains(cmd.Args, "--mcp-config") {
		t.Errorf("no servers set up, yet --mcp-config: %q", cmd.Args)
	}
}

func TestParseAuthStatus(t *testing.T) {
	info, err := New(nil).ParseAuthStatus([]byte(`{"loggedIn":true,"authMethod":"claude.ai","email":"a@b.c","subscriptionType":"max"}`))
	if err != nil || !info.LoggedIn || info.Subscription != "max" {
		t.Errorf("%+v %v", info, err)
	}
}

func fakeReleases(t *testing.T, payload []byte, checksum string) *httptest.Server {
	t.Helper()
	sum := sha256.Sum256(payload)
	if checksum == "" {
		checksum = hex.EncodeToString(sum[:])
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/stable", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "9.9.9\n") })
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "9.9.10") })
	mux.HandleFunc("/9.9.9/manifest.json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"version":"9.9.9","platforms":{"test-x64":{"binary":"claude","checksum":%q,"size":%d}}}`, checksum, len(payload))
	})
	mux.HandleFunc("/9.9.9/test-x64/claude", func(w http.ResponseWriter, _ *http.Request) { w.Write(payload) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestInstallerDownloadsAndVerifies(t *testing.T) {
	payload := bytes.Repeat([]byte("binary"), 50000)
	srv := fakeReleases(t, payload, "")
	inst := NewInstaller(t.TempDir())
	inst.BaseURL, inst.Platform = srv.URL, "test-x64"

	ch, err := inst.Channels(context.Background())
	if err != nil || ch["stable"] != "9.9.9" || ch["latest"] != "9.9.10" {
		t.Fatalf("channels = %v, %v", ch, err)
	}
	var last int64
	path, err := inst.Ensure(context.Background(), "9.9.9", func(done, total int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, payload) {
		t.Error("installed binary differs from download")
	}
	if last != int64(len(payload)) {
		t.Errorf("progress ended at %d of %d", last, len(payload))
	}
	if v, _ := inst.Installed(); !slices.Equal(v, []string{"9.9.9"}) {
		t.Errorf("installed = %v", v)
	}
	if p, ok := inst.Path("9.9.9"); !ok || p != path {
		t.Error("Path should find the installed binary")
	}
}

func TestInstallerRejectsBadChecksum(t *testing.T) {
	srv := fakeReleases(t, []byte("tampered"), strings.Repeat("0", 64))
	inst := NewInstaller(t.TempDir())
	inst.BaseURL, inst.Platform = srv.URL, "test-x64"
	if _, err := inst.Ensure(context.Background(), "9.9.9", nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v", err)
	}
	if _, ok := inst.Path("9.9.9"); ok {
		t.Error("a binary that failed verification must not be installed")
	}
	if _, err := inst.Ensure(context.Background(), "../evil", nil); err == nil {
		t.Error("path-like versions must be rejected")
	}
}

func TestDetectPlatform(t *testing.T) {
	for in, want := range map[[2]string]string{{"windows", "amd64"}: "win32-x64", {"darwin", "arm64"}: "darwin-arm64", {"linux", "amd64"}: "linux-x64", {"plan9", "386"}: ""} {
		if got := DetectPlatform(in[0], in[1]); got != want {
			t.Errorf("%v -> %q", in, got)
		}
	}
}

func TestLoginURL(t *testing.T) {
	// What "claude auth login" printed without a terminal (2.1.285).
	out := "Opening browser to sign in…\nIf the browser didn't open, visit: https://claude.com/cai/oauth/authorize?code=true&client_id=abc&response_type=code&state=xyz\nPaste code here if prompted > "
	u, ok := New(nil).LoginURL([]byte(out))
	if !ok || u != "https://claude.com/cai/oauth/authorize?code=true&client_id=abc&response_type=code&state=xyz" {
		t.Errorf("url = %q, %v", u, ok)
	}
	if _, ok := New(nil).LoginURL([]byte("Opening browser to sign in…\n")); ok {
		t.Error("no link yet")
	}
}

func TestTextTask(t *testing.T) {
	a := New(nil)
	cmd := a.TextTaskCommand("claude", core.TextTask{Model: "haiku", System: "sys", Schema: json.RawMessage(`{"type":"object"}`)})
	args := strings.Join(cmd.Args, "|")
	for _, want := range []string{"-p|--output-format|json|--no-session-persistence", "--tools||", "--setting-sources||", "--model|haiku", "--system-prompt|sys", `--json-schema|{"type":"object"}`} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q: %s", want, args)
		}
	}
	out, err := os.ReadFile(filepath.Join(fixtures, "text-task-json-schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.ParseTextTask(out)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Sections []struct {
			Block int
			Title string
		}
	}
	if json.Unmarshal(r.Structured, &s) != nil || len(s.Sections) != 5 || s.Sections[1].Title != "Saturday in Alfama" {
		t.Errorf("structured = %s", r.Structured)
	}
	if r.Usage.OutputTokens == 0 || r.CostUSD <= 0 {
		t.Errorf("usage = %+v, cost %v", r.Usage, r.CostUSD)
	}
	if _, err := a.ParseTextTask([]byte(`{"is_error":true,"result":"Not logged in"}`)); err == nil || err.Error() != "Not logged in" {
		t.Errorf("error = %v", err)
	}
}

// Every session waits for its MCP servers before its first turn, so their
// tools are there in the first message; the profile's own env still wins.
func TestBuildCommandWaitsForMCP(t *testing.T) {
	cmd, _ := New(nil).BuildCommand("x", core.LaunchSpec{})
	if cmd.Env["MCP_CONNECTION_NONBLOCKING"] != "0" || cmd.Env["MCP_CONNECT_TIMEOUT_MS"] != "15000" {
		t.Errorf("env = %v", cmd.Env)
	}
	cmd, _ = New(nil).BuildCommand("x", core.LaunchSpec{Env: map[string]string{"MCP_CONNECT_TIMEOUT_MS": "5000"}})
	if cmd.Env["MCP_CONNECT_TIMEOUT_MS"] != "5000" {
		t.Errorf("env = %v", cmd.Env)
	}
}

// The user's servers a session is given are reported (user scope when
// isolated and shared; with the project's and .mcp.json when not), and
// those a host's server replaces are left out: dropped from the shared
// config UNCLI builds, and refused as a whole ("mcp__<server>", which the
// CLI drops from the model's tools, 2.1.352) in case the CLI loads them.
func TestBuildCommandReplacedMCP(t *testing.T) {
	work := t.TempDir()
	a := New(nil)
	a.userConfig = func() []byte {
		return []byte(`{"mcpServers":{"bruv-home":{"type":"http","url":"https://board.example/mcp"},"github":{"type":"http","url":"https://api.github.com/mcp"}},
			"projects":{"` + filepath.ToSlash(work) + `":{"mcpServers":{"proj copy":{"command":"node","args":["x.mjs"]}}}}}`)
	}
	if err := os.WriteFile(filepath.Join(work, ".mcp.json"), []byte(`{"mcpServers":{"repo":{"url":"https://repo.example/mcp"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	names := func(us []core.UserMCPServer) (out []string) {
		for _, u := range us {
			out = append(out, u.Name)
		}
		return out
	}
	if got := names(a.SharedMCP(core.LaunchSpec{Workdir: work, Isolated: true, ShareMCP: true})); !slices.Equal(got, []string{"bruv-home", "github"}) {
		t.Errorf("shared, isolated = %v", got)
	}
	if got := names(a.SharedMCP(core.LaunchSpec{Workdir: work})); !slices.Equal(got, []string{"bruv-home", "github", "proj copy", "repo"}) {
		t.Errorf("shared, settings = %v", got)
	}
	if got := a.SharedMCP(core.LaunchSpec{Workdir: work, Isolated: true}); got != nil {
		t.Errorf("isolated, not shared = %v", got)
	}

	cmd, err := a.BuildCommand("x", core.LaunchSpec{Workdir: work, Isolated: true, ShareMCP: true, HideMCP: []string{"bruv-home"}, DisallowedTools: []string{"WebFetch"}})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(cmd.Args, "--disallowedTools")
	if i < 0 || cmd.Args[i+1] != "WebFetch" || cmd.Args[i+2] != "mcp__bruv-home" {
		t.Errorf("args = %v", cmd.Args)
	}
	for j, s := range cmd.Args {
		if s == "--mcp-config" && (strings.Contains(cmd.Args[j+1], "bruv-home") || !strings.Contains(cmd.Args[j+1], "github")) {
			t.Errorf("shared config = %s", cmd.Args[j+1])
		}
	}
	// Nothing replaced: nothing refused.
	cmd, _ = a.BuildCommand("x", core.LaunchSpec{Workdir: work})
	if slices.Contains(cmd.Args, "--disallowedTools") {
		t.Errorf("args = %v", cmd.Args)
	}
	// A server's name as its tools have it.
	cmd, _ = a.BuildCommand("x", core.LaunchSpec{Workdir: work, HideMCP: []string{"proj copy"}})
	if !slices.Contains(cmd.Args, "mcp__proj_copy") {
		t.Errorf("args = %v", cmd.Args)
	}
}
