package session

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/config"
	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/adapter/claude"
	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/profile"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// UNCLI is a provider-agnostic tool: one conversation, the same for every
// provider, built in and in the plugin hub, with a fake CLI that speaks the
// provider's protocol. What it proves is UNCLI's side: the adapter, the
// manifest and the session. The real CLIs are internal/integration's.

// fakeCLI is a CLI both fakes are: what it was started with and sent.
type fakeCLI interface {
	core.Runtime
	signIn(bool)
	started() []core.Command
	sentAll() string // every line UNCLI wrote, joined
}

func (f *fakeACP) signIn(in bool) { f.mu.Lock(); f.signedIn = in; f.mu.Unlock() }
func (f *fakeACP) started() []core.Command {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.starts)
}
func (f *fakeACP) sentAll() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.Marshal(f.received)
	return string(b)
}

// fakeStreamJSON is a CLI that speaks stream-json, with the turns fakeACP
// has. Its lines are shaped as recorded in testdata/streams/claude.
type fakeStreamJSON struct {
	mu       sync.Mutex
	starts   []core.Command
	received []string
	signedIn bool
}

func (f *fakeStreamJSON) ID() string     { return "local" }
func (f *fakeStreamJSON) signIn(in bool) { f.mu.Lock(); f.signedIn = in; f.mu.Unlock() }
func (f *fakeStreamJSON) started() []core.Command {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.starts)
}
func (f *fakeStreamJSON) sentAll() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.received, "\n")
}

func (f *fakeStreamJSON) Start(_ context.Context, cmd core.Command, workdir string) (core.Proc, error) {
	f.mu.Lock()
	f.starts = append(f.starts, cmd)
	f.mu.Unlock()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go f.serve(inR, outW, workdir)
	return &acpProc{in: inW, out: outR, done: make(chan struct{})}, nil
}

func (f *fakeStreamJSON) serve(in io.Reader, out *io.PipeWriter, workdir string) {
	defer out.Close()
	write := buffered(out)
	send := func(lines ...string) { write(seg(lines...)) }
	allowed, stopped := make(chan bool, 1), make(chan struct{}, 1)
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		l := sc.Text()
		f.mu.Lock()
		f.received = append(f.received, l)
		signedIn := f.signedIn
		f.mu.Unlock()
		var m struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
			Response struct {
				Response struct {
					Behavior string `json:"behavior"`
				} `json:"response"`
			} `json:"response"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(l), &m) != nil {
			continue
		}
		switch m.Type {
		case "control_request":
			send(`{"type":"control_response","response":{"subtype":"success","request_id":"` + m.RequestID + `","response":{}}}`)
			if m.Request.Subtype == "interrupt" {
				stopped <- struct{}{}
			}
		case "control_response":
			allowed <- m.Response.Response.Behavior == "allow"
		case "user":
			if !signedIn {
				b, _ := os.ReadFile("../../testdata/streams/claude/" + claude.PinnedVersion + "/error-not-logged-in.jsonl")
				send(strings.TrimSpace(string(b)))
				continue
			}
			send(`{"type":"system","subtype":"init","session_id":"s1","tools":[],"mcp_servers":[],"model":"model-one"}`)
			go turnStreamJSON(send, string(m.Message.Content), workdir, allowed, stopped)
		}
	}
}

func turnStreamJSON(send func(...string), text, workdir string, allowed chan bool, stopped chan struct{}) {
	say := func(s string) string {
		return `{"type":"assistant","message":{"model":"model-one","role":"assistant","content":[{"type":"text","text":"` + s + `"}]},"session_id":"s1"}`
	}
	switch {
	case strings.Contains(text, "mute"): // no answer, ever
	case strings.Contains(text, "write"):
		path := filepath.Join(workdir, "hello.txt")
		in := map[string]string{"file_path": path, "content": "hi"}
		send(toolUseLine("call-1", "Write", in), askLine("ask-1", "call-1", "Write", in))
		if !<-allowed {
			send(toolResultLine("call-1", "denied", true), say("Refused."), scriptedResult)
			return
		}
		_ = os.WriteFile(path, []byte("hi"), 0o644)
		send(toolResultLine("call-1", "ok", false), say("Done."), scriptedResult)
	case strings.Contains(text, "slow"):
		send(say("Thinking about it"))
		<-stopped
		send(`{"type":"result","subtype":"error_during_execution","is_error":true,"terminal_reason":"aborted_streaming","num_turns":1,"session_id":"s1","usage":{}}`)
	case strings.Contains(text, "sum"): // the wrong type first, then as asked
		answer := `{\"sum\":\"42\"}`
		if strings.Contains(text, "doesn't fit") {
			answer = `Here it is: {\"sum\":42}`
		}
		send(say(answer), scriptedResult)
	case strings.Contains(text, "endless"): // one tool after another, asking about none
		for i := 0; ; i++ {
			id := fmt.Sprintf("loop-%d", i)
			send(toolUseLine(id, "Read", map[string]string{"file_path": "a.txt"}), toolResultLine(id, "ok", false))
			select {
			case <-stopped:
				send(`{"type":"result","subtype":"error_during_execution","is_error":true,"terminal_reason":"aborted_tools","num_turns":1,"session_id":"s1","usage":{}}`)
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	default:
		send(say("Hello!"), strings.Replace(scriptedResult, "Done.", "Hello!", 1))
	}
}

// provider is one under test: its adapter, and the fake its protocol needs.
type provider struct {
	id   string
	make func(t *testing.T, state string) (core.Adapter, fakeCLI)
}

// everyProvider is the built-in providers and every plugin the hub ships.
// A new built-in one must be added here before anything passes.
func everyProvider(t *testing.T) []provider {
	t.Helper()
	acp := func() fakeCLI { return &fakeACP{signedIn: true, offers: []string{"model-one", "model-two"}} }
	builtin := map[string]func(*testing.T, string) (core.Adapter, fakeCLI){
		"claude": func(*testing.T, string) (core.Adapter, fakeCLI) {
			return claude.New(nil), &fakeStreamJSON{signedIn: true}
		},
		"antigravity": func(_ *testing.T, state string) (core.Adapter, fakeCLI) { return antigravity.New(nil, state), acp() },
	}
	var out []provider
	for _, id := range hub.Builtin {
		mk, ok := builtin[id]
		if !ok {
			t.Fatalf("the built-in provider %s isn't covered: add it to everyProvider", id)
		}
		out = append(out, provider{id, mk})
	}
	idx := hub.NewClient(t.TempDir()).Current().Index
	if len(idx.Plugins) == 0 {
		t.Fatal("the shipped plugin hub is empty")
	}
	for _, e := range idx.Plugins {
		text := e.Files[manifest.File]
		out = append(out, provider{e.ID, func(t *testing.T, state string) (core.Adapter, fakeCLI) {
			m, err := manifest.Parse([]byte(text))
			if err != nil {
				t.Fatal(err)
			}
			if m.Protocol != "acp" {
				t.Fatalf("no fake CLI speaks %q yet: write one, so this provider is tested", m.Protocol)
			}
			return manifest.New(m, nil, state, ""), acp()
		}})
	}
	return out
}

// everyone runs a test on each provider, never as the first one: Others is
// where a provider is that shared code forgot.
func everyone(t *testing.T, run func(t *testing.T, c *conversation)) {
	for _, p := range everyProvider(t) {
		t.Run(p.id, func(t *testing.T) {
			t.Parallel()
			run(t, startConversation(t, p))
		})
	}
}

// decoy is the first provider when another is under test, and when Claude
// is: what's sent to it instead of the session's own provider fails.
type decoy struct{ core.Adapter }

func (decoy) ID() string { return "decoy" }
func (decoy) BuildCommand(string, core.LaunchSpec) (core.Command, error) {
	return core.Command{}, errDecoy
}

type decoyError struct{}

func (decoyError) Error() string { return "shared code used the first provider, not the session's own" }

var errDecoy = decoyError{}

const boardServer = `{"mcpServers":{"hostboard":{"type":"stdio","command":"node","args":["board.mjs"]}}}`

type conversation struct {
	t    *testing.T
	m    *Manager
	cli  fakeCLI
	dir  string // the test's own: the CLI's state is in it too
	work string
	id   string
}

func startConversation(t *testing.T, p provider) *conversation {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "uncli.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	defaults, _ := fs.Sub(config.Defaults, "defaults")
	set, err := profile.Load(defaults, "")
	if err != nil {
		t.Fatal(err)
	}
	ad, cli := p.make(t, filepath.Join(dir, "state"))
	m, err := NewManager(Deps{
		Store: db, Adapter: decoy{claude.New(nil)}, Others: []core.Adapter{ad}, Runtime: cli, Profiles: set, Sink: &recSink{},
		HostMCP: func(string) HostServers {
			return HostServers{Config: []string{boardServer}, Names: []string{"hostboard"}}
		},
		ScratchDir: filepath.Join(dir, "scratch"),
		Binary:     func(_ context.Context, id string) (string, string, error) { return id + ".exe", "test", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	c := &conversation{t: t, m: m, cli: cli, dir: dir, work: filepath.Join(dir, "work")}
	v, err := m.CreateWith(NewSession{Profile: "code", Workdir: c.work, Provider: p.id})
	if err != nil {
		t.Fatal(err)
	}
	c.id = v.ID
	if _, err := m.SetMode(c.id, ModeAlways); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *conversation) send(text string) {
	c.t.Helper()
	if err := c.m.Send(context.Background(), c.id, text); err != nil {
		c.t.Fatal(err)
	}
}

func (c *conversation) idle(what string) store.Page {
	c.t.Helper()
	waitView(c.t, c.m, c.id, func(v View) bool { return !v.Busy }, what)
	return lastPage(c.t, c.m, c.id)
}

// card waits for the approval card a write asks for, and answers it.
func (c *conversation) card(answer string) Approval {
	c.t.Helper()
	a := waitView(c.t, c.m, c.id, func(v View) bool { return len(v.Approvals) == 1 }, "a card").Approvals[0]
	if _, err := os.Stat(filepath.Join(c.work, "hello.txt")); err == nil {
		c.t.Error("the file was written while its card waited")
	}
	if err := c.m.Answer(c.id, a.RequestID, answer, ""); err != nil {
		c.t.Fatal(err)
	}
	return a
}

// reached: text is in what the CLI was started with, sent, or given in its
// state folder.
func (c *conversation) reached(text string) bool {
	for _, s := range c.cli.started() {
		if strings.Contains(strings.Join(s.Args, "\n"), text) {
			return true
		}
	}
	if strings.Contains(c.cli.sentAll(), text) {
		return true
	}
	found := false
	_ = filepath.WalkDir(filepath.Join(c.dir, "state"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			found = found || strings.Contains(string(b), text)
		}
		return nil
	})
	return found
}

func TestEveryProviderAnswers(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		c.send("hi")
		if p := c.idle("the answer"); p.AnswerMD != "Hello!" || p.Status != "done" {
			t.Errorf("page = %q (%s) %s", p.AnswerMD, p.Status, p.Error)
		}
	})
}

func TestEveryProviderAsksBeforeWriting(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		file := filepath.Join(c.work, "hello.txt")
		c.send("write a file")
		if a := c.card(Allow); a.Action.Kind != core.ActEdit && a.Action.Kind != core.ActWrite || !strings.HasSuffix(a.Action.Path, "hello.txt") {
			t.Errorf("card = %+v", a)
		}
		p := c.idle("the allowed turn")
		if _, err := os.Stat(file); err != nil || p.Status != "done" {
			t.Errorf("allowed: %v, page %s %s", err, p.Status, p.Error)
		}
		if len(p.Trace) != 1 || p.Trace[0].Approved != "you" || len(p.TouchedFiles) != 1 {
			t.Errorf("trace %+v, files %+v", p.Trace, p.TouchedFiles)
		}
		_ = os.Remove(file)
		c.send("write it again")
		c.card(Deny)
		c.idle("the denied turn")
		if _, err := os.Stat(file); err == nil {
			t.Error("the file was written after a denial")
		}
	})
}

// Switching to Never leaves what's waiting to the user, on the way to
// another level or not, and lets the next one run.
func TestEveryProviderNeverLeavesWhatWaits(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		file := filepath.Join(c.work, "hello.txt")
		c.send("write a file")
		waitView(t, c.m, c.id, func(v View) bool { return len(v.Approvals) == 1 }, "a card")
		for _, to := range []struct{ level, heldAt string }{{ModeNever, ModeAlways}, {ModeNever, ModeAlways}, {ModeAlways, ""}, {ModeNever, ModeAlways}} {
			v, err := c.m.SetMode(c.id, to.level)
			if err != nil || len(v.Approvals) != 1 || v.Approvals[0].HeldAt != to.heldAt || v.State != NeedsApproval {
				t.Fatalf("at %s: %+v, %s, %v", to.level, v.Approvals, v.State, err)
			}
		}
		c.m.rejudgeAll() // as a change to the safe list does
		c.card(Allow)
		if p := c.idle("the allowed turn"); len(p.Trace) != 1 || p.Trace[0].Approved != "you" {
			t.Errorf("trace = %+v", p.Trace)
		}
		_ = os.Remove(file)
		c.send("write it again")
		if p := c.idle("the turn under Never"); len(p.Trace) != 1 || p.Trace[0].Approved != "never" {
			t.Errorf("trace under Never = %+v", p.Trace)
		}
	})
}

func TestEveryProviderStops(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		c.send("slow one")
		waitView(t, c.m, c.id, func(v View) bool { return v.State == Writing }, "the slow turn")
		if err := c.m.Interrupt(c.id); err != nil {
			t.Fatal(err)
		}
		if p := c.idle("the stop"); p.Status != "interrupted" {
			t.Errorf("stopped turn = %s", p.Status)
		}
		c.send("hi")
		if p := c.idle("the next answer"); p.AnswerMD != "Hello!" || len(c.cli.started()) != 1 {
			t.Errorf("after a stop: %q, %d processes", p.AnswerMD, len(c.cli.started()))
		}
	})
}

func TestEveryProviderResumes(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		c.send("hi")
		c.idle("the first answer")
		sid := mustSID(t, c)
		s, _ := c.m.get(c.id)
		s.stop()
		c.send("hi again")
		if p := c.idle("the resumed answer"); p.AnswerMD != "Hello!" {
			t.Errorf("answer = %q", p.AnswerMD)
		}
		starts := c.cli.started()
		if len(starts) != 2 {
			t.Fatalf("processes = %d", len(starts))
		}
		if !strings.Contains(strings.Join(starts[1].Args, " "), sid) && !strings.Contains(c.cli.sentAll(), `"session/load"`) {
			t.Errorf("the conversation %s wasn't resumed: %v", sid, starts[1].Args)
		}
	})
}

func mustSID(t *testing.T, c *conversation) string {
	t.Helper()
	v, err := c.m.View(c.id)
	if err != nil || v.ProviderSID == "" {
		t.Fatalf("no provider session: %+v, %v", v, err)
	}
	return v.ProviderSID
}

// A model chosen for the session reaches the CLI, before it starts and
// while it runs.
func TestEveryProviderTakesAModel(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		if err := c.m.SetModel(c.id, "model-two"); err != nil {
			t.Fatal(err)
		}
		c.send("hi")
		c.idle("the answer")
		if !c.reached("model-two") {
			t.Errorf("the model chosen before the start never reached the CLI: %v", c.cli.started())
		}
		if err := c.m.SetModel(c.id, "model-three"); err != nil {
			t.Fatal(err)
		}
		c.send("hi")
		c.idle("the second answer")
		if !c.reached("model-three") {
			t.Error("the model chosen while it ran never reached the CLI")
		}
	})
}

func TestEveryProviderGetsTheHostsServers(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		c.send("hi")
		c.idle("the answer")
		if !c.reached("hostboard") {
			t.Error("the session's MCP server never reached the CLI")
		}
	})
}

// Signed out, the turn fails as a sign-in (so the UI offers it), and works
// once signed in.
func TestEveryProviderSaysItsSignedOut(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		c.cli.signIn(false)
		c.send("hi")
		if p := c.idle("the failed turn"); p.Status != "error" || !strings.HasPrefix(p.Error, core.ErrAuthFailed+": ") {
			t.Errorf("not shown as a sign-in: %s %q", p.Status, p.Error)
		}
		c.cli.signIn(true)
		c.send("hi")
		if p := c.idle("the answer once signed in"); p.AnswerMD != "Hello!" {
			t.Errorf("signed in: %q %s", p.AnswerMD, p.Error)
		}
	})
}

// The session type's instructions (what a chat, co-work or code session is
// told about UNCLI) reach the CLI.
func TestEveryProviderGetsItsInstructions(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		v, _ := c.m.View(c.id)
		for _, id := range []string{"chat", "cowork"} {
			p, ok := c.m.d.Profiles.Profile(id)
			line, _, _ := strings.Cut(strings.TrimSpace(p.SystemPrompt+p.AppendPrompt), "\n")
			if !ok || line == "" {
				t.Fatalf("%s has no instructions to check with", id)
			}
			n, err := c.m.CreateWith(NewSession{Profile: id, Workdir: c.work, Provider: v.Adapter})
			if err != nil {
				t.Fatal(err)
			}
			c.id = n.ID
			c.send("hi")
			c.idle("the answer")
			if !c.reached(line) {
				t.Errorf("%s: never told %q", id, line)
			}
		}
	})
}

// The folder a CLI keeps its state in is there when it starts, on a new
// machine too: Codex doesn't start without its own.
func TestEveryProvidersStateFolderIsThere(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		c.send("hi")
		c.idle("the answer")
		state := filepath.Join(c.dir, "state")
		for _, v := range c.cli.started()[0].Env {
			if strings.HasPrefix(v, state) {
				if _, err := os.Stat(state); err != nil {
					t.Errorf("told to keep its state in %s: %v", v, err)
				}
			}
		}
	})
}

// A CLI that says nothing is asked whether it's signed in: signed out, the
// turn ends as that; signed in, it's left to answer.
func TestEveryProviderSilentAndSignedOut(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		var out atomic.Bool
		asked := make(chan string, 4)
		c.m.Silence = 50 * time.Millisecond
		c.m.d.SignedOut = func(p string) bool { asked <- p; return out.Load() }
		c.send("mute")
		v, _ := c.m.View(c.id)
		if p := <-asked; p != v.Adapter {
			t.Errorf("asked about %s", p)
		}
		time.Sleep(100 * time.Millisecond)
		if v, _ := c.m.View(c.id); !v.Busy {
			t.Fatal("a slow CLI that's signed in was cut off")
		}
		s, _ := c.m.get(c.id)
		if _, err := s.Restart(context.Background()); err != nil {
			t.Fatal(err)
		}
		out.Store(true)
		c.send("mute")
		if p := c.idle("the check"); !strings.HasPrefix(p.Error, core.ErrAuthFailed+": ") {
			t.Errorf("page = %s %q", p.Status, p.Error)
		}
		out.Store(false) // signed in
		c.send("hi")
		if p := c.idle("the next answer"); p.AnswerMD != "Hello!" {
			t.Errorf("after signing in: %q %s", p.AnswerMD, p.Error)
		}
	})
}
