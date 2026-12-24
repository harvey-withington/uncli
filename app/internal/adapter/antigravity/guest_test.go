package antigravity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// The CLI runs in Ubuntu containers, with a state folder of the session's
// own holding the MCP servers that can run there: the user's too only when
// the container shares them.
func TestGuest(t *testing.T) {
	dir := t.TempDir()
	a := New(NewInstaller(t.TempDir()), dir)
	if _, err := a.GuestInstaller(core.GuestUbuntu); err != nil {
		t.Error(err)
	}
	if _, err := a.GuestInstaller(core.GuestAlpine); err == nil {
		t.Error("offered on Alpine, which it has no build for")
	}
	if si := a.GuestSignIn(); !si.OwnState || si.Optional || len(si.Files) == 0 {
		t.Errorf("sign-in = %+v", si)
	}
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	user := `{"mcpServers":{"web":{"serverUrl":"https://example.com/mcp"},"windows":{"command":"C:\\tools\\mcp.exe"}}}`
	if err := os.WriteFile(filepath.Join(dir, "config", mcpConfigFile), []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	host := `{"mcpServers":{"board":{"type":"http","url":"https://host.example/mcp"}}}`
	for _, share := range []bool{true, false} {
		state := t.TempDir()
		g := a.InGuest(core.GuestPlace{State: state, GuestState: "/home/uncli/.uncli/antigravity/s1", Workdir: "/workspace/p", ShareMCP: share})
		cmd, err := g.BuildCommand("/opt/uncli/agy", core.LaunchSpec{Session: "s1", Workdir: t.TempDir(), MCPConfig: []string{host}})
		if err != nil {
			t.Fatal(err)
		}
		if all := strings.Join(cmd.Args, " "); strings.Contains(all, dir) || strings.Contains(all, state) || !strings.Contains(all, "/home/uncli/.uncli/antigravity/s1") {
			t.Errorf("args name this computer's paths: %q", cmd.Args)
		}
		got := readServers(t, state)
		if got["board"] == nil || (got["web"] != nil) != share || got["windows"] != nil {
			t.Errorf("sharing %v, servers = %v", share, got)
		}
	}
}
