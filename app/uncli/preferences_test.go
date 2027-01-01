package uncli

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// With nothing said, a host has UNCLI's defaults, but for quick tasks: they
// follow the session.
func TestPreferencesLeftOut(t *testing.T) {
	c := start(t, Options{})
	want := Preferences{UnknownCommands: CommandsJudged, PromptCache: CacheAuto, AutoSummary: SummaryOff,
		SmartBookmark: SmartBookmark{Kinds: []string{"steps", "commands", "tables", "explainer"}}}
	if got := c.Preferences(); !reflect.DeepEqual(got, want) {
		t.Errorf("preferences = %+v", got)
	}
}

func TestPreferencesFromTheHost(t *testing.T) {
	all := Preferences{
		QuickTasks:      ModelChoice{Provider: "antigravity", Model: "m"},
		Decisions:       DecisionService{Endpoint: "http://127.0.0.1:9", Model: "kev", Version: "1", Key: "sk", LocalOnly: true, Threshold: 0.8},
		UnknownCommands: CommandsAsked, PromptCache: CacheLong, AutoSummary: SummaryAlways,
		SmartBookmark: SmartBookmark{On: true, Kinds: []string{"code"}}, NoMCPApps: true, NeverAllowsWaiting: true,
	}
	c := start(t, Options{Preferences: all})
	if got := c.Preferences(); !reflect.DeepEqual(got, all) {
		t.Errorf("started with %+v", got)
	}

	// Changing one while it runs, as a host's settings would.
	p := c.Preferences()
	p.PromptCache = CacheShort
	if err := c.SetPreferences(p); err != nil {
		t.Fatal(err)
	}
	if got := c.Preferences(); got.PromptCache != CacheShort || got.Decisions.Key != "sk" {
		t.Errorf("changed to %+v", got)
	}
	p.UnknownCommands = "whatever"
	if err := c.SetPreferences(p); err == nil || c.Preferences().UnknownCommands != CommandsAsked {
		t.Errorf("a value it doesn't know: %v, %+v", err, c.Preferences())
	}

	// A page sees them, less the key, and still can't change them.
	srv := httptest.NewServer(c.Handler())
	defer srv.Close()
	boot := rpc(t, srv.URL, "", nil, "Bootstrap")
	var b struct {
		Preferences struct {
			PromptCache   string         `json:"promptCache"`
			DecisionModel map[string]any `json:"decisionModel"`
		} `json:"preferences"`
	}
	if err := json.Unmarshal(boot.Result, &b); err != nil || b.Preferences.PromptCache != CacheShort {
		t.Errorf("the page has %+v (%v)", b, err)
	}
	for k, v := range b.Preferences.DecisionModel {
		if v == "sk" {
			t.Errorf("the page has the key, as %s", k)
		}
	}
	for _, m := range []string{"SetPreferences", "SetAutoSummary", "SetSmartBookmark", "SetResumeCutOff", "SetDecisionKey", "SetProviderVersion"} {
		if r := rpc(t, srv.URL, "", nil, m); r.Error == nil {
			t.Errorf("a page called %s", m)
		}
	}
}

// Start says what's wrong with a preference, and frees the folder.
func TestStartWithAPreferenceItDoesntKnow(t *testing.T) {
	dir := t.TempDir()
	if _, err := Start(Options{DataDir: dir, Preferences: Preferences{AutoSummary: "sometimes"}}); err == nil {
		t.Fatal("started")
	}
	start(t, Options{DataDir: dir})
}

func TestProvidersSayWhichModelsAreLight(t *testing.T) {
	c := start(t, Options{})
	p := c.Providers(context.Background())[0]
	light := map[string]bool{}
	for _, m := range p.Models {
		light[m.ID] = m.Light
	}
	if !light["haiku"] || light["sonnet"] || light["opus"] {
		t.Errorf("light = %v", light)
	}
	if !p.HostTools || p.Version == "" || p.Updating {
		t.Errorf("provider = %+v", p)
	}
}

func TestBusy(t *testing.T) {
	c := start(t, Options{})
	if _, err := c.svc.Sessions.CreateWith(session.NewSession{Profile: "chat"}); err != nil {
		t.Fatal(err)
	}
	if got := c.Busy(); got == nil || len(got) != 0 {
		t.Errorf("an idle session is busy: %+v", got)
	}
	shell := []core.BackgroundTask{{}}
	for _, tc := range []struct {
		name string
		v    session.View
		want BusyState
	}{
		{"idle", session.View{Running: true}, ""},
		{"a turn", session.View{Running: true, Busy: true, Background: shell}, Working},
		{"an approval", session.View{Busy: true, Approvals: []session.Approval{{Judging: true}, {}}}, Waiting},
		{"one the model is judging", session.View{Busy: true, Approvals: []session.Approval{{Judging: true}}}, Working},
		{"an MCP server's request", session.View{Busy: true, Elicitations: []session.Elicitation{{}}}, Waiting},
		{"a command left running", session.View{Running: true, Background: shell}, Background},
		{"one whose CLI has stopped", session.View{Background: shell}, ""},
	} {
		if got := busyState(tc.v); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBookmarkKindsAreTheHostsToChange(t *testing.T) {
	BookmarkKinds()[0] = "changed"
	if slices.Contains(BookmarkKinds(), "changed") {
		t.Error("a host changed UNCLI's list")
	}
}
