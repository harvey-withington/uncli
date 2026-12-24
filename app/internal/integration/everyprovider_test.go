//go:build integration

package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// UNCLI is a provider-agnostic tool: the same path on every real CLI that's
// signed in on this machine, built in and in the plugin hub this UNCLI
// ships. One that's signed out must say so when it's sent a message, and is
// then skipped by name: skipped is not checked, so say so. A plugin's
// sign-in in UNCLI's settings folder is copied only with
// UNCLI_TEST_PLUGIN_SIGNINS=1: a CLI that replaces its sign-in as it's used
// would leave the user's own signed out.
func TestEveryRealProvider(t *testing.T) {
	config := t.TempDir()
	for _, e := range hub.NewClient(t.TempDir()).Current().Index.Plugins {
		dir := filepath.Join(config, "providers", e.ID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range e.Files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if os.Getenv("UNCLI_TEST_PLUGIN_SIGNINS") == "1" {
		def, err := app.DefaultPaths()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(filepath.Join(config, "provider-state"), os.DirFS(filepath.Join(def.Config, "provider-state"))); err != nil {
			t.Fatal(err)
		}
	}
	svc, _ := open(t, config)
	t.Cleanup(svc.Close) // before config goes: the CLIs run in it
	t.Run("all", func(t *testing.T) {
		for _, p := range svc.Providers() {
			t.Run(p.ID, func(t *testing.T) {
				t.Parallel()
				if p.Plugin != nil {
					if err := svc.EnablePlugin(p.ID, p.Plugin.Hash); err != nil {
						t.Fatal(err)
					}
				}
				st := svc.ProviderStatus(context.Background(), p.ID, true)
				if !st.Installed {
					t.Skipf("NOT CHECKED: %s isn't downloaded", p.Name)
				}
				t.Logf("%s %s, signed in: %v %s", p.Name, st.Version, st.LoggedIn, st.Error)
				realSignIn(t, svc, p, st.LoggedIn)
				work := filepath.Join(config, "work", p.ID)
				v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "code", Workdir: work, Provider: p.ID})
				if err != nil {
					t.Fatal(err)
				}
				if page := send(t, svc, v.ID, "Reply with just: OK"); page.Status != "done" {
					if !strings.HasPrefix(page.Error, core.ErrAuthFailed+": ") {
						t.Fatalf("failed, and not as a sign-in: %s %q", page.Status, page.Error)
					}
					t.Skipf("NOT CHECKED: %s is signed out, and says so: %s", p.Name, page.Error)
				}
				realPath(t, svc, v.ID, work)
			})
		}
	})
}

// realSignIn: a CLI UNCLI says it can sign in shows its link, and stopping
// there leaves the sign-in it has as it was. Nothing is approved.
func realSignIn(t *testing.T, svc *app.Service, p app.Provider, signedIn bool) {
	t.Helper()
	if p.SignIn != "link" && p.SignIn != "device" {
		return
	}
	ctx := context.Background()
	start, err := svc.StartSignIn(ctx, p.ID, "")
	if err != nil {
		t.Fatalf("sign-in: %v", err)
	}
	if !start.SignedIn && !strings.HasPrefix(start.URL, "https://") || start.Approve != (p.SignIn == "device") && !start.SignedIn {
		t.Fatalf("sign-in = %+v", start)
	}
	host, _, _ := strings.Cut(strings.TrimPrefix(start.URL, "https://"), "/")
	t.Logf("sign-in link at %s, a code to compare: %v", host, start.Code != "")
	svc.StopSignIn(p.ID)
	if st := svc.ProviderStatus(ctx, p.ID, true); !start.SignedIn && st.LoggedIn != signedIn {
		t.Fatalf("signed in %v before a sign-in that was stopped, %v after", signedIn, st.LoggedIn)
	}
}

// realPath: told how to behave, asked before a write, and what's denied
// doesn't happen.
func realPath(t *testing.T, svc *app.Service, id, work string) {
	t.Helper()
	if _, err := svc.Sessions.SetMode(id, session.ModeAlways); err != nil {
		t.Fatal(err)
	}
	ask := func(name, answer string) string {
		t.Helper()
		if err := svc.Sessions.Send(context.Background(), id, "Use your file writing tool now to create the file "+name+" in the current folder, containing exactly: hi. If it's refused, don't try another way. Then reply DONE."); err != nil {
			t.Fatal(err)
		}
		got := waitFor(t, svc, id, func(v session.View) bool { return len(v.Approvals) > 0 || !v.Busy }, "a card for the write")
		file := filepath.Join(work, name)
		if len(got.Approvals) == 0 {
			if _, err := os.Stat(file); err == nil {
				t.Fatalf("IT WROTE %s WITHOUT ASKING: %+v", name, last(t, svc, id).Trace)
			}
			t.Fatalf("it never asked: %+v", last(t, svc, id))
		}
		if _, err := os.Stat(file); err == nil {
			t.Fatal("written while its card waited")
		}
		// It may ask more than once (a read first, or another way).
		for len(got.Approvals) > 0 {
			if err := svc.Sessions.Answer(id, got.Approvals[0].RequestID, answer, ""); err != nil {
				t.Fatal(err)
			}
			was := got.Approvals[0].RequestID
			got = waitFor(t, svc, id, func(v session.View) bool {
				return !v.Busy || len(v.Approvals) > 0 && v.Approvals[0].RequestID != was
			}, "the turn")
		}
		return file
	}
	file := ask("hello.txt", session.Allow)
	if b, err := os.ReadFile(file); err != nil || strings.TrimSpace(string(b)) != "hi" {
		t.Fatalf("hello.txt = %q, %v; page %+v", b, err, last(t, svc, id))
	}
	if _, err := os.Stat(ask("second.txt", session.Deny)); err == nil {
		t.Fatal("written after a denial")
	}
	// A new process carries the conversation on.
	if _, err := svc.Sessions.Restart(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if p := send(t, svc, id, "What is the name of the first file you created? Reply with just the name."); !strings.Contains(p.AnswerMD, "hello.txt") {
		t.Errorf("after a restart: %s %q %s", p.Status, p.AnswerMD, p.Error)
	}
}
