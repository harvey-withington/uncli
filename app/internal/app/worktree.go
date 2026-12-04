package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
	"github.com/harvey-withington/uncli/app/internal/worktree"
)

// A session can start in a git worktree of its own (decision 0036): New
// session takes a branch name, UNCLI makes the worktree in its data folder
// (Paths.Worktrees) and the session's folder is that. It's kept when the
// session is archived or deleted, unless deleting it asks for it to go.

func (s *Service) worktreesDir() string {
	if s.Paths.Worktrees != "" {
		return s.Paths.Worktrees
	}
	return filepath.Join(s.Paths.Config, "worktrees")
}

// makeWorktree makes the worktree a new session asked for (n.Worktree's
// branch, of the repository n.Workdir is in) and returns its folder and
// what to keep with the session.
func (s *Service) makeWorktree(n session.NewSession) (string, *store.Worktree, error) {
	if p, ok := s.Profiles.Profile(n.Profile); ok && p.Folder == "scratch" {
		return "", nil, errors.New("a worktree is for a session in a folder of yours")
	}
	r := worktree.Look(s.life, n.Workdir)
	switch {
	case !r.Git:
		return "", nil, errors.New("git isn't installed (or isn't on the PATH), so a worktree can't be made")
	case !r.Repo:
		return "", nil, fmt.Errorf("%s isn't in a git repository, so a worktree can't be made", n.Workdir)
	}
	branch := n.Worktree.Branch
	dir := worktree.Dir(s.worktreesDir(), r.Root, branch)
	if err := worktree.Add(s.life, r.Root, branch, dir); err != nil {
		return "", nil, err
	}
	return dir, &store.Worktree{Repo: r.Root, Branch: branch}, nil
}

// RemoveWorktree removes the worktree made for a session, once its CLI has
// stopped. One with uncommitted changes is kept (worktree.ErrDirty).
func (s *Service) RemoveWorktree(ctx context.Context, sessionID string) error {
	v, err := s.Sessions.View(sessionID)
	if err != nil {
		return err
	}
	if v.Worktree == nil {
		return nil
	}
	if v.Busy {
		return errors.New("this session is still answering; wait or stop it first")
	}
	s.Sessions.Stop(sessionID)
	return worktree.Remove(ctx, v.Worktree.Repo, v.Workdir)
}
