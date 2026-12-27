package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

func embedded(t *testing.T, dir string, o Options) *Service {
	t.Helper()
	o.Embedded = true
	s, err := NewWith(Paths{Config: filepath.Join(dir, "c"), Cache: filepath.Join(dir, "k"), Scratch: filepath.Join(dir, "s")}, nopEmitter{}, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// A host's quick tasks run on the session's own CLI, on its light model,
// and on no other CLI: before, they all ran on the first provider's, set up
// or not.
func TestHostQuickTasksFollowTheSession(t *testing.T) {
	s := embedded(t, t.TempDir(), Options{})
	ctx := context.Background()
	agy, err := s.cli("antigravity")
	if err != nil {
		t.Fatal(err)
	}
	agy.auth = &core.AuthInfo{LoggedIn: true}
	agy.models = []core.ModelInfo{{Value: "gemini-4-neon-low"}, {Value: "gemini-helium-high"}, {Value: "gemini-helium-low"}, {Value: "gemini-4-hydrogen-low"}}
	if got := s.quickModel(ctx, "claude"); got != (ModelRef{"claude", "haiku"}) {
		t.Errorf("on Claude Code: %v", got)
	}
	if got := s.quickModel(ctx, "antigravity"); got != (ModelRef{"antigravity", "gemini-helium-low"}) {
		t.Errorf("on the Antigravity CLI: %v", got)
	}
	// No light model among the account's: the CLI's own default.
	agy.models = []core.ModelInfo{{Value: "gemini-4-neon-low"}}
	if got := s.quickModel(ctx, "antigravity"); got != (ModelRef{"antigravity", ""}) {
		t.Errorf("with no light model: %v", got)
	}
	// The decision model follows it too.
	d, err := s.decider(ctx, "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	if got := d.(quickDecider).model.Provider; got != "antigravity" {
		t.Errorf("judged on %q", got)
	}
	// One name for whichever CLI answered: judgements are shared.
	if k := s.deciderKey(); k != "quick-task/session/light@" {
		t.Errorf("decider = %s", k)
	}
	if _, err := s.judgeCommand(ctx, session.JudgeQuery{Provider: "antigravity", Part: "make"}); err == nil {
		t.Error("judged with no CLI installed")
	}
}

// The host's own choice wins over the session's CLI, on that provider's
// light model unless it names one.
func TestHostPreferences(t *testing.T) {
	dir := t.TempDir()
	s := embedded(t, dir, Options{})
	ctx := context.Background()
	p := s.Preferences()
	p.QuickTaskModel, p.AutoSummary = ModelRef{Provider: "claude"}, SummaryLong
	if _, err := s.SetHostPreferences(p, "sk-host"); err != nil {
		t.Fatal(err)
	}
	if got := s.quickModel(ctx, "antigravity"); got != (ModelRef{"claude", "haiku"}) {
		t.Errorf("quick tasks on %v", got)
	}
	if s.Preferences().AutoSummary != SummaryLong || s.decisionKey() != "sk-host" {
		t.Errorf("preferences = %+v", s.Preferences())
	}
	if raw, _ := s.Store.Setting(settingPrefs); raw != "" {
		t.Errorf("kept in the database: %s", raw)
	}
	was := s.Preferences()
	p.QuickTaskModel.Provider = "gone"
	if _, err := s.SetHostPreferences(p, ""); err == nil {
		t.Error("took a provider it doesn't have")
	}
	if s.Preferences().QuickTaskModel != was.QuickTaskModel || s.decisionKey() != "sk-host" {
		t.Error("a refused change changed something")
	}
	s.Close()
	if s := embedded(t, dir, Options{}); s.Preferences().AutoSummary != SummaryOff {
		t.Error("the last run's preferences are still in use")
	}
}

// A CLI that went since the host saved its choice doesn't stop it starting.
func TestHostStartsWithAProviderThatsGone(t *testing.T) {
	s := embedded(t, t.TempDir(), Options{})
	p := s.Preferences()
	p.QuickTaskModel.Provider = "gone"
	if _, err := s.SetHostPreferences(p, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.runTextTaskFor(context.Background(), "claude", core.TextTask{Prompt: "hi"}); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("the task says %v", err)
	}
}

// A host that ships a UNCLI with newer pins gets the CLIs it had set up
// updated, and until then hears "updating", not "not installed".
func TestEmbeddedFollowsPins(t *testing.T) {
	// A proxy that never answers: the download is under way until Close.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv("HTTPS_PROXY", "http://"+ln.Addr().String())

	setUp := func() string {
		dir := t.TempDir()
		name := "claude"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		old := filepath.Join(dir, "k", "cli", "claude", "1.0.0")
		if err := os.MkdirAll(old, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(old, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	ctx := context.Background()

	s := embedded(t, setUp(), Options{})
	st := s.ProviderStatus(ctx, "claude", false)
	if st.Installed || !st.Updating {
		t.Errorf("status = %+v", st)
	}
	if p := s.HostProviders(ctx)[0]; p.Ready || !p.Updating || !strings.Contains(p.Reason, "is being updated to version "+st.Pinned) {
		t.Errorf("the host hears %+v", p)
	}
	if _, _, err := s.binaryOf(ctx, "claude"); err != errCLIUpdating {
		t.Errorf("a message sent meanwhile: %v", err)
	}
	if st := s.ProviderStatus(ctx, "antigravity", false); st.Updating {
		t.Error("a CLI never set up is being downloaded")
	}

	s = embedded(t, setUp(), Options{KeepCLIs: true})
	if st := s.ProviderStatus(ctx, "claude", false); st.Installed || st.Updating {
		t.Errorf("with KeepCLIs: %+v", st)
	}
}
