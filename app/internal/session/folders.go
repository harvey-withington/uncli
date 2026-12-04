package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// A session that runs somewhere that sees only what it's given (a
// container) can have more folders than its own, chosen when it's created:
// an old project to read while rebuilding it in a new one, say. Each is
// read-only unless it was given to write to (decision 0035).

// Access to a session's folder.
const (
	FolderReadOnly  = "ro"
	FolderReadWrite = "rw"
)

// maxFolders is how many more folders a session can have.
const maxFolders = 8

// foldered is a runtime that can show a session more folders than its own:
// StartWith is Start with them, by path, true for those it may write to.
// files are files in those folders (or the session's own) that the runtime
// shows with its own content instead, by path: what a git worktree's links
// must say where the CLI runs (worktree.go).
type foldered interface {
	StartWith(ctx context.Context, cmd core.Command, workdir string, more map[string]bool, files map[string]string) (core.Proc, error)
}

// sameFolder: two paths to one folder (Windows ignores case).
func sameFolder(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if filepath.Separator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// checkFolders is a new session's folders as they're kept: full paths of
// folders that exist, none twice or the session's own, read-only unless
// they say rw. It refuses them where the session runs with the whole
// machine in reach, and any the app won't put in a container
// (Deps.FolderProblem).
func (m *Manager) checkFolders(rec store.Session, folders []store.Folder) ([]store.Folder, error) {
	out := []store.Folder{}
	if len(folders) == 0 {
		return out, nil
	}
	rt, err := m.runtime(rec)
	if err != nil {
		return nil, err
	}
	if _, ok := rt.(foldered); !ok {
		return nil, errors.New("more folders are for a session in a container; on this computer it can reach them already")
	}
	if len(folders) > maxFolders {
		return nil, fmt.Errorf("a session can have %d more folders at most", maxFolders)
	}
	for _, f := range folders {
		p := filepath.Clean(strings.TrimSpace(f.Path))
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("%q isn't a full path", f.Path)
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("the folder %s doesn't exist", p)
		}
		switch f.Access {
		case "", FolderReadOnly:
			f.Access = FolderReadOnly
		case FolderReadWrite:
		default:
			return nil, fmt.Errorf("%s: access is ro or rw, not %q", p, f.Access)
		}
		if sameFolder(p, rec.Workdir) {
			return nil, fmt.Errorf("%s is the session's own folder", p)
		}
		for _, o := range out {
			if sameFolder(p, o.Path) {
				return nil, fmt.Errorf("%s is listed twice", p)
			}
		}
		if why := m.folderProblem(p); why != "" {
			return nil, errors.New(why)
		}
		out = append(out, store.Folder{Path: p, Access: f.Access})
	}
	return out, nil
}

func (m *Manager) folderProblem(p string) string {
	if m.d.FolderProblem == nil {
		return ""
	}
	return m.d.FolderProblem(p)
}

// foldersLocked is the session's folders that can be shown now: one that
// has gone, or that the app no longer allows, is left out, and the session
// starts without it. Caller holds s.mu.
func (s *Session) foldersLocked() []store.Folder {
	var out []store.Folder
	for _, f := range s.rec.Folders {
		if st, err := os.Stat(f.Path); err != nil || !st.IsDir() || s.m.folderProblem(f.Path) != "" {
			continue
		}
		out = append(out, f)
	}
	return out
}

// startLocked starts the session's CLI in its runtime, with its folders
// where the runtime can show them. Caller holds s.mu.
func (s *Session) startLocked(ctx context.Context, rt core.Runtime, cmd core.Command) (core.Proc, error) {
	f, ok := rt.(foldered)
	if !ok {
		return rt.Start(ctx, cmd, s.rec.Workdir)
	}
	more := map[string]bool{}
	for _, x := range s.foldersLocked() {
		more[x.Path] = x.Access == FolderReadWrite
	}
	files := s.worktreeLinksLocked(rt, more)
	if len(more) == 0 {
		return rt.Start(ctx, cmd, s.rec.Workdir)
	}
	return f.StartWith(ctx, cmd, s.rec.Workdir, more, files)
}

// foldersBrief tells the model about the session's folders: where each is
// for the CLI, where it comes from and whether it can be written to.
// Caller holds s.mu.
func (s *Session) foldersBrief(rt core.Runtime) string {
	g, ok := rt.(guested)
	if _, shows := rt.(foldered); !ok || !shows {
		return ""
	}
	var parts []string
	for _, f := range s.foldersLocked() {
		access := "read-only"
		if f.Access == FolderReadWrite {
			access = "read and write"
		}
		parts = append(parts, fmt.Sprintf("%s (%s, %s)", g.GuestPath(f.Path), f.Path, access))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Besides its own folder, this session was given these folders to work with: " + strings.Join(parts, "; ") + "."
}
