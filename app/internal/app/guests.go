package app

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// Any provider's CLI in a container (decision 0052). A container has no CLI
// of its own: a session's is its provider's Linux build, one copy in UNCLI's
// cache for every container, mounted read-only. What the CLI keeps (its
// conversations) is a folder of the session's own on Windows, so it outlives
// a rebuilt container and no two containers share a database. Its sign-in is
// one per provider for all of them (guest_signin.go).

// ProviderContainers is what a provider can do in containers.
type ProviderContainers struct {
	// Systems are the Linux systems its CLI runs on (Base.System).
	Systems []string `json:"systems"`
	// SignIn is how it's signed in there: "own" (a token, or the whole
	// account: StartContainerSignIn), "once" (StartSignIn or SignInTerminal
	// with its id and @containers, before its sessions start) or "optional"
	// (the same, if the user likes).
	SignIn string `json:"signIn"`
}

var allSystems = []string{wsl.Ubuntu, wsl.Alpine}

var systemLabels = map[string]string{wsl.Ubuntu: "Ubuntu", wsl.Alpine: "Alpine Linux"}

func systemNames(systems []string) []string {
	out := []string{}
	for _, s := range systems {
		out = append(out, systemLabels[s])
	}
	return out
}

// guestInstaller is the installer of a provider's build for a container's
// system, or why there's none; one of each, so a build is fetched once.
func (c *cliProvider) guestInstaller(system string) (core.Installer, error) {
	ga, ok := c.adapter.(core.GuestAdapter)
	if !ok {
		return nil, fmt.Errorf("%s can't run in containers yet", c.adapter.ID())
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if i := c.guests[system]; i != nil {
		return i, nil
	}
	i, err := ga.GuestInstaller(system)
	if err != nil {
		return nil, err
	}
	if c.guests == nil {
		c.guests = map[string]core.Installer{}
	}
	c.guests[system] = i
	return i, nil
}

// containersOf is what a provider can do in containers; nil: nothing.
func containersOf(c *cliProvider) *ProviderContainers {
	pc := &ProviderContainers{Systems: []string{}}
	for _, sys := range allSystems {
		if _, err := c.guestInstaller(sys); err == nil {
			pc.Systems = append(pc.Systems, sys)
		}
	}
	if len(pc.Systems) == 0 {
		return nil
	}
	switch si := c.adapter.(core.GuestAdapter).GuestSignIn(); {
	case !si.OwnState:
		pc.SignIn = "own"
	case si.Optional:
		pc.SignIn = "optional"
	default:
		pc.SignIn = "once"
	}
	return pc
}

// guestSystems are the systems a provider's CLI runs on in containers.
func (s *Service) guestSystems(provider string) []string {
	if c, err := s.cli(provider); err == nil {
		if pc := containersOf(c); pc != nil {
			return pc.Systems
		}
	}
	return nil
}

// guest is a provider's CLI and the container it's to run in.
type guest struct {
	c       *cliProvider
	adapter core.GuestAdapter
	profile ContainerProfile
	system  string
	inst    core.Installer
	version string
}

func (s *Service) guest(provider, container string) (guest, error) {
	p, b, err := s.profileAndBase(container)
	if err != nil {
		return guest{}, err
	}
	c, err := s.cli(provider)
	if err != nil {
		return guest{}, err
	}
	if err := c.check(); err != nil {
		return guest{}, err
	}
	inst, err := c.guestInstaller(b.System)
	if err != nil {
		return guest{}, fmt.Errorf("%s can't run in %s: %w", s.ProviderName(c.adapter.ID()), p.Label, err)
	}
	return guest{c: c, adapter: c.adapter.(core.GuestAdapter), profile: p, system: b.System, inst: inst, version: s.versionOf(c)}, nil
}

// ProviderName is a provider's CLI by name, or its id if there's none.
func (s *Service) ProviderName(id string) string {
	for _, p := range s.Providers() {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// ready is the CLI's program, fetched if it isn't there.
func (g guest) ready(ctx context.Context) (string, error) {
	bin, err := g.inst.Ensure(ctx, g.version, nil)
	if err != nil {
		return "", fmt.Errorf("downloading the CLI for containers: %w", err)
	}
	return bin, nil
}

// inDistro is the CLI as the distro runs it, from its program on Windows.
func (g guest) inDistro(bin string) (wsl.CLI, error) {
	dir := versionDir(bin, g.version)
	rel, err := filepath.Rel(dir, bin)
	if dir == "" || err != nil {
		return wsl.CLI{}, fmt.Errorf("%s isn't in a folder named for its version, %s", bin, g.version)
	}
	return wsl.CLI{Provider: g.c.adapter.ID(), Dir: dir, Program: filepath.ToSlash(rel)}, nil
}

// versionDir is the folder an installer keeps a version in, named for it.
func versionDir(bin, version string) string {
	for dir := filepath.Dir(bin); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if filepath.Base(dir) == version {
			return dir
		}
	}
	return ""
}

// guests is session.Guests.
type guests struct{ s *Service }

func (g guests) Problem(provider, container string) error {
	_, err := g.s.guest(provider, container)
	return err
}

func (g guests) Ready(ctx context.Context, provider, container string) error {
	x, err := g.s.guest(provider, container)
	if err != nil {
		return err
	}
	_, err = x.ready(ctx)
	return err
}

func (g guests) CLI(rec store.Session) (session.GuestCLI, error) {
	s := g.s
	x, err := s.guest(rec.Adapter, rec.RuntimeRef)
	if err != nil {
		return session.GuestCLI{}, err
	}
	bin, ok := x.inst.Path(x.version)
	if !ok {
		go func() { _, _ = x.ready(s.life) }()
		return session.GuestCLI{}, fmt.Errorf("%s is being downloaded for containers", s.ProviderName(x.c.adapter.ID()))
	}
	own := ""
	if rec.OwnCopy {
		own = rec.ID
	}
	rt, err := s.containerRuntime(session.RuntimeWSL, rec.RuntimeRef, own)
	if err != nil {
		return session.GuestCLI{}, err
	}
	cli, err := x.inDistro(bin)
	if err != nil {
		return session.GuestCLI{}, err
	}
	profile := func() ContainerProfile { p, _ := s.profile(rec.RuntimeRef); return p }
	place := core.GuestPlace{Workdir: wsl.MountPoint(rec.Workdir), ShareMCP: x.profile.MCP == MCPShared}
	if si := x.adapter.GuestSignIn(); si.OwnState {
		st, err := s.guestState(x, rec.ID)
		if err != nil {
			return session.GuestCLI{}, err
		}
		place.State, place.GuestState = st.dir, st.at
		cli.SignIn, cli.Ended = st.signIn, st.ended
		cli.Prepare = prepareContainer(profile, st.prepare)
	} else {
		cli.SignIn = func() (map[string]string, error) { return s.homeSignIn(profile(), si.TokenEnv) }
		cli.Prepare = prepareContainer(profile, prepareHome(filepath.Join(s.Paths.Config, "wsl-data", rec.RuntimeRef), s.containerAccount))
	}
	return session.GuestCLI{Adapter: x.adapter.InGuest(place), Runtime: rt.Guest(cli), Bin: cli.Path(), Version: x.version}, nil
}

// guestStateDir holds a provider's sessions' state folders, by session.
func (s *Service) guestStateDir(provider string) string {
	return filepath.Join(s.Paths.Config, "wsl-data", "state", provider)
}

// guestStateAt is where a container shows a CLI's state folder.
func guestStateAt(provider, name string) string {
	return path.Join(wsl.Home, ".uncli", provider, name)
}

// forgetGuestState removes what a deleted session's CLI kept.
func (s *Service) forgetGuestState(ctx context.Context, v store.Session) {
	if v.Runtime != session.RuntimeWSL || v.Adapter == "" || v.ID == "" {
		return
	}
	dir := filepath.Join(s.guestStateDir(v.Adapter), v.ID)
	if _, err := os.Stat(dir); err != nil {
		return
	}
	s.containers.mu.Lock()
	r := s.containers.runtimes[v.RuntimeRef]
	s.containers.mu.Unlock()
	if r != nil && slices.ContainsFunc(r.Mounts(), func(m wsl.Mount) bool { return m.Source == dir }) {
		_ = r.Unmount(ctx, guestStateAt(v.Adapter, v.ID))
	}
	_ = os.RemoveAll(dir)
}

// fetchGuests fetches the Linux builds, for one system, of the CLIs the user
// has set up on this PC. One that can't be fetched says so when it's used.
func (s *Service) fetchGuests(ctx context.Context, system string) {
	for _, c := range s.allCLIs() {
		if _, _, err := s.binaryOf(ctx, c.adapter.ID()); err != nil {
			continue
		}
		if inst, err := c.guestInstaller(system); err == nil {
			_, _ = inst.Ensure(ctx, s.versionOf(c), nil)
		}
	}
}

// fetchForSession fetches a new session's CLI for the container it's in, so
// its first message needn't wait, when that container is built.
func (s *Service) fetchForSession(v session.View) {
	x, err := s.guest(v.Adapter, v.RuntimeRef)
	s.containers.mu.Lock()
	built := slices.Contains(s.containers.status.Distros, wsl.DistroName(v.RuntimeRef))
	s.containers.mu.Unlock()
	if err == nil && built {
		_, _ = x.ready(s.life)
	}
}

// followGuestPins fetches the Linux builds an update re-pinned, for the CLIs
// already used in containers, and removes the versions before them (some
// 300 MB each) once theirs is there.
func (s *Service) followGuestPins(ctx context.Context, clis []*cliProvider) {
	for _, c := range clis {
		if c.check() != nil {
			continue
		}
		for _, sys := range allSystems {
			inst, err := c.guestInstaller(sys)
			if err != nil {
				continue
			}
			v := s.versionOf(c)
			dir := versionsDir(inst, v)
			if len(otherVersions(dir, v)) == 0 {
				continue // never used, or up to date
			}
			if _, err := inst.Ensure(ctx, v, nil); err != nil {
				continue
			}
			for _, old := range otherVersions(dir, v) {
				_ = os.RemoveAll(filepath.Join(dir, old))
			}
		}
	}
}

// versionsDir is where an installer keeps its versions; "" when it can't say.
func versionsDir(inst core.Installer, version string) string {
	bin, _ := inst.Path(version)
	if dir := versionDir(bin, version); dir != "" {
		return filepath.Dir(dir)
	}
	return ""
}

var versionFolderRE = regexp.MustCompile(`^\d+\.\d+\.\d+[-.0-9A-Za-z]*$`)

// otherVersions are the version folders in an installer's folder but one.
func otherVersions(dir, version string) []string {
	if dir == "" {
		return nil
	}
	var out []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && e.Name() != version && versionFolderRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// containersSuffix marks a provider's sign-in for containers, where a
// sign-in is named by its provider: "<provider>@containers".
const containersSuffix = "@containers"

// inContainers is the provider of a sign-in for containers.
func inContainers(id string) (string, bool) { return strings.CutSuffix(id, containersSuffix) }
