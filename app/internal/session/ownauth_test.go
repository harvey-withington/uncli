package session

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/mcpauth/mcpauthtest"
)

// An Antigravity session's MCP servers are UNCLI's to list and sign in to
// (decision 0048): a server that wants a sign-in says so in the list;
// Sign in sends the browser to the server and back to UNCLI, which keeps
// the token; the CLI is then launched with it, so the next message starts
// it again; Sign out forgets it, everywhere.
func TestUNCLISignsInForTheCLI(t *testing.T) {
	h := newBuiltinAgyHarness(t, "code")
	srv := mcpauthtest.New(t)
	state := filepath.Join(h.dir, "agy")
	if err := os.MkdirAll(filepath.Join(state, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"mcpServers":{"board":{"serverUrl":"` + srv.MCP() + `"},"local":{"command":"node","args":["x.mjs"]}}}`
	if err := os.WriteFile(filepath.Join(state, "config", "mcp_config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := h.m.get(h.id)
	if err := s.warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := func(name string) string {
		for _, sv := range s.View().MCP {
			if sv.Name == name {
				return sv.Status
			}
		}
		return ""
	}
	waitFor := func(name, want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if status(name) == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s is %q, want %q", name, status(name), want)
	}
	waitFor("board", core.MCPNeedsAuth)
	if status("local") != core.MCPConnected {
		t.Errorf("a command server should show connected, is %q", status("local"))
	}
	before := s.procShares

	in, err := h.m.MCPSignIn(context.Background(), h.id, "board")
	if err != nil {
		t.Fatal(err)
	}
	if v := s.View(); !v.MCP[0].Signing && !v.MCP[1].Signing {
		t.Error("the server should show a sign-in waiting")
	}
	back := mcpauthtest.Browse(t, in.URL)
	if !strings.HasPrefix(back, "http://127.0.0.1:") {
		t.Fatalf("the browser should come back to UNCLI, went to %s", back)
	}
	resp, err := http.Get(back) // the browser arriving
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	waitFor("board", core.MCPConnected)
	for _, sv := range s.View().MCP {
		if sv.NoSignIn != (sv.Name == "local") {
			t.Errorf("%s: NoSignIn = %v", sv.Name, sv.NoSignIn)
		}
	}

	tok, ok := h.m.token(srv.MCP())
	if !ok || tok.Access == "" || tok.Refresh == "" {
		t.Fatalf("token kept = %+v, %v", tok, ok)
	}
	s.mu.Lock()
	spec, err := s.launchSpecLocked()
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if spec.MCPTokens[srv.MCP()] != tok.Access {
		t.Errorf("the launch should carry the token, has %v", spec.MCPTokens)
	}
	if sharesKey(spec) == before {
		t.Error("a new token should start the CLI again with the next message")
	}

	if err := h.m.MCPSignOut(h.id, "board"); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.m.token(srv.MCP()); ok {
		t.Error("Sign out should forget the token")
	}
	waitFor("board", core.MCPNeedsAuth)
}

// Turned off, a server is left out of the CLI's next launch and shown off.
func TestUNCLIKeepsServersOff(t *testing.T) {
	h := newBuiltinAgyHarness(t, "code")
	state := filepath.Join(h.dir, "agy")
	if err := os.MkdirAll(filepath.Join(state, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"mcpServers":{"local":{"command":"node","args":["x.mjs"]}}}`
	if err := os.WriteFile(filepath.Join(state, "config", "mcp_config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := h.m.get(h.id)
	if err := s.warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := h.m.MCPToggle(context.Background(), h.id, "local", false); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	spec, _ := s.launchSpecLocked()
	s.mu.Unlock()
	if len(spec.HideMCP) != 1 || spec.HideMCP[0] != "local" {
		t.Errorf("HideMCP = %v, want the server turned off", spec.HideMCP)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v := s.View(); len(v.MCP) == 1 && v.MCP[0].Off {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the server should be listed off, view = %+v", s.View().MCP)
}

// Shown, a session lists its servers before its CLI has started.
func TestUNCLIListsBeforeTheCLIStarts(t *testing.T) {
	h := newBuiltinAgyHarness(t, "code")
	srv := mcpauthtest.New(t)
	state := filepath.Join(h.dir, "agy")
	if err := os.MkdirAll(filepath.Join(state, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "config", "mcp_config.json"), []byte(`{"mcpServers":{"board":{"serverUrl":"`+srv.MCP()+`"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h.m.Focus(h.id)
	s, _ := h.m.get(h.id)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v := s.View(); len(v.MCP) == 1 && v.MCP[0].Status == core.MCPNeedsAuth {
			if v.Running {
				t.Error("listing shouldn't start the CLI")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no list before the CLI started: %+v", s.View().MCP)
}

// UNCLI's own sign-in from another device: the browser comes back at the
// address the device uses; a server that refuses it gets the loopback one,
// and the view says to paste.
func TestUNCLISignsInFromAnotherDevice(t *testing.T) {
	const away = "https://desktop.tail1234.ts.net:9871/mcp/callback"
	for _, refuses := range []bool{false, true} {
		h := newBuiltinAgyHarness(t, "code")
		srv := mcpauthtest.New(t)
		srv.LoopbackOnly = refuses
		state := filepath.Join(h.dir, "agy")
		if err := os.MkdirAll(filepath.Join(state, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "config", "mcp_config.json"), []byte(`{"mcpServers":{"board":{"serverUrl":"`+srv.MCP()+`"}}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		s, _ := h.m.get(h.id)
		if err := s.warm(context.Background()); err != nil {
			t.Fatal(err)
		}
		board := func() MCPServerView { return mcpOf(t, h.harness, h.id)["board"] }
		waitUntil(t, "the list", func() bool { return board().Status == core.MCPNeedsAuth })

		in, err := h.m.MCPSignInFrom(context.Background(), h.id, "board", MCPFrom{Away: true, Back: away})
		if err != nil {
			t.Fatal(err)
		}
		back := mcpauthtest.Browse(t, in.URL)
		if sv := board(); !sv.Signing || sv.PasteBack != refuses {
			t.Errorf("refuses %v: waiting = %+v", refuses, sv)
		}
		if refuses {
			if !strings.HasPrefix(back, "http://127.0.0.1:") {
				t.Fatalf("back = %s", back)
			}
			if err := h.m.MCPCallback(h.id, "board", back); err != nil { // pasted
				t.Fatal(err)
			}
		} else {
			if !strings.HasPrefix(back, away+"?") {
				t.Fatalf("back = %s", back)
			}
			if ok, err := h.m.MCPReturn(back); !ok || err != nil {
				t.Fatalf("return = %v, %v", ok, err)
			}
			if _, err := h.m.MCPReturn(back); err != ErrNoReturn {
				t.Errorf("a second return: %v", err)
			}
		}
		if sv := board(); sv.Status != core.MCPConnected || sv.Signing || sv.PasteBack {
			t.Errorf("refuses %v: after = %+v", refuses, sv)
		}
	}
}

// Cancelled, a sign-in's return is no longer taken.
func TestMCPReturnAfterCancel(t *testing.T) {
	h := newHarness(t, "single-turn")
	v, _ := h.m.Create("chat", "", "haiku")
	s, _ := h.m.get(v.ID)
	s.mu.Lock()
	s.awaitReturnLocked("BRUV", "https://auth.example/a?state=st", MCPFrom{Away: true, Back: "https://x"}, true, nil)
	s.mu.Unlock()
	if err := h.m.MCPCancel(v.ID, "BRUV"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.MCPReturn("https://x?code=c&state=st"); err != ErrNoReturn {
		t.Errorf("err = %v", err)
	}
}
