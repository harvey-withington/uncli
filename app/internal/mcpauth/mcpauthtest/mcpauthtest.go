// Package mcpauthtest is an MCP server that signs clients in as the MCP
// authorization spec has it (as BRUV does), for tests.
package mcpauthtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// Server is an MCP server that signs clients in as BRUV does: a 401
// naming its metadata, its own authorization server, registration, PKCE
// with S256, the resource required, codes used once, refresh tokens spent.
type Server struct {
	*httptest.Server
	mu        sync.Mutex
	clients   map[string]string // client id → redirect
	codes     map[string]codeGrant
	access    map[string]bool
	refresh   map[string]bool
	n         int
	LastScope string
	// LoopbackOnly refuses to register any redirect but a loopback one.
	LoopbackOnly bool
}

type codeGrant struct {
	client, redirect, challenge, resource string
}

func New(t testing.TB) *Server {
	f := &Server{clients: map[string]string{}, codes: map[string]codeGrant{}, access: map[string]bool{}, refresh: map[string]bool{}}
	mux := http.NewServeMux()
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	mcp := f.MCP()
	mux.HandleFunc("POST /repos/vault/mcp", func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		f.mu.Lock()
		ok := f.access[tok]
		f.mu.Unlock()
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+f.URL+`/.well-known/oauth-protected-resource/repos/vault/mcp", scope="board"`)
			http.Error(w, `{"error":"missing bearer token"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	})
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/repos/vault/mcp", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"resource": mcp, "authorization_servers": []string{f.URL}})
	})
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.URL, "authorization_endpoint": f.URL + "/oauth/authorize", "token_endpoint": f.URL + "/oauth/token",
			"registration_endpoint": f.URL + "/oauth/register", "code_challenge_methods_supported": []string{"S256"},
		})
	})
	mux.HandleFunc("POST /oauth/register", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name      string   `json:"client_name"`
			Redirects []string `json:"redirect_uris"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		if f.LoopbackOnly && !strings.HasPrefix(in.Redirects[0], "http://127.0.0.1:") {
			f.mu.Unlock()
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_redirect_uri"})
			return
		}
		f.n++
		id := "client-" + string(rune('0'+f.n))
		f.clients[id] = in.Redirects[0]
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": id, "client_name": in.Name})
	})
	// The browser's part: approved at once, sent back with a code.
	mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.clients[q.Get("client_id")] != q.Get("redirect_uri") || q.Get("code_challenge_method") != "S256" || q.Get("resource") != mcp {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		f.LastScope = q.Get("scope")
		f.codes["code-1"] = codeGrant{q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge"), q.Get("resource")}
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=code-1&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		fail := func() {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
		}
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			g, ok := f.codes[r.Form.Get("code")]
			delete(f.codes, r.Form.Get("code"))
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if !ok || g.client != r.Form.Get("client_id") || g.redirect != r.Form.Get("redirect_uri") || g.resource != r.Form.Get("resource") ||
				base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
				fail()
				return
			}
		case "refresh_token":
			if !f.refresh[r.Form.Get("refresh_token")] {
				fail()
				return
			}
			delete(f.refresh, r.Form.Get("refresh_token")) // spent
		default:
			fail()
			return
		}
		f.n++
		a, rf := "access-"+string(rune('0'+f.n)), "refresh-"+string(rune('0'+f.n))
		f.access[a], f.refresh[rf] = true, true
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": a, "refresh_token": rf, "expires_in": 3600, "token_type": "Bearer"})
	})
	return f
}

// MCP is the server's MCP address.
func (f *Server) MCP() string { return f.URL + "/repos/vault/mcp" }

// Browse follows the authorization URL as a browser would, and returns
// the address it was sent back to.
func Browse(t testing.TB, to string) string {
	t.Helper()
	var back string
	c := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		back = req.URL.String()
		return http.ErrUseLastResponse
	}}
	resp, err := c.Get(to)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if back == "" {
		t.Fatalf("the authorization page didn't redirect (%s)", resp.Status)
	}
	return back
}
