package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// everyTask runs a task on each provider, and checks nothing of it is left.
func everyTask(t *testing.T, task Task, check func(t *testing.T, c *conversation, r TaskResult)) {
	everyone(t, func(t *testing.T, c *conversation) {
		sink := c.m.d.Sink.(*recSink)
		sink.mu.Lock()
		heard := len(sink.events) + len(sink.states)
		sink.mu.Unlock()
		v, _ := c.m.View(c.id)
		task := task
		task.Provider, task.Meta = v.Adapter, "card:42"
		var asked []string
		c.m.d.HostMCP = func(id string) HostServers {
			asked = append(asked, c.m.Meta(id))
			return HostServers{Config: []string{boardServer}, Names: []string{"hostboard"}}
		}
		r, err := c.m.RunTask(t.Context(), task)
		if err != nil {
			t.Fatal(err)
		}
		check(t, c, r)
		if (len(asked) > 0) != task.HostTools || task.HostTools && asked[0] != "card:42" {
			t.Errorf("host tools %v, asked for %v", task.HostTools, asked)
		}
		if len(c.m.Tasks()) != 0 || len(c.m.List()) != 1 {
			t.Errorf("left running: %d tasks, %d sessions", len(c.m.Tasks()), len(c.m.List()))
		}
		if left, _ := os.ReadDir(filepath.Join(c.m.d.ScratchDir, tasksFolder)); len(left) != 0 {
			t.Errorf("left on disk: %v", left)
		}
		if all, _ := c.m.d.Store.ListSessions(); len(all) != 1 {
			t.Errorf("%d sessions saved", len(all))
		}
		sink.mu.Lock()
		if n := len(sink.events) + len(sink.states) - heard; n != 0 {
			t.Errorf("the pages heard %d things of a task", n)
		}
		sink.mu.Unlock()
	})
}

func TestEveryProviderRunsATask(t *testing.T) {
	everyTask(t, Task{System: "You are a poet of few words.", Prompt: "hi"}, func(t *testing.T, c *conversation, r TaskResult) {
		if r.Status != TaskDone || r.Answer != "Hello!" || r.Model == "" {
			t.Errorf("%+v", r)
		}
		if !c.reached("a poet of few words") {
			t.Error("its instructions never reached the CLI")
		}
		if c.reached("hostboard") {
			t.Error("it was given the host's servers unasked")
		}
	})
}

func TestEveryProviderTaskWithHostTools(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		v, _ := c.m.View(c.id)
		s, _ := c.m.get(c.id)
		r, err := c.m.RunTask(t.Context(), Task{Provider: v.Adapter, Prompt: "hi", HostTools: true})
		if !s.ad().Capabilities().HostTools {
			if err == nil {
				t.Error("it ran without the tools it was to have")
			}
			return
		}
		if err != nil || r.Status != TaskDone || !strings.Contains(sentOrStarted(c), "hostboard") && !c.reached("hostboard") {
			// The Antigravity CLI's are in the task's own state folder, gone by now.
			if f, ok := s.ad().(core.Forgetter); !ok || f == nil || err != nil || r.Status != TaskDone {
				t.Errorf("%+v, %v", r, err)
			}
		}
	})
}

func sentOrStarted(c *conversation) string {
	var b strings.Builder
	for _, s := range c.cli.started() {
		b.WriteString(strings.Join(s.Args, "\n"))
	}
	return b.String() + c.cli.sentAll()
}

// JSON that doesn't fit is sent back once, with what's wrong.
func TestEveryProviderTaskFitsItsSchema(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"sum":{"type":"integer"}},"required":["sum"]}`)
	everyTask(t, Task{Prompt: "the sum", Schema: schema}, func(t *testing.T, c *conversation, r TaskResult) {
		if r.Status != TaskDone || string(r.Structured) != `{"sum":42}` {
			t.Errorf("%+v %s", r, r.Structured)
		}
		if !strings.Contains(sentOrStarted(c), `must be of type integer`) {
			t.Error("it wasn't told what was wrong")
		}
	})
}

func TestEveryProviderTaskThatNeverFits(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","required":["total"]}`)
	everyTask(t, Task{Prompt: "hi", Schema: schema}, func(t *testing.T, _ *conversation, r TaskResult) {
		if r.Status != TaskFailed || r.Reason == "" || r.Answer != "Hello!" || r.Structured != nil {
			t.Errorf("%+v", r)
		}
	})
}

func TestEveryProviderTaskOutOfTime(t *testing.T) {
	everyTask(t, Task{Prompt: "slow one", Limits: ToolLimits{}, Time: 700 * time.Millisecond}, func(t *testing.T, _ *conversation, r TaskResult) {
		if r.Status != TaskLimited || !strings.Contains(r.Reason, "700ms") {
			t.Errorf("%+v", r)
		}
	})
}

func TestEveryProviderTaskPastItsToolCalls(t *testing.T) {
	everyTask(t, Task{Prompt: "endless", ToolCalls: 3}, func(t *testing.T, _ *conversation, r TaskResult) {
		if r.Status != TaskLimited || !strings.Contains(r.Reason, "3 tool calls") {
			t.Errorf("%+v", r)
		}
	})
}

func TestEveryProviderTaskCancelled(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		v, _ := c.m.View(c.id)
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			for {
				if ts := c.m.Tasks(); len(ts) == 1 && ts[0].State == Writing {
					cancel()
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		r, err := c.m.RunTask(ctx, Task{Provider: v.Adapter, Prompt: "slow one"})
		if err != nil || r.Status != TaskStopped || r.Answer == "" {
			t.Errorf("%+v, %v", r, err)
		}
		if _, err := c.m.RunTask(ctx, Task{Provider: v.Adapter, Prompt: "hi"}); !errors.Is(err, context.Canceled) {
			t.Errorf("one never started: %v", err)
		}
	})
}

// A task's own limit adds to the host's for every session, and never takes
// one away.
func TestEveryProviderTaskKeepsBothLimits(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		v, _ := c.m.View(c.id)
		hostLimits(c.m, ToolLimits{No: []string{core.LimitWrite}, BestEffort: true})
		r, err := c.m.RunTask(t.Context(), Task{Provider: v.Adapter, Prompt: "write a file", Limits: ToolLimits{No: []string{core.LimitWeb}, BestEffort: true}})
		if err != nil || r.Answer == "Done." {
			t.Errorf("it wrote past the host's limit: %+v, %v", r, err)
		}
	})
}

func TestTasksThatDontStart(t *testing.T) {
	h := newHarness(t, "single-turn")
	ad := h.m.d.Adapter.ID()
	for name, task := range map[string]Task{
		"no prompt":          {Prompt: " "},
		"no such provider":   {Provider: "nope", Prompt: "hi"},
		"a schema of a list": {Prompt: "hi", Schema: json.RawMessage(`{"type":"array"}`)},
		"not a schema":       {Prompt: "hi", Schema: json.RawMessage(`{`)},
		"a limit below zero": {Prompt: "hi", ToolCalls: -1},
		"an unknown limit":   {Prompt: "hi", Limits: ToolLimits{No: []string{"wbe"}}},
	} {
		if task.Provider == "" {
			task.Provider = ad
		}
		if _, err := h.m.RunTask(t.Context(), task); err == nil {
			t.Errorf("%s: it ran", name)
		}
	}
	if left, _ := os.ReadDir(filepath.Join(h.m.d.ScratchDir, tasksFolder)); len(left) != 0 {
		t.Errorf("left on disk: %v", left)
	}
}

// What it costs can only be limited where the CLI does it itself.
func TestEveryProviderTaskCostLimit(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		v, _ := c.m.View(c.id)
		s, _ := c.m.get(c.id)
		_, err := c.m.RunTask(t.Context(), Task{Provider: v.Adapter, Prompt: "hi", MaxCostUSD: 0.5})
		if can := s.ad().Capabilities().CostLimit; (err == nil) != can {
			t.Errorf("can %v, but %v", can, err)
		} else if can && !c.reached("0.5") {
			t.Error("the limit never reached the CLI")
		}
	})
}

// What a crash left of a task is cleared at the next start.
func TestTasksLeftByACrashAreCleared(t *testing.T) {
	h := newHarness(t, "single-turn")
	left := filepath.Join(h.m.d.ScratchDir, tasksFolder, "old")
	if err := os.MkdirAll(left, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(h.m.d); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(left); err == nil {
		t.Error("it's still there")
	}
}
