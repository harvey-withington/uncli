package hub

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
)

// Lock makes an npm plugin's package-lock.json afresh, for its package at
// the pinned version, with npm (npm is the command that runs it), and
// names it in the manifest's install.npm.lock. Nothing is installed and no
// package's scripts run.
func Lock(dir string, npm []string) error {
	path := filepath.Join(dir, manifest.File)
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	m, err := manifest.Parse(src)
	if err != nil {
		return err
	}
	n := m.Install.NPM
	if n == nil {
		return fmt.Errorf("%s isn't an npm plugin", m.ID)
	}
	tmp, err := os.MkdirTemp("", "uncli-lock-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	args := append(append([]string{}, npm[1:]...), "install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund",
		"--save-exact", n.Package+"@"+m.Install.Pinned)
	cmd := exec.Command(npm[0], args...)
	cmd.Dir = tmp
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("npm: %v: %s", err, bytes.TrimSpace(out))
	}
	lock, err := os.ReadFile(filepath.Join(tmp, manifest.LockFile))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, manifest.LockFile), lock, 0o644); err != nil {
		return err
	}
	fixed := lockLine.ReplaceAll(src, []byte("${1}"+Hash(lock)))
	if !bytes.Contains(fixed, []byte(Hash(lock))) {
		return fmt.Errorf("couldn't find install.npm.lock in %s to update", manifest.File)
	}
	return os.WriteFile(path, fixed, 0o644)
}

// lockLine is install.npm.lock's line in a manifest.
var lockLine = regexp.MustCompile(`(?m)^(\s+lock:\s*["']?)[0-9a-fA-F]{64}`)
