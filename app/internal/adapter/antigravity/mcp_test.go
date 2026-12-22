package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// gotState is the state folder a command runs with.
func gotState(t *testing.T, cmd core.Command) string {
	t.Helper()
	for _, a := range cmd.Args {
		if v, ok := strings.CutPrefix(a, "--gemini_dir="); ok {
			return v
		}
	}
	t.Fatalf("no --gemini_dir in %q", cmd.Args)
	return ""
}

func readServers(t *testing.T, state string) map[string]map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(state, "config", mcpConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.MCPServers
}

// A session's MCP servers (a host's, a profile's) reach the CLI through a
// state folder of the session's own: its servers in the CLI's own form,
// beside the user's, its hooks, and the shared conversations.
func TestSessionMCPServers(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir, "uncli hook")
	// The user's own server, as "agy mcp add" writes it.
	if err := os.MkdirAll(filepath.Join(dir, "config", "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	user := `{"mcpServers":{"mine":{"command":"node","args":["mine.mjs"],"disabled":false}}}`
	if err := os.WriteFile(filepath.Join(dir, "config", mcpConfigFile), []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "projects", "default-cli-project.json"), []byte(`{"id":"p"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "notes.json"), []byte(`{"mcpServers":{"notes":{"type":"stdio","command":"node","args":["notes.mjs"],"env":{"K":"V"}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	host := `{"mcpServers":{"board":{"type":"http","url":"https://host.example/mcp","headers":{"Authorization":"Bearer one"}}}}`
	cmd, err := a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s1", Approvals: true, Workdir: work, MCPConfig: []string{"notes.json", host}})
	if err != nil {
		t.Fatal(err)
	}
	state := gotState(t, cmd)
	if state != filepath.Join(dir, "sessions", "s1") {
		t.Fatalf("state = %s", state)
	}
	got := readServers(t, state)
	if got["board"]["serverUrl"] != "https://host.example/mcp" || got["board"]["headers"].(map[string]any)["Authorization"] != "Bearer one" {
		t.Errorf("board = %v", got["board"])
	}
	if got["notes"]["command"] != "node" || got["notes"]["args"].([]any)[0] != "notes.mjs" || got["notes"]["env"].(map[string]any)["K"] != "V" {
		t.Errorf("notes = %v", got["notes"])
	}
	if got["mine"]["command"] != "node" {
		t.Errorf("the user's own server is missing: %v", got)
	}
	// The hooks are the session folder's, so every call still asks UNCLI.
	if _, err := os.Stat(filepath.Join(state, "config", hooksFile)); err != nil {
		t.Errorf("no hooks in the session's folder: %v", err)
	}
	// Conversations and the config's folders are the shared ones, so the
	// session resumes as any other does.
	if err := os.WriteFile(filepath.Join(dir, cliData, "probe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(state, cliData, "probe")); err != nil || string(b) != "x" {
		t.Errorf("the conversations aren't shared: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(state, "config", "projects", "default-cli-project.json")); err != nil || string(b) != `{"id":"p"}` {
		t.Errorf("the projects aren't shared: %q %v", b, err)
	}
	// The shared config is left as it was.
	if b, _ := os.ReadFile(filepath.Join(dir, "config", mcpConfigFile)); string(b) != user {
		t.Errorf("the shared config changed: %s", b)
	}

	// Another session doesn't see the first one's servers, nor its token.
	other := `{"mcpServers":{"board":{"type":"http","url":"https://host.example/mcp","headers":{"Authorization":"Bearer two"}}}}`
	cmd2, err := a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s2", MCPConfig: []string{other}})
	if err != nil {
		t.Fatal(err)
	}
	got2 := readServers(t, gotState(t, cmd2))
	if _, ok := got2["notes"]; ok || got2["board"]["headers"].(map[string]any)["Authorization"] != "Bearer two" {
		t.Errorf("s2 = %v", got2)
	}
	if got = readServers(t, state); got["board"]["headers"].(map[string]any)["Authorization"] != "Bearer one" {
		t.Errorf("s1 changed with s2: %v", got["board"])
	}

	// Launched again with a new token, the session's servers are current.
	renewed := strings.ReplaceAll(host, "Bearer one", "Bearer three")
	if _, err := a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s1", Workdir: work, MCPConfig: []string{"notes.json", renewed}}); err != nil {
		t.Fatal(err)
	}
	if got = readServers(t, state); got["board"]["headers"].(map[string]any)["Authorization"] != "Bearer three" {
		t.Errorf("relaunched = %v", got["board"])
	}

	// Isolated leaves the user's own out, unless it shares them.
	cmd, _ = a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s3", Isolated: true, MCPConfig: []string{host}})
	if got := readServers(t, gotState(t, cmd)); got["mine"] != nil || got["board"] == nil {
		t.Errorf("isolated = %v", got)
	}
	cmd, _ = a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s4", Isolated: true, ShareMCP: true, MCPConfig: []string{host}})
	if got := readServers(t, gotState(t, cmd)); got["mine"] == nil || got["board"] == nil {
		t.Errorf("isolated, sharing = %v", got)
	}
	// Isolated with nothing of its own: the user's servers still go.
	cmd, _ = a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s5", Isolated: true})
	if got := readServers(t, gotState(t, cmd)); len(got) != 0 {
		t.Errorf("isolated, no servers = %v", got)
	}

	// With no servers of its own, a session uses the shared folder.
	cmd, _ = a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s6"})
	if gotState(t, cmd) != dir {
		t.Errorf("state = %s", gotState(t, cmd))
	}
	// A config that can't be read stops the launch, keeping a token out of
	// the message.
	_, err = a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s7", MCPConfig: []string{`{"mcpServers": "Bearer secret"`}})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v", err)
	}
}

// MCP tool calls reach UNCLI's hook as call_mcp_tool, named by server and
// tool as the safe list keys them, with the tool's own arguments; a
// refusal blocks the call (recorded 1.5.23, fixture mcp-tool-hook).
func TestMCPToolsThroughTheHook(t *testing.T) {
	a := &Adapter{}
	var mcp []core.ToolAction
	for _, raw := range readHookCalls(t, "mcp-tool-hook") {
		c, err := a.ReadHook(EventPreTool, raw)
		if err != nil {
			t.Fatal(err)
		}
		if c.Approval.Action.Kind == core.ActMCP {
			mcp = append(mcp, c.Approval.Action)
			// The card names the tool, and shows what it's given, as for
			// any CLI's MCP tool.
			if c.Approval.Tool != c.Approval.Action.Tool || string(c.Approval.Input) != string(c.Approval.Action.Input) {
				t.Errorf("approval = %+v", c.Approval)
			}
		}
	}
	if len(mcp) != 2 || mcp[0].Tool != "mcp__notes__read_note" || mcp[1].Tool != "mcp__notes__delete_note" {
		t.Fatalf("mcp calls = %+v", mcp)
	}
	if string(mcp[0].Input) != `{"name":"groceries"}` {
		t.Errorf("input = %s", mcp[0].Input)
	}
	fin := of[core.ToolFinished](t, parseFixture(t, "mcp-tool-hook"), core.EvToolFinished)
	var outs []string
	for _, f := range fin {
		if f.Denied {
			outs = append(outs, "denied")
		} else if strings.HasPrefix(f.Output, "ok: ") {
			outs = append(outs, f.Output)
		}
	}
	if strings.Join(outs, ",") != "ok: read_note,denied" {
		t.Errorf("finished = %v", outs)
	}
}

// The user's servers a session is given are reported, and those a host's
// server replaces are left out of its config; the rest stay.
func TestReplacedMCPServers(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir, "uncli hook")
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	user := `{"mcpServers":{"bruv-home":{"serverUrl":"https://ripped.example/repos/r1/mcp"},"mine":{"command":"node","args":["mine.mjs"]}}}`
	if err := os.WriteFile(filepath.Join(dir, "config", mcpConfigFile), []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	shared := a.SharedMCP(core.LaunchSpec{})
	if len(shared) != 2 || shared[0].Name != "bruv-home" || shared[0].URL != "https://ripped.example/repos/r1/mcp" || shared[1].Command != "node" {
		t.Errorf("shared = %+v", shared)
	}
	if a.SharedMCP(core.LaunchSpec{Isolated: true}) != nil {
		t.Error("an isolated session shares the user's servers")
	}
	host := `{"mcpServers":{"bruv":{"type":"http","url":"http://127.0.0.1:9870/repos/r1/mcp"}}}`
	cmd, err := a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s1", Approvals: true, MCPConfig: []string{host}, HideMCP: []string{"bruv-home"}})
	if err != nil {
		t.Fatal(err)
	}
	got := readServers(t, gotState(t, cmd))
	if _, ok := got["bruv-home"]; ok || got["mine"] == nil || got["bruv"] == nil {
		t.Errorf("servers = %v", got)
	}
	// Leaving one out alone gives the session a folder of its own.
	cmd, err = a.BuildCommand("agy.exe", core.LaunchSpec{Session: "s2", Approvals: true, HideMCP: []string{"mine"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := readServers(t, gotState(t, cmd)); got["mine"] != nil || got["bruv-home"] == nil {
		t.Errorf("servers = %v", got)
	}
}

// A server UNCLI signed in to gets its token as a header, in a state
// folder of the session's own, so the user's config never holds it; one
// with an Authorization header of its own keeps it. The list names every
// server with whether it's off and how many tools the CLI found on it
// (decision 0048).
func TestSignedInMCPServers(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir, "uncli hook")
	const board = "http://bruv:9870/repos/v/mcp"
	user := `{"mcpServers":{
		"bruv":{"serverUrl":"` + board + `"},
		"keyed":{"serverUrl":"http://other/mcp","headers":{"authorization":"Bearer theirs"}},
		"off":{"command":"node","args":["x.mjs"],"disabled":true}}}`
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", mcpConfigFile), []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(dir, cliData, "mcp", "bruv")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"list_cards.json", "get_card.json", "instructions.md"} {
		if err := os.WriteFile(filepath.Join(tools, f), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	spec := core.LaunchSpec{Session: "s1", Workdir: t.TempDir()}

	// Without a token, the shared folder.
	cmd, err := a.BuildCommand("agy.exe", spec)
	if err != nil {
		t.Fatal(err)
	}
	if gotState(t, cmd) != dir {
		t.Fatalf("no token should run in the shared folder, got %s", gotState(t, cmd))
	}

	spec.MCPTokens = map[string]string{board: "tok-1", "http://other/mcp": "ours"}
	cmd, err = a.BuildCommand("agy.exe", spec)
	if err != nil {
		t.Fatal(err)
	}
	state := gotState(t, cmd)
	if state == dir {
		t.Fatal("a token should run in the session's own folder")
	}
	got := readServers(t, state)
	if h, _ := got["bruv"]["headers"].(map[string]any); h["Authorization"] != "Bearer tok-1" {
		t.Errorf("bruv = %v, want UNCLI's token", got["bruv"])
	}
	if h, _ := got["keyed"]["headers"].(map[string]any); h["authorization"] != "Bearer theirs" || h["Authorization"] != nil {
		t.Errorf("keyed = %v, want its own header kept", got["keyed"])
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "config", mcpConfigFile)); strings.Contains(string(b), "tok-1") {
		t.Error("the user's own config shouldn't get the token")
	}

	list := a.MCPServersOf(spec)
	byName := map[string]core.ListedMCPServer{}
	for _, l := range list {
		byName[l.Name] = l
	}
	if b := byName["bruv"]; b.URL != board || b.Transport != "http" || b.Tools != 2 || b.Disabled {
		t.Errorf("bruv listed = %+v", b)
	}
	if o := byName["off"]; !o.Disabled || o.Transport != "stdio" {
		t.Errorf("off listed = %+v", o)
	}
	if len(list) != 3 {
		t.Errorf("listed %d servers, want 3", len(list))
	}
}
