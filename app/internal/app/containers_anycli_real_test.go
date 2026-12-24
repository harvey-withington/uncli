package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// containerBlocks are what the hub's plugins need to run in a container,
// until theirs have it.
var containerBlocks = map[string]string{
	"opencode": `
container:
  env: {XDG_DATA_HOME: "{state}/data", XDG_STATE_HOME: "{state}/state", XDG_CONFIG_HOME: "{state}/config"}
  signIn: ["{state}/data/opencode/auth.json"]
  signInOptional: true
`,
	"copilot": `
container:
  signIn: ["{state}/config.json"]
`,
}

// TestRealAnyCLIInAContainer runs CLIs other than the first in a real
// container (decision 0052): OpenCode, which needs no sign-in, through a
// whole conversation that asks before it writes, across a restart and a
// second session at once; the Antigravity and Copilot CLIs as far as their
// sign-in links, which nobody approves. It runs with UNCLI_WSL_REAL=1 and
// uses no account.
func TestRealAnyCLIInAContainer(t *testing.T) {
	if os.Getenv("UNCLI_WSL_REAL") != "1" {
		t.Skip("set UNCLI_WSL_REAL=1 to build a real container")
	}
	dir := t.TempDir()
	cache, _ := os.UserCacheDir()
	cfg := filepath.Join(dir, "c")
	for _, e := range hub.NewClient(t.TempDir()).Current().Index.Plugins {
		if containerBlocks[e.ID] == "" {
			continue
		}
		d := filepath.Join(cfg, "providers", e.ID)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range e.Files {
			if name == "provider.yaml" && !strings.Contains(text, "\ncontainer:") {
				text += containerBlocks[e.ID]
			}
			if err := os.WriteFile(filepath.Join(d, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	yml := "containers:\n  - id: it-any\n    label: Any\n    base: ubuntu-26.04\n    brain: shared\n    packages: []\n"
	if err := os.WriteFile(filepath.Join(cfg, "containers.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := New(Paths{Config: cfg, Cache: filepath.Join(cache, "uncli"), Scratch: filepath.Join(dir, "s")}, nopEmitter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		svc.Close()
		_ = wsl.Remove(context.Background(), wsl.DistroName("it-any"))
	})
	for _, p := range svc.Providers() {
		if p.Plugin != nil {
			if err := svc.EnablePlugin(p.ID, p.Plugin.Hash); err != nil {
				t.Fatalf("%s: %v %s", p.ID, err, p.Plugin.Error)
			}
		}
	}
	ctx := context.Background()
	if err := svc.BuildContainer("it-any"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Minute); ; time.Sleep(time.Second) {
		var info ContainerInfo
		for _, c := range svc.Containers(ctx).Containers {
			if c.ID == "it-any" {
				info = c
			}
		}
		if info.Step == "" && info.Built {
			break
		}
		if info.Step == "" && info.Error != "" || time.Now().After(deadline) {
			t.Fatalf("build: %+v", info)
		}
	}
	settled := func(t *testing.T, id string) session.View {
		t.Helper()
		for deadline := time.Now().Add(4 * time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if v, _ := svc.Sessions.View(id); !v.Busy || len(v.Approvals) > 0 {
				return v
			}
		}
		t.Fatal("no answer in 4 minutes")
		return session.View{}
	}
	last := func(id string) store.Page { ps, _ := svc.Sessions.Pages(id); return ps[len(ps)-1] }
	start := func(t *testing.T, provider string) session.View {
		t.Helper()
		folder := filepath.Join(dir, "work", provider+t.Name()[strings.LastIndex(t.Name(), "/")+1:])
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(folder, "colour.txt"), []byte("The colour is VERMILION.\n"), 0o644)
		v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "code", Workdir: folder, Provider: provider, Container: "it-any"})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	t.Run("all", func(t *testing.T) {
		for _, name := range []string{"first", "second"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				v := start(t, "opencode")
				if _, err := svc.Sessions.SetMode(v.ID, session.ModeAlways); err != nil {
					t.Fatal(err)
				}
				how := ""
				if name == "second" { // a CLI may repeat the path as the model typed it
					how = ", giving the tool the relative path exactly as second.txt, not a full path"
				}
				began := time.Now()
				if err := svc.Send(ctx, v.ID, "Read colour.txt, then use your file writing tool to create "+name+".txt here containing only the colour"+how+". Call the tool straight away: UNCLI asks me for approval itself, so do not ask in your answer. Then reply DONE.", nil); err != nil {
					t.Fatal(err)
				}
				file, asked := filepath.Join(v.Workdir, name+".txt"), false
				for {
					got := settled(t, v.ID)
					if len(got.Approvals) == 0 {
						break
					}
					a := got.Approvals[0]
					t.Logf("asked: %s %s %q", a.Action.Kind, a.Tool, a.Action.Path)
					if !asked {
						if _, err := os.Stat(file); err == nil {
							t.Fatal("it wrote while its card waited, or without asking")
						}
					}
					asked = asked || strings.EqualFold(a.Action.Path, file)
					if err := svc.Sessions.Answer(v.ID, a.RequestID, session.Allow, ""); err != nil {
						t.Fatal(err)
					}
				}
				page := last(v.ID)
				b, err := os.ReadFile(file)
				if err != nil || !strings.Contains(strings.ToUpper(string(b)), "VERMILION") || !asked {
					vw, _ := svc.Sessions.View(v.ID)
					t.Fatalf("%s = %q, %v, asked for it by its Windows path: %v; page %s %q %s; session error %q", file, b, err, asked, page.Status, page.AnswerMD, page.Error, vw.Error)
				}
				t.Logf("first turn %.1f s; %s", time.Since(began).Seconds(), page.Directives)
				if len(page.TouchedFiles) != 1 || !strings.EqualFold(page.TouchedFiles[0].Path, file) {
					t.Errorf("the page's files = %+v; trace %+v", page.TouchedFiles, page.Trace)
				}
				if _, err := svc.Sessions.Restart(ctx, v.ID); err != nil {
					t.Fatal(err)
				}
				if err := svc.Send(ctx, v.ID, "Without using any tool: what is the name of the file you created? Reply with just the name.", nil); err != nil {
					t.Fatal(err)
				}
				for got := settled(t, v.ID); len(got.Approvals) > 0; got = settled(t, v.ID) {
					_ = svc.Sessions.Answer(v.ID, got.Approvals[0].RequestID, session.Allow, "")
				}
				if p := last(v.ID); !strings.Contains(p.AnswerMD, name+".txt") {
					t.Errorf("after a restart: %s %q %s", p.Status, p.AnswerMD, p.Error)
				}
				state := filepath.Join(svc.guestStateDir("opencode"), v.ID)
				if es, _ := os.ReadDir(state); len(es) == 0 {
					t.Error("its state isn't on Windows")
				}
				if err := svc.DeleteSession(ctx, v.ID); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(state); err == nil {
					t.Error("deleting the session left its state")
				}
			})
		}
		for _, id := range []string{"antigravity", "copilot"} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				v := start(t, id)
				if err := svc.Send(ctx, v.ID, "hi", nil); !errors.Is(err, wsl.ErrNoToken) {
					t.Errorf("sent while signed out: %v", err)
				}
				in, err := svc.StartSignIn(ctx, id+containersSuffix, "")
				if err != nil || !strings.HasPrefix(in.URL, "https://") {
					t.Fatalf("sign-in = %+v, %v", in, err)
				}
				t.Logf("link at %.40s, code %v", in.URL, in.Code != "")
				if st := svc.SignInProgress(ctx, id+containersSuffix); !st.Waiting {
					t.Errorf("not waiting: %+v", st)
				}
				svc.StopSignIn(id + containersSuffix)
				if svc.guestSignedIn(id) {
					t.Error("signed in by nobody")
				}
			})
		}
	})
}
