//go:build !windows

package session

import "path/filepath"

// realPath is where a path that exists leads, links followed.
func realPath(p string) (string, error) { return filepath.EvalSymlinks(p) }
