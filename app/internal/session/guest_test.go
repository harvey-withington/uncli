package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// placedACP is the stand-in ACP agent in a container, which sees the session
// folder at /workspace/p.
type placedACP struct{ *fakeACP }

func (placedACP) ID() string { return "wsl" }
func (placedACP) HostPath(host, p string) (string, bool) {
	return placedRuntime{}.HostPath(host, p)
}

// fakeGuests runs one provider in one container.
type fakeGuests struct {
	ad    core.Adapter
	rt    core.Runtime
	ready error
	asked []string
}

func (f *fakeGuests) Problem(provider, container string) error {
	if container == "alpine" {
		return errors.New(provider + " has no build for alpine")
	}
	return nil
}

func (f *fakeGuests) Ready(_ context.Context, provider, container string) error {
	f.asked = append(f.asked, provider+"/"+container)
	return f.ready
}

func (f *fakeGuests) CLI(store.Session) (GuestCLI, error) {
	return GuestCLI{Adapter: f.ad, Runtime: f.rt, Bin: "/opt/uncli/grok", Version: "test"}, nil
}

// A session of any provider's runs in a container: its CLI waits to be
// ready, starts there as the adapter is there, and what it says about files
// is about the session folder here.
func TestAnyProviderInAContainer(t *testing.T) {
	m, rt, dir := newACPHarness(t, true)
	mf, _, err := manifest.Load("../../testdata/providers/grok")
	if err != nil {
		t.Fatal(err)
	}
	place := placedACP{rt}
	in := manifest.New(mf, nil, filepath.Join(dir, "grok-home"), "").At(core.GuestPlace{State: t.TempDir(), GuestState: "/state", Workdir: "/workspace/p"})
	g := &fakeGuests{ad: in, rt: place}
	m.d.Guests = g
	m.d.Runtimes = func(string, string, string) (core.Runtime, error) { return place, nil }
	work := filepath.Join(dir, "work")
	_ = os.MkdirAll(work, 0o755)

	if _, err := m.CreateWith(NewSession{Profile: "code", Workdir: work, Provider: "grok", Container: "alpine"}); err == nil || !strings.Contains(err.Error(), "alpine") {
		t.Errorf("in a container it can't run in: %v", err)
	}
	v, err := m.CreateWith(NewSession{Profile: "code", Workdir: work, Provider: "grok", Container: "ubuntu"})
	if err != nil {
		t.Fatal(err)
	}
	g.ready = errors.New("no connection to download it")
	if err := m.Send(context.Background(), v.ID, "hi"); err == nil || !strings.Contains(err.Error(), "no connection") {
		t.Errorf("before its CLI is there: %v", err)
	}
	g.ready = nil
	if err := m.Send(context.Background(), v.ID, "hi"); err != nil {
		t.Fatal(err)
	}
	waitView(t, m, v.ID, func(v View) bool { return !v.Busy }, "the answer")
	if len(g.asked) != 2 || g.asked[1] != "grok/ubuntu" {
		t.Errorf("readied %v", g.asked)
	}
	news := rt.sent("session/new")
	if len(news) != 1 || news[0]["params"].(map[string]any)["cwd"] != "/workspace/p" {
		t.Errorf("session/new = %v", news)
	}

	// A file is judged as the one it is on this computer.
	s, _ := m.get(v.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if got := s.atHome(core.ToolAction{Path: "/workspace/p/a.txt"}).Path; got != filepath.Join(work, "a.txt") {
		t.Errorf("a.txt is judged as %s", got)
	}
	if got := s.atHome(core.ToolAction{Path: "/etc/passwd"}).Path; got != "/etc/passwd" {
		t.Errorf("the container's own file is judged as %s", got)
	}
}
