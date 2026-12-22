package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// MCP Apps (decision 0044), fixture mcp-apps-view (CLI 2.1.351, launched
// with CLAUDE_CODE_MCP_APPS_HOST=1): mcp_status gives each tool's view, the
// call's whole result is kept for it, and the CLI reads the view and calls
// a tool for it, answering with the request's id.
func TestMCPAppsView(t *testing.T) {
	evs := parseFixture(t, "mcp-apps-view")
	hints := ofKind(evs, core.EvToolHints)
	if len(hints) == 0 {
		t.Fatal("no tool hints")
	}
	tools := decode[core.ToolHints](t, hints[0]).Tools
	if h := tools["mcp__apps__weather"]; h.View != "ui://apps/weather" || h.Name != "weather" || h.Server != "apps" || h.AppOnly || h.ViewHidden {
		t.Errorf("weather = %+v", h)
	}
	if h := tools["mcp__apps__refresh"]; h.View != "ui://apps/weather" || !h.AppOnly || h.ViewHidden {
		t.Errorf("refresh = %+v", h)
	}
	if h := tools["mcp__apps__offered"]; h.View != "" {
		t.Errorf("offered = %+v", h)
	}

	var weather core.ToolFinished
	for _, e := range ofKind(evs, core.EvToolFinished) {
		if f := decode[core.ToolFinished](t, e); len(f.Result) > 0 {
			weather = f
		}
	}
	var r struct {
		Content           []map[string]any `json:"content"`
		StructuredContent map[string]any   `json:"structuredContent"`
	}
	if err := json.Unmarshal(weather.Result, &r); err != nil || r.StructuredContent["city"] != "Porto" || len(r.Content) != 1 || r.Content[0]["type"] != "text" {
		t.Errorf("weather's result = %s (%v)", weather.Result, err)
	}

	answers := map[string]core.ControlAnswer{}
	for _, e := range ofKind(evs, core.EvControlAnswer) {
		a := decode[core.ControlAnswer](t, e)
		answers[a.RequestID] = a
	}
	if a := answers["read"]; a.Error != "" || !strings.Contains(string(a.Result), `"mimeType":"text/html;profile=mcp-app"`) || !strings.Contains(string(a.Result), `"prefersBorder":true`) {
		t.Errorf("read = %+v", a)
	}
	var call struct {
		Content           []map[string]any `json:"content"`
		StructuredContent map[string]any   `json:"structuredContent"`
	}
	if a := answers["call"]; a.Error != "" || json.Unmarshal(a.Result, &call) != nil || call.StructuredContent["refreshed"] != true || len(call.Content) != 1 {
		t.Errorf("call = %+v", a)
	}
	if a := answers["other"]; !strings.Contains(a.Error, "ui://") {
		t.Errorf("a non-ui:// read = %+v", a)
	}
	// The view's call asked first, as the model's would.
	asked := ofKind(evs, core.EvApprovalAsked)
	if len(asked) != 1 || decode[core.ApprovalAsked](t, asked[0]).Tool != "mcp__apps__refresh" {
		t.Errorf("asked = %v", asked)
	}
}

// Without CLAUDE_CODE_MCP_APPS_HOST the CLI offers servers no views
// (fixture mcp-apps-off), and UNCLI doesn't set it.
func TestMCPAppsOff(t *testing.T) {
	var text string
	for _, e := range ofKind(parseFixture(t, "mcp-apps-off"), core.EvToolFinished) {
		text += decode[core.ToolFinished](t, e).Output
	}
	if !strings.Contains(text, "offered: {}") {
		t.Errorf("offered = %q", text)
	}
	a := New(nil)
	for _, on := range []bool{true, false} {
		cmd, err := a.BuildCommand("claude", core.LaunchSpec{MCPApps: on})
		if err != nil {
			t.Fatal(err)
		}
		if got := cmd.Env["CLAUDE_CODE_MCP_APPS_HOST"] == "1"; got != on {
			t.Errorf("MCPApps %v: env %v", on, cmd.Env)
		}
	}
}

// The requests for a view are as recorded in mcp-apps-view.in.jsonl, and
// nothing else is sent for one.
func TestEncodeViewRequests(t *testing.T) {
	in, err := os.ReadFile(filepath.Join(fixtures, "mcp-apps-view.in.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(in)), "\n") {
		var m struct {
			RequestID string `json:"request_id"`
		}
		_ = json.Unmarshal([]byte(l), &m)
		recorded[m.RequestID] = l
	}
	a := New(nil)
	for id, c := range map[string]core.Control{
		"view.read": {Kind: core.CtlReadView, RequestID: "read", Server: "apps", URI: "ui://apps/weather"},
		"view.call": {Kind: core.CtlCallViewTool, RequestID: "call", Server: "apps", Tool: "mcp__apps__refresh", Arguments: json.RawMessage(`{"city":"Porto"}`)},
	} {
		b, ok := a.EncodeControl(c)
		if !ok {
			t.Fatalf("%s: not encoded", id)
		}
		var got, want any
		_ = json.Unmarshal(b, &got)
		_ = json.Unmarshal([]byte(recorded[id]), &want)
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		if string(gb) != string(wb) {
			t.Errorf("%s = %s, want %s", id, gb, wb)
		}
	}
	for _, c := range []core.Control{
		{Kind: core.CtlReadView, RequestID: "x", Server: "apps", URI: "https://example.com/"},
		{Kind: core.CtlReadView, Server: "apps", URI: "ui://apps/weather"},
		{Kind: core.CtlCallViewTool, RequestID: "x", Server: "apps", Tool: "Bash"},
		{Kind: core.CtlCallViewTool, RequestID: "x", Tool: "mcp__apps__refresh"},
	} {
		if _, ok := a.EncodeControl(c); ok {
			t.Errorf("%+v encoded", c)
		}
	}
}
