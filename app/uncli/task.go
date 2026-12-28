package uncli

import (
	"context"
	"encoding/json"
	"time"

	"github.com/harvey-withington/uncli/app/internal/session"
)

// Task is one prompt for a CLI to answer with nobody watching (RunTask).
type Task struct {
	Provider string // an id from Providers; "": the first
	Model    string // one of its models; "": its default
	System   string // the model's instructions; "": a plain assistant's
	Prompt   string // what to do; required
	// Schema, a JSON Schema of an object, asks for the answer as JSON that
	// fits it (TaskResult.Structured). An answer that doesn't fit is sent
	// back once with what's wrong; a second one fails the task. UNCLI does
	// this itself, the same on every CLI.
	Schema json.RawMessage
	Meta   string // what it's for, as a session's: SessionMeta gives it to MCPServers and HostToolPolicy
	Title  string // for Busy; "": the start of the prompt
	// HostTools gives it the host's MCP servers (MCPServers is asked, with
	// the task's id as the session). The user's own are never given.
	HostTools bool
	// Tools are limits on the CLI's own tools, on top of any
	// Options.ToolLimits puts on the task's id.
	Tools  ToolLimits
	Limits TaskLimits
}

// TaskLimits stop a task that goes on too long. Zero is no limit. There's
// none on tokens: no CLI says how many it has used until its turn ends.
type TaskLimits struct {
	// Time from the call to RunTask's end, the CLI's start included. Kept on
	// every CLI, by UNCLI.
	Time time.Duration
	// ToolCalls is how many tools it may use. Kept on every CLI, by UNCLI:
	// the call past it is refused if the CLI asks about it, and the task
	// stopped either way.
	ToolCalls int
	// CostUSD is kept by the CLI itself, which checks between its calls to
	// the model, so it can go over by one. Only some can
	// (Provider.CostLimit); on another the task doesn't start.
	CostUSD float64
}

// TaskStatus is how a task ended.
type TaskStatus string

const (
	TaskDone    TaskStatus = "done"
	TaskStopped TaskStatus = "stopped" // ctx was cancelled, or this UNCLI closed
	TaskFailed  TaskStatus = "failed"
	TaskLimited TaskStatus = "limited" // it reached one of its TaskLimits
)

// TaskResult is what came of a task. However it ended, it has what there
// was of an answer, and what was used.
type TaskResult struct {
	Answer     string          // in Markdown
	Structured json.RawMessage // with Task.Schema, the JSON that fits it
	Status     TaskStatus
	Reason     string // why it isn't done, in a sentence (in English)
	Model      string // the model it ran on, as the CLI names it
	Usage      Usage
}

// Usage is what a turn or a task used, as the CLI said when it ended. All
// zeros where it doesn't say. CostUSD is 0 on a CLI that gives no cost.
type Usage struct {
	InputTokens  int // not counting those read from or written to the cache
	OutputTokens int
	CacheRead    int
	CacheWrite   int
	CostUSD      float64
}

// RunTask has a CLI answer a prompt, with no page and nobody to ask: what
// would need the user's approval is refused, and the model told so.
// HostToolPolicy and ToolLimits hold as in a session, with a PolicyAsk
// refused. It runs in an empty folder, shows in no list of sessions, and
// nothing of it is kept: its folder is gone when RunTask returns. Cancel ctx
// to stop it. Tasks may run at the same time.
//
// The error is for a task that never started: a CLI that isn't ready, or
// can't keep a limit it was given. One that started always returns nil, and
// Status says how it ended.
func (c *Core) RunTask(ctx context.Context, t Task) (TaskResult, error) {
	r, err := c.svc.RunHostTask(ctx, session.Task{Provider: t.Provider, Model: t.Model, System: t.System, Prompt: t.Prompt, Schema: t.Schema,
		Meta: t.Meta, Title: t.Title, HostTools: t.HostTools, Limits: t.Tools.toSession(),
		Time: t.Limits.Time, ToolCalls: t.Limits.ToolCalls, MaxCostUSD: t.Limits.CostUSD})
	if err != nil {
		return TaskResult{}, err
	}
	return TaskResult{Answer: r.Answer, Structured: r.Structured, Status: TaskStatus(r.Status), Reason: r.Reason, Model: r.Model,
		Usage: Usage{InputTokens: r.Usage.InputTokens, OutputTokens: r.Usage.OutputTokens, CacheRead: r.Usage.CacheRead, CacheWrite: r.Usage.CacheWrite, CostUSD: r.CostUSD}}, nil
}
