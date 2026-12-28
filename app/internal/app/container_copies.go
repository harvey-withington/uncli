package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// A session can run in a copy of a container made for it alone (decision
// 0037), instead of the one the container's other sessions share. A built
// container keeps a snapshot; a copy is a distro of its own imported from
// that, made when the session's CLI first starts, removed
// when the session is archived or deleted, and made afresh (from the
// snapshot as it is then) when a restored session next starts. What the
// copy held is gone by then; the conversation is kept apart, as ever.

// WSL's part, which tests replace.
var (
	buildDistro       = wsl.Build
	snapshotContainer = wsl.Snapshot
	copyContainer     = wsl.Copy
	containerExists   = wsl.Exists
	removeDistro      = wsl.Remove
	terminateDistro   = wsl.Terminate
)

// snapshotPath is the tar file a profile's copies are made from.
func (s *Service) snapshotPath(id string) string {
	return filepath.Join(s.Paths.Config, "wsl-snapshots", id+".tar")
}

// copiesDir holds each copy's disk, in a folder named as its distro.
func (s *Service) copiesDir() string { return filepath.Join(s.Paths.Config, "wsl-copies") }

// copyKey names a copy's runtime among the service's runtimes.
func copyKey(profile, sessionID string) string { return profile + "/" + sessionID }

// ensureCopy makes a session's copy of a container unless WSL has it.
func (s *Service) ensureCopy(ctx context.Context, profile, sessionID string) error {
	name := wsl.CopyName(profile, sessionID)
	if ok, err := containerExists(ctx, name); err != nil || ok {
		return err
	}
	c := &s.containers
	c.copyMu.Lock() // one disk is copied at a time
	defer c.copyMu.Unlock()
	snap, err := s.snapshot(ctx, profile)
	if err != nil {
		return err
	}
	dir := filepath.Join(s.copiesDir(), name)
	_ = os.RemoveAll(dir) // what an interrupted copy left
	if err := copyContainer(ctx, name, snap, dir); err != nil {
		return err
	}
	go s.refreshContainers()
	return nil
}

// snapshot is a profile's snapshot, taken now if the container was built
// before UNCLI kept one. That stops the container, so it waits for its
// sessions to finish answering.
func (s *Service) snapshot(ctx context.Context, id string) (string, error) {
	path := s.snapshotPath(id)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	p, _, err := s.profileAndBase(id)
	if err != nil {
		return "", err
	}
	c := &s.containers
	c.mu.Lock()
	building := c.building[id] != ""
	c.mu.Unlock()
	if building {
		return "", fmt.Errorf("%s is being built. It takes a few minutes; send again once Settings → Containers says it's built", p.Label)
	}
	if ok, err := containerExists(ctx, wsl.DistroName(id)); err != nil {
		return "", err
	} else if !ok {
		return "", wsl.ErrNotBuilt
	}
	if s.Sessions != nil && s.Sessions.BusyIn(session.RuntimeWSL, id) {
		return "", fmt.Errorf("%s was built before UNCLI kept a snapshot to copy, and taking one stops it. Send again once its other sessions have finished answering, or rebuild it in Settings → Containers", p.Label)
	}
	if err := s.stopContainer(ctx, id); errors.Is(err, wsl.ErrUnresponsive) {
		return "", err
	}
	if err := snapshotContainer(ctx, id, path); err != nil {
		return "", err
	}
	return path, nil
}

// removeCopy removes a session's copy of a container and all it held.
func (s *Service) removeCopy(ctx context.Context, profile, sessionID string) error {
	s.closeRuntime(copyKey(profile, sessionID))
	name := wsl.CopyName(profile, sessionID)
	if err := removeDistro(ctx, name); err != nil && !errors.Is(err, wsl.ErrNotBuilt) {
		return err
	}
	_ = os.RemoveAll(filepath.Join(s.copiesDir(), name))
	go s.refreshContainers()
	return nil
}

// Archive archives a session (on) or restores it. A session with a copy
// of a container to itself loses the copy when it's archived.
func (s *Service) Archive(ctx context.Context, sessionID string, on bool) (session.View, error) {
	v, err := s.Sessions.Archive(sessionID, on)
	if err == nil && on && v.OwnCopy {
		// Left behind if WSL won't answer: sweepCopies takes it next time.
		_ = s.removeCopy(ctx, v.RuntimeRef, sessionID)
	}
	return v, err
}

// DeleteSession deletes a session, and its copy of a container if it has one.
func (s *Service) DeleteSession(ctx context.Context, sessionID string) error {
	v, verr := s.Sessions.View(sessionID)
	if err := s.Sessions.Delete(sessionID); err != nil {
		return err
	}
	if verr == nil && v.OwnCopy {
		_ = s.removeCopy(ctx, v.RuntimeRef, sessionID)
	}
	if verr == nil {
		s.forgetGuestState(ctx, v.Session)
		s.emit.Emit(EvtSessionDeleted, sessionID) // for the other pages showing it
	}
	return nil
}

// sweepCopies removes the copies this UNCLI made that no session has any
// more: a session archived or deleted while WSL wasn't answering, or a
// copy cut short. Only its own folder of copies is looked at: another
// UNCLI on this PC (a development build) keeps its own.
func (s *Service) sweepCopies(ctx context.Context) {
	entries, err := os.ReadDir(s.copiesDir())
	if err != nil || s.Sessions == nil {
		return
	}
	wanted := map[string]bool{}
	for _, v := range s.Sessions.List() {
		if v.OwnCopy && !v.Archived {
			wanted[wsl.CopyName(v.RuntimeRef, v.ID)] = true
		}
	}
	for _, e := range entries {
		if name := e.Name(); e.IsDir() && wsl.IsCopy(name) && !wanted[name] {
			if err := removeDistro(ctx, name); err == nil || errors.Is(err, wsl.ErrNotBuilt) {
				_ = os.RemoveAll(filepath.Join(s.copiesDir(), name))
			}
		}
	}
}

// copiesOf counts a profile's copies and the disk they take.
func (s *Service) copiesOf(id string) (n int, bytes int64) {
	entries, _ := os.ReadDir(s.copiesDir())
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), wsl.DistroName(id)+".") {
			continue
		}
		if fi, err := os.Stat(filepath.Join(s.copiesDir(), e.Name(), wsl.Disk)); err == nil {
			n++
			bytes += fi.Size()
		}
	}
	return n, bytes
}

// stopCopies stops every session's copy that's running (StopContainers).
func (s *Service) stopCopies(ctx context.Context, distros []string) error {
	if s.Sessions == nil {
		return nil
	}
	var errs []error
	for _, v := range s.Sessions.List() {
		name := wsl.CopyName(v.RuntimeRef, v.ID)
		if !v.OwnCopy || !slices.Contains(distros, name) {
			continue
		}
		s.Sessions.Stop(v.ID)
		s.closeRuntime(copyKey(v.RuntimeRef, v.ID))
		errs = append(errs, terminateDistro(ctx, name))
	}
	return errors.Join(errs...)
}
