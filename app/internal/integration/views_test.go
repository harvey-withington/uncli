//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/store"
)

// An MCP tool's view through the real CLI (MCP Apps, decision 0044): the
// tool call carries its view and whole result, the view is read through the
// CLI, and a tool only views may call runs for it, answered as the model's
// would be; turned off, the server isn't offered views
// (testdata/streams/claude/mcp-apps.mjs). Two small turns (Haiku).
func TestToolViews(t *testing.T) {
	config, dir := t.TempDir(), t.TempDir()
	server, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "streams", "claude", "mcp-apps.mjs"))
	cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"apps": map[string]any{"command": "node", "args": []string{filepath.ToSlash(server)}}}})
	os.WriteFile(filepath.Join(dir, "mcp.json"), cfg, 0o644)
	os.WriteFile(filepath.Join(config, "profiles.yaml"), []byte(`profiles:
  - id: apps
    label: Apps
    folder: pick
    model: haiku
    tools: [Read]
    isolated: true
    permission_mode: default
    mcp_config: ["`+filepath.ToSlash(filepath.Join(dir, "mcp.json"))+`"]
`), 0o644)
	svc, _ := open(t, config)
	defer svc.Close()
	ctx := context.Background()
	if _, err := svc.InstallCLI(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := svc.Sessions.Create("apps", t.TempDir(), "haiku")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Sessions.Send(ctx, v.ID, "Call the apps weather tool once for Porto, then reply with exactly what it returned."); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	p := last(t, svc, v.ID)
	var item *store.TraceItem
	for i := range p.Trace {
		if p.Trace[i].Name == "mcp__apps__weather" {
			item = &p.Trace[i]
		}
	}
	if item == nil || item.View == nil || item.View.URI != "ui://apps/weather" || !strings.Contains(string(item.View.Result), `"structuredContent"`) {
		t.Fatalf("the weather call = %+v", item)
	}

	rctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	res, err := svc.Sessions.ReadView(rctx, v.ID, "apps", "ui://apps/weather")
	if err != nil || !strings.Contains(string(res), "text/html;profile=mcp-app") || !strings.Contains(string(res), "Refresh") {
		t.Fatalf("read: %.200s, %v", res, err)
	}
	res, err = svc.Sessions.CallViewTool(rctx, v.ID, "apps", "refresh", json.RawMessage(`{"city":"Porto"}`))
	if err != nil || !strings.Contains(string(res), `"refreshed":true`) {
		t.Fatalf("call: %s, %v", res, err)
	}
	if _, err := svc.Sessions.CallViewTool(rctx, v.ID, "apps", "nope", nil); err == nil {
		t.Error("a tool the server doesn't have was called")
	}

	// Off: the next message restarts the CLI without offering views.
	prefs := svc.Preferences()
	prefs.MCPApps = false
	if _, err := svc.SetPreferences(prefs); err != nil {
		t.Fatal(err)
	}
	if err := svc.Sessions.Send(ctx, v.ID, "Call the apps offered tool once, then reply with exactly what it returned."); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	p = last(t, svc, v.ID)
	offered := ""
	for _, it := range p.Trace {
		if it.Name == "mcp__apps__offered" {
			offered = it.Output
		}
	}
	if !strings.Contains(offered, "offered: {}") {
		t.Errorf("offered with views off = %q", offered)
	}
	if _, err := svc.Sessions.ReadView(rctx, v.ID, "apps", "ui://apps/weather"); err == nil {
		t.Error("a view was read with views off")
	}
}
