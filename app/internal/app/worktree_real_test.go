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

// TestRealWorktreeInAContainer makes a worktree for a session in a real
// container and checks git works there: the worktree is a checkout of its
// branch, a commit made in the container is in the repository on Windows,
// and Windows' own link files are untouched. It needs WSL, git and a
// container token, uses a little of the account's usage (one turn starts
// the CLI), and runs only with UNCLI_WSL_REAL=1.
func TestRealWorktreeInAContainer(t *testing.T) {
	if os.Getenv("UNCLI_WSL_REAL") != "1" {
		t.Skip("set UNCLI_WSL_REAL=1 to build a real container")
	}
	keyring = osSecrets{}
	t.Cleanup(func() { keyring = &memSecrets{} })
	if tok, _ := secrets.Get(secretContainerToken); tok == "" {
		t.Skip("no container token in the credential store")
	}
	repo := gitRepo(t)
	dir := t.TempDir()
	cache, _ := os.UserCacheDir()
	cfg := filepath.Join(dir, "c")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	yml := "containers:\n  - id: it-wt\n    label: Test\n    base: alpine-3.24\n    packages: [git]\n"
	if err := os.WriteFile(filepath.Join(cfg, "containers.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := New(Paths{Config: cfg, Cache: filepath.Join(cache, "uncli"), Scratch: filepath.Join(dir, "s")}, nopEmitter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		svc.Close()
		_ = wsl.Remove(context.Background(), wsl.DistroName("it-wt"))
	})
	if err := svc.BuildContainer("it-wt"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Minute)
	var info ContainerInfo
	for time.Now().Before(deadline) {
		for _, c := range svc.Containers(context.Background()).Containers {
			if c.ID == "it-wt" {
				info = c
			}
		}
		if info.Step == "" && (info.Built || info.Error != "") {
			break
		}
		time.Sleep(time.Second)
	}
	if !info.Built {
		t.Fatalf("build: %+v", info)
	}

	api := NewAPI(svc, func() context.Context { return context.Background() })
	created, err := api.CreateSessionWith("code", repo, "haiku", "it-wt", "", nil, CreateOptions{Worktree: "rebuild"})
	if err != nil {
		t.Fatal(err)
	}
	v := created.Session
	gitFile := filepath.Join(v.Workdir, ".git")
	before, _ := os.ReadFile(gitFile)
	if err := svc.Send(context.Background(), v.ID, "Reply with only the word ready.", nil); err != nil {
		t.Fatal(err)
	}
	done := false
	for time.Now().Before(deadline) && !done {
		ps, _ := svc.Sessions.Pages(v.ID)
		done = len(ps) > 0 && ps[len(ps)-1].Status != "open"
		time.Sleep(500 * time.Millisecond)
	}
	if !done {
		t.Fatal("the turn never finished")
	}
	at := wsl.MountPoint(v.Workdir)
	sh := func(script string) string {
		out, _ := exec.Command(wsl.Exe, "--distribution", wsl.DistroName("it-wt"), "--user", "uncli", "--cd", at, "--exec", "sh", "-c", script).CombinedOutput()
		return string(out)
	}
	if out := sh(`git rev-parse --abbrev-ref HEAD && git status --porcelain && cat a.txt && echo CLEAN`); !strings.HasPrefix(out, "rebuild\n") || !strings.Contains(out, "CLEAN") {
		t.Fatalf("git in the container: %s", out)
	}
	if out := sh(`echo made > made.txt && git add made.txt && git -c user.name=t -c user.email=t@example.com commit -q -m "from the container" && git log --oneline -1`); !strings.Contains(out, "from the container") {
		t.Fatalf("a commit in the container: %s", out)
	}
	// On Windows: the commit is on the branch, the worktree is clean and
	// still linked as Windows wrote it.
	win := func(dir string, args ...string) string {
		out, _ := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		return string(out)
	}
	if out := win(repo, "log", "--oneline", "-1", "rebuild"); !strings.Contains(out, "from the container") {
		t.Errorf("the repository's branch: %s", out)
	}
	if out := win(v.Workdir, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Errorf("the worktree on Windows: %q", out)
	}
	if after, _ := os.ReadFile(gitFile); string(after) != string(before) {
		t.Errorf("Windows' .git file changed: %q -> %q", before, after)
	}
	if out := win(repo, "worktree", "list"); !strings.Contains(filepath.ToSlash(out), filepath.ToSlash(v.Workdir)) {
		t.Errorf("worktree list on Windows: %s", out)
	}
	if out := sh(`grep -c '"kind": "file"' /etc/uncli/mounts.json`); !strings.HasPrefix(out, "2") {
		t.Errorf("manifest: %s", out)
	}
}
