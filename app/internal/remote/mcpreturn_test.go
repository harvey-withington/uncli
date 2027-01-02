package remote

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

func signInRig(t *testing.T) (*rig, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNCLI_FAKE_CLI", "1")
	t.Setenv("UNCLI_CLAUDE_BIN", exe)
	r := newRig(t)
	var created app.CreatedSession
	if err := r.call(&created, "CreateSession", "code", t.TempDir(), "haiku", "", "", []string{}); err != nil {
		t.Fatal(err)
	}
	return r, created.Session.ID
}

func (r *rig) board(id string) session.MCPServerView {
	r.t.Helper()
	v, err := r.svc.Sessions.View(id)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, sv := range v.MCP {
		if sv.Name == "board" {
			return sv
		}
	}
	return session.MCPServerView{}
}

// visit opens an address as the device's browser would: no token.
func (r *rig) visit(method, to string) (int, string) {
	r.t.Helper()
	req, _ := http.NewRequest(method, to, nil)
	resp, err := r.https.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// Started on a device, a sign-in sends its browser back to UNCLI at the
// address the device uses, which finishes it and says so; the code works
// once and isn't logged.
func TestMCPSignInFromADevice(t *testing.T) {
	r, id := signInRig(t)
	var in session.MCPSignIn
	if err := r.call(&in, "MCPSignIn", id, "board"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(in.URL)
	back := u.Query().Get("redirect_uri")
	if back != r.base()+"/mcp/callback" {
		t.Fatalf("redirect = %q", back)
	}
	// Another sign-in's state, or no code at all, finishes nothing.
	for _, q := range []string{"?code=abc&state=other", "?code=abc", "?state=st-1"} {
		if code, page := r.visit("GET", back+q); code != http.StatusBadRequest || !strings.Contains(page, "Sign-in failed") {
			t.Errorf("%s: %d %s", q, code, page)
		}
	}
	if code, _ := r.visit("HEAD", back+"?code=abc&state=st-1"); code != http.StatusMethodNotAllowed {
		t.Errorf("HEAD = %d", code)
	}
	if code, page := r.visit("GET", back+"?code=SECRET&state=st-1"); code != http.StatusOK || !strings.Contains(page, "Signed in") || !strings.Contains(page, "close this tab") {
		t.Fatalf("page = %d %s", code, page)
	}
	if sv := r.board(id); sv.Status != core.MCPConnected || sv.Signing || sv.PasteBack {
		t.Errorf("after = %+v", sv)
	}
	if code, page := r.visit("GET", back+"?code=SECRET&state=st-1"); code != http.StatusBadRequest || !strings.Contains(page, "used already") {
		t.Errorf("a second visit = %d %s", code, page)
	}
	if n, err := r.svc.Store.CountEvents(id); err != nil || n != 0 {
		t.Errorf("%d events logged (%v), the callback's code could be in them", n, err)
	}
}

// Declined on the approval page: the page and the server's row both say so.
func TestMCPSignInDeclinedFromADevice(t *testing.T) {
	r, id := signInRig(t)
	if err := r.call(nil, "MCPSignIn", id, "board"); err != nil {
		t.Fatal(err)
	}
	code, page := r.visit("GET", r.base()+"/mcp/callback?error=access_denied&error_description=%3Cb%3ENo&state=st-1")
	if code != http.StatusBadRequest || !strings.Contains(page, "access_denied &lt;b&gt;No") {
		t.Errorf("page = %d %s", code, page)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if sv := r.board(id); strings.Contains(sv.Error, "access_denied") && !sv.Signing {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("row = %+v", sv)
		}
	}
}

// The server refuses the redirect: the CLI's own stays, and the view says
// the address has to be pasted, which still works.
func TestMCPSignInFromADeviceRefused(t *testing.T) {
	t.Setenv("UNCLI_FAKE_REFUSES", "1")
	r, id := signInRig(t)
	if err := r.call(nil, "MCPSignIn", id, "board"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); !r.board(id).PasteBack; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("row = %+v", r.board(id))
		}
	}
	if err := r.call(nil, "MCPCallback", id, "board", "http://localhost:4567/callback?code=c&state=st-1"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); r.board(id).Status != core.MCPConnected; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("row = %+v", r.board(id))
		}
	}
	if r.board(id).PasteBack {
		t.Error("still asks for the address once connected")
	}
}

func TestSignInFrom(t *testing.T) {
	for _, c := range []struct {
		name, url, origin string
		own               bool
		want              session.MCPFrom
	}{
		{"this PC's browser", "http://127.0.0.1:9871/rpc", "http://127.0.0.1:9871", true, session.MCPFrom{}},
		{"a device", "https://desktop.tail1234.ts.net:9871/rpc", "https://desktop.tail1234.ts.net:9871", true,
			session.MCPFrom{Away: true, Back: "https://desktop.tail1234.ts.net:9871/mcp/callback"}},
		{"another PC's UNCLI", "https://desktop.tail1234.ts.net:9871/rpc", "", true,
			session.MCPFrom{Away: true, Back: "https://desktop.tail1234.ts.net:9871/mcp/callback"}},
		{"plain http", "http://desktop.tail1234.ts.net:9871/rpc", "", true, session.MCPFrom{Away: true}},
		{"a host's page here", "http://localhost:9870/uncli/rpc", "http://wails.localhost", false, session.MCPFrom{}},
		{"a host's page elsewhere", "https://board.example/uncli/rpc", "https://board.example", false, session.MCPFrom{Away: true}},
		{"a host forwarding from loopback", "http://127.0.0.1:5000/rpc", "https://board.example", false, session.MCPFrom{Away: true}},
		{"IPv6 loopback", "http://[::1]:9871/rpc", "", true, session.MCPFrom{}},
	} {
		req := httptest.NewRequest("POST", c.url, nil) // https sets TLS
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if got := signInFrom(req, c.own); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// A host's own UNCLI has no such page: the host decides what it serves.
func TestEmbeddedHasNoMCPReturn(t *testing.T) {
	r := newRig(t)
	h := r.srv.EmbeddedHandler(func(string, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "https://board.example/mcp/callback?code=a&state=b", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d", w.Code)
	}
}
