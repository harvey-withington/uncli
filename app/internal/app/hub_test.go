package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/session"
)

const grokPlugin = "../../testdata/providers/grok/" + manifest.File

// hubServer serves an index of the given plugin manifests (id → text).
type hubServer struct {
	*httptest.Server
	mu    sync.Mutex
	index hub.Index
}

func newHubServer(t *testing.T) *hubServer {
	h := &hubServer{}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		_ = json.NewEncoder(w).Encode(h.index)
	}))
	t.Cleanup(h.Close)
	return h
}

// set builds the index from manifests, as the hub's tooling does.
func (h *hubServer) set(t *testing.T, manifests map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for id, text := range manifests {
		_ = os.MkdirAll(filepath.Join(dir, id), 0o755)
		_ = os.WriteFile(filepath.Join(dir, id, manifest.File), []byte(text), 0o644)
		_ = os.WriteFile(filepath.Join(dir, id, hub.InfoFile), []byte(`{"description":"xAI's coding agent."}`), 0o644)
	}
	idx, err := hub.BuildIndex(dir, hub.Builtin)
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.index = idx
	h.mu.Unlock()
}

func hubPlugin(l HubListing, id string) (HubPlugin, bool) {
	for _, p := range l.Plugins {
		if p.ID == id {
			return p, true
		}
	}
	return HubPlugin{}, false
}

func TestPluginHub(t *testing.T) {
	grok, err := os.ReadFile(grokPlugin)
	if err != nil {
		t.Fatal(err)
	}
	srv := newHubServer(t)
	srv.set(t, map[string]string{"grok": string(grok)})
	svc := pluginService(t, t.TempDir(), nil)
	svc.hub.URL = srv.URL
	ctx := context.Background()

	l := svc.PluginHub(ctx, true)
	g, ok := hubPlugin(l, "grok")
	if l.Error != "" || l.Fetched == "" || !ok || g.Installed != "" || g.Status != "untested" || g.Name != "Grok Build" || g.Protocol != "acp" {
		t.Fatalf("listing = %+v", l)
	}

	// Installed: listed at once, without a restart, and disabled.
	ps, err := svc.InstallHubPlugin("grok")
	if err != nil {
		t.Fatal(err)
	}
	var p Provider
	for _, x := range ps {
		if x.ID == "grok" {
			p = x
		}
	}
	if p.Plugin == nil || p.Plugin.Enabled || p.Plugin.Error != "" {
		t.Fatalf("installed = %+v", p)
	}
	if g, _ := hubPlugin(svc.PluginHub(ctx, false), "grok"); g.Installed != "same" {
		t.Errorf("after installing: %q", g.Installed)
	}
	if _, _, err := svc.CreateSessionWith(session.NewSession{Profile: "chat", Provider: "grok"}); err == nil {
		t.Error("a session started on a plugin not enabled")
	}
	if err := svc.EnablePlugin("grok", p.Plugin.Hash); err != nil {
		t.Fatal(err)
	}
	v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "chat", Provider: "grok"})
	if err != nil {
		t.Fatal(err)
	}

	// The hub has a newer one: an update. Edited here: said so.
	srv.set(t, map[string]string{"grok": string(grok) + "\n# a newer one\n"})
	if g, _ := hubPlugin(svc.PluginHub(ctx, true), "grok"); g.Installed != "update" {
		t.Errorf("with a newer one: %q", g.Installed)
	}
	mine := filepath.Join(svc.pluginsDir(), "grok", manifest.File)
	_ = os.WriteFile(mine, append(grok, "\n# mine\n"...), 0o644)
	if g, _ := hubPlugin(svc.PluginHub(ctx, false), "grok"); g.Installed != "edited" {
		t.Errorf("edited here: %q", g.Installed)
	}
	// Updating replaces it, and it needs enabling again.
	if _, err := svc.InstallHubPlugin("grok"); err != nil {
		t.Fatal(err)
	}
	if q, _ := providerNamed(svc, "grok"); q.Plugin.Enabled || !q.Plugin.Changed {
		t.Errorf("after updating: %+v", q.Plugin)
	}

	// Share and report fill in the hub's forms.
	share, err := svc.PluginShareURL("grok")
	if u, _ := url.Parse(share); err != nil || !strings.HasPrefix(share, hub.Repo+"/issues/new?") ||
		u.Query().Get("template") != "plugin.yml" || !strings.Contains(u.Query().Get("manifest"), "id: grok") {
		t.Errorf("share = %s, %v", share, err)
	}
	report, err := svc.PluginReportURL("grok", false)
	q, _ := providerNamed(svc, "grok")
	if u, _ := url.Parse(report); err != nil || u.Query().Get("works") != "No" || u.Query().Get("hash") != q.Plugin.Hash ||
		u.Query().Get("platform") == "" || u.Query().Get("cli-version") != "1.0.50" {
		t.Errorf("report = %s, %v", report, err)
	}

	// Removed: gone at once, the CLI it downloaded too, and no other's; its
	// session keeps its pages and can't go on.
	clis := filepath.Join(svc.Paths.Cache, "cli")
	for _, id := range []string{"grok", "claude"} {
		_ = os.MkdirAll(filepath.Join(clis, id, "1.0.0"), 0o755)
		_ = os.WriteFile(filepath.Join(clis, id, "1.0.0", "cli.exe"), []byte("x"), 0o755)
	}
	if _, err := svc.RemovePlugin("grok"); err != nil {
		t.Fatal(err)
	}
	if _, ok := providerNamed(svc, "grok"); ok {
		t.Error("still listed after removing")
	}
	if _, err := os.Stat(filepath.Join(svc.pluginsDir(), "grok")); !os.IsNotExist(err) {
		t.Error("its folder is still there")
	}
	if left, _ := filepath.Glob(filepath.Join(clis, "*")); len(left) != 1 || filepath.Base(left[0]) != "claude" {
		t.Errorf("downloads left: %v", left)
	}
	// A folder that took a built-in's id goes without that CLI's download.
	_ = os.MkdirAll(filepath.Join(svc.pluginsDir(), "claude"), 0o755)
	_ = os.WriteFile(filepath.Join(svc.pluginsDir(), "claude", manifest.File), grok, 0o644)
	svc.ReloadPlugins()
	if _, err := svc.RemovePlugin("claude"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(clis, "claude", "1.0.0", "cli.exe")); err != nil {
		t.Error("the built-in's download went with it")
	}
	if _, err := svc.Sessions.View(v.ID); err != nil {
		t.Error(err)
	}
	if err := svc.Sessions.Send(ctx, v.ID, "hi"); err == nil {
		t.Error("a removed plugin's session started")
	}
	if g, _ := hubPlugin(svc.PluginHub(ctx, false), "grok"); g.Installed != "" {
		t.Errorf("after removing: %q", g.Installed)
	}
}

// What the hub can't make UNCLI install.
func TestPluginHubRefuses(t *testing.T) {
	grok, _ := os.ReadFile(grokPlugin)
	srv := newHubServer(t)
	srv.set(t, map[string]string{"grok": string(grok)})
	srv.mu.Lock()
	srv.index.Plugins[0].Files[manifest.File] += "\n# tampered\n" // no longer its hash
	srv.index.Plugins = append(srv.index.Plugins, hub.Entry{ID: "../evil", Hash: "x", Files: map[string]string{}})
	srv.mu.Unlock()
	svc := pluginService(t, t.TempDir(), nil)
	svc.hub.URL = srv.URL
	svc.PluginHub(context.Background(), true)
	if _, err := svc.InstallHubPlugin("grok"); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a tampered manifest: %v", err)
	}
	if _, err := svc.InstallHubPlugin("../evil"); err == nil {
		t.Error("a path was installed")
	}
	if _, err := svc.RemovePlugin("claude"); err == nil {
		t.Error("a built-in was removed")
	}
}

// The models a plugin's session reports (an ACP agent's, as its
// conversation starts) are kept, through a restart, for its model picker.
func TestReportedModels(t *testing.T) {
	config := t.TempDir()
	svc := pluginService(t, config, map[string]string{"antigravity-manifest": agyText(t)})
	ms := []core.ModelInfo{{Value: "auto", DisplayName: "Auto"}, {Value: "gemini-2.5-pro", DisplayName: "gemini-2.5-pro"}}
	svc.reportedModels("antigravity-manifest", ms)
	c, _ := svc.cli("antigravity-manifest")
	c.mu.Lock()
	got := svc.reportedOf(c)
	c.mu.Unlock()
	if len(got) != 2 || got[1].Value != "gemini-2.5-pro" {
		t.Fatalf("kept = %+v", got)
	}
	svc.Close()

	again := pluginService(t, config, nil)
	c, _ = again.cli("antigravity-manifest")
	c.mu.Lock()
	got = again.reportedOf(c)
	c.mu.Unlock()
	if len(got) != 2 || got[0].DisplayName != "Auto" {
		t.Errorf("after a restart = %+v", got)
	}
}

// A plugin folder added by hand counts after Check for new plugins.
func TestReloadPlugins(t *testing.T) {
	svc := pluginService(t, t.TempDir(), nil)
	if _, ok := providerNamed(svc, "antigravity-manifest"); ok {
		t.Fatal("listed before it was added")
	}
	dir := filepath.Join(svc.pluginsDir(), "antigravity-manifest")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, manifest.File), []byte(agyText(t)), 0o644)
	svc.ReloadPlugins()
	p, ok := providerNamed(svc, "antigravity-manifest")
	if !ok || p.Plugin == nil || p.Plugin.Error != "" {
		t.Fatalf("after reloading: %+v", p)
	}
	if err := svc.EnablePlugin("antigravity-manifest", p.Plugin.Hash); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateSessionWith(session.NewSession{Profile: "chat", Provider: "antigravity-manifest"}); err != nil {
		t.Errorf("a session on a plugin added since: %v", err)
	}
}
