//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// MCP sign-in against the real CLI (decision 0020): a local MCP server that
// needs OAuth (testdata/streams/claude/mcp-oauth-server.mjs, which approves
// at once), signed in through UNCLI with no restart, then signed out. The
// CLI gets a config folder of its own, so no token reaches the user's, and
// no turn is sent (no usage).
func TestMCPSignIn(t *testing.T) {
	svc, id := lockedSession(t)
	ctx := context.Background()
	in, err := svc.Sessions.MCPSignIn(ctx, id, "locked")
	if err != nil {
		t.Fatal(err)
	}
	if in.URL == "" || in.Connector {
		t.Fatalf("sign-in = %+v", in)
	}
	// The status comes in once the CLI has started: needs signing in, waiting.
	waitTil(t, "signing", 20*time.Second, func() bool { return mcpStatus(t, svc, id).Signing })

	// The browser: the server approves and sends it back to the CLI's listener.
	back := approve(t, in.URL)
	if _, err := http.Get(back); err != nil {
		t.Fatalf("the CLI's listener at %s: %v", back, err)
	}
	waitTil(t, "connected", 20*time.Second, func() bool {
		s := mcpStatus(t, svc, id)
		return s.Status == core.MCPConnected && s.Tools == 1 && !s.Signing
	})

	if err := svc.Sessions.MCPSignOut(id, "locked"); err != nil {
		t.Fatal(err)
	}
	waitTil(t, "signed out", 20*time.Second, func() bool { return mcpStatus(t, svc, id).Status == core.MCPNeedsAuth })
	// Reconnecting without a sign-in is refused, on the server, not the session.
	if err := svc.Sessions.MCPReconnect(ctx, id, "locked"); err != nil {
		t.Fatal(err)
	}
	waitTil(t, "the refusal", 20*time.Second, func() bool { return mcpStatus(t, svc, id).Error != "" })
	if view, _ := svc.Sessions.View(id); view.Error != "" {
		t.Errorf("session error: %s", view.Error)
	}
}

// From another device (decision 0064), the browser comes back to UNCLI's
// https address, also after a sign-in here was left unfinished (the CLI
// must register again: a server takes only the redirects registered).
func TestMCPSignInFromAnotherDevice(t *testing.T) {
	const away = "https://desktop.tail1234.ts.net:9871/mcp/callback"
	svc, id := lockedSession(t)
	ctx := context.Background()
	if _, err := svc.Sessions.MCPSignIn(ctx, id, "locked"); err != nil {
		t.Fatal(err)
	}
	in, err := svc.Sessions.MCPSignInFrom(ctx, id, "locked", session.MCPFrom{Away: true, Back: away})
	if err != nil {
		t.Fatal(err)
	}
	back := approve(t, in.URL)
	if !strings.HasPrefix(back, away+"?") {
		t.Fatalf("back = %s", back)
	}
	if mcpStatus(t, svc, id).PasteBack {
		t.Error("nothing to paste: the browser comes back")
	}
	if ok, err := svc.Sessions.MCPReturn(back); !ok || err != nil {
		t.Fatalf("return = %v, %v", ok, err)
	}
	if s := mcpStatus(t, svc, id); s.Status != core.MCPConnected || s.Signing {
		t.Errorf("after = %+v", s)
	}
}

// A server that takes only loopback redirects: the CLI falls back to its
// own, UNCLI says to paste the address, and the pasted one works.
func TestMCPSignInFromAnotherDeviceRefused(t *testing.T) {
	svc, id := lockedSession(t, "loopback-only")
	in, err := svc.Sessions.MCPSignInFrom(context.Background(), id, "locked",
		session.MCPFrom{Away: true, Back: "https://desktop.tail1234.ts.net:9871/mcp/callback"})
	if err != nil {
		t.Fatal(err)
	}
	back := approve(t, in.URL)
	if !strings.HasPrefix(back, "http://localhost:") {
		t.Fatalf("back = %s", back)
	}
	waitTil(t, "asking for the address", 20*time.Second, func() bool { return mcpStatus(t, svc, id).PasteBack })
	if err := svc.Sessions.MCPCallback(id, "locked", back); err != nil {
		t.Fatal(err)
	}
	waitTil(t, "connected", 20*time.Second, func() bool {
		s := mcpStatus(t, svc, id)
		return s.Status == core.MCPConnected && !s.PasteBack
	})
}

// approve is the browser on the server's approval page: where it's sent.
func approve(t *testing.T, link string) string {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	back := r.Header.Get("Location")
	if back == "" {
		t.Fatalf("the server didn't send the browser back: %s", r.Status)
	}
	return back
}

// lockedSession is a session whose one MCP server, "locked", is the fake
// OAuth one (started with args after its port).
func lockedSession(t *testing.T, args ...string) (*app.Service, string) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	port := freePort(t)
	server := exec.Command("node", append([]string{filepath.Join("..", "..", "testdata", "streams", "claude", "mcp-oauth-server.mjs"), port}, args...)...)
	if err := server.Start(); err != nil {
		t.Skipf("node: %v", err)
	}
	t.Cleanup(func() { _ = server.Process.Kill() })
	waitTil(t, "the fake server", 10*time.Second, func() bool {
		r, err := http.Get("http://127.0.0.1:" + port + "/.well-known/oauth-authorization-server")
		return err == nil && r.StatusCode == 200
	})

	config, dir := t.TempDir(), t.TempDir()
	cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"locked": map[string]any{"type": "http", "url": "http://127.0.0.1:" + port + "/mcp"}}})
	os.WriteFile(filepath.Join(dir, "mcp.json"), cfg, 0o644)
	os.WriteFile(filepath.Join(config, "profiles.yaml"), []byte(`profiles:
  - id: locked
    label: Locked
    folder: pick
    model: haiku
    tools: [Read]
    isolated: true
    permission_mode: default
    mcp_config: ["`+filepath.ToSlash(filepath.Join(dir, "mcp.json"))+`"]
`), 0o644)
	svc, _ := open(t, config)
	t.Cleanup(svc.Close)
	if _, err := svc.InstallCLI(context.Background()); err != nil {
		t.Fatal(err)
	}
	v, err := svc.Sessions.Create("locked", t.TempDir(), "haiku")
	if err != nil {
		t.Fatal(err)
	}
	return svc, v.ID
}

func mcpStatus(t *testing.T, svc *app.Service, id string) (out struct {
	Status, Error      string
	Tools              int
	Signing, PasteBack bool
}) {
	t.Helper()
	v, err := svc.Sessions.View(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range v.MCP {
		if s.Name == "locked" {
			out.Status, out.Error, out.Tools, out.Signing, out.PasteBack = s.Status, s.Error, s.Tools, s.Signing, s.PasteBack
		}
	}
	return out
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func waitTil(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// A session's MCP server turned off and on again through the CLI
// (mcp_toggle, CLI 2.1.285): off, its status is disabled, which needs
// nothing from the user, so a server they won't sign in to stops asking.
// No turn is sent (no usage).
func TestMCPToggle(t *testing.T) {
	config := t.TempDir()
	dir := t.TempDir()
	server := filepath.Join(dir, "notes.mjs")
	os.WriteFile(server, []byte(notesServer), 0o644)
	cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"notes": map[string]any{"command": "node", "args": []string{filepath.ToSlash(server)}}}})
	os.WriteFile(filepath.Join(dir, "mcp.json"), cfg, 0o644)
	os.WriteFile(filepath.Join(config, "profiles.yaml"), []byte(`profiles:
  - id: notes
    label: Notes
    folder: pick
    model: haiku
    tools: [Read]
    isolated: true
    permission_mode: default
    mcp_config: ["`+filepath.ToSlash(filepath.Join(dir, "mcp.json"))+`"]
`), 0o644)
	svc, _ := open(t, config)
	defer svc.Close()
	ctx := context.Background()
	if _, err := svc.InstallCLI(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := svc.Sessions.Create("notes", t.TempDir(), "haiku")
	if err != nil {
		t.Fatal(err)
	}
	// status is what the session's CLI says of the server, and whether the
	// user turned it off (saved by UNCLI).
	status := func(id string) (string, bool) {
		view, _ := svc.Sessions.View(id)
		for _, s := range view.MCP {
			if s.Name == "notes" {
				return s.Status, s.Off
			}
		}
		return "", false
	}
	is := func(id, want string, off bool) func() bool {
		return func() bool { st, o := status(id); return st == want && o == off }
	}
	if err := svc.Sessions.MCPToggle(ctx, v.ID, "notes", false); err != nil {
		t.Fatal(err)
	}
	waitTil(t, "notes disabled", 30*time.Second, is(v.ID, "disabled", true))

	// Turn off is kept: a session whose CLI starts afterwards has its CLI
	// turn the server off as it reports it.
	w, err := svc.Sessions.Create("notes", t.TempDir(), "haiku")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Sessions.Commands(w.ID); err != nil { // starts its CLI
		t.Fatal(err)
	}
	waitTil(t, "the new CLI turning notes off", 45*time.Second, is(w.ID, "disabled", true))

	// Turn on, from either: both CLIs connect it again.
	if err := svc.Sessions.MCPToggle(ctx, w.ID, "notes", true); err != nil {
		t.Fatal(err)
	}
	waitTil(t, "notes connected again", 30*time.Second, is(w.ID, "connected", false))
	waitTil(t, "notes connected again in the first", 30*time.Second, is(v.ID, "connected", false))
}
