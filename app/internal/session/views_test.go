package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/store"
)

// recordedAnswer is the fixture's answer to the request it recorded with
// id, for the CLI to give under the id the session used.
func recordedAnswer(t *testing.T, fixture, id, as string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtures, fixture+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, `{"type":"control_response"`) && strings.Contains(l, `"request_id":"`+id+`"`) {
			return strings.Replace(l, `"request_id":"`+id+`"`, `"request_id":"view.`+as+`"`, 1) + "\n"
		}
	}
	t.Fatalf("%s has no answer to %s", fixture, id)
	return ""
}

// answerView waits for the session to send a view request of the subtype,
// and answers it with the fixture's answer to recorded.
func answerView(t *testing.T, h *harness, s *Session, subtype, recorded string) map[string]any {
	t.Helper()
	var req map[string]any
	waitUntil(t, subtype, func() bool {
		for _, l := range h.rt.lines() {
			if strings.Contains(l, `"subtype":"`+subtype+`"`) && strings.Contains(l, `"view.`) {
				_ = json.Unmarshal([]byte(l), &req)
				return true
			}
		}
		return false
	})
	id := strings.TrimPrefix(req["request_id"].(string), "view.")
	_, _ = procOf(s).outW.Write([]byte(recordedAnswer(t, "mcp-apps-view", recorded, id)))
	r, _ := req["request"].(map[string]any)
	return r
}

func viewItem(pages []store.Page) *store.TraceItem {
	for _, p := range pages {
		for i := range p.Trace {
			if p.Trace[i].Name == "mcp__apps__weather" {
				return &p.Trace[i]
			}
		}
	}
	return nil
}

// A tool with a view gets it on its trace item, with its arguments and
// whole result; the CLI was told UNCLI shows views; the view is read and
// calls its server's tool through the CLI (fixture mcp-apps-view).
func TestToolView(t *testing.T) {
	h := newHarness(t, "mcp-apps-view")
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	pages := h.send(v.ID, "weather in Porto")
	if env := h.rt.starts[0].Env; env["CLAUDE_CODE_MCP_APPS_HOST"] != "1" {
		t.Errorf("env = %v", env)
	}
	it := viewItem(pages)
	if it == nil || it.View == nil {
		t.Fatalf("no view on the weather call: %+v", it)
	}
	if it.View.Server != "apps" || it.View.URI != "ui://apps/weather" || !strings.Contains(string(it.View.Input), "Porto") || !strings.Contains(string(it.View.Result), `"structuredContent"`) {
		t.Errorf("view = %+v (input %s, result %s)", it.View, it.View.Input, it.View.Result)
	}
	s, _ := h.m.get(v.ID)

	done := make(chan error, 1)
	var got json.RawMessage
	go func() {
		var err error
		got, err = h.m.ReadView(context.Background(), v.ID, "apps", "ui://apps/weather")
		done <- err
	}()
	if r := answerView(t, h, s, "mcp_read_resource", "view.read"); r["uri"] != "ui://apps/weather" || r["serverName"] != "apps" {
		t.Errorf("read = %v", r)
	}
	if err := <-done; err != nil || !strings.Contains(string(got), "text/html;profile=mcp-app") {
		t.Fatalf("read: %s, %v", got, err)
	}

	go func() {
		var err error
		got, err = h.m.CallViewTool(context.Background(), v.ID, "apps", "refresh", json.RawMessage(`{"city":"Porto"}`))
		done <- err
	}()
	if r := answerView(t, h, s, "mcp_call", "view.call"); r["tool"] != "mcp__apps__refresh" || r["check_permissions"] != true {
		t.Errorf("call = %v", r)
	}
	if err := <-done; err != nil || !strings.Contains(string(got), `"refreshed":true`) {
		t.Fatalf("call: %s, %v", got, err)
	}

	// Only the view's own server's tools, by their names there.
	for _, c := range [][2]string{{"apps", "nope"}, {"other", "refresh"}, {"apps", "mcp__apps__refresh"}} {
		if _, err := h.m.CallViewTool(context.Background(), v.ID, c[0], c[1], nil); err == nil {
			t.Errorf("%s/%s was called", c[0], c[1])
		}
	}
	if _, err := h.m.ReadView(context.Background(), v.ID, "apps", "https://example.com/"); err == nil {
		t.Error("a non-ui:// resource was read")
	}

	// A request waiting when the CLI stops fails at once.
	go func() {
		_, err := h.m.ReadView(context.Background(), v.ID, "apps", "ui://apps/weather")
		done <- err
	}()
	waitUntil(t, "a second read", func() bool {
		n := 0
		for _, l := range h.rt.lines() {
			if strings.Contains(l, `"mcp_read_resource"`) {
				n++
			}
		}
		return n == 2
	})
	s.stop()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a read the CLI never answered succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a read waited on a stopped CLI")
	}
}

// Turned off, the CLI isn't told, tool calls carry no view, and views
// can't be read.
func TestToolViewOff(t *testing.T) {
	h := newHarness(t, "mcp-apps-view")
	h.m.d.MCPApps = func() bool { return false }
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	pages := h.send(v.ID, "weather in Porto")
	if _, on := h.rt.starts[0].Env["CLAUDE_CODE_MCP_APPS_HOST"]; on {
		t.Errorf("env = %v", h.rt.starts[0].Env)
	}
	if it := viewItem(pages); it == nil || it.View != nil {
		t.Errorf("the weather call = %+v", it)
	}
	if _, err := h.m.ReadView(context.Background(), v.ID, "apps", "ui://apps/weather"); err != errViewsOff {
		t.Errorf("read = %v", err)
	}
}

// What a view asks the model to know goes with the next turn, once; a
// view's newer word replaces its older, and empty text forgets it.
func TestViewContext(t *testing.T) {
	h := newHarness(t, "mcp-apps-view")
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	s, _ := h.m.get(v.ID)
	_ = h.m.SetViewContext(v.ID, "t1", "apps", "Porto, 18°C")
	_ = h.m.SetViewContext(v.ID, "t1", "apps", "Porto, 19°C")
	_ = h.m.SetViewContext(v.ID, "t2", "apps", "Oslo")
	_ = h.m.SetViewContext(v.ID, "t2", "apps", " ")
	s.mu.Lock()
	got := s.viewDirectivesLocked()
	again := s.viewDirectivesLocked()
	s.mu.Unlock()
	if len(got) != 1 || !strings.Contains(got[0], "Porto, 19°C") || !strings.Contains(got[0], "apps") || len(again) != 0 {
		t.Errorf("directives = %q, then %q", got, again)
	}
}

// A view's call the CLI asks about comes between turns: its card waits
// for the user like any other, the session in Needs approval, then back to
// Idle once answered. With no view's call waiting, a request between turns
// is still refused (fixture mcp-apps-view).
func TestViewCallAsks(t *testing.T) {
	h := newHarness(t, "mcp-apps-view")
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	h.send(v.ID, "weather in Porto")
	s, _ := h.m.get(v.ID)
	// A tool that changes things, so the call needs the user.
	s.mu.Lock()
	refresh := s.hints["mcp__apps__refresh"]
	refresh.ReadOnly, refresh.Destructive = false, true
	s.hints["mcp__apps__refresh"] = refresh
	s.mu.Unlock()
	b, _ := os.ReadFile(filepath.Join(fixtures, "mcp-apps-view.jsonl"))
	var ask string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, `"can_use_tool"`) {
			ask = l + "\n"
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := h.m.CallViewTool(context.Background(), v.ID, "apps", "refresh", json.RawMessage(`{"city":"Porto"}`))
		done <- err
	}()
	waitUntil(t, "the call", func() bool {
		for _, l := range h.rt.lines() {
			if strings.Contains(l, `"mcp_call"`) {
				return true
			}
		}
		return false
	})
	_, _ = procOf(s).outW.Write([]byte(ask))
	waitUntil(t, "its card", func() bool { return len(s.View().Approvals) == 1 })
	vw := s.View()
	if vw.State != NeedsApproval || vw.Approvals[0].Tool != "mcp__apps__refresh" {
		t.Fatalf("state %s, card %+v", vw.State, vw.Approvals[0])
	}
	if err := h.m.Answer(v.ID, vw.Approvals[0].RequestID, "allow", ""); err != nil {
		t.Fatal(err)
	}
	if c := lastControl(h); c["behavior"] != "allow" {
		t.Errorf("answered %v", c)
	}
	if st := s.View().State; st != Idle {
		t.Errorf("after answering: %s", st)
	}
	answerView(t, h, s, "mcp_call", "view.call")
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	// No view's call waits now: the same request is refused.
	_, _ = procOf(s).outW.Write([]byte(ask))
	waitUntil(t, "the refusal", func() bool { c := lastControl(h); return c["behavior"] == "deny" })
	if len(s.View().Approvals) != 0 {
		t.Error("a request with no turn and no view's call got a card")
	}
}
