package session

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// An MCP tool whose name fits more than one server's, or none (a CLI that
// names tools mcp_<server>_<tool>), is never run without the user, whatever
// the level, the host or the safe list say, and is refused if the host or
// the user would refuse any tool it could be.
func TestUnnamedToolNeverRunsByItself(t *testing.T) {
	for _, level := range []string{ModeNever, ModeUnsafe, ModeAlways} {
		h := newHarness(t, "single-turn")
		v, _ := h.m.Create("chat", "", "haiku")
		var asked []string
		h.m.d.HostTool = func(c HostToolCall) HostDecision {
			asked = append(asked, c.Server+"/"+c.Tool+string(c.Input))
			switch c.Tool {
			case "add_item":
				return HostDecision{Decision: actionRun}
			case "drop_all":
				return HostDecision{Decision: actionBlock, Reason: "Chat mode"}
			case "ask_me":
				return HostDecision{Decision: actionPrompt}
			}
			return HostDecision{}
		}
		for words, verdict := range map[string]string{"mcp_board_listed": store.Safe, "mcp__mine__listed": store.Safe, "mcp__mine__no": store.Blocked} {
			if err := h.db.SetSafeEntry(store.SafeEntry{Kind: store.KindTool, Words: words, Verdict: verdict}); err != nil {
				t.Fatal(err)
			}
		}
		s, _ := h.m.get(v.ID)
		if _, err := s.SetMode(level); err != nil {
			t.Fatal(err)
		}
		for _, x := range []struct {
			name   string
			maybe  []string
			action string
			reason string
		}{
			{"mcp_other_x", nil, actionPrompt, ""},
			{"mcp_board_listed", nil, actionPrompt, ""},
			{"mcp_b_add_item", []string{"mcp__b__add_item", "mcp__b_two__add_item"}, actionPrompt, ""},
			{"mcp_b_ask_me", []string{"mcp__b__ask_me", "mcp__b_two__add_item"}, actionPrompt, ""},
			{"mcp_mine_listed", []string{"mcp__mine__listed", "mcp__b__add_item"}, actionPrompt, ""},
			{"mcp_b_drop_all", []string{"mcp__b__add_item", "mcp__b_two__drop_all"}, actionBlock, "Chat mode"},
			{"mcp_mine_no", []string{"mcp__b__add_item", "mcp__mine__no"}, actionBlock, deniedByUser},
		} {
			got := s.verdictLocked(s.policyLocked(), core.ToolAction{Kind: core.ActMCP, Tool: x.name, Input: json.RawMessage(`{"id":1}`), Unresolved: true, MayBe: x.maybe})
			if got.action != x.action || got.reason != x.reason {
				t.Errorf("%s, %s: %+v", level, x.name, got)
			}
			if x.action == actionPrompt {
				if classes, ok := learnable(got.why); ok {
					t.Errorf("%s, %s: This is safe would remember %+v", level, x.name, classes)
				}
			}
		}
		if len(asked) == 0 || !strings.HasSuffix(asked[0], `{"id":1}`) {
			t.Errorf("%s: the host saw %v", level, asked)
		}
	}
}

// The Antigravity CLI names a host's tool one of two ways; the host's policy
// gives the same answer to both, and the card shows the same tool.
func TestHostPolicyForEitherToolName(t *testing.T) {
	h := newHarness(t, "single-turn")
	v, _ := h.m.Create("chat", "", "haiku")
	h.m.d.HostTool = func(c HostToolCall) HostDecision {
		if c.Server != "my_board" || string(c.Input) != `{"id":"42"}` {
			t.Errorf("asked about %s/%s %s", c.Server, c.Tool, c.Input)
		}
		switch c.Tool {
		case "get_card":
			return HostDecision{Decision: actionRun}
		case "delete_card":
			return HostDecision{Decision: actionBlock, Reason: "Chat mode"}
		}
		return HostDecision{Decision: actionPrompt, Prompt: &HostPrompt{Title: "Update the card"}}
	}
	s, _ := h.m.get(v.ID)
	d := antigravity.New(nil, t.TempDir()).NewDriver(core.LaunchSpec{Session: "s", Workdir: t.TempDir(),
		MCPConfig: []string{`{"mcpServers":{"my_board":{"type":"http","url":"http://127.0.0.1:1"},"my":{"type":"http","url":"http://127.0.0.1:2"}}}`},
		MCPTools:  map[string][]string{"my": {"notes"}}})
	n := 0
	ask := func(call string) core.ApprovalAsked {
		n++
		evs, _ := d.Feed([]byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"session/request_permission","params":{"toolCall":{"toolCallId":"c%d",%s},"options":[]}}`, n, n, call)))
		if len(evs) != 1 {
			t.Fatalf("events %+v", evs)
		}
		a, _ := core.Decode[core.ApprovalAsked](evs[0])
		return a
	}
	for tool, want := range map[string]string{"get_card": actionRun, "update_card": actionPrompt, "delete_card": actionBlock} {
		lazy := ask(`"name":"call_mcp_tool","kind":"execute","title":"MCP Tool ` + tool + `","rawInput":{"Arguments":{"id":"42"},"ServerName":"my_board","ToolName":"` + tool + `"}`)
		eager := ask(`"name":"mcp_my_board_` + tool + `","kind":"other","title":"Run mcp_my_board_` + tool + `","rawInput":{"id":"42","toolSummary":"A card"}`)
		if eager.Tool != lazy.Tool || eager.Tool != "mcp__my_board__"+tool || string(eager.Input) != string(lazy.Input) || eager.Description != lazy.Description {
			t.Errorf("%s: cards differ\n%+v\n%+v", tool, lazy, eager)
		}
		for _, a := range []core.ApprovalAsked{lazy, eager} {
			if got := s.verdictLocked(s.policyLocked(), a.Action); got.action != want || got.why[0].By != "host" {
				t.Errorf("%s: %+v, want %s", tool, got, want)
			}
		}
	}
}
