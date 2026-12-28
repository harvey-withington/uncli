package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/jsonshape"
	"github.com/harvey-withington/uncli/app/internal/store"
	"github.com/harvey-withington/uncli/app/internal/texttask"
)

// A host's task (decision 0062): one prompt, answered with nobody watching.
// It runs as a session does, so approvals, the host's servers and policy,
// and the limits on tools all apply, but it's no chat: it's in no list,
// nothing of it is saved or sent to a page, and it's gone when it ends. As
// it's never saved, a crash leaves only its folder, cleared at the next
// start, and it's never carried on.

// Task is what to do.
type Task struct {
	Provider, Model string // as NewSession's
	System          string // instructions, in place of the chat's
	Prompt          string
	Schema          json.RawMessage // a JSON Schema of an object the answer must be
	Meta, Title     string
	HostTools       bool // it gets the host's MCP servers
	Limits          ToolLimits
	Time            time.Duration // 0: no limit, here and below
	ToolCalls       int
	MaxCostUSD      float64
}

// How a task ended.
const (
	TaskDone    = "done"
	TaskStopped = "stopped" // the caller's context, or UNCLI closing
	TaskFailed  = "failed"
	TaskLimited = "limited" // it reached one of its limits
)

// TaskResult is how it went. Answer holds what there was of one, however it
// ended.
type TaskResult struct {
	Answer     string
	Structured json.RawMessage // with Schema, once it fits
	Status     string
	Reason     string // why it isn't done
	Model      string // the model it ran on
	Usage      core.Usage
	CostUSD    float64
}

// taskRun is a session's task while it runs. A nil one is a chat's: its
// methods then do nothing.
type taskRun struct {
	Task
	ended chan store.Page // each turn's page, as it closes

	mu    sync.Mutex
	calls map[string]bool // the tool calls so far, by id
	limit string          // the limit it reached, in words
}

// over counts a tool call, once however often it's reported, and says
// whether it's the one that is too many.
func (t *taskRun) over(id string) bool {
	if t == nil || t.ToolCalls == 0 || id == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.calls[id] = true
	if len(t.calls) <= t.ToolCalls || t.limit != "" {
		return false
	}
	t.limit = fmt.Sprintf("It reached its limit of %d tool calls.", t.ToolCalls)
	return true
}

// failed notes a turn's error code.
func (t *taskRun) failed(code string) {
	if t == nil || code != core.ErrCostLimit {
		return
	}
	t.mu.Lock()
	t.limit = fmt.Sprintf("It reached its limit of $%g.", t.MaxCostUSD)
	t.mu.Unlock()
}

func (t *taskRun) reached() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.limit
}

// stopping: it has reached a limit, so nothing more of it runs.
func (t *taskRun) stopping() bool { return t.reached() != "" }

func (t *taskRun) turnEnded(p *store.Page) {
	if t == nil {
		return
	}
	select {
	case t.ended <- *p:
	default: // a turn the CLI began by itself, after the task's own
	}
}

// taskSpecLocked makes a chat's launch a task's: its own instructions, and
// none of the chat's tools for the user or for artifacts.
func (s *Session) taskSpecLocked(spec *core.LaunchSpec) {
	if s.task == nil {
		return
	}
	parts := []string{strings.TrimSpace(s.task.System)}
	if parts[0] == "" {
		parts[0] = "You are a helpful assistant, doing a task for an app."
	}
	if len(s.task.Schema) > 0 {
		parts = append(parts, texttask.JSONOnly+string(s.task.Schema))
	}
	spec.SystemPrompt, spec.AppendPrompt = strings.Join(parts, "\n\n"), ""
	if len(spec.Tools) > 0 {
		spec.Tools = []string{"WebSearch", "WebFetch"}
	}
	spec.MaxCostUSD, spec.Ephemeral = s.task.MaxCostUSD, true
	spec.MCPApps = false
}

// tasksFolder holds the folders tasks run in, one each.
const tasksFolder = "tasks"

// clearTasks removes what tasks a crash cut off left behind.
func (m *Manager) clearTasks() {
	if m.d.ScratchDir != "" {
		_ = os.RemoveAll(filepath.Join(m.d.ScratchDir, tasksFolder))
	}
}

// checkTask says why a task can't run.
func checkTask(t Task, ad core.Adapter) error {
	if strings.TrimSpace(t.Prompt) == "" {
		return errors.New("the task has no prompt")
	}
	if len(t.Schema) > 0 {
		if err := jsonshape.Object(t.Schema); err != nil {
			return fmt.Errorf("the task's schema: %w", err)
		}
	}
	if t.Time < 0 || t.ToolCalls < 0 || t.MaxCostUSD < 0 {
		return errors.New("a task's limit can't be less than nothing")
	}
	if t.MaxCostUSD > 0 && !ad.Capabilities().CostLimit {
		return fmt.Errorf("%s can't be given a limit on what it spends", ad.ID())
	}
	if t.HostTools && !ad.Capabilities().HostTools {
		return fmt.Errorf("%s can't use the app's own tools", ad.ID())
	}
	no, err := cleanLimits(t.Limits.No)
	if err != nil {
		return err
	}
	return keeps(ad, no, t.Limits.BestEffort)
}

// RunTask runs a task and returns when it has ended and nothing of it is
// left. The error is for one that never started; however else it ends,
// cancelled included, the result says so.
func (m *Manager) RunTask(ctx context.Context, t Task) (TaskResult, error) {
	ad, err := m.adapterNamed(t.Provider)
	if err != nil {
		return TaskResult{}, err
	}
	if err := checkTask(t, ad); err != nil {
		return TaskResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return TaskResult{}, err
	}
	s, err := m.newTask(t, ad)
	if err != nil {
		return TaskResult{}, err
	}
	defer m.dropTask(s)
	run, cancel := ctx, context.CancelFunc(func() {})
	if t.Time > 0 {
		run, cancel = context.WithTimeout(ctx, t.Time)
	}
	defer cancel()
	var res TaskResult
	if err := s.taskTurn(ctx, run, t.Prompt, &res); err != nil {
		return TaskResult{}, err
	}
	if len(t.Schema) == 0 || res.Status != TaskDone {
		return res, nil
	}
	wrong := res.fit(t.Schema)
	if wrong == nil {
		return res, nil
	}
	// Once more, saying what's wrong with it: models get it right then.
	again := "Your answer doesn't fit the JSON Schema you were given: " + wrong.Error() + ".\n" + texttask.JSONOnly + string(t.Schema)
	if err := s.taskTurn(ctx, run, again, &res); err != nil {
		res.Status, res.Reason = TaskFailed, err.Error()
		return res, nil
	}
	if res.Status == TaskDone {
		if wrong = res.fit(t.Schema); wrong != nil {
			res.Status, res.Reason = TaskFailed, "The answer doesn't fit the schema: "+wrong.Error()+"."
		}
	}
	return res, nil
}

// fit reads the answer as the JSON asked for, and says what's wrong with it.
func (r *TaskResult) fit(schema json.RawMessage) error {
	raw := texttask.FindJSON(r.Answer, schema)
	if raw == nil {
		return errors.New("there's no JSON object with everything it requires")
	}
	if err := jsonshape.Check(schema, raw); err != nil {
		return err
	}
	r.Structured = raw
	return nil
}

func (m *Manager) newTask(t Task, ad core.Adapter) (*Session, error) {
	id := NewID()
	rec := store.Session{ID: id, Adapter: ad.ID(), Runtime: m.d.Runtime.ID(), ProfileID: "chat", Model: t.Model, Modifiers: []string{},
		Workdir: filepath.Join(m.d.ScratchDir, tasksFolder, id), ShareChoice: []string{}, Title: strings.TrimSpace(t.Title), Meta: t.Meta}
	p, ok := m.d.Profiles.Profile(rec.ProfileID)
	if !ok {
		return nil, fmt.Errorf("unknown profile %q", rec.ProfileID)
	}
	rec.Model = m.modelFor(ad, p, t.Model)
	if rec.Title == "" {
		rec.Title = titleFrom(t.Prompt)
	}
	if err := os.MkdirAll(rec.Workdir, 0o755); err != nil {
		return nil, err
	}
	s := newSession(m, rec)
	s.task = &taskRun{Task: t, ended: make(chan store.Page, 1), calls: map[string]bool{}}
	s.unattended = true // the model is told as its turn starts
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	return s, nil
}

// dropTask stops the task's CLI and removes its folder, and what the CLI
// kept for it.
func (m *Manager) dropTask(s *Session) {
	m.mu.Lock()
	delete(m.sessions, s.rec.ID)
	m.mu.Unlock()
	s.stop()
	if f, ok := s.ad().(core.Forgetter); ok {
		_ = f.Forget(s.rec.ID)
	}
	// The CLI may hold its folder a moment after it's stopped; what's still
	// there after that goes at the next start.
	for range 20 {
		if os.RemoveAll(s.rec.Workdir) == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// taskTurn sends the prompt, waits for its turn to end and adds it to the
// result. ctx is the caller's; run ends with it, or when the time is up.
func (s *Session) taskTurn(ctx, run context.Context, prompt string, res *TaskResult) error {
	if err := s.m.SendWith(run, s.rec.ID, prompt, ""); err != nil {
		if run.Err() == nil {
			return err
		}
		res.Status, res.Reason = s.cutShort(ctx)
		return nil
	}
	var p store.Page
	select {
	case p = <-s.task.ended:
	case <-run.Done():
		_ = s.Interrupt() // the turn ends within Manager.InterruptGrace
		p = <-s.task.ended
	}
	res.Answer, res.Model = p.AnswerMD, p.RanOn
	res.Usage = res.Usage.Plus(core.Usage{InputTokens: p.InputTokens, OutputTokens: p.OutputTokens, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite})
	res.CostUSD += p.CostUSD
	switch limit := s.task.reached(); {
	case p.Status == "done":
		res.Status, res.Reason = TaskDone, ""
	case limit != "":
		res.Status, res.Reason = TaskLimited, limit
	case run.Err() != nil:
		res.Status, res.Reason = s.cutShort(ctx)
	case p.Status == "interrupted": // by itself: some do when a tool is refused
		res.Status, res.Reason = TaskFailed, "The CLI ended its turn before it was done."
	default:
		res.Status, res.Reason = TaskFailed, p.Error
	}
	return nil
}

// cutShort is why the task was stopped: by its caller, or out of time.
func (s *Session) cutShort(ctx context.Context) (status, reason string) {
	if ctx.Err() != nil {
		return TaskStopped, "The app stopped it."
	}
	return TaskLimited, fmt.Sprintf("It ran out of time (%s).", s.task.Time)
}

// sink is where the session's news goes: a task's, nowhere.
func (s *Session) sink() Sink {
	if s.task != nil {
		return quiet{}
	}
	return s.m.d.Sink
}

type quiet struct{}

func (quiet) SessionEvent(string, core.Event) {}
func (quiet) SessionChanged(View)             {}
func (quiet) PageChanged(store.Page)          {}
