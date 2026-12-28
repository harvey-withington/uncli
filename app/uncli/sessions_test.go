package uncli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// A host finds the chats it made for something, after a restart too, and
// deletes one.
func TestSessionsByWhatTheyreFor(t *testing.T) {
	dir := t.TempDir()
	c := start(t, Options{DataDir: dir})
	var ids []string
	for _, meta := range []string{"card:42", "card:4", "card:42", ""} {
		v, err := c.svc.Sessions.CreateWith(session.NewSession{Profile: "chat", Meta: meta, Title: "t " + meta})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, v.ID)
	}
	c.Close()
	c = start(t, Options{DataDir: dir})
	if got := c.SessionMeta(ids[0]); got != "card:42" {
		t.Errorf("after a restart its meta is %q", got)
	}
	of := func(f SessionFilter) []string {
		out := []string{}
		for _, s := range c.Sessions(f) {
			out = append(out, s.ID)
		}
		slices.Sort(out)
		return out
	}
	want := []string{ids[0], ids[2]}
	slices.Sort(want)
	if got := of(SessionFilter{Meta: "card:42"}); !slices.Equal(got, want) {
		t.Errorf("card:42's = %q, want %q", got, want)
	}
	if got := of(SessionFilter{}); len(got) != 4 {
		t.Errorf("all = %q", got)
	}
	if got := of(SessionFilter{Meta: "card:9"}); got == nil || len(got) != 0 {
		t.Errorf("none = %#v", got)
	}
	s := c.Sessions(SessionFilter{Meta: "card:4"})[0]
	if s.Title != "t card:4" || s.Provider != "claude" || s.Created.IsZero() || !s.LastMessage.IsZero() || s.Busy || s.Archived {
		t.Errorf("%+v", s)
	}
	if err := c.DeleteSession(context.Background(), ids[0]); err != nil {
		t.Fatal(err)
	}
	if got := of(SessionFilter{Meta: "card:42"}); !slices.Equal(got, ids[2:3]) {
		t.Errorf("after deleting = %q", got)
	}
	if err := c.DeleteSession(context.Background(), ids[0]); err == nil {
		t.Error("deleting it twice says nothing")
	}
}

func TestATurnsEnd(t *testing.T) {
	if onTurnEnd(nil) != nil {
		t.Error("a host that doesn't ask is told")
	}
	var got []Turn
	f := onTurnEnd(func(t Turn) { got = append(got, t) })
	page := store.Page{SessionID: "s1", RanOn: "claude-haiku-5-5", Status: "done", InputTokens: 1, OutputTokens: 2, CacheRead: 3, CacheWrite: 4, CostUSD: 0.5, StartedAt: 1000, FinishedAt: 3000}
	for _, status := range []string{"done", "interrupted", "error"} {
		page.Status = status
		f(app.TurnEnd{Session: store.Session{ID: "s1", Meta: "card:42", Adapter: "claude"}, Page: page})
	}
	want := Turn{Session: "s1", Meta: "card:42", Provider: "claude", Model: "claude-haiku-5-5", Status: TurnDone,
		Usage: Usage{InputTokens: 1, OutputTokens: 2, CacheRead: 3, CacheWrite: 4, CostUSD: 0.5}, Started: time.UnixMilli(1000), Ended: time.UnixMilli(3000)}
	if len(got) != 3 || got[0] != want || got[1].Status != TurnStopped || got[2].Status != TurnFailed {
		t.Errorf("%+v", got)
	}
}

// What a task needs that this UNCLI can't give is an error at once.
func TestATaskThatCantStart(t *testing.T) {
	c := start(t, Options{})
	for provider, want := range map[string]string{"": "Claude Code isn't installed", "nope": `no AI provider "nope"`} {
		if _, err := c.RunTask(context.Background(), Task{Provider: provider, Prompt: "hi"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("on %q: %v", provider, err)
		}
	}
}

func TestProvidersSayWhichLimitsTheyKeep(t *testing.T) {
	all := []ToolKind{ToolWeb, ToolShell, ToolWrite, ToolReadOutside, ToolAgents}
	for _, p := range start(t, Options{}).Providers(context.Background()) {
		for _, k := range all {
			if !slices.Contains(p.CanLimit, k) {
				t.Errorf("%s isn't said to keep a limit on %s", p.ID, k)
			}
		}
		if p.CostLimit != (p.ID == "claude") {
			t.Errorf("%s: a limit on cost %v", p.ID, p.CostLimit)
		}
	}
}

func TestTheHostsLimitsReachTheSession(t *testing.T) {
	if toolLimits(nil) != nil {
		t.Error("no limits of the host's, yet it's asked")
	}
	got := toolLimits(func(id string) ToolLimits { return ToolLimits{No: []ToolKind{ToolWeb, ToolKind(id)}, BestEffort: true} })("shell")
	if !got.BestEffort || !slices.Equal(got.No, []string{"web", "shell"}) {
		t.Errorf("%+v", got)
	}
}

func TestTheComputersNameReachesThePage(t *testing.T) {
	c := start(t, Options{ComputerName: "Home server"})
	srv := httptest.NewServer(c.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/rpc", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"Bootstrap","params":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct{ Result struct{ ComputerName string } }
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Result.ComputerName != "Home server" {
		t.Errorf("%+v, %v", r, err)
	}
}
