package session

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// folderRuntime is a container that shows a session more folders: it
// records what each start was given.
type folderRuntime struct {
	briefRuntime
	more  *[]map[string]bool
	files *[]map[string]string
}

func (folderRuntime) GuestPath(host string) string { return "/workspace/" + filepath.Base(host) }

func (r folderRuntime) StartWith(ctx context.Context, cmd core.Command, workdir string, more map[string]bool, files map[string]string) (core.Proc, error) {
	*r.more = append(*r.more, more)
	if r.files != nil {
		*r.files = append(*r.files, files)
	}
	return r.Start(ctx, cmd, workdir)
}

func inContainer(h *harness) *[]map[string]bool {
	more := &[]map[string]bool{}
	h.m.d.Runtimes = func(string, string, string) (core.Runtime, error) {
		return folderRuntime{briefRuntime{otherRuntime{h.rt}}, more, nil}, nil
	}
	return more
}

// A session in a container keeps the folders it was created with, starts
// its CLI with them, and tells the model where they are.
func TestSessionFolders(t *testing.T) {
	h := newHarness(t, "multi-turn-partial")
	more := inContainer(h)
	work, old, lib := t.TempDir(), filepath.Join(t.TempDir(), "old-app"), filepath.Join(t.TempDir(), "lib")
	for _, d := range []string{old, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v, err := h.m.CreateWith(NewSession{Profile: "code", Workdir: work, Model: "haiku", Container: "dev",
		Folders: []store.Folder{{Path: old}, {Path: lib + string(filepath.Separator), Access: FolderReadWrite}}})
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Folder{{Path: old, Access: FolderReadOnly}, {Path: lib, Access: FolderReadWrite}}
	if !slices.Equal(v.Folders, want) {
		t.Fatalf("folders = %+v", v.Folders)
	}
	if rec, _ := h.db.GetSession(v.ID); !slices.Equal(rec.Folders, want) {
		t.Errorf("kept = %+v", rec.Folders)
	}
	pages := h.send(v.ID, "one")
	if len(*more) != 1 || len((*more)[0]) != 2 || (*more)[0][old] || !(*more)[0][lib] {
		t.Errorf("started with %v", *more)
	}
	d := pages[0].Directives
	if !strings.Contains(d, "/workspace/old-app ("+old+", read-only)") || !strings.Contains(d, "/workspace/lib ("+lib+", read and write)") {
		t.Errorf("told %q", d)
	}

	// Without its folders a session starts as any other, and says nothing.
	plain, _ := h.m.CreateIn("code", work, "haiku", "dev")
	if len(plain.Folders) != 0 || plain.Folders == nil {
		t.Errorf("no folders = %#v", plain.Folders)
	}
}

func TestSessionFoldersRefused(t *testing.T) {
	h := newHarness(t, "single-turn")
	work, old := t.TempDir(), t.TempDir()
	one := []store.Folder{{Path: old}}
	if _, err := h.m.CreateWith(NewSession{Profile: "code", Workdir: work, Model: "haiku", Folders: one}); err == nil || !strings.Contains(err.Error(), "container") {
		t.Errorf("on this computer: %v", err)
	}
	inContainer(h)
	h.m.d.FolderProblem = func(p string) string {
		if strings.HasSuffix(p, "sealed") {
			return p + " holds your sign-ins"
		}
		return ""
	}
	sealed := filepath.Join(t.TempDir(), "sealed")
	if err := os.MkdirAll(sealed, 0o755); err != nil {
		t.Fatal(err)
	}
	many := make([]store.Folder, maxFolders+1)
	for name, folders := range map[string][]store.Folder{
		"not a full path":  {{Path: "old"}},
		"missing":          {{Path: filepath.Join(old, "gone")}},
		"its own folder":   {{Path: work}},
		"twice":            {{Path: old}, {Path: old, Access: FolderReadWrite}},
		"an access":        {{Path: old, Access: "all"}},
		"refused by guard": {{Path: sealed}},
		"too many":         many,
	} {
		if _, err := h.m.CreateWith(NewSession{Profile: "code", Workdir: work, Model: "haiku", Container: "dev", Folders: folders}); err == nil {
			t.Errorf("%s: created", name)
		}
	}
	if list := h.m.List(); len(list) != 0 {
		t.Errorf("%d sessions were made", len(list))
	}
}

// A session in a worktree, in a container: the repository's git data comes
// along to write to, and the two files that link the worktree and the
// repository are shown with the container's paths; the model is told its
// folder is a worktree. On this machine nothing is added.
func TestWorktreeInAContainer(t *testing.T) {
	h := newHarness(t, "multi-turn-partial")
	more := inContainer(h)
	var files []map[string]string
	run := h.m.d.Runtimes
	h.m.d.Runtimes = func(id, ref, own string) (core.Runtime, error) {
		rt, err := run(id, ref, own)
		fr := rt.(folderRuntime)
		fr.files = &files
		return fr, err
	}
	repo, wt := filepath.Join(t.TempDir(), "app"), filepath.Join(t.TempDir(), "rebuild")
	admin := filepath.Join(repo, ".git", "worktrees", "rebuild")
	for _, d := range []string{admin, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+filepath.ToSlash(admin)+"\n"), 0o644)
	v, err := h.m.CreateWith(NewSession{Profile: "code", Workdir: wt, Model: "haiku", Container: "dev", Worktree: &store.Worktree{Repo: repo, Branch: "rebuild"}})
	if err != nil {
		t.Fatal(err)
	}
	pages := h.send(v.ID, "one")
	git := filepath.Join(repo, ".git")
	if len(*more) != 1 || !(*more)[0][git] || len((*more)[0]) != 1 {
		t.Fatalf("started with %v", *more)
	}
	want := map[string]string{
		filepath.Join(wt, ".git"):      "gitdir: /workspace/.git/worktrees/rebuild\n",
		filepath.Join(admin, "gitdir"): "/workspace/rebuild/.git\n",
	}
	if len(files) != 1 || len(files[0]) != 2 {
		t.Fatalf("files = %v", files)
	}
	for p, c := range want {
		if files[0][p] != c {
			t.Errorf("%s shown as %q, want %q", p, files[0][p], c)
		}
	}
	if d := pages[0].Directives; !strings.Contains(d, "git worktree of the repository at "+repo) || !strings.Contains(d, "branch rebuild") {
		t.Errorf("told %q", d)
	}

	// On this machine the worktree needs nothing, and the model is still told.
	h2 := newHarness(t, "multi-turn-partial")
	v2, err := h2.m.CreateWith(NewSession{Profile: "code", Workdir: wt, Model: "haiku", Worktree: &store.Worktree{Repo: repo, Branch: "rebuild"}})
	if err != nil {
		t.Fatal(err)
	}
	if d := h2.send(v2.ID, "one")[0].Directives; !strings.Contains(d, "git worktree of the repository") {
		t.Errorf("local: told %q", d)
	}
}
