package session

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/adapter/claude"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// sharing is Claude Code's adapter with the user's own servers set here,
// not read from this machine's config.
type sharing struct {
	*claude.Adapter
	user []core.UserMCPServer
}

func (a sharing) SharedMCP(core.LaunchSpec) []core.UserMCPServer { return a.user }

// hostHarness: a session given the host's "bruv" server, which replaces
// the user's own BRUV (bruv-home, by its URL) and not their notes server.
func hostHarness(t *testing.T) (*harness, *Session) {
	h := newHarness(t, "single-turn")
	h.m.d.Adapter = sharing{claude.New(nil), []core.UserMCPServer{
		{Name: "bruv-home", Transport: "http", URL: "http://homeserver.example:9870/repos/r1/mcp"},
		{Name: "notes", Transport: "stdio", Command: "node", Args: []string{"notes.mjs"}},
	}}
	h.m.d.HostMCP = func(string) HostServers {
		return HostServers{Config: []string{`{"mcpServers":{"bruv":{"type":"http","url":"http://127.0.0.1:9870/repos/r1/mcp"}}}`}, Names: []string{"bruv"},
			Replace: func(u core.UserMCPServer) (string, bool) {
				return "Left out: BRUV gives this chat its own board tools", strings.HasSuffix(u.URL, "/repos/r1/mcp")
			}}
	}
	v, err := h.m.Create("chat", "", "haiku")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := h.m.get(v.ID)
	if err := s.warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	return h, s
}

// A user server the host replaces isn't given to the session's CLI, and is
// listed as left out with the host's reason; one it doesn't replace is
// still shared, and its tools aren't refused.
func TestHostReplacesUserServer(t *testing.T) {
	h, s := hostHarness(t)
	args := h.rt.starts[0].Args
	if !slices.Contains(args, "mcp__bruv-home") || slices.Contains(args, "mcp__notes") {
		t.Errorf("args = %v", args)
	}
	s.mu.Lock()
	view := s.mcpViewLocked()
	p := s.policyLocked()
	refused := s.verdictLocked(p, core.ToolAction{Kind: core.ActMCP, Tool: "mcp__bruv-home__add_card"})
	other, _ := s.replacedVerdict(core.ToolAction{Kind: core.ActMCP, Tool: "mcp__notes__read_note"})
	s.mu.Unlock()
	if len(view) != 1 || view[0].Name != "bruv-home" || !view[0].Replaced || view[0].Reason != "Left out: BRUV gives this chat its own board tools" {
		t.Errorf("view = %+v", view)
	}
	if refused.action != actionBlock || refused.reason != replacedRefused {
		t.Errorf("a replaced server's tool: %+v", refused)
	}
	if other.action != "" {
		t.Errorf("a shared server's tool: %+v", other)
	}
}

// A host's server is the host's: marked as such, never off (an old Turn
// off for its name is ignored, and not sent to the CLI), and nothing can
// be done to it from UNCLI but a reconnect the host allows.
func TestHostServerIsTheHosts(t *testing.T) {
	h, s := hostHarness(t)
	if err := h.m.setMCPOff(s.ad().ID(), "bruv", true); err != nil {
		t.Fatal(err)
	}
	answerAs(s, core.EvMCPServers, core.MCPServers{List: []core.MCPServer{{Name: "bruv", Status: core.MCPConnected, Tools: 40}}})
	s.mu.Lock()
	view := s.mcpViewLocked()
	s.mu.Unlock()
	if len(view) < 1 || view[0].Name != "bruv" || !view[0].Host || view[0].Off || view[0].Reconnect {
		t.Errorf("view = %+v", view)
	}
	if n := h.toggles("bruv", false); n != 0 {
		t.Errorf("%d turn-offs sent for the host's server", n)
	}
	ctx := context.Background()
	if err := h.m.MCPToggle(ctx, s.rec.ID, "bruv", false); err != errHostServer {
		t.Errorf("turn off: %v", err)
	}
	if err := h.m.MCPSignOut(s.rec.ID, "bruv"); err != errHostServer {
		t.Errorf("sign out: %v", err)
	}
	if err := h.m.MCPReconnect(ctx, s.rec.ID, "bruv"); err != errHostServer {
		t.Errorf("reconnect: %v", err)
	}
	if _, err := h.m.MCPSignIn(ctx, s.rec.ID, "bruv"); err != errHostServer {
		t.Errorf("sign in: %v", err)
	}
	// The host may allow a reconnect.
	s.mu.Lock()
	s.hostMCP["bruv"] = hostServer{reconnect: true}
	s.mu.Unlock()
	if err := s.hostOnly("bruv", true); err != nil {
		t.Errorf("an allowed reconnect: %v", err)
	}
}
