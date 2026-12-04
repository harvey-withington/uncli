package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
)

// fakeWSL stands in for WSL's distros: the names it has, and what was
// asked of it.
type fakeWSL struct {
	mu      sync.Mutex
	distros []string
	log     []string
}

func (f *fakeWSL) note(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, what)
}

func (f *fakeWSL) said() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

func withFakeWSL(t *testing.T, distros ...string) *fakeWSL {
	t.Helper()
	f := &fakeWSL{distros: distros}
	oldS, oldC, oldE, oldR, oldT := snapshotContainer, copyContainer, containerExists, removeDistro, terminateDistro
	t.Cleanup(func() {
		snapshotContainer, copyContainer, containerExists, removeDistro, terminateDistro = oldS, oldC, oldE, oldR, oldT
	})
	snapshotContainer = func(_ context.Context, profile, dest string) error {
		f.note("snapshot " + profile)
		_ = os.MkdirAll(filepath.Dir(dest), 0o755)
		return os.WriteFile(dest, []byte("disk"), 0o644)
	}
	copyContainer = func(_ context.Context, name, snapshot, dir string) error {
		f.note("copy " + name)
		b, err := os.ReadFile(snapshot)
		if err != nil {
			return err
		}
		_ = os.MkdirAll(dir, 0o755)
		f.mu.Lock()
		f.distros = append(f.distros, name)
		f.mu.Unlock()
		return os.WriteFile(filepath.Join(dir, wsl.Disk), b, 0o644)
	}
	containerExists = func(_ context.Context, name string) (bool, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Contains(f.distros, name), nil
	}
	removeDistro = func(_ context.Context, name string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.log = append(f.log, "remove "+name)
		if !slices.Contains(f.distros, name) {
			return wsl.ErrNotBuilt
		}
		f.distros = slices.DeleteFunc(f.distros, func(d string) bool { return d == name })
		return nil
	}
	terminateDistro = func(_ context.Context, name string) error { f.note("stop " + name); return nil }
	return f
}

// A session given a copy of a container to itself runs in a distro of its
// own, made from the container's snapshot when its CLI first starts,
// removed when it's archived and made again when it's restored; deleting
// the session removes it too, and the container's settings count it.
func TestSessionWithACopyOfItsContainer(t *testing.T) {
	f := withFakeWSL(t, "uncli-sandbox")
	svc := newTestService(t)
	api := NewAPI(svc, func() context.Context { return context.Background() })
	ctx := context.Background()

	created, err := api.CreateSessionWith("code", t.TempDir(), "haiku", "sandbox", "", nil, CreateOptions{OwnCopy: true})
	if err != nil {
		t.Fatal(err)
	}
	v := created.Session
	name := wsl.CopyName("sandbox", v.ID)
	if !v.OwnCopy || v.RuntimeRef != "sandbox" {
		t.Fatalf("session = %+v", v.Session)
	}
	if local, _ := api.CreateSessionWith("code", t.TempDir(), "haiku", "", "", nil, CreateOptions{OwnCopy: true}); local.Session.OwnCopy {
		t.Error("a session on this computer has no container to copy")
	}
	runtime := func() *wsl.Runtime {
		rt, err := svc.runtimeFor("wsl", "sandbox", v.ID)
		if err != nil {
			t.Fatal(err)
		}
		return rt.(*wsl.Runtime)
	}
	r := runtime()
	if shared, _ := svc.runtimeFor("wsl", "sandbox", ""); r.Distro != name || shared.(*wsl.Runtime).Distro != "uncli-sandbox" || r.Ensure == nil {
		t.Fatalf("the copy's runtime is for %s", r.Distro)
	}

	// Built before snapshots were kept: one is taken, stopping the container.
	if err := r.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.said(); !slices.Equal(got, []string{"stop uncli-sandbox", "snapshot sandbox", "copy " + name}) {
		t.Errorf("first start: %q", got)
	}
	if err := r.Ensure(ctx); err != nil || len(f.said()) != 3 {
		t.Errorf("a copy that's there was made again: %v, %q", err, f.said())
	}
	disk := filepath.Join(svc.Paths.Config, "wsl-copies", name, wsl.Disk)
	if _, err := os.Stat(disk); err != nil {
		t.Error("the copy's disk isn't in UNCLI's data folder")
	}
	for _, c := range svc.containersInfo().Containers {
		if want := map[bool]int{true: 1}[c.ID == "sandbox"]; c.Copies != want || (want == 1 && c.CopyBytes != 4) {
			t.Errorf("%s counts %d copies, %d bytes", c.ID, c.Copies, c.CopyBytes)
		}
	}

	// Archived: the copy goes. Restored: made again at the next start.
	if _, err := api.Archive(v.ID, true); err != nil {
		t.Fatal(err)
	}
	if ok, _ := containerExists(ctx, name); ok {
		t.Error("archiving kept the copy")
	}
	if _, err := os.Stat(filepath.Dir(disk)); !errors.Is(err, os.ErrNotExist) {
		t.Error("archiving kept the copy's folder")
	}
	if _, err := api.Archive(v.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := runtime().Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.said(); got[len(got)-1] != "copy "+name || slices.Contains(got[3:], "snapshot sandbox") {
		t.Errorf("restored: %q", got)
	}

	// A copy no session has any more is swept; this one is kept.
	stray := wsl.CopyName("sandbox", "gone")
	_ = os.MkdirAll(filepath.Join(svc.Paths.Config, "wsl-copies", stray), 0o755)
	svc.sweepCopies(ctx)
	if _, err := os.Stat(filepath.Join(svc.Paths.Config, "wsl-copies", stray)); !errors.Is(err, os.ErrNotExist) {
		t.Error("a stray copy was kept")
	}
	if ok, _ := containerExists(ctx, name); !ok {
		t.Error("the sweep took a session's copy")
	}

	if err := api.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	if ok, _ := containerExists(ctx, name); ok {
		t.Error("deleting the session kept its copy")
	}
}

// A copy can't be made of a container that isn't built, or is being built.
func TestNoCopyOfAContainerThatIsNotBuilt(t *testing.T) {
	f := withFakeWSL(t)
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.ensureCopy(ctx, "sandbox", "s1"); !errors.Is(err, wsl.ErrNotBuilt) {
		t.Errorf("not built: %v", err)
	}
	svc.containers.mu.Lock()
	svc.containers.building["sandbox"] = "packages"
	svc.containers.mu.Unlock()
	if err := svc.ensureCopy(ctx, "sandbox", "s1"); err == nil || !strings.Contains(err.Error(), "is being built") {
		t.Errorf("being built: %v", err)
	}
	if got := f.said(); len(got) != 0 {
		t.Errorf("WSL was asked for %q", got)
	}
}
