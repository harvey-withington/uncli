// Package worktree makes and removes git worktrees for sessions: a session
// that asks for one works in a folder of its own on a branch of its own,
// beside whatever the repository's main folder has checked out (decision
// 0036). It runs the user's git.
package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/gitinfo"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
)

// lockReason is why a session's worktree is locked: git then never prunes
// it, even when it can't find its folder (as git in a container can't,
// where Windows paths don't exist).
const lockReason = "in use by an UNCLI session"

// Repo is what a folder is to git.
type Repo struct {
	Git    bool   `json:"git"`              // git is installed
	Repo   bool   `json:"repo"`             // the folder is in a repository's working tree
	Root   string `json:"root,omitempty"`   // the working tree's top folder
	Branch string `json:"branch,omitempty"` // what it has checked out; "" when detached
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := local.Run(ctx, core.Command{Path: "git", Args: append([]string{"-C", dir}, args...)})
	return strings.TrimSpace(string(out)), err
}

// Look says what folder is to git.
func Look(ctx context.Context, folder string) Repo {
	if _, err := local.Run(ctx, core.Command{Path: "git", Args: []string{"--version"}}); err != nil {
		return Repo{}
	}
	r := Repo{Git: true}
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		return r
	}
	root, err := git(ctx, folder, "rev-parse", "--show-toplevel")
	if err != nil || root == "" {
		return r
	}
	r.Repo, r.Root = true, filepath.Clean(filepath.FromSlash(root))
	r.Branch, _ = git(ctx, folder, "symbolic-ref", "--quiet", "--short", "HEAD")
	return r
}

// Uncommitted lists the files in the repository dir is in that differ from its
// last commit: changed, added, deleted, or new to git. It only looks: git
// takes no lock another git could trip on, and runs no file watcher the
// repository's config names.
func Uncommitted(ctx context.Context, dir string) ([]gitinfo.ChangedFile, error) {
	out, err := git(ctx, dir, "--no-optional-locks", "-c", "core.fsmonitor=false", "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	return parseStatus(out), nil
}

// parseStatus reads "git status --porcelain=v2 -z": an entry's kind, its
// fields and, last, its path; a rename's old path follows as an entry.
func parseStatus(out string) []gitinfo.ChangedFile {
	fieldsBefore := map[string]int{"1": 8, "2": 9, "u": 10, "?": 1}
	var files []gitinfo.ChangedFile
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		kind, _, _ := strings.Cut(entries[i], " ")
		n, ok := fieldsBefore[kind]
		if !ok {
			continue
		}
		f := strings.SplitN(entries[i], " ", n+1)
		if len(f) <= n {
			continue
		}
		how := "edit"
		switch {
		case kind == "?" || kind == "1" && strings.HasPrefix(f[1], "A"):
			how = "write"
		case kind == "1" && strings.Contains(f[1], "D"):
			how = "deleted"
		case kind == "2":
			i++ // its old path
		}
		files = append(files, gitinfo.ChangedFile{Path: f[n], How: how})
	}
	return files
}

// CheckBranch refuses a name git wouldn't take for a branch.
func CheckBranch(ctx context.Context, repo, branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") || strings.ContainsAny(branch, "\x00\r\n") {
		return fmt.Errorf("%q isn't a branch name", branch)
	}
	if _, err := git(ctx, repo, "check-ref-format", "--branch", branch); err != nil {
		return fmt.Errorf("%q isn't a branch name git accepts", branch)
	}
	return nil
}

// Dir is where a repository's worktree for a branch goes under base: a
// folder per repository (its name and a hash of its path, so two of one
// name don't meet), then one per branch.
func Dir(base, repo, branch string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(repo))))
	return filepath.Join(base, safe(filepath.Base(filepath.Clean(repo)))+"-"+hex.EncodeToString(sum[:4]), safe(branch))
}

// safe is a name as one folder: letters, digits, dots, dashes and
// underscores, anything else a dash.
func safe(name string) string {
	out := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, name)
	if out = strings.Trim(out, "-."); out == "" {
		out = "worktree"
	}
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

// Add makes a worktree of repo at dir on branch, which is created from
// what repo has checked out when it doesn't exist yet. The worktree is
// locked (lockReason).
func Add(ctx context.Context, repo, branch, dir string) error {
	if err := CheckBranch(ctx, repo, branch); err != nil {
		return err
	}
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("the branch %s already has a worktree made by UNCLI (%s); use another name, or start the session in that folder", branch, dir)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	args := []string{"worktree", "add", "--lock", "--reason", lockReason}
	if _, err := git(ctx, repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		args = append(args, dir, branch)
	} else {
		args = append(args, "-b", branch, dir)
	}
	if _, err := git(ctx, repo, args...); err != nil {
		return fmt.Errorf("git couldn't make the worktree: %w", err)
	}
	return nil
}

// ErrDirty: the worktree has changes that aren't committed.
var ErrDirty = errors.New("the worktree has changes that aren't committed (or files git doesn't know), so it's kept. Commit or discard them first")

// Remove takes the worktree at dir out of repo and deletes its folder; the
// branch stays. One with uncommitted changes or untracked files is kept
// (ErrDirty). A worktree that's already gone is fine.
func Remove(ctx context.Context, repo, dir string) error {
	if _, err := os.Stat(dir); err != nil {
		_, _ = git(ctx, repo, "worktree", "unlock", dir)
		_, _ = git(ctx, repo, "worktree", "prune")
		return nil
	}
	if out, err := git(ctx, dir, "status", "--porcelain"); err == nil && out != "" {
		return ErrDirty
	}
	_, _ = git(ctx, repo, "worktree", "unlock", dir)
	var err error
	for range 3 { // a program that just ended may still hold a file for a moment
		if _, err = git(ctx, repo, "worktree", "remove", dir); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	_, _ = git(ctx, repo, "worktree", "lock", "--reason", lockReason, dir)
	return fmt.Errorf("git couldn't remove the worktree: %w", err)
}

// Links are the two files that tie a worktree to its repository: the
// worktree's .git file, which names its folder in the repository's git
// data, and that folder's gitdir file, which names the worktree back.
type Links struct {
	GitFile string // <worktree>/.git
	Admin   string // <repository's .git>/worktrees/<name>
	Common  string // the repository's .git folder
	Name    string // the worktree's name in the repository
}

// Back is the file in the repository that names the worktree.
func (l Links) Back() string { return filepath.Join(l.Admin, "gitdir") }

// LinksOf reads a worktree's links; ok is false when dir isn't a worktree.
func LinksOf(dir string) (Links, bool) {
	file := filepath.Join(dir, ".git")
	b, err := os.ReadFile(file)
	if err != nil {
		return Links{}, false
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return Links{}, false
	}
	admin := filepath.FromSlash(strings.TrimSpace(rest))
	if !filepath.IsAbs(admin) {
		admin = filepath.Join(dir, admin)
	}
	admin = filepath.Clean(admin)
	if !strings.EqualFold(filepath.Base(filepath.Dir(admin)), "worktrees") {
		return Links{}, false
	}
	return Links{GitFile: file, Admin: admin, Common: filepath.Dir(filepath.Dir(admin)), Name: filepath.Base(admin)}, true
}
