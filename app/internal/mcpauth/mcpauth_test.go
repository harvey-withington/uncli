package mcpauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/mcpauth/mcpauthtest"
)

func TestSignsInRefreshesAndUsesTheToken(t *testing.T) {
	f := mcpauthtest.New(t)
	mcp := f.MCP()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	c := &Client{Now: func() time.Time { return now }}
	ctx := context.Background()

	if st, err := c.Probe(ctx, mcp, ""); st != NeedsAuth || err != nil {
		t.Fatalf("probe without a token = %s, %v; want needs-auth", st, err)
	}
	flow, err := c.Begin(ctx, mcp, "http://127.0.0.1:5555/callback")
	if err != nil {
		t.Fatal(err)
	}
	back := mcpauthtest.Browse(t, flow.URL)
	if f.LastScope != "board" {
		t.Errorf("scope asked = %q, want the 401's", f.LastScope)
	}
	if _, err := c.Finish(ctx, flow, strings.Replace(back, flow.state, "other", 1)); err == nil {
		t.Error("an address from another sign-in should be refused")
	}
	tok, err := c.Finish(ctx, flow, back)
	if err != nil {
		t.Fatal(err)
	}
	if tok.Access == "" || tok.Refresh == "" || tok.Resource != mcp || tok.Expiry != now.Add(time.Hour).UnixMilli() {
		t.Fatalf("token = %+v", tok)
	}
	if st, err := c.Probe(ctx, mcp, tok.Access); st != Connected || err != nil {
		t.Fatalf("probe with the token = %s, %v", st, err)
	}
	if !tok.Expiring(now.Add(55*time.Minute), 10*time.Minute) || tok.Expiring(now, 10*time.Minute) {
		t.Error("expiring is wrong")
	}

	again, err := c.Refresh(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if again.Access == tok.Access || again.Refresh == tok.Refresh || again.ClientID != tok.ClientID {
		t.Fatalf("refreshed = %+v", again)
	}
	if _, err := c.Refresh(ctx, tok); err == nil {
		t.Error("a spent refresh token should be refused")
	}
}

func TestProbeSaysWhyItFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()
	st, err := (&Client{}).Probe(context.Background(), srv.URL, "")
	if st != Failed || err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("probe = %s, %v", st, err)
	}
}

func TestChallengeParams(t *testing.T) {
	h := http.Header{}
	h.Add("WWW-Authenticate", `Basic realm="x"`)
	h.Add("WWW-Authenticate", `Bearer error="invalid_token", resource_metadata="https://a/b", scope=board`)
	p := challenge(h)
	if p["resource_metadata"] != "https://a/b" || p["scope"] != "board" || p["error"] != "invalid_token" {
		t.Fatalf("params = %v", p)
	}
	if !bearerChallenge(h) {
		t.Error("a Bearer challenge is there")
	}
}
