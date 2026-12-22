//go:build !windows

package antigravity

import "os"

func linkDir(from, to string) error { return os.Symlink(from, to) }
