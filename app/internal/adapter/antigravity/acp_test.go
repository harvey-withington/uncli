package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	plugin "github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/attach"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// The built-in adapter's ACP driver against the 1.6.4 recordings
// (testdata/streams/antigravity/1.6.4, recorded over ACP by uncli-record,
// decision 0050): it must send what was sent, line for line, and read
// what came back.

const acpStreams = "../../../testdata/streams/antigravity/" + PinnedVersion

// acpFixture is how a recording was made: what uncli-record's agyFixtures
// say for it.
type acpFixture struct {
	spec   core.LaunchSpec
	deny   []string
	cancel int
}

var acpFixtures = map[string]acpFixture{
	"tools-allow":     {},
	"tools-deny":      {deny: []string{"run_command"}},
	"mcp-tool":        {deny: []string{"mcp__notes__delete_note"}},
	"multi-turn":      {},
	"resume":          {},
	"instructions":    {spec: core.LaunchSpec{AppendPrompt: "End every reply with the word PINEAPPLE on a line of its own."}},
	"plan":            {spec: core.LaunchSpec{PermissionMode: "plan"}},
	"subagent":        {},
	"cancel":          {cancel: 3},
	"error-bad-model": {spec: core.LaunchSpec{Model: "no-such-model"}},
}

type acpReplay struct {
	events []core.Event
	sent   []map[string]any
	asked  []core.ApprovalAsked
	text   string
}

func readJSONL(t *testing.T, path string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		out = append(out, m)
	}
	return out
}

// playACP feeds a recording through the adapter's driver as uncli-record
// drove agy: each turn once the session is ready or the last turn ended,
// approvals answered as the fixture says.
func playACP(t *testing.T, name string) acpReplay {
	t.Helper()
	return playWith(t, name, New(nil, t.TempDir()).NewDriver)
}

func playWith(t *testing.T, name string, driver func(core.LaunchSpec) core.Driver) acpReplay {
	t.Helper()
	f := acpFixtures[name]
	in := readJSONL(t, filepath.Join(acpStreams, name+".in.jsonl"))
	var turns []string
	for _, m := range in {
		switch m["method"] {
		case "session/prompt":
			p := m["params"].(map[string]any)["prompt"].([]any)[0].(map[string]any)
			turns = append(turns, p["text"].(string))
		case "session/load":
			f.spec.ResumeID = m["params"].(map[string]any)["sessionId"].(string)
		}
	}
	spec := f.spec
	spec.Workdir = `C:\uncli-spike`
	if spec.Model == "" {
		spec.Model = "gemini-4-hydrogen-low"
	}
	d := driver(spec)
	var r acpReplay
	write := func(ls ...[]byte) {
		for _, l := range ls {
			if l == nil {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal(l, &m); err != nil {
				t.Fatalf("driver wrote %q", l)
			}
			r.sent = append(r.sent, m)
		}
	}
	turn, deltas := 0, 0
	next := func() {
		if turn < len(turns) {
			b, err := d.Turn(core.UserTurn{Text: turns[turn]})
			if err != nil {
				t.Fatal(err)
			}
			turn++
			write(b)
		}
	}
	write(d.Start()...)
	b, err := os.ReadFile(filepath.Join(acpStreams, name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		evs, replies := d.Feed([]byte(l))
		write(replies...)
		for _, e := range evs {
			r.events = append(r.events, e)
			switch e.Kind {
			case core.EvSessionReady:
				if turn == 0 {
					next()
				}
			case core.EvTurnResult:
				next()
			case core.EvTextDelta:
				v, _ := core.Decode[core.TextDelta](e)
				r.text += v.Text
				fallthrough
			case core.EvThinking:
				if deltas++; f.cancel > 0 && deltas == f.cancel {
					if b, ok := d.Control(core.Control{Kind: core.CtlInterrupt}); ok {
						write(b)
					}
				}
			case core.EvApprovalAsked:
				ap, _ := core.Decode[core.ApprovalAsked](e)
				r.asked = append(r.asked, ap)
				allow := !slices.Contains(f.deny, ap.Tool)
				b, ok := d.Control(core.Control{Kind: core.CtlApprove, RequestID: ap.RequestID, Allow: allow})
				if !ok {
					t.Fatalf("no answer for %s", ap.RequestID)
				}
				write(b)
			}
		}
	}
	return r
}

func ofKind[T any](evs []core.Event, k core.EventKind) []T {
	var out []T
	for _, e := range evs {
		if e.Kind == k {
			v, _ := core.Decode[T](e)
			out = append(out, v)
		}
	}
	return out
}

// The driver sends what was recorded, and reads every line.
func TestACPRecordings(t *testing.T) {
	for name := range acpFixtures {
		t.Run(name, func(t *testing.T) {
			r := playACP(t, name)
			want := readJSONL(t, filepath.Join(acpStreams, name+".in.jsonl"))
			if !reflect.DeepEqual(r.sent, want) {
				got, _ := json.MarshalIndent(r.sent, "", " ")
				t.Errorf("sent:\n%s", got)
			}
			for _, e := range r.events {
				if e.Kind == core.EvUnknown {
					t.Errorf("unread line: %s", e.Raw)
				}
			}
		})
	}
}

// The Antigravity CLI as a provider plugin (testdata/providers/
// antigravity-acp, the manifest this adapter's acp.yaml is copied from)
// drives the CLI as the built-in adapter does.
func TestPluginManifestMatches(t *testing.T) {
	m, _, err := plugin.Load("../../../testdata/providers/antigravity-acp")
	if err != nil {
		t.Fatal(err)
	}
	p := plugin.New(m, nil, t.TempDir(), "")
	for name := range acpFixtures {
		t.Run(name, func(t *testing.T) {
			got, want := playWith(t, name, p.NewDriver), playACP(t, name)
			if !reflect.DeepEqual(got.sent, want.sent) {
				t.Errorf("the plugin sent %v\nthe adapter %v", got.sent, want.sent)
			}
			if len(got.events) != len(want.events) {
				t.Fatalf("the plugin read %d events, the adapter %d", len(got.events), len(want.events))
			}
			for i := range got.events {
				if g, w := got.events[i], want.events[i]; g.Kind != w.Kind || timeless(g) != timeless(w) {
					t.Errorf("event %d: the plugin's %s %s, the adapter's %s %s", i, g.Kind, g.Data, w.Kind, w.Data)
				}
			}
		})
	}
}

// timeless is an event's data without how long the replay took.
func timeless(e core.Event) string {
	if e.Kind == core.EvTurnResult {
		r, _ := core.Decode[core.TurnResult](e)
		r.DurationMS = 0
		b, _ := json.Marshal(r)
		return string(b)
	}
	return string(e.Data)
}

// Each tool call asks, as UNCLI's tools: read, write and shell.
func TestACPTools(t *testing.T) {
	r := playACP(t, "tools-allow")
	var kinds []string
	for _, a := range r.asked {
		kinds = append(kinds, a.Tool+":"+a.Action.Kind)
	}
	if want := []string{"read_file:" + core.ActRead, "write_file:" + core.ActWrite, "run_command:" + core.ActShell}; !reflect.DeepEqual(kinds, want) {
		t.Errorf("asked %v, want %v", kinds, want)
	}
	if !strings.Contains(r.asked[0].Action.Path, "note.txt") || !strings.Contains(r.asked[2].Action.Command, "Get-Content") {
		t.Errorf("actions = %+v", r.asked)
	}
	if !strings.Contains(strings.ToLower(r.text), "teal") {
		t.Errorf("answer %q", r.text)
	}
	res := ofKind[core.TurnResult](r.events, core.EvTurnResult)
	if len(res) != 1 || res[0].IsError || res[0].Usage.InputTokens == 0 || res[0].Usage.OutputTokens == 0 {
		t.Errorf("results = %+v", res)
	}
}

// The CLI writes a finished call's path as /C:/dir/file; the page lists the
// file as Windows names it, as the approval card did.
func TestACPWindowsPaths(t *testing.T) {
	r := playACP(t, "tools-allow")
	files := ofKind[core.FileTouched](r.events, core.EvFileTouched)
	if len(files) != 1 || files[0].Path != `C:\uncli-spike\colour.txt` {
		t.Errorf("touched %+v", files)
	}
	for _, a := range r.asked {
		if strings.HasPrefix(a.Action.Path, "/") {
			t.Errorf("card's path %q", a.Action.Path)
		}
	}
}

// It takes every file UNCLI attaches: over ACP each format was played to the
// model (1.6.1).
func TestCapabilitiesAttachments(t *testing.T) {
	c := New(nil, t.TempDir()).Capabilities()
	for _, mediaType := range attach.Types() {
		if !c.Takes(mediaType) {
			t.Errorf("%s isn't taken", mediaType)
		}
	}
}

// A refused call doesn't run, and the trace says it was denied.
func TestACPDenied(t *testing.T) {
	r := playACP(t, "tools-deny")
	if len(r.asked) != 1 || r.asked[0].Tool != "run_command" {
		t.Fatalf("asked %+v", r.asked)
	}
	var denied bool
	for _, f := range ofKind[core.ToolFinished](r.events, core.EvToolFinished) {
		if f.ID == r.asked[0].ToolUseID {
			denied = f.Denied && !f.OK
		}
	}
	if !denied {
		t.Errorf("the refused call isn't denied: %+v", ofKind[core.ToolFinished](r.events, core.EvToolFinished))
	}
}

// An MCP tool's card names it by server and tool, as the safe list and a
// host's policy do, with its arguments.
func TestACPMCPTool(t *testing.T) {
	r := playACP(t, "mcp-tool")
	var mcp []string
	for _, a := range r.asked {
		if a.Action.Kind == core.ActMCP {
			mcp = append(mcp, a.Tool)
			if a.Action.Tool != a.Tool || !strings.Contains(string(a.Action.Input), "groceries") {
				t.Errorf("action = %+v", a.Action)
			}
		}
	}
	if want := []string{"mcp__notes__read_note", "mcp__notes__delete_note"}; !reflect.DeepEqual(mcp, want) {
		t.Errorf("MCP calls asked %v, want %v", mcp, want)
	}
}

// Resuming loads the conversation without showing it again.
func TestACPResume(t *testing.T) {
	r := playACP(t, "resume")
	if strings.TrimSpace(r.text) != "42" {
		t.Errorf("answer %q, want just 42 (not the replayed conversation)", r.text)
	}
}

// The session's instructions reach the CLI, and it follows them.
func TestACPInstructions(t *testing.T) {
	r := playACP(t, "instructions")
	if !strings.Contains(r.text, "PINEAPPLE") {
		t.Errorf("answer %q", r.text)
	}
}

// Plan mode is the CLI's own plan mode, set as the session starts.
func TestACPPlanMode(t *testing.T) {
	r := playACP(t, "plan")
	var set bool
	for _, m := range r.sent {
		if m["method"] == "session/set_mode" {
			set = m["params"].(map[string]any)["modeId"] == "plan"
		}
	}
	if !set {
		t.Error("plan mode wasn't set")
	}
	for _, a := range r.asked {
		if a.Action.Kind == core.ActWrite && strings.Contains(a.Action.Path, `C:\uncli-spike`) {
			t.Errorf("plan mode wrote in the workspace: %+v", a.Action)
		}
	}
}

// A sub-agent is a tool call of its own, and its tools still ask: over
// ACP they come as the session's own calls.
func TestACPSubagent(t *testing.T) {
	r := playACP(t, "subagent")
	var started bool
	for _, s := range ofKind[core.ToolStarted](r.events, core.EvToolStarted) {
		started = started || s.Name == "invoke_subagent"
	}
	if !started || len(r.asked) != 1 || r.asked[0].Tool != "read_file" {
		t.Errorf("started %v, asked %+v", started, r.asked)
	}
	if !strings.Contains(strings.ToLower(r.text), "teal") {
		t.Errorf("answer %q", r.text)
	}
}

// Stopping a turn cancels it.
func TestACPCancel(t *testing.T) {
	r := playACP(t, "cancel")
	res := ofKind[core.TurnResult](r.events, core.EvTurnResult)
	if len(res) != 1 || !res[0].Interrupted {
		t.Errorf("results = %+v", res)
	}
}

// A model the CLI doesn't have is said, though the CLI carries on with
// its own.
func TestACPBadModel(t *testing.T) {
	r := playACP(t, "error-bad-model")
	errs := ofKind[core.ErrorInfo](r.events, core.EvError)
	if len(errs) != 1 || !strings.Contains(errs[0].Message, "no-such-model") || errs[0].Fatal {
		t.Errorf("errors = %+v", errs)
	}
}
