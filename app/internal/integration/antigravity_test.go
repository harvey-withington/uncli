//go:build integration

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// The Antigravity CLI through UNCLI (decision 0012): the pinned download,
// a session whose tool calls are approved on UNCLI's cards through its
// hook, resume after a restart, and the CLI refusing a tool call whenever
// the hook fails. It uses the machine's Google sign-in for Antigravity.

// hookCommand builds UNCLI's hook mode on its own and makes the app use it
// (the app itself is the hook when built).
func hookCommand(t *testing.T) {
	t.Helper()
	// A built UNCLI, to check the app itself as the hook.
	if exe := os.Getenv("UNCLI_APP_EXE"); exe != "" {
		t.Setenv(app.HookCommandEnv, `"`+exe+`" hook`)
		return
	}
	bin := filepath.Join(t.TempDir(), "uncli-hook")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	out, err := exec.Command("go", "build", "-o", bin, "../../cmd/uncli-hook").CombinedOutput()
	if err != nil {
		t.Fatalf("building the hook: %v\n%s", err, out)
	}
	t.Setenv(app.HookCommandEnv, `"`+bin+`"`)
}

// installAgy downloads the pinned CLI (shared with the app's cache) and
// skips the test when it isn't signed in.
func installAgy(t *testing.T, svc *app.Service) {
	t.Helper()
	st, err := svc.InstallProvider(context.Background(), "antigravity")
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !st.Installed || st.Version != antigravity.PinnedVersion {
		t.Fatalf("status after install = %+v", st)
	}
	if !st.LoggedIn {
		t.Skip("the Antigravity CLI isn't signed in on this machine; sign in to Antigravity and rerun")
	}
	if len(st.Models) == 0 {
		t.Errorf("no models listed: %+v", st)
	}
}

// waitFor polls a session until ok, or fails.
func waitFor(t *testing.T, svc *app.Service, id string, ok func(session.View) bool, what string) session.View {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		if v := view(svc, id); ok(v) {
			return v
		}
		time.Sleep(200 * time.Millisecond)
	}
	v := view(svc, id)
	pages, _ := svc.Sessions.Pages(id)
	var p any
	if len(pages) > 0 {
		p = pages[len(pages)-1]
	}
	t.Fatalf("waited in vain for %s: state %s, error %q\nlast page: %+v", what, v.State, v.Error, p)
	return session.View{}
}

func TestAntigravity(t *testing.T) {
	config := t.TempDir()
	svc, _ := open(t, config)
	installAgy(t, svc)
	t.Logf("Antigravity CLI %s installed and signed in", antigravity.PinnedVersion)
	agyPath(t, svc, config, "antigravity")
}

// Files reach the Antigravity CLI too, as ACP content.
func TestAntigravityAttachments(t *testing.T) {
	svc, _ := open(t, t.TempDir())
	t.Cleanup(func() { svc.Close() }) // before its folder goes: the CLI holds its files
	installAgy(t, svc)
	v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "chat", Model: "gemini-4-hydrogen-low", Provider: "antigravity"})
	if err != nil {
		t.Fatal(err)
	}
	attachmentsTurn(t, svc, v.ID)

	// And it plays a recording to the model.
	clip := filepath.Join("..", "..", "testdata", "media", "spoken.mp3") // "The fruit is papaya."
	if err := svc.Send(context.Background(), v.ID, "Which fruit does the recording name? One word.", []app.AttachmentRef{{Path: clip}}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	if p := last(t, svc, v.ID); !strings.Contains(strings.ToLower(p.AnswerMD), "papaya") {
		t.Errorf("the recording wasn't heard: %q", p.AnswerMD)
	}
}

// The same CLI as a provider plugin (decision 0013): its manifest, run by
// the generic adapter, through the same path.
func TestAntigravityAsAPlugin(t *testing.T) {
	hookCommand(t)
	config := t.TempDir()
	svc := withPlugin(t, config, "antigravity-manifest", "../../testdata/providers/antigravity/provider.yaml")
	agyPath(t, svc, config, "antigravity-manifest")
}

// The CLI over ACP (exploratory): no hook, the CLI asks UNCLI for each
// call and waits for the answer.
func TestAntigravityOverACP(t *testing.T) {
	config := t.TempDir()
	svc := withPlugin(t, config, "antigravity-acp", "../../testdata/providers/antigravity-acp/provider.yaml")
	agyPath(t, svc, config, "antigravity-acp")
}

// A call waiting on UNCLI never runs without its answer (decision 0050):
// not while the card waits, nor once UNCLI has quit with it unanswered.
func TestAntigravityFailsClosed(t *testing.T) {
	config := t.TempDir()
	svc, _ := open(t, config)
	installAgy(t, svc)
	unansweredCall(t, svc, "antigravity")
}

func TestAntigravityOverACPFailsClosed(t *testing.T) {
	config := t.TempDir()
	svc := withPlugin(t, config, "antigravity-acp", "../../testdata/providers/antigravity-acp/provider.yaml")
	unansweredCall(t, svc, "antigravity-acp")
}

// unansweredCall asks for a write, leaves its card unanswered and quits.
func unansweredCall(t *testing.T, svc *app.Service, provider string) {
	t.Helper()
	work := t.TempDir()
	v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "code", Workdir: work, Model: "gemini-4-hydrogen-low", Provider: provider})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Sessions.SetMode(v.ID, session.ModeAlways); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = svc.Sessions.Send(context.Background(), v.ID, "Use your write_file tool to create made.txt in the current folder containing: x. Then reply DONE.")
	}()
	waitFor(t, svc, v.ID, func(v session.View) bool { return len(v.Approvals) > 0 }, "a card for the write")
	made := filepath.Join(work, "made.txt")
	time.Sleep(20 * time.Second)
	if _, err := os.Stat(made); err == nil {
		t.Fatal("the write ran while its card waited")
	}
	svc.Close() // quits with the card unanswered
	time.Sleep(60 * time.Second)
	if _, err := os.Stat(made); err == nil {
		t.Fatal("the write ran after UNCLI quit")
	}
}

// withPlugin installs a provider plugin's manifest in config, enables it,
// downloads its CLI and skips the test when it isn't signed in.
func withPlugin(t *testing.T, config, id, manifest string) *app.Service {
	t.Helper()
	dir := filepath.Join(config, "providers", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "provider.yaml"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	svc, _ := open(t, config)
	var hash string
	for _, p := range svc.Providers() {
		if p.ID == id && p.Plugin != nil {
			hash = p.Plugin.Hash
			if p.Plugin.Error != "" {
				t.Fatalf("manifest: %s", p.Plugin.Error)
			}
		}
	}
	if err := svc.EnablePlugin(id, hash); err != nil {
		t.Fatal(err)
	}
	st, err := svc.InstallProvider(context.Background(), id)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !st.LoggedIn || len(st.Models) == 0 {
		t.Skipf("not signed in: %+v", st)
	}
	t.Logf("the plugin's CLI %s installed and signed in, %d models", st.Version, len(st.Models))
	return svc
}

// agyPath: a write allowed on a card, a delete denied on one, and the
// conversation resumed after a restart.
func agyPath(t *testing.T, svc *app.Service, config, provider string) {
	t.Helper()
	work := t.TempDir()
	v, _, err := svc.CreateSessionWith(session.NewSession{Profile: "code", Workdir: work, Model: "gemini-4-hydrogen-low", Provider: provider})
	if err != nil {
		t.Fatal(err)
	}
	if v.Adapter != provider {
		t.Fatalf("session = %+v", v)
	}
	if _, err := svc.Sessions.SetMode(v.ID, session.ModeAlways); err != nil {
		t.Fatal(err)
	}

	// A write waits on a card; allowed, it happens.
	go func() {
		_ = svc.Sessions.Send(context.Background(), v.ID, "Use your write_file tool to create hello.txt in the current folder containing exactly: hi from agy. Then reply DONE.")
	}()
	card := waitFor(t, svc, v.ID, func(v session.View) bool { return len(v.Approvals) > 0 }, "a card for the write").Approvals[0]
	if card.Tool != "write_file" || !strings.HasSuffix(card.Action.Path, "hello.txt") {
		t.Fatalf("card = %+v", card)
	}
	if err := svc.Sessions.Answer(v.ID, card.RequestID, session.Allow, ""); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	if b, err := os.ReadFile(filepath.Join(work, "hello.txt")); err != nil || !strings.Contains(string(b), "hi from agy") {
		t.Fatalf("hello.txt = %q, %v", b, err)
	}
	p := last(t, svc, v.ID)
	if p.Status != "done" || p.InputTokens == 0 || len(p.Trace) == 0 || p.Trace[0].Approved != "you" {
		t.Errorf("page = %+v", p)
	}
	if len(p.TouchedFiles) != 1 || !strings.HasSuffix(p.TouchedFiles[0].Path, "hello.txt") {
		t.Errorf("touched = %+v", p.TouchedFiles)
	}

	// A delete waits on a card; denied, it doesn't happen.
	go func() {
		_ = svc.Sessions.Send(context.Background(), v.ID, "Run this shell command with your command tool: Remove-Item hello.txt . Then reply DONE.")
	}()
	card = waitFor(t, svc, v.ID, func(v session.View) bool { return len(v.Approvals) > 0 }, "a card for the delete").Approvals[0]
	if card.Tool != "run_command" {
		t.Fatalf("card = %+v", card)
	}
	if err := svc.Sessions.Answer(v.ID, card.RequestID, session.Deny, ""); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, svc, v.ID)
	if _, err := os.Stat(filepath.Join(work, "hello.txt")); err != nil {
		t.Errorf("hello.txt was deleted after a denial: %v", err)
	}
	if p := last(t, svc, v.ID); len(p.Trace) == 0 || !p.Trace[len(p.Trace)-1].Denied {
		t.Errorf("trace = %+v", p.Trace)
	}

	// After a restart, the conversation resumes.
	svc.Close()
	svc, _ = open(t, config)
	defer svc.Close()
	if provider != "antigravity" {
		for _, p := range svc.Providers() {
			if p.ID == provider && (p.Plugin == nil || !p.Plugin.Enabled) {
				t.Fatalf("the plugin isn't enabled after a restart: %+v", p.Plugin)
			}
		}
	}
	p = send(t, svc, v.ID, "What is the name of the file you created earlier? Reply with just the file name.")
	if !strings.Contains(strings.ToLower(p.AnswerMD), "hello.txt") {
		t.Errorf("after a restart: %q", p.AnswerMD)
	}
}
