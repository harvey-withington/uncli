package manifest

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// containerAdapter is the Grok plugin as if its CLI had a Linux build, for
// Ubuntu alone, and kept a sign-in in its state.
func containerAdapter(t *testing.T) *Adapter {
	t.Helper()
	a := grokAdapter(t)
	a.M.Container = &Container{Env: map[string]string{"DATA": "{state}/data"}, SignIn: []string{"{state}/data/auth.json"}}
	a.M.Install.Builds[a.M.Install.Pinned]["linux/"+runtime.GOARCH] = Build{URL: "https://x.ai/grok-linux", SHA256: strings.Repeat("a", 64)}
	a.installer = NewInstaller(a.M, t.TempDir())
	return a
}

// A plugin says what its CLI needs in a container; its Linux build says
// which containers.
func TestGuestInstaller(t *testing.T) {
	a := containerAdapter(t)
	i, err := a.GuestInstaller(core.GuestUbuntu)
	if err != nil {
		t.Fatal(err)
	}
	if g := i.(*Installer); g.GOOS != "linux" || g.Dir == a.installer.Dir {
		t.Errorf("the Linux build is %s's, kept in %s", g.GOOS, g.Dir)
	}
	if _, err := a.GuestInstaller(core.GuestAlpine); err == nil {
		t.Error("offered on Alpine, which it has no build for")
	}
	if si := a.GuestSignIn(); !si.OwnState || si.Optional || !slices.Equal(si.Files, []string{"data/auth.json"}) {
		t.Errorf("sign-in = %+v", si)
	}
	a.M.Container = nil
	if _, err := a.GuestInstaller(core.GuestUbuntu); err == nil {
		t.Error("offered without a container block")
	}
}

// In a container the CLI is told the container's paths, for its state, its
// folder and files, while UNCLI writes to this computer's.
func TestGuestPaths(t *testing.T) {
	a := containerAdapter(t)
	host := t.TempDir()
	g := a.At(core.GuestPlace{State: host, GuestState: "/home/uncli/.uncli/grok/s1", Workdir: "/workspace/p"})
	cmd, err := g.BuildCommand("/opt/uncli/grok/1/grok", core.LaunchSpec{Workdir: `C:\work\p`})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Env["DATA"] != "/home/uncli/.uncli/grok/s1/data" || cmd.Env["GROK_HOME"] != "/home/uncli/.uncli/grok/s1" {
		t.Errorf("env = %v", cmd.Env)
	}
	if got := g.seen(filepath.Join(host, "attachments", "a b.png")); got != "/home/uncli/.uncli/grok/s1/attachments/a b.png" {
		t.Errorf("an attachment is at %s", got)
	}
	if p := newSessionParams(t, g, core.LaunchSpec{Workdir: `C:\work\p`}); p["cwd"] != "/workspace/p" {
		t.Errorf("cwd = %v", p["cwd"])
	}
	// The one on this computer is as it was.
	if cmd, _ := a.BuildCommand("grok", core.LaunchSpec{}); cmd.Env["DATA"] != "" || cmd.Env["GROK_HOME"] != a.StateDir {
		t.Errorf("env here = %v", cmd.Env)
	}
}

// newSessionParams are what a session is started with.
func newSessionParams(t *testing.T, a *Adapter, spec core.LaunchSpec) map[string]any {
	t.Helper()
	d := a.NewDriver(spec)
	d.Start()
	_, out := d.Feed([]byte(readLines(t, filepath.Join(grokStreams, "tools-allow.jsonl"))[0]))
	for _, l := range out {
		var m map[string]any
		_ = json.Unmarshal(l, &m)
		if m["method"] == "session/new" {
			return m["params"].(map[string]any)
		}
	}
	t.Fatal("no session/new")
	return nil
}

// Some agents name a file as the model did, relative to the session's
// folder (OpenCode's diffs): it's the file in that folder, on this computer
// and in a container.
func TestACPRelativePaths(t *testing.T) {
	wrote := func(a *Adapter, workdir, path string) string {
		d := a.NewDriver(core.LaunchSpec{Workdir: workdir})
		b, _ := json.Marshal(path)
		evs, _ := d.Feed([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"tool_call_update","toolCallId":"t1","kind":"edit","title":"write","status":"completed","content":[{"type":"diff","path":` + string(b) + `,"oldText":"","newText":"x"}]}}}`))
		files := eventsOf[core.FileTouched](t, evs, core.EvFileTouched)
		if len(files) != 1 {
			t.Fatalf("%s: files = %+v", path, files)
		}
		return files[0].Path
	}
	a, dir := containerAdapter(t), t.TempDir()
	if got, want := wrote(a, dir, "sub/new.txt"), filepath.Join(dir, "sub", "new.txt"); got != want {
		t.Errorf("here: %s, want %s", got, want)
	}
	full := filepath.Join(dir, "new.txt")
	if got := wrote(a, dir, full); got != full {
		t.Errorf("a full path became %s", got)
	}
	g := a.At(core.GuestPlace{State: dir, GuestState: "/s", Workdir: "/workspace/p"})
	for path, want := range map[string]string{"sub/new.txt": "/workspace/p/sub/new.txt", "/workspace/p/a.txt": "/workspace/p/a.txt", "/etc/x": "/etc/x"} {
		if got := wrote(g, dir, path); got != want {
			t.Errorf("in a container: %s became %s, want %s", path, got, want)
		}
	}
}
