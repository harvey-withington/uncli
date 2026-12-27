package worktree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/gitinfo"
)

// repo makes a repository with one commit, or skips without git.
func repo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	dir := filepath.Join(t.TempDir(), "my app")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

func TestLook(t *testing.T) {
	ctx := context.Background()
	dir := repo(t)
	real, _ := filepath.EvalSymlinks(dir)
	r := Look(ctx, filepath.Join(dir, "sub"))
	got, _ := filepath.EvalSymlinks(r.Root)
	if !r.Git || !r.Repo || !strings.EqualFold(got, real) || r.Branch != "main" {
		t.Errorf("in a repository: %+v", r)
	}
	if r := Look(ctx, t.TempDir()); !r.Git || r.Repo {
		t.Errorf("outside one: %+v", r)
	}
	if r := Look(ctx, filepath.Join(dir, "gone")); r.Repo {
		t.Errorf("a folder that isn't there: %+v", r)
	}
}

// A worktree is made on a new branch (or an existing one), locked, linked
// to its repository, and removed only when nothing in it would be lost.
func TestAddAndRemove(t *testing.T) {
	ctx := context.Background()
	dir := repo(t)
	base := t.TempDir()
	at := Dir(base, dir, "feature/rebuild")
	if filepath.Base(at) != "feature-rebuild" || !strings.HasPrefix(filepath.Base(filepath.Dir(at)), "my-app-") {
		t.Fatalf("dir = %s", at)
	}
	if err := Add(ctx, dir, "feature/rebuild", at); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(at, "a.txt")); err != nil || strings.TrimSpace(string(b)) != "a" {
		t.Errorf("checked out: %q %v", b, err)
	}
	if r := Look(ctx, at); r.Branch != "feature/rebuild" {
		t.Errorf("branch = %+v", r)
	}
	l, ok := LinksOf(at)
	if !ok || l.Name != "feature-rebuild" || !strings.EqualFold(filepath.Base(l.Common), ".git") {
		t.Fatalf("links = %+v %v", l, ok)
	}
	if b, err := os.ReadFile(l.Back()); err != nil || !strings.Contains(filepath.ToSlash(string(b)), "feature-rebuild/.git") {
		t.Errorf("back link: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(l.Admin, "locked")); err != nil {
		t.Error("the worktree isn't locked")
	}
	if _, ok := LinksOf(dir); ok {
		t.Error("the repository's own folder isn't a worktree")
	}
	// The same branch again, a bad name: refused.
	if err := Add(ctx, dir, "feature/rebuild", at); err == nil {
		t.Error("made twice")
	}
	for _, bad := range []string{"", "-x", "a..b", "with space", "a\nb"} {
		if err := Add(ctx, dir, bad, Dir(base, dir, "x")); err == nil {
			t.Errorf("%q was taken as a branch", bad)
		}
	}

	_ = os.WriteFile(filepath.Join(at, "new.txt"), []byte("x"), 0o644)
	if err := Remove(ctx, dir, at); !errors.Is(err, ErrDirty) {
		t.Errorf("with a new file: %v", err)
	}
	_ = os.Remove(filepath.Join(at, "new.txt"))
	if err := Remove(ctx, dir, at); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(at); err == nil {
		t.Error("the folder is still there")
	}
	if out, _ := exec.Command("git", "-C", dir, "branch", "--list", "feature/rebuild").Output(); !strings.Contains(string(out), "feature/rebuild") {
		t.Error("the branch went with it")
	}
	// The branch exists now: a worktree of it again, and removing one that's gone.
	if err := Add(ctx, dir, "feature/rebuild", at); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(at)
	if err := Remove(ctx, dir, at); err != nil {
		t.Errorf("already gone: %v", err)
	}
}

// The kinds of entry git lists, with names it would quote or that have spaces.
func TestParseStatus(t *testing.T) {
	h := strings.Repeat("a", 40)
	mode := " N... 100644 100644 100644 " + h + " " + h + " "
	out := strings.Join([]string{
		"1 .M" + mode + "with space.txt", "1 A." + mode + "añadido.txt", "1 .D" + mode + "gone.txt",
		"2 R." + mode + "R100 new name.txt", "? old name.txt",
		"u UU N... 100644 100644 100644 100644 " + h + " " + h + " " + h + " both.txt", "? fresh.txt", "",
	}, "\x00")
	want := []gitinfo.ChangedFile{{Path: "with space.txt", How: "edit"}, {Path: "añadido.txt", How: "write"}, {Path: "gone.txt", How: "deleted"},
		{Path: "new name.txt", How: "edit"}, {Path: "both.txt", How: "edit"}, {Path: "fresh.txt", How: "write"}}
	if got := parseStatus(out); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if got := parseStatus(""); len(got) != 0 {
		t.Errorf("a clean repository = %v", got)
	}
}

// Uncommitted lists every file that differs from the last commit, across
// the repository, and leaves its index alone.
func TestUncommitted(t *testing.T) {
	ctx := context.Background()
	dir := repo(t)
	sub := filepath.Join(dir, "sub")
	count := func(want int, when string) {
		t.Helper()
		if fs, err := Uncommitted(ctx, sub); err != nil || len(fs) != want {
			t.Errorf("%s: %v, %v; want %d", when, fs, err, want)
		}
	}
	count(0, "clean")
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644)
	count(1, "a file changed above the folder")
	_ = os.MkdirAll(filepath.Join(sub, "new"), 0o755)
	_ = os.WriteFile(filepath.Join(sub, "new", "1.txt"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(sub, "new", "2.txt"), nil, 0o644)
	count(3, "and a folder with two new files")
	fs, _ := Uncommitted(ctx, sub)
	if want := []gitinfo.ChangedFile{{Path: "a.txt", How: "edit"}, {Path: "sub/new/1.txt", How: "write"}, {Path: "sub/new/2.txt", How: "write"}}; !slices.Equal(fs, want) {
		t.Errorf("files = %v, want %v", fs, want)
	}
	if _, err := Uncommitted(ctx, t.TempDir()); err == nil {
		t.Error("a folder outside a repository was counted")
	}
}
