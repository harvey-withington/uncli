//go:build integration

package integration

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// UNCLI is a provider-agnostic tool: the same path on every real CLI that's
// signed in on this machine, built in and in the plugin hub this UNCLI
// ships. One that's signed out must say so when it's sent a message, and is
// then skipped by name: skipped is not checked, so say so. A plugin's
// sign-in in UNCLI's settings folder is copied only with
// UNCLI_TEST_PLUGIN_SIGNINS=1: a CLI that replaces its sign-in as it's used
// would leave the user's own signed out.
func TestEveryRealProvider(t *testing.T) {
	config := hubConfig(t)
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

// A quick task, asked for JSON, on every real CLI that's signed in.
func TestEveryRealQuickTask(t *testing.T) {
	svc, _ := open(t, hubConfig(t))
	t.Cleanup(svc.Close)
	for _, p := range svc.Providers() {
		t.Run(p.ID, func(t *testing.T) {
			if p.Plugin != nil {
				if err := svc.EnablePlugin(p.ID, p.Plugin.Hash); err != nil {
					t.Fatal(err)
				}
			}
			if st := svc.ProviderStatus(t.Context(), p.ID, true); !st.Installed || !st.LoggedIn {
				t.Skipf("NOT CHECKED: %s, downloaded: %v, signed in: %v", p.Name, st.Installed, st.LoggedIn)
			}
			prefs := svc.Preferences()
			prefs.QuickTaskModel = app.ModelRef{Provider: p.ID}
			if _, err := svc.SetPreferences(prefs); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			res, ref, err := svc.RunTextTask(t.Context(), core.TextTask{System: "You answer sums. Reply only with the requested JSON.", Prompt: "What is 17 + 25?",
				Schema: []byte(`{"type":"object","properties":{"sum":{"type":"integer"}},"required":["sum"]}`)})
			if err != nil && strings.Contains(err.Error(), "sign") {
				t.Skipf("NOT CHECKED: %s is signed out, and says so: %v", p.Name, err)
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%v answered %s in %s", ref, res.Structured, time.Since(start).Round(100*time.Millisecond))
			if !strings.Contains(string(res.Structured), "42") {
				t.Errorf("answer = %q", res.Text)
			}
		})
	}
}

// A host's quick tasks, with nothing chosen: each summary runs on its own
// session's CLI, on that CLI's light model where it names one.
func TestHostSummariesOnTheSessionsCLI(t *testing.T) {
	svc, err := app.NewWith(paths(t, t.TempDir()), &recorder{states: map[string][]session.State{}}, app.Options{Embedded: true, KeepCLIs: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	for _, p := range svc.Providers() {
		t.Run(p.ID, func(t *testing.T) {
			if st := svc.ProviderStatus(t.Context(), p.ID, true); !st.Installed || !st.LoggedIn {
				t.Skipf("NOT CHECKED: %s, downloaded: %v, signed in: %v", p.Name, st.Installed, st.LoggedIn)
			}
			id := "s-" + p.ID
			if err := svc.Store.CreateSession(&store.Session{ID: id, Adapter: p.ID, Runtime: "local", ProfileID: "chat"}); err != nil {
				t.Fatal(err)
			}
			if err := svc.Store.SavePage(&store.Page{ID: "p-" + p.ID, SessionID: id, Seq: 1, Status: "done"}); err != nil {
				t.Fatal(err)
			}
			page, err := svc.SummarisePage(t.Context(), id, "p-"+p.ID, []string{"# Bread", "Mix flour, water and salt.", "# Baking", "Bake it for forty minutes."})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s summarised it on %q", page.Outline.Provider, page.Outline.Model)
			if page.Outline.Provider != p.ID || page.Outline.Model == "" {
				t.Errorf("ran on %s, model %q", page.Outline.Provider, page.Outline.Model)
			}
		})
	}
}

// hubConfig is a settings folder with every plugin in the hub this UNCLI
// ships, or those in the folder UNCLI_TEST_PLUGINS names (a clone of the
// hub's plugins/, to check a change to one); none enabled.
func hubConfig(t *testing.T) string {
	t.Helper()
	config := t.TempDir()
	if from := os.Getenv("UNCLI_TEST_PLUGINS"); from != "" {
		if err := os.CopyFS(filepath.Join(config, "providers"), os.DirFS(from)); err != nil {
			t.Fatal(err)
		}
		return config
	}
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
	return config
}

// Every CLI that signs in only in a terminal draws its sign-in in one a
// paired phone shows (decision 0056), at a phone's size. Nothing is chosen.
func TestEverySignInTerminal(t *testing.T) {
	svc, _ := open(t, hubConfig(t))
	t.Cleanup(svc.Close)
	t.Run("all", func(t *testing.T) {
		for _, p := range svc.Providers() {
			if p.SignIn != "elsewhere" {
				continue
			}
			t.Run(p.ID, func(t *testing.T) {
				t.Parallel()
				if err := svc.EnablePlugin(p.ID, p.Plugin.Hash); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
				defer cancel()
				if !svc.ProviderStatus(ctx, p.ID, true).Installed {
					t.Skipf("NOT CHECKED: %s isn't downloaded", p.Name)
				}
				key, err := svc.StartSignInTerminal(ctx, p.ID, "phone-"+p.ID, "Test phone", 44, 20)
				if err != nil {
					t.Fatal(err)
				}
				defer svc.CloseSignInTerminal(key, "phone-"+p.ID)
				seen, from := "", 0
				for quiet := false; !quiet; {
					o, err := svc.ReadSignInTerminal(ctx, key, "phone-"+p.ID, from)
					if err != nil {
						break // the time is up: what it drew by then counts
					}
					seen, from = seen+string(o.Data), o.Next
					quiet = o.Ended || len(o.Data) == 0
				}
				text := strings.Join(strings.Fields(escapes.ReplaceAllString(seen, " ")), " ")
				t.Logf("%s drew: %.700q", p.Name, text)
				if len(text) < 10 {
					t.Errorf("nothing to sign in with")
				}
			})
		}
	})
}

// escapes are a terminal's codes, between the words it draws.
var escapes = regexp.MustCompile("\x1b(\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(\x07|\x1b\\\\)|[()][0-9A-B]|[=>78M])")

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
		// Never on the way to another level leaves the card waiting.
		for _, level := range []string{session.ModeNever, session.ModeAlways} {
			v, err := svc.Sessions.SetMode(id, level)
			if err != nil || len(v.Approvals) == 0 {
				t.Fatalf("at %s the card went: %v", level, err)
			}
		}
		if _, err := os.Stat(file); err == nil {
			t.Fatal("written by passing Never")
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
