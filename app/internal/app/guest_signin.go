package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// A provider signs in once for every container (core.GuestSignIn): its CLI
// runs in one that's built, with a folder of UNCLI's as its state
// (wsl-data/accounts/<provider>), and the files the sign-in leaves there are
// the sign-in. Each session gets a copy of them in its own state before its
// CLI starts, and what the CLI changed (a renewed token) is kept after.

func (s *Service) guestAccountDir(provider string) string {
	return filepath.Join(s.Paths.Config, "wsl-data", "accounts", provider)
}

// guestSignedIn: a provider's sign-in for containers is there.
func (s *Service) guestSignedIn(provider string) bool {
	c, err := s.cli(provider)
	if err != nil {
		return false
	}
	ga, ok := c.adapter.(core.GuestAdapter)
	if !ok {
		return false
	}
	for _, f := range ga.GuestSignIn().Files {
		if st, err := os.Stat(filepath.Join(s.guestAccountDir(c.adapter.ID()), filepath.FromSlash(f))); err == nil && st.Size() > 0 {
			return true
		}
	}
	return false
}

// guestSignIns are the providers signed in for containers this way.
func (s *Service) guestSignIns() map[string]bool {
	out := map[string]bool{}
	for _, c := range s.allCLIs() {
		if id := c.adapter.ID(); s.guestSignedIn(id) {
			out[id] = true
		}
	}
	return out
}

// guestState is a session's state folder for its CLI, with the provider's
// sign-in in it while it runs.
type guestState struct {
	dir, at string // on Windows, and in the container
	account string // the provider's sign-in for containers
	files   []string
	signIn  func() (map[string]string, error)
	given   map[string]time.Time // each sign-in file's time in account when the CLI started
}

func (s *Service) guestState(x guest, sessionID string) (*guestState, error) {
	id, si := x.c.adapter.ID(), x.adapter.GuestSignIn()
	st := &guestState{dir: filepath.Join(s.guestStateDir(id), sessionID), at: guestStateAt(id, sessionID), account: s.guestAccountDir(id), given: map[string]time.Time{}}
	for _, f := range si.Files {
		st.files = append(st.files, filepath.FromSlash(f))
	}
	st.signIn = func() (map[string]string, error) {
		if !si.Optional && !s.guestSignedIn(id) {
			return nil, wsl.ErrNoToken
		}
		return nil, nil
	}
	return st, os.MkdirAll(st.dir, 0o700)
}

// prepare gives the CLI its state, with the sign-in as it is now.
func (st *guestState) prepare(ctx context.Context, r *wsl.Runtime, _ ContainerProfile, _, _ string) error {
	if err := st.giveSignIn(); err != nil {
		return err
	}
	return r.MountAt(ctx, st.dir, st.at)
}

func (st *guestState) giveSignIn() error {
	for _, f := range st.files {
		from, to := filepath.Join(st.account, f), filepath.Join(st.dir, f)
		have, err := os.Stat(from)
		if errors.Is(err, os.ErrNotExist) { // signed out: the session is too
			if err := os.Remove(to); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		st.given[f] = have.ModTime()
		if err := copyAsIs(from, to); err != nil {
			return fmt.Errorf("giving the session the sign-in: %w", err)
		}
	}
	return nil
}

// ended keeps a sign-in the CLI renewed, unless the user signed in or out
// (or another session renewed it) meanwhile.
func (st *guestState) ended() {
	for f, given := range st.given {
		from, to := filepath.Join(st.dir, f), filepath.Join(st.account, f)
		was, err := os.Stat(to)
		if err != nil || !was.ModTime().Equal(given) {
			continue
		}
		if now, err := os.Stat(from); err == nil && now.Size() > 0 && now.ModTime().After(given) {
			_ = copyAsIs(from, to)
		}
	}
}

// copyAsIs copies a file with its time, whole or not at all.
func copyAsIs(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(to), ".copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chtimes(out.Name(), st.ModTime(), st.ModTime()); err != nil {
		return err
	}
	return os.Rename(out.Name(), to)
}

// guestToSignIn is a provider's CLI in a built container, for a sign-in, its
// build fetched if need be. WSL's GUI bridge is closed first
// (closeContainerGUI).
func (s *Service) guestToSignIn(ctx context.Context, provider, container string) (*wsl.Guest, error) {
	x, err := s.guest(provider, container)
	if err != nil {
		return nil, err
	}
	bin, err := x.ready(ctx)
	if err != nil {
		return nil, err
	}
	cli, err := x.inDistro(bin)
	if err != nil {
		return nil, err
	}
	r, err := s.containerRuntime(session.RuntimeWSL, container, "")
	if err != nil {
		return nil, err
	}
	return r.Guest(cli), closeContainerGUI(ctx, r.Distro)
}

// guestLogin is a provider's sign-in command for containers, to run on this
// PC, and what to do once it has ended.
func (s *Service) guestLogin(ctx context.Context, provider string) (core.Command, func(), error) {
	none := func() {}
	id, _, err := s.signInContainer(ctx, provider)
	if err != nil {
		return core.Command{}, none, err
	}
	x, err := s.guest(provider, id)
	if err != nil {
		return core.Command{}, none, err
	}
	if !x.adapter.GuestSignIn().OwnState {
		return core.Command{}, none, fmt.Errorf("%s has its own sign-in for containers", s.ProviderName(provider))
	}
	g, err := s.guestToSignIn(ctx, provider, id)
	if err != nil {
		return core.Command{}, none, err
	}
	dir, at := s.guestAccountDir(provider), guestStateAt(provider, "account")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return core.Command{}, none, err
	}
	if err := g.MountAt(ctx, dir, at); err != nil {
		return core.Command{}, none, err
	}
	cmd, err := g.Command(ctx, x.adapter.InGuest(core.GuestPlace{State: dir, GuestState: at, Workdir: wsl.Home}).LoginCommand(g.CLI.Path()))
	return cmd, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = g.Unmount(ctx, at) // sessions get the sign-in itself, not its folder
	}, err
}

// SignOutGuests signs a provider out of every container: its own sign-in for
// them, and its sessions' copies.
func (s *Service) SignOutGuests(provider string) error {
	c, err := s.cli(provider)
	if err != nil {
		return err
	}
	ga, ok := c.adapter.(core.GuestAdapter)
	if !ok {
		return nil
	}
	id := c.adapter.ID()
	dirs := []string{s.guestAccountDir(id)}
	entries, _ := os.ReadDir(s.guestStateDir(id))
	for _, e := range entries {
		dirs = append(dirs, filepath.Join(s.guestStateDir(id), e.Name()))
	}
	var errs []error
	for _, f := range ga.GuestSignIn().Files {
		for _, d := range dirs {
			if err := os.Remove(filepath.Join(d, filepath.FromSlash(f))); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	s.emitContainers()
	return errors.Join(errs...)
}
