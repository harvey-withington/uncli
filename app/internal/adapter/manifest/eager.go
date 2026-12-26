package manifest

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// A CLI may name an MCP tool in one flat name, <prefix><server>_<tool>
// (tools.mcp.eager in its manifest). Server and tool names can hold
// underscores themselves, so the name isn't split: it's matched against the
// servers the session has, and their tools where those are known.

// eagerTool is an MCP tool called by its flat name: tool is what it
// resolved to, mcp__<server>__<tool>; else maybe is what it could be.
type eagerTool struct {
	tool  string
	maybe []string
}

// nameEager recognises a call made by a flat name, and gives it the title
// and arguments it would have if called the CLI's other way.
func (d *acp) nameEager(t *acpTool) {
	tl := d.a.M.Tools
	e := tl.MCP.Eager
	flat, ok := strings.CutPrefix(t.name, e.Prefix)
	if e.Prefix == "" || !ok || tl.Kinds[t.name] != "" {
		return
	}
	t.input = without(t.input, e.Drop)
	fits := fitting(flat, d.servers, d.spec.MCPTools)
	if len(fits) != 1 || !fits[0].sure {
		t.mcp = &eagerTool{}
		for _, f := range fits {
			t.mcp.maybe = append(t.mcp.maybe, f.name())
		}
		return
	}
	t.mcp = &eagerTool{tool: fits[0].name()}
	if e.Title != "" {
		t.title = strings.ReplaceAll(e.Title, "{tool}", fits[0].tool)
	}
}

// action is the call in UNCLI's terms.
func (m *eagerTool) action(t *acpTool) core.ToolAction {
	return core.ToolAction{Kind: core.ActMCP, Tool: t.identity(), Input: t.input, Unresolved: m.tool == "", MayBe: m.maybe}
}

// fit is a server and tool a flat name could mean. sure: nothing says the
// server doesn't have the tool.
type fit struct {
	server, tool string
	sure         bool
}

func (f fit) name() string { return "mcp__" + f.server + "__" + f.tool }

// fitting are the tools a flat name (<server>_<tool>) could mean. Servers
// known not to have the tool count only when no other fits: the list may be
// out of date, so it can't settle the name, but the tool can still be
// refused by the name it would have.
func fitting(flat string, servers []string, known map[string][]string) []fit {
	var sure, unsure []fit
	for _, s := range servers {
		for _, written := range slices.Compact([]string{s, core.MCPServerToolName(s)}) {
			tool, ok := strings.CutPrefix(flat, written+"_")
			if !ok || tool == "" {
				continue
			}
			tools, listed := known[s]
			if f := (fit{server: s, tool: tool, sure: !listed || slices.Contains(tools, tool)}); f.sure {
				sure = append(sure, f)
			} else {
				unsure = append(unsure, f)
			}
			break
		}
	}
	if len(sure) > 0 {
		return sure
	}
	return unsure
}

// without is a JSON object without some of its fields.
func without(raw json.RawMessage, drop []string) json.RawMessage {
	var m map[string]json.RawMessage
	if len(drop) == 0 || json.Unmarshal(raw, &m) != nil || m == nil {
		return raw
	}
	had := len(m)
	for _, k := range drop {
		delete(m, k)
	}
	if len(m) == had {
		return raw
	}
	b, _ := json.Marshal(m)
	return b
}
