package antigravity

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

type hooksJSON map[string]struct {
	PreToolUse []struct {
		Matcher string
		Hooks   []struct{ Type, Command string }
	}
}

func readHooks(t *testing.T, state string) hooksJSON {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(state, "config", hooksFile))
	if err != nil {
		t.Fatal(err)
	}
	var h hooksJSON
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	return h
}

// The CLI never asks before a web search or a sub-agent: a hook of the
// session's own says no to them.
func TestAHookHoldsWhatTheCLIDoesntAskAbout(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir)
	if got := a.ToolLimits(); len(got) != len(core.Limits()) {
		t.Errorf("limits = %q", got)
	}
	cmd, err := a.BuildCommand("agy", core.LaunchSpec{Session: "s1", Limits: []string{core.LimitWeb, core.LimitAgents, core.LimitShell}})
	if err != nil {
		t.Fatal(err)
	}
	state := gotState(t, cmd)
	if state != filepath.Join(dir, "sessions", "s1") {
		t.Fatalf("state = %s", state)
	}
	pre := readHooks(t, state)["uncli-limits"].PreToolUse[0]
	match := regexp.MustCompile("^(?:" + pre.Matcher + ")$")
	for tool, want := range map[string]bool{"search_web": true, "read_url_content": true, "browser_open": true, "invoke_subagent": true, "browser_subagent": true,
		"run_command": false, "write_file": false, "read_file": false, "call_mcp_tool": false} {
		if match.MatchString(tool) != want {
			t.Errorf("%s held: %v", tool, !want)
		}
	}
	// What the shell makes of it is the answer, whole.
	sh, flag := "sh", "-c"
	if runtime.GOOS == "windows" {
		sh, flag = "cmd", "/c"
	}
	c := exec.Command(sh, flag)
	setCommandLine(c, sh, flag, pre.Hooks[0].Command)
	out, err := c.Output()
	var answer struct{ Decision, Reason string }
	if err != nil || json.Unmarshal(out, &answer) != nil || answer.Decision != "deny" || answer.Reason == "" {
		t.Errorf("the hook says %q, %v", out, err)
	}

	// Only the web: agents run. And none, once the limits are gone.
	if _, err := a.BuildCommand("agy", core.LaunchSpec{Session: "s1", Limits: []string{core.LimitWeb}}); err != nil {
		t.Fatal(err)
	}
	if m := readHooks(t, state)["uncli-limits"].PreToolUse[0].Matcher; slices.Contains(strings.Split(m, "|"), "invoke_subagent") || !strings.Contains(m, "search_web") {
		t.Errorf("matcher = %s", m)
	}
	// It has a server of its own, so it keeps its folder.
	host := `{"mcpServers":{"board":{"type":"http","url":"https://host.example/mcp"}}}`
	if _, err := a.BuildCommand("agy", core.LaunchSpec{Session: "s1", MCPConfig: []string{host}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, "config", hooksFile)); err == nil {
		t.Error("the hook outlived the limits")
	}
	// The limits the CLI asks about need neither.
	if cmd, err = a.BuildCommand("agy", core.LaunchSpec{Session: "s2", Limits: []string{core.LimitShell, core.LimitWrite}}); err != nil || gotState(t, cmd) != dir {
		t.Errorf("state = %s, %v", gotState(t, cmd), err)
	}
}

// Forgetting a session takes its folder and its links, never what the
// links lead to: every session's conversations are there.
func TestForgetLeavesTheSharedFolders(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir)
	keep := []string{filepath.Join(dir, cliData, "conversations", "c.pb"), filepath.Join(dir, "config", "projects", "p.json"), filepath.Join(dir, "sessions", "other", "x")}
	for _, f := range keep {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.BuildCommand("agy", core.LaunchSpec{Session: "s1", Limits: []string{core.LimitWeb}}); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "sessions", "s1")
	for _, linked := range []string{filepath.Join(cliData, "conversations", "c.pb"), filepath.Join("config", "projects", "p.json")} {
		if _, err := os.Stat(filepath.Join(state, linked)); err != nil {
			t.Fatalf("the session doesn't see %s: %v", linked, err)
		}
	}
	for _, id := range []string{"s1", "never-was", "", "../.."} {
		if err := a.Forget(id); err != nil {
			t.Errorf("Forget(%q): %v", id, err)
		}
	}
	if _, err := os.Lstat(state); err == nil {
		t.Error("the session's folder is still there")
	}
	for _, f := range keep {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("FORGETTING A SESSION DELETED %s", f)
		}
	}
}

func TestOwnReads(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir)
	for path, want := range map[string]bool{
		filepath.Join(dir, cliData, "mcp", "board", "get.json"):                   true,
		filepath.Join(dir, "sessions", "s1", cliData, "mcp", "board", "get.json"): true,
		filepath.Join(dir, cliData, "mcp"):                                        false,
		filepath.Join(dir, cliData, "conversations", "c.pb"):                      false,
		filepath.Join(dir, cliData, "antigravity-oauth-token"):                    false,
		filepath.Join(dir, "sessions", "s1", "config", mcpConfigFile):             false,
		filepath.Join(filepath.Dir(dir), cliData, "mcp", "board", "get.json"):     false,
	} {
		if got := a.OwnRead(path); got != want {
			t.Errorf("OwnRead(%s) = %v", path, got)
		}
	}
}
