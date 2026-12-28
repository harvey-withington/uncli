// Package texttask runs a one-off text task (a page summary, a judgement)
// on any provider's CLI, as a conversation of one turn: for the CLIs with no
// command of their own for it (core.TextTasker).
package texttask

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// session names the state a CLI that keeps some per session keeps for
// these tasks: they share it, and none of the user's MCP servers are in it.
const session = "quick-tasks"

const noTools = "Answer from the text you are given. You have no tools here: don't call any."

// JSONOnly asks for an answer in JSON; its schema goes after it.
const JSONOnly = "Reply with one JSON object and nothing else: no code fence, no explanation. It must match this JSON Schema:\n"

// Result is a task's answer, and the models the CLI said it has.
type Result struct {
	core.TextResult
	Models []core.ModelInfo
}

// starting keeps two tasks from preparing the CLI's shared state at once.
var starting sync.Mutex

// Supports says why a provider's CLI can't run a task; nil when it can. One
// whose tool calls go through a hook can't: the hook answers to a session,
// and some CLIs run a call when their hook fails.
func Supports(ad core.Adapter) error {
	if ad.Capabilities().HookApprovals {
		return errors.New("this provider can't run quick tasks: UNCLI can only refuse its tools in a session")
	}
	return nil
}

// Run asks the CLI once, in dir (an empty folder), and stops it. Every tool
// call it asks about is refused.
func Run(ctx context.Context, rt core.Runtime, ad core.Adapter, bin, dir string, t core.TextTask) (Result, error) {
	if err := Supports(ad); err != nil {
		return Result{}, err
	}
	spec := core.LaunchSpec{Session: session, Model: t.Model, Workdir: dir, SystemPrompt: instructions(t), Isolated: true, Approvals: ad.Capabilities().Approvals}
	c, err := start(ctx, rt, ad, bin, spec)
	if err != nil {
		return Result{}, err
	}
	defer c.stop()
	res, err := c.ask(t.Prompt)
	if err != nil {
		if ctx.Err() != nil {
			err = errors.New("the CLI took too long to answer")
		}
		return Result{Models: c.models}, err
	}
	if len(t.Schema) > 0 {
		res.Structured = FindJSON(res.Text, t.Schema)
	}
	return Result{TextResult: res, Models: c.models}, nil
}

func instructions(t core.TextTask) string {
	parts := []string{noTools}
	if s := strings.TrimSpace(t.System); s != "" {
		parts = append([]string{s}, parts...)
	}
	if len(t.Schema) > 0 {
		parts = append(parts, JSONOnly+string(t.Schema))
	}
	return strings.Join(parts, "\n\n")
}

// conversation is one CLI process, read by its driver or its parser.
type conversation struct {
	ad     core.Adapter
	driver core.Driver // nil: the parser and encoders
	parser core.Parser
	proc   core.Proc
	stderr *lastBytes
	models []core.ModelInfo
}

func start(ctx context.Context, rt core.Runtime, ad core.Adapter, bin string, spec core.LaunchSpec) (*conversation, error) {
	starting.Lock()
	defer starting.Unlock()
	cmd, err := ad.BuildCommand(bin, spec)
	if err != nil {
		return nil, err
	}
	c := &conversation{ad: ad, stderr: &lastBytes{}}
	if da, ok := ad.(core.DriverAdapter); ok {
		c.driver = da.NewDriver(spec)
	}
	if c.driver == nil {
		c.parser = ad.NewParser()
	}
	if c.proc, err = rt.Start(ctx, cmd, spec.Workdir); err != nil {
		return nil, fmt.Errorf("could not start the CLI: %w", err)
	}
	go func() { _, _ = io.Copy(c.stderr, c.proc.Stderr()) }()
	return c, nil
}

func (c *conversation) stop() {
	_ = c.proc.Kill()
	_ = c.proc.Wait()
}

func (c *conversation) write(lines ...[]byte) error {
	for _, l := range lines {
		if len(l) == 0 {
			continue
		}
		if _, err := c.proc.Stdin().Write(l); err != nil {
			return c.ended()
		}
	}
	return nil
}

// ended is why the CLI stopped before it answered.
func (c *conversation) ended() error {
	if s := c.stderr.lastLine(); s != "" {
		return errors.New("the CLI stopped without answering: " + s)
	}
	return errors.New("the CLI stopped without answering")
}

func (c *conversation) control(ctl core.Control) []byte {
	encode := c.ad.EncodeControl
	if c.driver != nil {
		encode = c.driver.Control
	}
	b, _ := encode(ctl)
	return b
}

func (c *conversation) feed(line []byte) ([]core.Event, [][]byte, error) {
	if c.driver != nil {
		evs, replies := c.driver.Feed(line)
		return evs, replies, nil
	}
	evs, err := c.parser.Feed(line)
	return evs, nil, err
}

// opening starts the conversation and sends the prompt; a driver may hold
// the prompt until the CLI is ready for it.
func (c *conversation) opening(prompt string) error {
	turn := core.UserTurn{Text: prompt}
	if c.driver == nil {
		b, err := c.ad.EncodeTurn(turn)
		if err != nil {
			return err
		}
		return c.write(c.control(core.Control{Kind: core.CtlInitialize}), b)
	}
	if err := c.write(c.driver.Start()...); err != nil {
		return err
	}
	b, err := c.driver.Turn(turn)
	if err != nil {
		return err
	}
	return c.write(b)
}

// ask sends the prompt and reads until the turn ends.
func (c *conversation) ask(prompt string) (core.TextResult, error) {
	if err := c.opening(prompt); err != nil {
		return core.TextResult{}, err
	}
	var text []string
	sc := bufio.NewScanner(c.proc.Stdout())
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		evs, replies, err := c.feed(sc.Bytes())
		if err != nil {
			return core.TextResult{}, err
		}
		if err := c.write(replies...); err != nil {
			return core.TextResult{}, err
		}
		for _, ev := range evs {
			switch ev.Kind {
			case core.EvAccount:
				if a := read[core.Account](ev); len(a.Models) > 0 {
					c.models = a.Models
				}
			case core.EvTextBlock:
				text = append(text, read[core.TextBlock](ev).Text)
			case core.EvApprovalAsked:
				err = c.write(c.control(core.Control{Kind: core.CtlApprove, RequestID: read[core.ApprovalAsked](ev).RequestID, Message: noTools}))
			case core.EvElicitationAsked:
				err = c.write(c.control(core.Control{Kind: core.CtlElicitation, RequestID: read[core.ElicitationAsked](ev).RequestID, Answer: core.ElicitCancel}))
			case core.EvError:
				// Such as a model it didn't switch to: another one's answer
				// isn't what was asked for.
				return core.TextResult{}, errors.New(read[core.ErrorInfo](ev).Message)
			case core.EvTurnResult:
				return result(read[core.TurnResult](ev), text)
			}
			if err != nil {
				return core.TextResult{}, err
			}
		}
	}
	return core.TextResult{}, c.ended()
}

func result(tr core.TurnResult, text []string) (core.TextResult, error) {
	res := core.TextResult{Text: strings.Join(text, "\n\n"), Usage: tr.Usage, CostUSD: tr.TotalCost}
	switch {
	case tr.IsError && tr.Text != "":
		return core.TextResult{}, errors.New(tr.Text)
	case tr.IsError || tr.Interrupted:
		return core.TextResult{}, errors.New("the task failed")
	case strings.TrimSpace(res.Text) == "":
		return core.TextResult{}, errors.New("the model's answer was empty")
	}
	return res, nil
}

func read[T any](ev core.Event) T {
	var v T
	_ = json.Unmarshal(ev.Data, &v)
	return v
}

// FindJSON is the last object in the answer with everything the schema
// requires: a model asked for JSON alone may still fence it or introduce
// it. nil when there's none.
func FindJSON(text string, schema json.RawMessage) json.RawMessage {
	var want struct {
		Required []string `json:"required"`
	}
	_ = json.Unmarshal(schema, &want)
	var found json.RawMessage
	for at := 0; at < len(text); {
		i := strings.IndexByte(text[at:], '{')
		if i < 0 {
			break
		}
		at += i
		dec := json.NewDecoder(strings.NewReader(text[at:]))
		var raw json.RawMessage
		var obj map[string]json.RawMessage
		if dec.Decode(&raw) != nil || json.Unmarshal(raw, &obj) != nil {
			at++
			continue
		}
		if hasAll(obj, want.Required) {
			found = raw
			at += int(dec.InputOffset())
		} else {
			at++ // it may be inside
		}
	}
	return found
}

func hasAll(obj map[string]json.RawMessage, keys []string) bool {
	for _, k := range keys {
		if _, ok := obj[k]; !ok {
			return false
		}
	}
	return true
}

// lastBytes keeps the end of what a CLI says on stderr.
type lastBytes struct {
	mu sync.Mutex
	b  []byte
}

func (l *lastBytes) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b = append(l.b, p...)
	if n := len(l.b) - 4096; n > 0 {
		l.b = bytes.Clone(l.b[n:])
	}
	return len(p), nil
}

func (l *lastBytes) lastLine() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(l.b)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
