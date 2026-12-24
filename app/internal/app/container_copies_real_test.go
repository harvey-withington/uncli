package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/secrets"
)

// realContainer builds a real container (id, on realBase with packages) in
// a service of its own, removed with the test. It needs WSL and a
// container token, and runs only with UNCLI_WSL_REAL=1.
func realContainer(t *testing.T, id string, packages string) *Service {
	t.Helper()
	if os.Getenv("UNCLI_WSL_REAL") != "1" {
		t.Skip("set UNCLI_WSL_REAL=1 to build a real container")
	}
	keyring = osSecrets{}
	t.Cleanup(func() { keyring = &memSecrets{} })
	if tok, _ := secrets.Get(secretContainerToken); tok == "" {
		t.Skip("no container token in the credential store")
	}
	dir := t.TempDir()
	cache, _ := os.UserCacheDir()
	cfg := filepath.Join(dir, "c")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	yml := "containers:\n  - id: " + id + "\n    label: Test\n    base: " + realBase() + "\n    packages: [" + packages + "]\n"
	if err := os.WriteFile(filepath.Join(cfg, "containers.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := New(Paths{Config: cfg, Cache: filepath.Join(cache, "uncli"), Scratch: filepath.Join(dir, "s")}, nopEmitter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		svc.Close()
		_ = wsl.Remove(context.Background(), wsl.DistroName(id))
	})
	if err := svc.BuildContainer(id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Minute)
	var info ContainerInfo
	for time.Now().Before(deadline) {
		for _, c := range svc.Containers(context.Background()).Containers {
			if c.ID == id {
				info = c
			}
		}
		if info.Step == "" && (info.Built || info.Error != "") {
			break
		}
		time.Sleep(time.Second)
	}
	if !info.Built || info.Error != "" {
		t.Fatalf("build: %+v", info)
	}
	return svc
}

// realTurn sends one message and waits for its page to close.
func realTurn(t *testing.T, svc *Service, sessionID, text string) {
	t.Helper()
	if err := svc.Send(context.Background(), sessionID, text, nil); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Minute); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if ps, _ := svc.Sessions.Pages(sessionID); len(ps) > 0 && ps[len(ps)-1].Status != "open" {
			return
		}
	}
	t.Fatal("the turn never finished")
}

// TestRealCopyOfAContainer gives a session a copy of a real container: the
// build keeps a snapshot, the session's CLI runs in a distro of its own
// made from it, what's written there isn't in the container itself,
// archiving removes the copy and restoring starts from a fresh one. It
// uses a little of the account's usage (two turns start the CLI).
func TestRealCopyOfAContainer(t *testing.T) {
	svc := realContainer(t, "it-copy", "jq")
	ctx := context.Background()
	if fi, err := os.Stat(svc.snapshotPath("it-copy")); err != nil || fi.Size() == 0 {
		t.Fatalf("the build kept no snapshot: %v", err)
	}
	api := NewAPI(svc, func() context.Context { return ctx })
	created, err := api.CreateSessionWith("code", t.TempDir(), "haiku", "it-copy", "", nil, CreateOptions{OwnCopy: true})
	if err != nil {
		t.Fatal(err)
	}
	v := created.Session
	name := wsl.CopyName("it-copy", v.ID)
	t.Cleanup(func() { _ = wsl.Remove(context.Background(), name) })
	sh := func(distro, script string) string {
		out, _ := exec.Command(wsl.Exe, "--distribution", distro, "--user", "uncli", "--exec", "sh", "-c", script).CombinedOutput()
		return strings.TrimSpace(strings.ReplaceAll(string(out), "\x00", ""))
	}

	started := time.Now()
	realTurn(t, svc, v.ID, "Reply with only the word ready.")
	t.Logf("first turn, with the copy made: %s", time.Since(started).Round(time.Second))
	if ok, _ := wsl.Exists(ctx, name); !ok {
		t.Fatalf("WSL has no %s", name)
	}
	if out := sh(name, "command -v jq && ls "+wsl.CLIRoot+"/*/*/* >/dev/null && grep -c "+wsl.MountPoint(v.Workdir)+" /etc/uncli/mounts.json"); !strings.Contains(out, "jq") || !strings.HasSuffix(out, "1") {
		t.Errorf("the copy: %q", out)
	}
	// The session's folder is mounted in its copy alone, and what's written
	// to the copy's disk stays there.
	sh(name, "echo mine > /home/uncli/marker")
	if out := sh(wsl.DistroName("it-copy"), "cat /home/uncli/marker 2>/dev/null; ls /workspace 2>/dev/null | wc -l"); out != "0" {
		t.Errorf("the container itself sees the copy's: %q", out)
	}
	for _, c := range svc.Containers(ctx).Containers {
		if c.ID == "it-copy" && (c.Copies != 1 || c.CopyBytes == 0 || !c.Built) {
			t.Errorf("settings: %d copies, %d bytes, built %v", c.Copies, c.CopyBytes, c.Built)
		}
	}

	if _, err := api.Archive(v.ID, true); err != nil {
		t.Fatal(err)
	}
	if ok, _ := wsl.Exists(ctx, name); ok {
		t.Error("archiving kept the copy")
	}
	if _, err := os.Stat(filepath.Join(svc.copiesDir(), name)); err == nil {
		t.Error("archiving kept the copy's disk")
	}
	if _, err := api.Archive(v.ID, false); err != nil {
		t.Fatal(err)
	}
	realTurn(t, svc, v.ID, "Reply with only the word again.")
	if out := sh(name, "cat /home/uncli/marker 2>/dev/null; echo fresh"); out != "fresh" {
		t.Errorf("restored into: %q", out)
	}
	if ps, _ := svc.Sessions.Pages(v.ID); len(ps) != 2 || ps[1].Status != "done" {
		t.Errorf("pages after restoring: %d", len(ps))
	}
	if err := api.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	if ok, _ := wsl.Exists(ctx, name); ok {
		t.Error("deleting the session kept its copy")
	}
}
