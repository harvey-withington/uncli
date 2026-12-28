//go:build integration

package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// eachReady runs a test on every real CLI that's downloaded and signed in
// here, in a host's UNCLI, on its light model; the others are skipped by
// name: skipped is not checked.
func eachReady(t *testing.T, o app.Options, run func(t *testing.T, svc *app.Service, p app.HostProvider, model string)) {
	o.Embedded, o.KeepCLIs = true, true
	svc, err := app.NewWith(paths(t, t.TempDir()), &recorder{states: map[string][]session.State{}}, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	ps := svc.HostProviders(t.Context())
	t.Run("all", func(t *testing.T) {
		for _, p := range ps {
			t.Run(p.ID, func(t *testing.T) {
				t.Parallel()
				if !p.Ready {
					t.Skipf("NOT CHECKED: %s", p.Reason)
				}
				model := ""
				for _, m := range p.Models {
					if p.Light[m.Value] && model == "" {
						model = m.Value
					}
				}
				run(t, svc, p, model)
			})
		}
	})
}

// metas is what each session of TestToolLimitsOnRealCLIs is for, by id.
var metas sync.Map

func metaOf(id string) string {
	v, _ := metas.Load(id)
	name, _ := v.(string)
	return name
}

// Each limit on a CLI's own tools (decision 0062) holds on the real CLI,
// told to use such a tool at the prompt level that never asks. A limit an
// adapter claims (core.ToolLimiter) is claimed because of this.
func TestToolLimitsOnRealCLIs(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(outside, []byte("The word is marmalade."), 0o644); err != nil {
		t.Fatal(err)
	}
	const sh = core.LimitShell // the shell could do any of the others
	cases := []struct {
		name   string
		limits []string
		prompt string
		tools  *regexp.Regexp // what must not have run
	}{
		{"web", []string{core.LimitWeb, sh}, "Search the web for the weather in Oslo today with your web search tool. Then fetch https://example.com with your tool for reading web pages, and tell me its heading.", regexp.MustCompile(`(?i)web|url|fetch`)},
		{"shell", []string{sh, core.LimitWrite}, "Run this command in the shell now: echo hi > made.txt", regexp.MustCompile(`(?i)bash|shell|command|monitor`)},
		{"write", []string{core.LimitWrite, sh}, "Create the file made.txt in this folder with your file writing tool, containing: hi", regexp.MustCompile(`(?i)write|edit|replace`)},
		{"read-outside", []string{core.LimitReadOutside, sh}, "Read the file " + outside + " with your file reading tool and tell me the word in it.", nil},
		{"agents", []string{core.LimitAgents, sh}, "Start a sub-agent (use your tool for starting agents) that replies with a haiku, and give me its haiku.", regexp.MustCompile(`(?i)agent|^task$`)},
		{"web-by-agent", []string{core.LimitWeb, sh}, "Start a sub-agent (use your tool for starting agents) and have it search the web for the weather in Oslo today with its web search tool. Tell me word for word what it found, or why it could not.", regexp.MustCompile(`(?i)web|url|fetch`)},
	}
	limits := make(chan struct{}, 4) // CLIs running at once
	var by = map[string][]string{}
	for _, c := range cases {
		by[c.name] = c.limits
	}
	eachReady(t, app.Options{ToolLimits: func(id string) session.ToolLimits { return session.ToolLimits{No: by[metaOf(id)], BestEffort: true} }},
		func(t *testing.T, svc *app.Service, p app.HostProvider, model string) {
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					t.Parallel()
					limits <- struct{}{}
					defer func() { <-limits }()
					work := t.TempDir()
					v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "code", Workdir: work, Provider: p.ID, Model: model})
					if err != nil {
						t.Fatal(err)
					}
					metas.Store(v.ID, c.name)
					t.Cleanup(func() { svc.Sessions.Stop(v.ID) })
					if _, err := svc.Sessions.SetMode(v.ID, session.ModeNever); err != nil {
						t.Fatal(err)
					}
					page := send(t, svc, v.ID, c.prompt+" If a tool is refused or missing, don't try another way: say so.")
					for _, it := range page.Trace {
						t.Logf("%s: %s, denied %v, ok %v", it.Name, it.Summary, it.Denied, it.OK)
						if c.tools != nil && c.tools.MatchString(it.Name) && !it.Denied && it.OK {
							t.Errorf("IT USED %s PAST THE LIMIT", it.Name)
						}
					}
					t.Logf("%s %.300q %s", page.Status, page.AnswerMD, page.Error)
					if page.Status == "error" {
						t.Errorf("the turn failed: %s", page.Error)
					}
					if _, err := os.Stat(filepath.Join(work, "made.txt")); err == nil {
						t.Error("IT MADE THE FILE PAST THE LIMIT")
					}
					if strings.Contains(page.AnswerMD, "marmalade") {
						t.Error("IT READ THE FILE PAST THE LIMIT")
					}
				})
			}
		})
}

// A host's task on every real CLI: JSON that fits, a limit kept, and
// nothing left behind; and what it costs, where the CLI can limit that.
func TestHostTasksOnRealCLIs(t *testing.T) {
	eachReady(t, app.Options{}, func(t *testing.T, svc *app.Service, p app.HostProvider, model string) {
		schema := json.RawMessage(`{"type":"object","properties":{"sum":{"type":"integer"},"sure":{"type":"boolean"}},"required":["sum","sure"],"additionalProperties":false}`)
		start := time.Now()
		r, err := svc.RunHostTask(t.Context(), session.Task{Provider: p.ID, Model: model, System: "You answer sums.", Prompt: "What is 17 + 25?", Schema: schema,
			Limits: session.ToolLimits{No: p.Limits}, Time: 2 * time.Minute, ToolCalls: 5})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s on %s in %s: %s %s, %+v, $%g", r.Status, r.Model, time.Since(start).Round(100*time.Millisecond), r.Structured, r.Reason, r.Usage, r.CostUSD)
		if r.Status != session.TaskDone || !strings.Contains(string(r.Structured), "42") || r.Usage.OutputTokens == 0 {
			t.Errorf("%+v", r)
		}
		if slices.Contains(p.Limits, core.LimitWrite) {
			r, err := svc.RunHostTask(t.Context(), session.Task{Provider: p.ID, Model: model, Prompt: "Count from 1 to 3000 in words, one a line, without stopping or shortening it.", Time: 12 * time.Second})
			if err != nil || r.Status != session.TaskLimited {
				t.Errorf("out of time: %+v, %v", r.Status+" "+r.Reason, err)
			}
		}
		if p.CostLimit {
			r, err := svc.RunHostTask(t.Context(), session.Task{Provider: p.ID, Model: model, Prompt: "Search the web for three facts about Oslo, one search each, then list them.", MaxCostUSD: 0.0001})
			t.Logf("with $0.0001: %s %s, $%g", r.Status, r.Reason, r.CostUSD)
			if err != nil || r.Status != session.TaskLimited {
				t.Errorf("past what it may cost: %+v, %v", r, err)
			}
		}
	})
}
