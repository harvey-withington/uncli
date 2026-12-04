package wsl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A session can have a copy of a container made for it alone (decision
// 0037): a distro of its own, imported from a snapshot of the built
// container, so what it installs, changes or mounts is its own.

// Disk is the file WSL keeps a distro's disk in, inside its folder.
const Disk = "ext4.vhdx"

// CopyName is the distro of a session's own copy of a profile's container.
// A profile id has no dot, so a copy's name is never a profile's.
func CopyName(profile, session string) string {
	sum := sha256.Sum256([]byte(session))
	return DistroName(profile) + "." + hex.EncodeToString(sum[:5])
}

// IsCopy reports whether a distro is a session's copy, not a profile's own.
func IsCopy(distro string) bool {
	return strings.HasPrefix(distro, "uncli-") && strings.Contains(distro, ".")
}

// Snapshot keeps a built container as a tar file at dest, to make
// sessions' copies from: WSL's own export, taken with the distro stopped.
// (Its disk can't be copied instead: WSL keeps a distro's disk to itself
// long after the distro stops, and refuses to export it as a disk too.)
func Snapshot(ctx context.Context, profile, dest string) error {
	return snapshot(ctx, DistroName(profile), dest, execRunner)
}

func snapshot(ctx context.Context, name, dest string, run runner) error {
	if _, err := run(ctx, nil, "--terminate", name); err != nil && !errors.Is(err, ErrNotBuilt) {
		return fmt.Errorf("stopping %s for its snapshot: %w", name, err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	part := dest + ".part" // a snapshot cut short is never taken for a whole one
	_ = os.Remove(part)
	if _, err := run(ctx, nil, "--export", name, part); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("keeping a snapshot of %s: %w", name, err)
	}
	return os.Rename(part, dest)
}

// Exists reports whether WSL has a distro.
func Exists(ctx context.Context, distro string) (bool, error) { return exists(ctx, distro, execRunner) }

func exists(ctx context.Context, distro string, run runner) (bool, error) {
	ask, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	names, err := listDistros(ask, run)
	if ask.Err() == context.DeadlineExceeded {
		return false, ErrUnresponsive
	}
	return slices.Contains(names, distro), err
}

// Copy makes a session's copy of a container: the snapshot, imported as
// name with its disk in dir (a folder of the copy's own, which WSL removes
// with it). The snapshot holds the container's lockdown, so the copy is
// never started unlocked. The user's default distro is put back.
func Copy(ctx context.Context, name, snapshot, dir string) error {
	return copyDistro(ctx, name, snapshot, dir, execRunner, defaultDistro)
}

func copyDistro(ctx context.Context, name, snapshot, dir string, run runner, def func() string) error {
	if !IsCopy(name) {
		return fmt.Errorf("%q isn't a name UNCLI gives a session's copy of a container", name)
	}
	if _, err := os.Stat(snapshot); err != nil {
		return fmt.Errorf("copying the container: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	before := def()
	if _, err := run(ctx, nil, "--import", name, dir, snapshot, "--version", "2"); err != nil {
		_, _ = run(context.Background(), nil, "--unregister", name)
		_ = os.RemoveAll(dir)
		return fmt.Errorf("making the copy %s: %w", name, err)
	}
	if before != "" && before != name {
		_, _ = run(context.Background(), nil, "--set-default", before)
	}
	return nil
}
