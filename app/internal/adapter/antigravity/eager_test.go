package antigravity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// The CLI over ACP as measured on 1.6.4 (2026-12-26), for what the
// recordings don't hold: MCP tools loaded up front, and refusals.

// conversation is a driver with its session ready and a turn sent.
type conversation struct {
	t    *testing.T
	d    core.Driver
	sent []map[string]any
	call int
}

func converse(t *testing.T, spec core.LaunchSpec) *conversation {
	t.Helper()
	spec.Session, spec.Workdir = "s1", t.TempDir()
	c := &conversation{t: t, d: New(nil, t.TempDir()).NewDriver(spec)}
	c.write(c.d.Start()...)
	c.feed(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}`)
	c.feed(`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"x"}}`)
	c.turn("Add milk.")
	return c
}

func (c *conversation) write(ls ...[]byte) {
	for _, l := range ls {
		if l == nil {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(l, &m); err != nil {
			c.t.Fatalf("driver wrote %q", l)
		}
		c.sent = append(c.sent, m)
	}
}

func (c *conversation) feed(line string) []core.Event {
	evs, out := c.d.Feed([]byte(line))
	c.write(out...)
	return evs
}

func (c *conversation) turn(text string) {
	b, err := c.d.Turn(core.UserTurn{Text: text})
	if err != nil {
		c.t.Fatal(err)
	}
	c.write(b)
}

// ask is the CLI asking about a tool call.
func (c *conversation) ask(name, kind, title, input string) core.ApprovalAsked {
	c.t.Helper()
	c.call++
	call := fmt.Sprintf(`"toolCallId":"c%d","name":%q,"kind":%q,"title":%q,"rawInput":%s`, c.call, name, kind, title, input)
	c.feed(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"x","update":{"sessionUpdate":"tool_call",` + call + `,"status":"in_progress"}}}`)
	evs := c.feed(fmt.Sprintf(`{"jsonrpc":"2.0","id":"p%d","method":"session/request_permission","params":{"sessionId":"x","toolCall":{%s},"options":[{"optionId":"allow","kind":"allow_once"},{"optionId":"deny","kind":"reject_once"}]}}`, c.call, call))
	asked := ofKind[core.ApprovalAsked](evs, core.EvApprovalAsked)
	if len(asked) != 1 {
		c.t.Fatalf("asked %+v", asked)
	}
	return asked[0]
}

func (c *conversation) eager(name string) core.ApprovalAsked {
	c.t.Helper()
	return c.ask(name, "other", "Run "+name, `{"text":"milk","toolSummary":"Add milk item"}`)
}

func (c *conversation) lazy(server, tool string) core.ApprovalAsked {
	c.t.Helper()
	return c.ask("call_mcp_tool", "execute", "MCP Tool "+tool, fmt.Sprintf(`{"Arguments":{"text":"milk"},"ServerName":%q,"ToolName":%q}`, server, tool))
}

func (c *conversation) refuse(a core.ApprovalAsked, why string) {
	c.t.Helper()
	b, ok := c.d.Control(core.Control{Kind: core.CtlApprove, RequestID: a.RequestID, Message: why})
	if !ok {
		c.t.Fatal("no answer")
	}
	c.write(b)
}

func (c *conversation) say(text string) {
	c.feed(fmt.Sprintf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"x","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":%q}}}}`, text))
}

// end is the CLI ending the prompt it was last sent.
func (c *conversation) end(stop string) []core.Event {
	c.t.Helper()
	id, _ := json.Marshal(c.prompts()[len(c.prompts())-1]["id"])
	return c.feed(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":{"stopReason":%q,"usage":{"inputTokens":10,"outputTokens":2}}}`, id, stop))
}

func (c *conversation) prompts() []map[string]any {
	var out []map[string]any
	for _, m := range c.sent {
		if m["method"] == "session/prompt" {
			out = append(out, m)
		}
	}
	return out
}

func promptText(m map[string]any) string {
	return m["params"].(map[string]any)["prompt"].([]any)[0].(map[string]any)["text"].(string)
}

func servers(names ...string) core.LaunchSpec {
	m := map[string]any{}
	for _, n := range names {
		m[n] = map[string]any{"type": "http", "url": "http://127.0.0.1:1/" + n}
	}
	b, _ := json.Marshal(map[string]any{"mcpServers": m})
	return core.LaunchSpec{MCPConfig: []string{string(b)}}
}

// A tool loaded up front (mcp_<server>_<tool>, what the CLI does when it
// can't write its tool files) is the same tool to UNCLI as one called
// through call_mcp_tool: its name, its arguments and its words.
func TestEagerToolIsTheSameTool(t *testing.T) {
	c := converse(t, servers("board_app", "notes"))
	lazy, eager := c.lazy("board_app", "add_checklist_items"), c.eager("mcp_board_app_add_checklist_items")
	if want := "mcp__board_app__add_checklist_items"; eager.Tool != want || eager.Action.Tool != want || lazy.Tool != want || eager.Action.Kind != core.ActMCP {
		t.Errorf("eager = %+v\nlazy = %+v", eager, lazy)
	}
	for _, a := range []core.ApprovalAsked{lazy, eager} {
		if string(a.Input) != `{"text":"milk"}` || string(a.Action.Input) != `{"text":"milk"}` || a.Description != "MCP Tool add_checklist_items" {
			t.Errorf("%s: input %s, action %s, description %q", a.Tool, a.Input, a.Action.Input, a.Description)
		}
	}
}

func TestEagerNamesThatDontResolve(t *testing.T) {
	two := servers("board", "board_two")
	told := two
	told.MCPTools = map[string][]string{"board": {"get_card", "two_add"}, "board_two": {"add_item"}}
	dash := servers("my-board", "my_board")
	for _, x := range []struct {
		about, name string
		spec        core.LaunchSpec
		want        string   // resolved to
		maybe       []string // or what it could be
	}{
		{"one server starts another's name", "mcp_board_get_card", two, "mcp__board__get_card", nil},
		{"either server", "mcp_board_two_add_item", two, "", []string{"mcp__board__two_add_item", "mcp__board_two__add_item"}},
		{"the host says which has it", "mcp_board_two_add_item", told, "mcp__board_two__add_item", nil},
		{"and the other way", "mcp_board_two_add", told, "mcp__board__two_add", nil},
		{"a tool its server doesn't have", "mcp_board_drop_all", told, "", []string{"mcp__board__drop_all"}},
		{"names that differ by a mark", "mcp_my-board_x", dash, "mcp__my-board__x", nil},
		{"no such server", "mcp_other_get_card", two, "", nil},
		{"a server with no tool", "mcp_board_", two, "", nil},
		{"no servers at all", "mcp_board_get_card", core.LaunchSpec{}, "", nil},
	} {
		a := converse(t, x.spec).eager(x.name)
		if x.want != "" {
			if a.Tool != x.want || a.Action.Unresolved {
				t.Errorf("%s: %+v", x.about, a)
			}
			continue
		}
		if a.Tool != x.name || a.Action.Kind != core.ActMCP || !a.Action.Unresolved || strings.Join(a.Action.MayBe, " ") != strings.Join(x.maybe, " ") {
			t.Errorf("%s: %+v", x.about, a)
		}
	}
}

// The CLI takes no reason with a refusal, and ends the turn with no reply:
// the model is told why at once, in the same turn, and answers.
func TestRefusalIsExplainedToTheModel(t *testing.T) {
	for _, why := range []string{"Suggest mode is on: the board can't be changed.", "Denied by the user in UNCLI."} {
		c := converse(t, servers("board"))
		c.refuse(c.lazy("board", "add_item"), why)
		if evs := c.end("end_turn"); len(ofKind[core.TurnResult](evs, core.EvTurnResult)) != 0 {
			t.Errorf("the turn ended, blank: %+v", evs)
		}
		ps := c.prompts()
		if len(ps) != 2 {
			t.Fatalf("%d prompts", len(ps))
		}
		if note := promptText(ps[1]); !strings.Contains(note, why) || !strings.Contains(note, "add_item") || !strings.Contains(note, "not from the user") {
			t.Errorf("told %q", note)
		}
		c.say("I couldn't: " + why)
		res := ofKind[core.TurnResult](c.end("end_turn"), core.EvTurnResult)
		if len(res) != 1 || res[0].IsError || res[0].Usage.InputTokens != 20 || res[0].Usage.OutputTokens != 4 {
			t.Errorf("result = %+v", res)
		}
		if len(c.prompts()) != 2 {
			t.Error("told again after it answered")
		}
	}
}

func TestRefusalNotesOnlyWhenNeeded(t *testing.T) {
	ended := func(evs []core.Event) bool { return len(ofKind[core.TurnResult](evs, core.EvTurnResult)) == 1 }

	// It said something after the refusal: that's the answer.
	c := converse(t, servers("board"))
	c.refuse(c.lazy("board", "add_item"), "no")
	c.say("I wasn't allowed to.")
	if !ended(c.end("end_turn")) || len(c.prompts()) != 1 {
		t.Error("a reply after a refusal: told all the same")
	}
	// The next turn starts clean.
	c.turn("Thanks.")
	if !ended(c.end("end_turn")) || len(c.prompts()) != 2 {
		t.Error("an old refusal was told in the next turn")
	}

	// What it said before the refusal doesn't explain it.
	c = converse(t, servers("board"))
	c.say("Adding it.")
	c.refuse(c.lazy("board", "add_item"), "no")
	if ended(c.end("end_turn")) || len(c.prompts()) != 2 {
		t.Error("text before the refusal counted as an answer to it")
	}

	// Stopped by the user: over.
	c = converse(t, servers("board"))
	c.refuse(c.lazy("board", "add_item"), "The user stopped this turn.")
	if b, ok := c.d.Control(core.Control{Kind: core.CtlInterrupt}); ok {
		c.write(b)
	}
	if !ended(c.end("end_turn")) || len(c.prompts()) != 1 {
		t.Error("a stopped turn went on")
	}

	// No refusal, no text: nothing to tell.
	c = converse(t, servers("board"))
	if !ended(c.end("end_turn")) || len(c.prompts()) != 1 {
		t.Error("a blank turn with no refusal was told something")
	}

	// A model that only tries again can't keep the turn going.
	c = converse(t, servers("board"))
	for i := 0; i < 20; i++ {
		c.refuse(c.lazy("board", "add_item"), "no")
		if ended(c.end("end_turn")) {
			if n := len(c.prompts()); n < 2 || n > 5 {
				t.Errorf("ended after %d prompts", n)
			}
			return
		}
	}
	t.Error("refusals went round for ever")
}
