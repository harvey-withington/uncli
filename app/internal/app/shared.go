package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/store"
)

// ErrNotShared is a file a paired device may not have.
var ErrNotShared = errors.New("only files in the session's folders, or that it changed, can be opened away from the PC")

// SharedFile is where a file is that a paired device asks a session for: one
// in the session's folders, or one its pages list. path is absolute, or
// relative to the session's folder. Links are followed, and what they lead
// to must be in there too. Where a path is, is settled before the disk is
// touched, since only looking for a file on a network path makes Windows
// connect out.
func (s *Service) SharedFile(sessionID, path string) (string, error) {
	v, err := s.Sessions.View(sessionID)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", ErrNotShared
	}
	p := filepath.FromSlash(path)
	if !filepath.IsAbs(p) {
		if v.Workdir == "" || filepath.VolumeName(p) != "" || os.IsPathSeparator(p[0]) {
			return "", ErrNotShared
		}
		p = filepath.Join(v.Workdir, p)
	}
	p = filepath.Clean(p)
	roots := []string{}
	for _, r := range append([]string{v.Workdir}, folderPaths(v.Folders)...) {
		if r != "" {
			roots = append(roots, filepath.Clean(r))
		}
	}
	within := func(p string, roots []string) bool {
		return slices.ContainsFunc(roots, func(r string) bool { return inFolder(r, p) })
	}
	listed := false
	if !within(p, roots) {
		if listed, err = s.touched(sessionID, p); err != nil {
			return "", err
		}
		if !listed {
			return "", ErrNotShared
		}
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", errors.New("that file doesn't exist any more")
	}
	if !listed {
		realRoots := []string{}
		for _, r := range roots {
			if rr, err := filepath.EvalSymlinks(r); err == nil {
				realRoots = append(realRoots, rr)
			}
		}
		if !within(real, realRoots) {
			return "", ErrNotShared
		}
	}
	st, err := os.Stat(real)
	if err != nil {
		return "", errors.New("that file doesn't exist any more")
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("that's a folder, not a file")
	}
	return real, nil
}

func folderPaths(fs []store.Folder) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Path)
	}
	return out
}

// touched says whether a session's pages list a file as changed.
func (s *Service) touched(sessionID, path string) (bool, error) {
	pages, err := s.Sessions.Pages(sessionID)
	if err != nil {
		return false, err
	}
	for _, pg := range pages {
		for _, f := range pg.TouchedFiles {
			if samePath(filepath.Clean(filepath.FromSlash(f.Path)), path) {
				return true, nil
			}
		}
	}
	return false, nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func inFolder(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
