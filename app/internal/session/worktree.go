package session

import (
	"fmt"
	"os"
	"path"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/worktree"
)

// A session can work in a git worktree UNCLI made for it: a folder of its
// own on a branch of its own, so it doesn't disturb what the repository's
// main folder has checked out (decision 0036). The app makes the worktree
// and removes it; the session only knows its folder is one.

// worktreeLinksLocked makes a worktree work where the CLI sees folders at
// other paths (a container). A worktree and its repository name each other
// by full path, which only Windows has, so the repository's git data is
// added to more (to write to: commits go there), and it returns the two
// link files as the CLI must read them, for the runtime to show in place
// of the real ones. Windows' own files are untouched. nil on this machine,
// or when the folder isn't a worktree (any more). Caller holds s.mu.
func (s *Session) worktreeLinksLocked(rt core.Runtime, more map[string]bool) map[string]string {
	g, ok := rt.(guested)
	if s.rec.Worktree == nil || !ok {
		return nil
	}
	l, ok := worktree.LinksOf(s.rec.Workdir)
	if !ok {
		return nil
	}
	if st, err := os.Stat(l.Admin); err != nil || !st.IsDir() {
		return nil
	}
	more[l.Common] = true
	return map[string]string{
		l.GitFile: "gitdir: " + path.Join(g.GuestPath(l.Common), "worktrees", l.Name) + "\n",
		l.Back():  path.Join(g.GuestPath(s.rec.Workdir), ".git") + "\n",
	}
}

// worktreeBrief tells the model its folder is a worktree, so it commits to
// its branch and leaves the worktree itself to UNCLI. Caller holds s.mu.
func (s *Session) worktreeBrief() string {
	w := s.rec.Worktree
	if w == nil {
		return ""
	}
	return fmt.Sprintf("This session's folder is a git worktree of the repository at %s, made for this session on the branch %s. "+
		"Work and commit here as in any checkout; don't remove or move the worktree, or check its branch out elsewhere.", w.Repo, w.Branch)
}
