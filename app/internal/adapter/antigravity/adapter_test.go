package antigravity

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

func TestBuildCommand(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, dir)
	cmd, err := a.BuildCommand("agy.exe", core.LaunchSpec{Approvals: true, ResumeID: "abc", Model: "gemini-4-hydrogen-low", Effort: "high",
		Env: map[string]string{"X": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	// Options before the subcommand; nothing that approves by itself.
	want := []string{"--gemini_dir=" + dir, "--model", "gemini-4-hydrogen-low", "--effort", "high", "acp"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("args = %q", cmd.Args)
	}
	if cmd.Env["AGY_CLI_DISABLE_AUTO_UPDATE"] != "true" || cmd.Env["X"] != "1" {
		t.Errorf("env = %v", cmd.Env)
	}
	// An older UNCLI's hooks are gone: their command is, and a failing
	// hook lets a call through.
	old := filepath.Join(dir, "config", hooksFile)
	_ = os.MkdirAll(filepath.Dir(old), 0o755)
	_ = os.WriteFile(old, []byte(`{"uncli":{}}`), 0o644)
	if _, err := a.BuildCommand("agy.exe", core.LaunchSpec{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the old hooks.json is still there")
	}
	// The ask rules are in place before the CLI starts, beside what the
	// CLI keeps there itself.
	path := filepath.Join(dir, cliData, "settings.json")
	if err := os.WriteFile(path, []byte(`{"theme":"dark","permissions":{"allow":["command(git status)"],"ask":[]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.BuildCommand("agy.exe", core.LaunchSpec{}); err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Theme       string
		Permissions struct{ Allow, Ask []string }
	}
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Theme != "dark" || !slices.Equal(settings.Permissions.Ask, askRules) || len(settings.Permissions.Allow) != 1 {
		t.Errorf("settings.json = %s", b)
	}
	c := a.Capabilities()
	if !c.Approvals || c.HookApprovals || !c.Interrupt || !c.Resume || !c.MCPOwnAuth || !c.SharedTools || !c.HostTools {
		t.Errorf("capabilities = %+v", c)
	}
	if a.NewDriver(core.LaunchSpec{}) == nil {
		t.Error("no ACP driver")
	}
}

func TestParseModels(t *testing.T) {
	out := "Fetching available models...\ngemini-3.8-flash-high\tGemini 3.8 Flash (High)\r\nclaude-opus-5-5-low\tClaude Opus 5.5 (Low)\n"
	ms := ParseModels([]byte(out))
	if len(ms) != 2 || ms[0].Value != "gemini-3.8-flash-high" || ms[1].DisplayName != "Claude Opus 5.5 (Low)" {
		t.Errorf("models = %+v", ms)
	}
	if info, _ := (&Adapter{}).ParseAuthStatus([]byte("error: not signed in")); info.LoggedIn {
		t.Error("signed in without models")
	}
}

func TestInstaller(t *testing.T) {
	bin := []byte("agy binary")
	sum := sha512.Sum512(bin)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifests/windows_amd64.json":
			_ = json.NewEncoder(w).Encode(map[string]string{"version": "1.4.0", "url": "https://" + r.Host + "/bin", "sha512": hex.EncodeToString(sum[:])})
		case "/bin":
			_, _ = w.Write(bin)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	i := NewInstaller(t.TempDir())
	i.ManifestURL, i.Platform, i.Client = srv.URL+"/manifests", "windows_amd64", srv.Client()

	ch, err := i.Channels(context.Background())
	if err != nil || ch["latest"] != "1.4.0" {
		t.Fatalf("channels = %v, %v", ch, err)
	}
	// Neither pinned nor the latest: nowhere to get it from.
	if _, err := i.Ensure(context.Background(), "1.0.0", nil); err == nil {
		t.Error("an unknown version was downloaded")
	}
	// The manifest's URL is https; the test server's isn't reachable that way,
	// so point the build at it and check the checksum is enforced.
	pinned["9.9.9"] = map[string]Build{"windows_amd64": {URL: srv.URL + "/bin", SHA512: hex.EncodeToString(sum[:])}}
	pinned["9.9.8"] = map[string]Build{"windows_amd64": {URL: srv.URL + "/bin", SHA512: strings.Repeat("0", 128)}}
	defer delete(pinned, "9.9.9")
	defer delete(pinned, "9.9.8")
	p, err := i.Ensure(context.Background(), "9.9.9", nil)
	if err != nil || filepath.Base(p) != "agy.exe" {
		t.Fatalf("ensure = %s, %v", p, err)
	}
	if got, _ := os.ReadFile(p); string(got) != string(bin) {
		t.Errorf("binary = %q", got)
	}
	if _, err := i.Ensure(context.Background(), "9.9.8", nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("a bad checksum: %v", err)
	}
	if v, _ := i.Installed(); !slices.Equal(v, []string{"9.9.9"}) {
		t.Errorf("installed = %v", v)
	}
	// The CLI updating itself in place: no longer the pinned version, so
	// it's fetched again rather than run.
	if err := os.WriteFile(p, []byte("agy binary, updated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := i.Path("9.9.9"); ok {
		t.Error("a binary that changed itself counts as installed")
	}
	if p, err = i.Ensure(context.Background(), "9.9.9", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != string(bin) {
		t.Errorf("binary after fetching again = %q", got)
	}
	// One installed before UNCLI sealed binaries is checked against the
	// pinned checksum.
	_ = os.Remove(p + ".sealed")
	if _, ok := i.Path("9.9.9"); !ok {
		t.Error("the pinned binary, unsealed, isn't installed")
	}
	_ = os.Remove(p + ".sealed")
	_ = os.WriteFile(p, []byte("something else"), 0o755)
	if _, ok := i.Path("9.9.9"); ok {
		t.Error("an unsealed binary that isn't the pinned one counts as installed")
	}
}
