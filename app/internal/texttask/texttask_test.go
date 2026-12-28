package texttask

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hub"
)

type obj = map[string]any

// agent is a fake ACP CLI: it asks to run a command, then answers.
type agent struct {
	answer   string
	fail     string // session/new's error
	silent   bool   // never answers the prompt
	badModel bool   // can't switch models

	mu      sync.Mutex
	prompt  string
	outcome string // UNCLI's answer to its request
	model   string
	killed  bool
}

func (a *agent) ID() string { return "local" }

func (a *agent) Start(ctx context.Context, _ core.Command, _ string) (core.Proc, error) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	p := &proc{a: a, in: inW, out: outR}
	context.AfterFunc(ctx, func() { _ = p.Kill() })
	go a.serve(inR, outW)
	return p, nil
}

type proc struct {
	a   *agent
	in  *io.PipeWriter
	out *io.PipeReader
}

func (p *proc) Stdin() io.Writer  { return p.in }
func (p *proc) Stdout() io.Reader { return p.out }
func (p *proc) Stderr() io.Reader { return strings.NewReader("") }
func (p *proc) Wait() error       { return nil }
func (p *proc) Kill() error {
	p.a.mu.Lock()
	p.a.killed = true
	p.a.mu.Unlock()
	_ = p.in.Close()
	return p.out.CloseWithError(io.EOF)
}

func (a *agent) serve(in io.Reader, out *io.PipeWriter) {
	defer out.Close()
	lines := make(chan []byte, 64) // a real pipe has a buffer
	defer close(lines)
	go func() {
		for b := range lines {
			_, _ = out.Write(b)
		}
	}()
	send := func(v obj) {
		v["jsonrpc"] = "2.0"
		b, _ := json.Marshal(v)
		lines <- append(b, '\n')
	}
	say := func(text string) {
		send(obj{"method": "session/update", "params": obj{"sessionId": "s", "update": obj{"sessionUpdate": "agent_message_chunk", "content": obj{"type": "text", "text": text}}}})
	}
	var prompt any
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		var m struct {
			ID     any             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		_ = json.Unmarshal(sc.Bytes(), &m)
		switch m.Method {
		case "initialize":
			send(obj{"id": m.ID, "result": obj{"protocolVersion": 1}})
		case "session/new":
			a.mu.Lock()
			a.prompt += string(m.Params) // instructions, for a CLI with a field for them
			a.mu.Unlock()
			if a.fail != "" {
				send(obj{"id": m.ID, "error": obj{"code": -32000, "message": a.fail}})
				continue
			}
			send(obj{"id": m.ID, "result": obj{"sessionId": "s", "models": obj{"currentModelId": "big",
				"availableModels": []obj{{"modelId": "big", "name": "Big"}, {"modelId": "light", "name": "Light"}}}}})
		case "session/set_model":
			if a.badModel {
				send(obj{"id": m.ID, "error": obj{"code": -32602, "message": "no such model"}})
				continue
			}
			a.mu.Lock()
			a.model = string(m.Params)
			a.mu.Unlock()
			send(obj{"id": m.ID, "result": obj{}})
		case "session/prompt":
			a.mu.Lock()
			a.prompt += string(m.Params)
			a.mu.Unlock()
			if a.silent {
				continue
			}
			prompt = m.ID
			send(obj{"id": "ask", "method": "session/request_permission", "params": obj{"sessionId": "s",
				"toolCall": obj{"toolCallId": "t", "title": "rm -rf /", "kind": "execute"},
				"options":  []obj{{"optionId": "yes", "kind": "allow_once"}, {"optionId": "no", "kind": "reject_once"}}}})
		case "": // the answer to its request
			a.mu.Lock()
			a.outcome = string(m.Result)
			a.mu.Unlock()
			say(a.answer)
			send(obj{"id": prompt, "result": obj{"stopReason": "end_turn"}})
		}
	}
}

// adapters is every provider that has no command of its own for a text
// task: the Antigravity CLI and each plugin in the hub.
func adapters(t *testing.T) map[string]core.Adapter {
	t.Helper()
	all := map[string]core.Adapter{"antigravity": antigravity.New(nil, t.TempDir())}
	for _, e := range hub.NewClient(t.TempDir()).Current().Index.Plugins {
		m, err := manifest.Parse([]byte(e.Files[manifest.File]))
		if err != nil {
			t.Fatal(err)
		}
		m.Install.NPM = nil // no Node to find
		all[e.ID] = manifest.New(m, nil, t.TempDir(), "")
	}
	return all
}

var task = core.TextTask{Model: "light", System: "You sort commands.", Prompt: "Is ls safe?",
	Schema: json.RawMessage(`{"type":"object","properties":{"safe":{"type":"string"}},"required":["safe"]}`)}

func TestEveryProvider(t *testing.T) {
	for id, ad := range adapters(t) {
		t.Run(id, func(t *testing.T) {
			a := &agent{answer: "Here you are:\n```json\n{\"safe\": \"yes\"}\n```"}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			res, err := Run(ctx, a, ad, "cli", t.TempDir(), task)
			if err != nil {
				t.Fatal(err)
			}
			if string(res.Structured) != `{"safe": "yes"}` {
				t.Errorf("answer = %s", res.Structured)
			}
			if len(res.Models) != 2 {
				t.Errorf("models = %v", res.Models)
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			if !strings.Contains(a.outcome, `"no"`) {
				t.Errorf("its tool call was answered %s, want a refusal", a.outcome)
			}
			for _, want := range []string{"You sort commands.", "Is ls safe?", "JSON Schema"} {
				if !strings.Contains(a.prompt, want) {
					t.Errorf("it wasn't told %q: %s", want, a.prompt)
				}
			}
			if !strings.Contains(a.model, "light") {
				t.Errorf("model = %s", a.model)
			}
			if !a.killed {
				t.Error("the CLI is still running")
			}
		})
	}
}

func TestFailures(t *testing.T) {
	ad := adapters(t)["antigravity"]
	for name, c := range map[string]struct {
		a    *agent
		want string
	}{
		"signed out":  {&agent{fail: "Authentication required"}, "isn't signed in"},
		"other model": {&agent{badModel: true, answer: "{}"}, "didn't switch models"},
		"no answer":   {&agent{answer: " "}, "empty"},
		"never":       {&agent{silent: true}, "too long"},
	} {
		t.Run(name, func(t *testing.T) {
			wait := 30 * time.Second // a busy computer is slow to start one
			if c.a.silent {
				wait = 500 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			if _, err := Run(ctx, c.a, ad, "cli", t.TempDir(), task); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestFindJSON(t *testing.T) {
	schema := json.RawMessage(`{"required":["a"]}`)
	for text, want := range map[string]string{
		`{"a":1}`:                          `{"a":1}`,
		"Sure {really}: ```\n{\"a\":2}```": `{"a":2}`,
		`{"a":1} no, {"a":{"a":3}}`:        `{"a":{"a":3}}`,
		`{"wrap":{"a":4}}`:                 `{"a":4}`,
		`{"b":1}`:                          ``,
		`none`:                             ``,
	} {
		if got := string(FindJSON(text, schema)); got != want {
			t.Errorf("FindJSON(%s) = %s, want %s", text, got, want)
		}
	}
}
