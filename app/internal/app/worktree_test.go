package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// gitRepo makes a repository with one commit, or skips without git.
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

// A session asked to work in a worktree gets one in UNCLI's data folder on
// its branch; the repository is what's remembered for next time; deleting
// the session keeps the worktree unless it's asked to go, and one with
// uncommitted work is never removed.
func TestSessionInAWorktree(t *testing.T) {
	repo := gitRepo(t)
	svc := newTestService(t)
	api := NewAPI(svc, func() context.Context { return context.Background() })
	ctx := context.Background()

	if r := api.GitRepo(repo); !r.Repo || r.Branch != "main" {
		t.Fatalf("GitRepo = %+v", r)
	}
	created, err := api.CreateSessionWith("code", repo, "haiku", "", "", nil, CreateOptions{Worktree: " rebuild "})
	if err != nil {
		t.Fatal(err)
	}
	v := created.Session
	if v.Worktree == nil || v.Worktree.Branch != "rebuild" || !strings.EqualFold(filepath.Base(v.Worktree.Repo), "app") {
		t.Fatalf("worktree = %+v", v.Worktree)
	}
	if !strings.HasPrefix(v.Workdir, filepath.Join(svc.Paths.Config, "worktrees")) || filepath.Base(v.Workdir) != "rebuild" {
		t.Errorf("folder = %s", v.Workdir)
	}
	if _, err := os.Stat(filepath.Join(v.Workdir, "a.txt")); err != nil {
		t.Error("the worktree isn't checked out")
	}
	if got := created.LastNew.Folders["code"]; !strings.EqualFold(filepath.Base(got), "app") {
		t.Errorf("remembered folder = %s", got)
	}
	if rec, _ := svc.Store.GetSession(v.ID); rec.Worktree == nil || *rec.Worktree != *v.Worktree {
		t.Errorf("kept = %+v", rec.Worktree)
	}

	// The same branch twice, a folder that's no repository, a chat: refused, and nothing is made.
	for name, n := range map[string]session.NewSession{
		"twice":   {Profile: "code", Workdir: repo, Model: "haiku", Worktree: &store.Worktree{Branch: "rebuild"}},
		"no repo": {Profile: "code", Workdir: t.TempDir(), Model: "haiku", Worktree: &store.Worktree{Branch: "x"}},
		"chat":    {Profile: "chat", Model: "haiku", Worktree: &store.Worktree{Branch: "x"}},
	} {
		if _, _, err := svc.CreateSessionWith(n); err == nil {
			t.Errorf("%s: created", name)
		}
	}
	if n := len(svc.Sessions.List()); n != 1 {
		t.Errorf("%d sessions", n)
	}

	// Work that isn't committed keeps the worktree, and the session.
	_ = os.WriteFile(filepath.Join(v.Workdir, "new.txt"), []byte("x"), 0o644)
	if err := api.DeleteWith(v.ID, DeleteOptions{RemoveWorktree: true}); err == nil || !strings.Contains(err.Error(), "aren't committed") {
		t.Errorf("with uncommitted work: %v", err)
	}
	if _, err := svc.Sessions.View(v.ID); err != nil {
		t.Error("the session went though its worktree couldn't")
	}
	_ = os.Remove(filepath.Join(v.Workdir, "new.txt"))
	if err := api.DeleteWith(v.ID, DeleteOptions{RemoveWorktree: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(v.Workdir); err == nil {
		t.Error("the worktree is still there")
	}
	if out, _ := exec.CommandContext(ctx, "git", "-C", repo, "branch", "--list", "rebuild").Output(); !strings.Contains(string(out), "rebuild") {
		t.Error("the branch went with it")
	}

	// Deleted without asking for it to go, the worktree stays.
	created, err = api.CreateSessionWith("code", repo, "haiku", "", "", nil, CreateOptions{Worktree: "rebuild"})
	if err != nil {
		t.Fatal(err)
	}
	if err := api.Delete(created.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(created.Session.Workdir); err != nil {
		t.Error("a plain delete removed the worktree")
	}
}
