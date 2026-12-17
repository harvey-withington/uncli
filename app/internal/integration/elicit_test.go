//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// An MCP server's tool asks the user through the real CLI (decision 0043):
// its form waits on a card, the answer reaches the server, whose tool gives
// it to the model; its link, declined, is declined at the server; a link
// opened waits until the server says the user finished; one the server
// withdraws loses its card (testdata/streams/claude/mcp-elicit.mjs). Four
// small turns (Haiku).
func TestElicitationAnswered(t *testing.T) {
	config, dir := t.TempDir(), t.TempDir()
	server, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "streams", "claude", "mcp-elicit.mjs"))
	cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"elicit": map[string]any{"command": "node", "args": []string{filepath.ToSlash(server)}}}})
	os.WriteFile(filepath.Join(dir, "mcp.json"), cfg, 0o644)
	os.WriteFile(filepath.Join(config, "profiles.yaml"), []byte(`profiles:
  - id: elicit
    label: Elicit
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
	v, err := svc.Sessions.Create("elicit", t.TempDir(), "haiku")
	if err != nil {
		t.Fatal(err)
	}
	card := func() session.Elicitation {
		t.Helper()
		var e session.Elicitation
		waitTil(t, "the elicitation's card", 4*time.Minute, func() bool {
			if es := view(svc, v.ID).Elicitations; len(es) > 0 {
				e = es[0]
				return true
			}
			return false
		})
		return e
	}

	if err := svc.Sessions.Send(ctx, v.ID, "Call the elicit book_room tool once, then reply with exactly what it returned."); err != nil {
		t.Fatal(err)
	}
	e := card()
	if e.Mode != core.ElicitForm || len(e.Fields) != 4 || view(svc, v.ID).State != session.NeedsApproval {
		t.Fatalf("card %+v, state %s", e, view(svc, v.ID).State)
	}
	if err := svc.Sessions.AnswerElicitation(v.ID, e.RequestID, core.ElicitAccept, map[string]any{"city": "Porto", "nights": 3.0, "room": "double"}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	if p := last(t, svc, v.ID); p.Status != "done" || !strings.Contains(p.AnswerMD, "Porto") || !strings.Contains(p.AnswerMD, "accept") {
		t.Errorf("page = %s %q", p.Status, p.AnswerMD)
	}

	if err := svc.Sessions.Send(ctx, v.ID, "Call the elicit open_portal tool once, then reply with exactly what it returned."); err != nil {
		t.Fatal(err)
	}
	e = card()
	if e.Mode != core.ElicitURL || e.URL != "https://example.com/portal/confirm?booking=42" {
		t.Fatalf("card %+v", e)
	}
	if err := svc.Sessions.AnswerElicitation(v.ID, e.RequestID, core.ElicitDecline, nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	if p := last(t, svc, v.ID); p.Status != "done" || !strings.Contains(p.AnswerMD, "decline") {
		t.Errorf("page = %s %q", p.Status, p.AnswerMD)
	}

	// Opened, a link waits until its server says the user finished there.
	if err := svc.Sessions.Send(ctx, v.ID, "Call the elicit confirm_in_portal tool once, then reply with exactly what it returned."); err != nil {
		t.Fatal(err)
	}
	e = card()
	if err := svc.Sessions.AnswerElicitation(v.ID, e.RequestID, core.ElicitAccept, nil); err != nil {
		t.Fatal(err)
	}
	if es := view(svc, v.ID).Elicitations; len(es) != 1 || !es[0].Waiting {
		t.Errorf("after Open link: %+v", es)
	}
	waitIdle(t, svc, v.ID)
	if es := view(svc, v.ID).Elicitations; len(es) != 0 {
		t.Errorf("after the portal: %+v", es)
	}

	// Withdrawn by its server (the user decided in the portal): the card goes unanswered.
	if err := svc.Sessions.Send(ctx, v.ID, "Call the elicit portal_decided tool once, then reply with exactly what it returned."); err != nil {
		t.Fatal(err)
	}
	card()
	waitIdle(t, svc, v.ID)
	if p := last(t, svc, v.ID); p.Status != "done" || !strings.Contains(p.AnswerMD, "decided in the portal") || len(view(svc, v.ID).Elicitations) != 0 {
		t.Errorf("page = %s %q, cards %+v", p.Status, p.AnswerMD, view(svc, v.ID).Elicitations)
	}
}
