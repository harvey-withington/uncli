package session

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// startElicit runs fixture name up to its elicitation, which then waits on
// a card. It returns the rest of the turn, to release once it's answered.
func startElicit(t *testing.T, h *harness, name string) (string, *Session, []byte) {
	t.Helper()
	lines := bytes.SplitAfter(h.rt.turns[0], []byte("\n"))
	cut := 0
	for i, l := range lines {
		if bytes.Contains(l, []byte(`"subtype":"elicitation"`)) {
			cut = i + 1
			break
		}
	}
	if cut == 0 {
		t.Fatalf("%s has no elicitation", name)
	}
	h.rt.turns[0] = bytes.Join(lines[:cut], nil)
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	if err := h.m.Send(context.Background(), v.ID, "go"); err != nil {
		t.Fatal(err)
	}
	s, _ := h.m.get(v.ID)
	waitUntil(t, "the elicitation's card", func() bool { return len(s.View().Elicitations) == 1 })
	return v.ID, s, bytes.Join(lines[cut:], nil)
}

// An MCP server's form waits on a card, with the session needing the user,
// until it's answered; the answer is checked against the form and reaches
// the CLI as the recording gave it, and the turn carries on (fixture
// mcp-elicit-form).
func TestElicitationForm(t *testing.T) {
	h := newHarness(t, "mcp-elicit-form")
	id, s, rest := startElicit(t, h, "mcp-elicit-form")
	vw := s.View()
	e := vw.Elicitations[0]
	if vw.State != NeedsApproval || e.Server != "elicit" || e.Mode != core.ElicitForm || e.Message != "Which room should I book?" || e.Unreadable != "" {
		t.Fatalf("state %s, card %+v", vw.State, e)
	}
	var names []string
	for _, f := range e.Fields {
		names = append(names, f.Name+":"+f.Kind)
	}
	if strings.Join(names, " ") != "city:text nights:integer breakfast:boolean room:choice" {
		t.Errorf("fields = %v", names)
	}
	// A form missing what it needs isn't sent.
	if err := h.m.AnswerElicitation(id, e.RequestID, core.ElicitAccept, map[string]any{"city": "Porto"}); err == nil || !strings.Contains(err.Error(), "Room") {
		t.Errorf("an incomplete form: %v", err)
	}
	if len(s.View().Elicitations) != 1 {
		t.Fatal("a refused answer must leave the card")
	}
	if err := h.m.AnswerElicitation(id, e.RequestID, core.ElicitAccept, map[string]any{"city": "Porto", "nights": 3.0, "breakfast": true, "room": "double"}); err != nil {
		t.Fatal(err)
	}
	c := lastControl(h)
	content, _ := c["content"].(map[string]any)
	if c["request_id"] != e.RequestID || c["action"] != "accept" || content["city"] != "Porto" || content["nights"] != 3.0 || content["room"] != "double" {
		t.Errorf("sent %+v", c)
	}
	if vw := s.View(); len(vw.Elicitations) != 0 || vw.State == NeedsApproval {
		t.Errorf("after answering: %d cards, state %s", len(vw.Elicitations), vw.State)
	}
	if err := h.m.AnswerElicitation(id, e.RequestID, core.ElicitDecline, nil); err == nil {
		t.Error("answering twice should fail")
	}
	s.mu.Lock()
	p := h.rt.procs[0]
	s.mu.Unlock()
	_, _ = p.outW.Write(rest)
	pages := h.waitIdle(id)
	if got := pages[len(pages)-1]; got.Status != "done" {
		t.Errorf("the turn: %s", got.Status)
	}
}

// A link waits on its card too; accepted, it's answered with no content.
// Declining sends decline (fixtures mcp-elicit-url, mcp-elicit-decline).
func TestElicitationLinkAndDecline(t *testing.T) {
	h := newHarness(t, "mcp-elicit-url")
	id, s, _ := startElicit(t, h, "mcp-elicit-url")
	e := s.View().Elicitations[0]
	if e.Mode != core.ElicitURL || e.URL != "https://example.com/portal/confirm?booking=42" || len(e.Fields) != 0 {
		t.Fatalf("card %+v", e)
	}
	if err := h.m.AnswerElicitation(id, e.RequestID, core.ElicitAccept, map[string]any{"x": 1}); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h); c["action"] != "accept" || c["content"] != nil {
		t.Errorf("sent %+v", c)
	}

	h2 := newHarness(t, "mcp-elicit-decline")
	id2, s2, _ := startElicit(t, h2, "mcp-elicit-decline")
	if err := h2.m.AnswerElicitation(id2, s2.View().Elicitations[0].RequestID, core.ElicitDecline, nil); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h2); c["action"] != "decline" {
		t.Errorf("sent %+v", c)
	}
}

// Stopping the turn cancels what's waiting; so does going unattended, since
// nobody's there to answer (an unanswered request holds its call for good).
func TestElicitationStoppedOrAway(t *testing.T) {
	h := newHarness(t, "mcp-elicit-form")
	id, s, _ := startElicit(t, h, "mcp-elicit-form")
	if err := h.m.Interrupt(id); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h); c["action"] != "cancel" || len(s.View().Elicitations) != 0 {
		t.Errorf("after stopping: sent %+v, cards %d", c, len(s.View().Elicitations))
	}

	h2 := newHarness(t, "mcp-elicit-form")
	id2, s2, _ := startElicit(t, h2, "mcp-elicit-form")
	if _, err := h2.m.SetUnattended(id2, true); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h2); c["action"] != "cancel" || len(s2.View().Elicitations) != 0 {
		t.Errorf("going away: sent %+v, cards %d", c, len(s2.View().Elicitations))
	}
	// Away already: cancelled as it comes, no card.
	s2.mu.Lock()
	gen := s2.gen
	s2.mu.Unlock()
	s2.handle(gen, core.NewEvent(core.EvElicitationAsked, core.ElicitationAsked{RequestID: "e2", Server: "elicit", Mode: core.ElicitURL, URL: "https://example.com"}, nil))
	if c := lastControl(h2); c["request_id"] != "e2" || c["action"] != "cancel" || len(s2.View().Elicitations) != 0 {
		t.Errorf("while away: sent %+v", c)
	}
}

// What UNCLI can't show can only be declined: a form with a field it can't
// hold, a link that isn't a web address.
func TestElicitationUnreadable(t *testing.T) {
	h := newHarness(t, "mcp-elicit-form")
	id, s, _ := startElicit(t, h, "mcp-elicit-form")
	s.mu.Lock()
	gen := s.gen
	s.mu.Unlock()
	s.handle(gen, core.NewEvent(core.EvElicitationAsked, core.ElicitationAsked{RequestID: "e2", Mode: core.ElicitForm,
		Schema: []byte(`{"type":"object","properties":{"a":{"type":"object"}}}`)}, nil))
	s.handle(gen, core.NewEvent(core.EvElicitationAsked, core.ElicitationAsked{RequestID: "e3", Mode: core.ElicitURL, URL: "file:///C:/Windows/system32/calc.exe"}, nil))
	es := s.View().Elicitations
	if len(es) != 3 || es[1].Unreadable == "" || es[2].Unreadable == "" || es[2].URL != "" {
		t.Fatalf("cards %+v", es)
	}
	for _, rid := range []string{"e2", "e3"} {
		if err := h.m.AnswerElicitation(id, rid, core.ElicitAccept, nil); err == nil {
			t.Errorf("%s accepted", rid)
		}
		if err := h.m.AnswerElicitation(id, rid, core.ElicitDecline, nil); err != nil {
			t.Errorf("%s: %v", rid, err)
		}
	}
}

// A background task's tool asking as the turn ends keeps waiting, on the
// CLI's own page, as a background approval does.
func TestElicitationOutlivesItsTurn(t *testing.T) {
	h := newHarness(t, "single-turn")
	h.rt.turns = [][]byte{seg(toolUseLine("toolu_agent", "Agent", map[string]any{"description": "Book it", "run_in_background": true}))}
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	if err := h.m.Send(t.Context(), v.ID, "book in the background"); err != nil {
		t.Fatal(err)
	}
	s, _ := h.m.get(v.ID)
	waitUntil(t, "the turn's tool", func() bool { ps, _ := h.m.Pages(v.ID); return len(ps) == 1 && len(ps[0].Trace) == 1 })
	s.mu.Lock()
	gen := s.gen
	s.mu.Unlock()
	s.handle(gen, core.NewEvent(core.EvBackground, core.BackgroundTasks{Tasks: []core.BackgroundTask{{ID: "a1", Kind: "local_agent", Description: "Book it"}}}, nil))
	s.handle(gen, core.NewEvent(core.EvElicitationAsked, core.ElicitationAsked{RequestID: "e1", Server: "elicit", Mode: core.ElicitURL, URL: "https://example.com/confirm"}, nil))
	s.handle(gen, core.NewEvent(core.EvTurnResult, core.TurnResult{Text: "Started."}, nil))
	vw := s.View()
	pages, _ := h.m.Pages(v.ID)
	if len(vw.Elicitations) != 1 || vw.State != NeedsApproval || !vw.Busy || len(pages) != 2 || pages[1].Origin != OriginCLI {
		t.Fatalf("after the turn: %d cards, state %s, busy %v, %d pages", len(vw.Elicitations), vw.State, vw.Busy, len(pages))
	}
	if err := h.m.AnswerElicitation(v.ID, "e1", core.ElicitAccept, nil); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h); c["request_id"] != "e1" || c["action"] != "accept" {
		t.Errorf("sent %+v", c)
	}
}

// procOf is the session's CLI process, to write the rest of a turn to.
func procOf(s *Session) *fakeProc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proc.(*fakeProc)
}

// An accepted link waits, asking nothing, until its server says the user
// finished there; dismissing a link cancels it (fixture mcp-elicit-complete).
func TestElicitationLinkWaitsUntilDone(t *testing.T) {
	h := newHarness(t, "mcp-elicit-complete")
	id, s, rest := startElicit(t, h, "mcp-elicit-complete")
	e := s.View().Elicitations[0]
	if err := h.m.AnswerElicitation(id, e.RequestID, core.ElicitAccept, nil); err != nil {
		t.Fatal(err)
	}
	vw := s.View()
	if len(vw.Elicitations) != 1 || !vw.Elicitations[0].Waiting || vw.State == NeedsApproval {
		t.Fatalf("after Open link: %+v, state %s", vw.Elicitations, vw.State)
	}
	if err := h.m.AnswerElicitation(id, e.RequestID, core.ElicitDecline, nil); err == nil {
		t.Error("a link accepted can't be answered again")
	}
	// Up to the server's word that the user is done, before the call ends.
	lines := bytes.SplitAfter(rest, []byte("\n"))
	cut := slices.IndexFunc(lines, func(l []byte) bool { return bytes.Contains(l, []byte(`"elicitation_complete"`)) }) + 1
	if cut == 0 {
		t.Fatal("the fixture has no elicitation_complete")
	}
	_, _ = procOf(s).outW.Write(bytes.Join(lines[:cut], nil))
	waitUntil(t, "the link's card going", func() bool { return len(s.View().Elicitations) == 0 })
	_, _ = procOf(s).outW.Write(bytes.Join(lines[cut:], nil))
	h.waitIdle(id)

	// Dismissed: cancel.
	h2 := newHarness(t, "mcp-elicit-url")
	id2, s2, _ := startElicit(t, h2, "mcp-elicit-url")
	if err := h2.m.AnswerElicitation(id2, s2.View().Elicitations[0].RequestID, core.ElicitCancel, nil); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h2); c["action"] != "cancel" || len(s2.View().Elicitations) != 0 {
		t.Errorf("dismissed: sent %+v", c)
	}
}

// An accepted link whose call ends without the server's word goes with it.
func TestElicitationLinkGoesWithItsCall(t *testing.T) {
	h := newHarness(t, "mcp-elicit-url")
	id, s, rest := startElicit(t, h, "mcp-elicit-url")
	if err := h.m.AnswerElicitation(id, s.View().Elicitations[0].RequestID, core.ElicitAccept, nil); err != nil {
		t.Fatal(err)
	}
	if es := s.View().Elicitations; len(es) != 1 || !es[0].Waiting {
		t.Fatalf("after Open link: %+v", es)
	}
	_, _ = procOf(s).outW.Write(rest)
	h.waitIdle(id)
	if es := s.View().Elicitations; len(es) != 0 {
		t.Errorf("after its call: %+v", es)
	}
}

// A request the CLI withdraws (its server cancelled it, or its call ended)
// loses its card, unanswered, and the session goes back to work (fixtures
// mcp-elicit-decided, mcp-elicit-ends). An approval it withdraws goes too.
func TestElicitationWithdrawn(t *testing.T) {
	for _, name := range []string{"mcp-elicit-decided", "mcp-elicit-ends"} {
		h := newHarness(t, name)
		id, s, rest := startElicit(t, h, name)
		lines := bytes.SplitAfter(rest, []byte("\n"))
		cut := slices.IndexFunc(lines, func(l []byte) bool { return bytes.Contains(l, []byte(`"control_cancel_request"`)) }) + 1
		if cut == 0 {
			t.Fatalf("%s has no control_cancel_request", name)
		}
		_, _ = procOf(s).outW.Write(bytes.Join(lines[:cut], nil))
		waitUntil(t, name+": the card going", func() bool { return len(s.View().Elicitations) == 0 })
		if st := s.View().State; st == NeedsApproval {
			t.Errorf("%s: still %s", name, st)
		}
		_, _ = procOf(s).outW.Write(bytes.Join(lines[cut:], nil))
		h.waitIdle(id)
		for _, l := range h.rt.lines() {
			if strings.Contains(l, `"action"`) {
				t.Errorf("%s: answered a withdrawn request: %s", name, l)
			}
		}
	}

	h := newHarness(t, "single-turn")
	h.rt.turns = [][]byte{seg(toolUseLine("toolu_push", "Bash", map[string]any{"command": "git push"}))}
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	_ = h.m.Send(t.Context(), v.ID, "push")
	s, _ := h.m.get(v.ID)
	waitUntil(t, "the tool", func() bool { ps, _ := h.m.Pages(v.ID); return len(ps) == 1 && len(ps[0].Trace) == 1 })
	s.mu.Lock()
	gen := s.gen
	s.mu.Unlock()
	s.handle(gen, core.NewEvent(core.EvApprovalAsked, core.ApprovalAsked{RequestID: "r1", Tool: "Bash", ToolUseID: "toolu_push",
		Input: json.RawMessage(`{"command":"git push"}`), Action: core.ToolAction{Kind: core.ActShell, Tool: "Bash", Command: "git push"}}, nil))
	if len(s.View().Approvals) != 1 {
		t.Fatal("no card")
	}
	s.handle(gen, core.NewEvent(core.EvRequestWithdrawn, core.RequestWithdrawn{RequestID: "r1"}, nil))
	if vw := s.View(); len(vw.Approvals) != 0 || vw.State == NeedsApproval {
		t.Errorf("after withdrawing: %d cards, state %s", len(vw.Approvals), vw.State)
	}
}

// A server's request is the user's to answer at every prompt level, Never
// included: it isn't a tool use for the rules to settle.
func TestElicitationAsksEvenUnderNever(t *testing.T) {
	h := newHarness(t, "mcp-elicit-form")
	lines := bytes.SplitAfter(h.rt.turns[0], []byte("\n"))
	cut := slices.IndexFunc(lines, func(l []byte) bool { return bytes.Contains(l, []byte(`"subtype":"elicitation"`)) }) + 1
	h.rt.turns[0] = bytes.Join(lines[:cut], nil)
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	if _, err := h.m.SetMode(v.ID, ModeNever); err != nil {
		t.Fatal(err)
	}
	if err := h.m.Send(context.Background(), v.ID, "go"); err != nil {
		t.Fatal(err)
	}
	s, _ := h.m.get(v.ID)
	waitUntil(t, "the card", func() bool { return len(s.View().Elicitations) == 1 })
	if st := s.View().State; st != NeedsApproval {
		t.Errorf("state %s", st)
	}
	for _, l := range h.rt.lines() {
		if strings.Contains(l, `"action"`) {
			t.Errorf("answered without the user: %s", l)
		}
	}
}

// A server's name as its tools carry it, to find the call asking.
func TestMCPName(t *testing.T) {
	for in, want := range map[string]string{"arc-tm1": "arc-tm1", "elicit": "elicit", "my server.x": "my_server_x"} {
		if got := mcpName(in); got != want {
			t.Errorf("mcpName(%q) = %q, want %q", in, got, want)
		}
	}
}
