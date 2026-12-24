package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/harvey-withington/uncli/app/config"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// Containers are WSL distros UNCLI builds from container profiles
// (decision 0011). Profiles are config (containers.yaml); a built profile
// is a distro named uncli-<id>.

// EvtContainers tells the UI the containers changed (ContainersInfo).
const EvtContainers = "containers:changed"

// secretContainerToken names the CLI's OAuth token for containers in the
// credential store (from claude setup-token; container-signin.go).
const secretContainerToken = "claude-oauth-token"

// Base is a pinned root filesystem.
type Base struct {
	ID     string `yaml:"id" json:"id"`
	Label  string `yaml:"label" json:"label"`
	System string `yaml:"system" json:"system"` // wsl.Alpine (the default) or wsl.Ubuntu
	URL    string `yaml:"url" json:"-"`
	SHA256 string `yaml:"sha256" json:"-"`
}

// ContainerProfile is one container a session can run in.
type ContainerProfile struct {
	ID          string   `yaml:"id" json:"id"`
	Label       string   `yaml:"label" json:"label"`
	Description string   `yaml:"description" json:"description,omitempty"`
	Base        string   `yaml:"base" json:"base"`
	Packages    []string `yaml:"packages" json:"packages"`
	// Brain is what the container knows of the user: "shared" mounts their
	// memories, skills, agents and commands and copies in their CLAUDE.md
	// and git name; "sandboxed" (the default) keeps its own.
	Brain string `yaml:"brain" json:"brain"`
	// MCP is "shared" to give the container the user's MCP servers that can
	// run on Linux; "none" (the default) gives it none.
	MCP string `yaml:"mcp" json:"mcp"`
	// Connectors is "shared" to give the container the user's claude.ai
	// connectors (Jira, Office…), which needs the provider's full account
	// sign-in; "none" (the default) keeps it to the models-only token.
	Connectors string `yaml:"connectors" json:"connectors"`
	// Secrets is "shared" to mount the user's secrets folder
	// (%USERPROFILE%\.secrets) read-only at ~/.secrets; "none" (the
	// default) doesn't.
	Secrets string `yaml:"secrets,omitempty" json:"secrets"`
	// Network is "internet" to keep the container to the internet: this PC
	// and the local network (home, office, Tailscale) are refused
	// (decision 0042); "full" (the default) reaches whatever WSL does.
	Network string `yaml:"network,omitempty" json:"network"`
	// Folders are more Windows folders it mounts (container_folders.go).
	Folders []ContainerFolder `yaml:"folders,omitempty" json:"folders"`
	// Local is paths in a session's folder the container keeps on its own
	// disk, such as node_modules (container_local.go).
	Local []string `yaml:"local,omitempty" json:"local,omitempty"`
	// Setup is shell steps run as root after the packages when the
	// container is built (for what isn't a package: npm i -g, pip install).
	Setup []string `yaml:"setup,omitempty" json:"setup"`
	// From is the project container it was imported from (decision 0028);
	// only importing sets it.
	From *ContainerSource `yaml:"from,omitempty" json:"from,omitempty"`
}

const (
	BrainShared      = "shared"
	BrainSandboxed   = "sandboxed"
	MCPShared        = "shared"
	MCPNone          = "none"
	ConnectorsShared = "shared"
	ConnectorsNone   = "none"
	NetworkInternet  = "internet"
	NetworkFull      = "full"
)

type containersFile struct {
	Bases      []Base             `yaml:"bases"`
	Containers []ContainerProfile `yaml:"containers"`
}

// loadContainers reads the built-in containers.yaml and merges the user's
// over it by id.
func loadContainers(defaults fs.FS, userDir string) (containersFile, error) {
	var c containersFile
	b, err := fs.ReadFile(defaults, "containers.yaml")
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("built-in containers.yaml: %w", err)
	}
	if userDir != "" {
		b, err := os.ReadFile(filepath.Join(userDir, "containers.yaml"))
		if err == nil {
			var u containersFile
			if err := yaml.Unmarshal(b, &u); err != nil {
				return c, fmt.Errorf("%s: %w", filepath.Join(userDir, "containers.yaml"), err)
			}
			c.Bases = mergeID(c.Bases, u.Bases, func(b Base) string { return b.ID })
			c.Containers = mergeID(c.Containers, u.Containers, func(p ContainerProfile) string { return p.ID })
		} else if !errors.Is(err, os.ErrNotExist) {
			return c, err
		}
	}
	for i, b := range c.Bases {
		if b.System == "" { // a user's own, from before there was a choice
			c.Bases[i].System = wsl.Alpine
		} else if !wsl.ValidSystem(b.System) {
			return c, fmt.Errorf("base %q: system is %s or %s, not %q", b.ID, wsl.Ubuntu, wsl.Alpine, b.System)
		}
	}
	for _, p := range c.Containers {
		if err := validProfile(p, c.Bases); err != nil {
			return c, err
		}
	}
	return c, nil
}

// validProfile checks a container profile, from the file or the editor.
func validProfile(p ContainerProfile, bases []Base) error {
	if !wsl.ValidProfile(p.ID) {
		return fmt.Errorf("container id %q: use lower-case letters, digits and dashes", p.ID)
	}
	if !slices.ContainsFunc(bases, func(b Base) bool { return b.ID == p.Base }) {
		return fmt.Errorf("container %q: no base %q", p.ID, p.Base)
	}
	if p.Brain != "" && p.Brain != BrainShared && p.Brain != BrainSandboxed {
		return fmt.Errorf("container %q: brain is shared or sandboxed, not %q", p.ID, p.Brain)
	}
	if p.MCP != "" && p.MCP != MCPShared && p.MCP != MCPNone {
		return fmt.Errorf("container %q: mcp is shared or none, not %q", p.ID, p.MCP)
	}
	if p.Connectors != "" && p.Connectors != ConnectorsShared && p.Connectors != ConnectorsNone {
		return fmt.Errorf("container %q: connectors is shared or none, not %q", p.ID, p.Connectors)
	}
	if p.Secrets != "" && p.Secrets != SecretsShared && p.Secrets != SecretsNone {
		return fmt.Errorf("container %q: secrets is shared or none, not %q", p.ID, p.Secrets)
	}
	if p.Network != "" && p.Network != NetworkInternet && p.Network != NetworkFull {
		return fmt.Errorf("container %q: network is internet or full, not %q", p.ID, p.Network)
	}
	if err := validFolders(p.ID, p.Folders); err != nil {
		return err
	}
	if err := validLocal(p.ID, p.Local); err != nil {
		return err
	}
	for _, pkg := range p.Packages {
		if !wsl.ValidPackage(pkg) {
			return fmt.Errorf("container %q: %q isn't a package name", p.ID, pkg)
		}
	}
	for i, st := range p.Setup {
		if strings.TrimSpace(st) == "" || len(st) > 4000 || strings.ContainsRune(st, 0) {
			return fmt.Errorf("container %q: setup step %d is empty or too long", p.ID, i+1)
		}
	}
	return nil
}

func mergeID[T any](base, over []T, id func(T) string) []T {
	out := append([]T(nil), base...)
	for _, o := range over {
		i := slices.IndexFunc(out, func(x T) bool { return id(x) == id(o) })
		if i >= 0 {
			out[i] = o
		} else {
			out = append(out, o)
		}
	}
	return out
}

// containers is the service's container state.
type containers struct {
	mu       sync.Mutex
	cfg      containersFile
	err      error             // a broken containers.yaml
	building map[string]string // profile id -> step
	percent  map[string]int    // profile id -> how much of a download is done (0-100)
	failed   map[string]string // profile id -> why its last build failed
	runtimes map[string]*wsl.Runtime
	status   wsl.Status // WSL as last asked; progress is sent with this
	emitMu   sync.Mutex // updates leave in the order they were made
	copyMu   sync.Mutex // one session's copy is made at a time
}

// checkWSL asks wsl.exe (tests replace it).
var checkWSL = wsl.CheckStatus

// ContainerInfo is a profile as the UI shows it.
type ContainerInfo struct {
	ContainerProfile
	BaseLabel string `json:"baseLabel"`
	System    string `json:"system"` // the Linux it runs (Base.System), which decides the CLIs that can
	Built     bool   `json:"built"`
	Step      string `json:"step,omitempty"`    // building: download, remove, import, packages, setup, lockdown, snapshot
	Percent   int    `json:"percent,omitempty"` // download: how much is done, 0 when not known
	Error     string `json:"error,omitempty"`   // the last build failed
	// Changes: what differs from how a built container was built (packages,
	// base, setup, or unknown when it predates the record); a rebuild
	// brings it up to date.
	Changes []string `json:"changes,omitempty"`
	Builtin bool     `json:"builtin"` // ships with UNCLI
	Edited  bool     `json:"edited"`  // the user's containers.yaml has their own version
	// Missing: folders it would mount (secrets, its own) that aren't there;
	// its sessions start without them.
	Missing []string `json:"missing"`
	// Copies: how many sessions have a copy of it to themselves, and the
	// disk those take (decision 0037).
	Copies    int   `json:"copies,omitempty"`
	CopyBytes int64 `json:"copyBytes,omitempty"`
}

// ContainersInfo is everything the containers settings show.
type ContainersInfo struct {
	WSL      wsl.Status `json:"wsl"`
	SignedIn bool       `json:"signedIn"`
	// AccountSignedIn: the provider's full account sign-in is kept, for
	// containers that share connectors.
	AccountSignedIn bool `json:"accountSignedIn"`
	// SignIns: the other providers' sign-ins for containers, by provider
	// (guests.go); those not there aren't signed in.
	SignIns    map[string]bool `json:"signIns"`
	Containers []ContainerInfo `json:"containers"`
	Bases      []Base          `json:"bases"`           // to build containers on
	Error      string          `json:"error,omitempty"` // containers.yaml couldn't be read
}

// Containers asks WSL afresh and reports it, the sign-in and each profile.
func (s *Service) Containers(ctx context.Context) ContainersInfo {
	if s.embedded { // WSL distros belong to the whole Windows user, not one host (decision 0027)
		return ContainersInfo{WSL: wsl.Status{Distros: []string{}}, SignIns: map[string]bool{}, Containers: []ContainerInfo{}, Bases: []Base{}}
	}
	s.reloadContainers()
	st, _ := checkWSL(ctx)
	s.containers.mu.Lock()
	s.containers.status = st
	s.containers.mu.Unlock()
	return s.containersInfo()
}

// containersInfo reports with WSL as last asked.
func (s *Service) containersInfo() ContainersInfo {
	builtin, edited := s.editState()
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.status
	if st.Distros == nil {
		st.Distros = []string{}
	}
	info := ContainersInfo{WSL: st, SignedIn: s.containerToken() != "", AccountSignedIn: s.containerAccount() != "", SignIns: s.guestSignIns(), Containers: []ContainerInfo{}, Bases: append([]Base{}, c.cfg.Bases...)}
	if c.err != nil {
		info.Error = c.err.Error()
	}
	for _, p := range c.cfg.Containers {
		ci := ContainerInfo{Builtin: builtin[p.ID], Edited: edited[p.ID], ContainerProfile: p, Built: slices.Contains(st.Distros, wsl.DistroName(p.ID)),
			Step: c.building[p.ID], Percent: c.percent[p.ID], Error: c.failed[p.ID]}
		if ci.Error == "" && ci.Step == "" {
			ci.Error = s.lastBuildError(p.ID) // a failure from before UNCLI last started
		}
		if ci.Packages == nil {
			ci.Packages = []string{}
		}
		if ci.Setup == nil {
			ci.Setup = []string{}
		}
		if ci.Folders == nil {
			ci.Folders = []ContainerFolder{}
		}
		ci.Missing = missingFolders(p)
		ci.Copies, ci.CopyBytes = s.copiesOf(p.ID)
		for _, b := range c.cfg.Bases {
			if b.ID == p.Base {
				ci.BaseLabel, ci.System = b.Label, b.System
				if ci.Built && ci.Step == "" {
					ci.Changes = s.changesSince(p.ID, b.System, recordFor(p, b))
				}
			}
		}
		info.Containers = append(info.Containers, ci)
	}
	return info
}

// emitContainers sends the containers straight away, with WSL as last
// asked: asking again means waiting on wsl.exe, which queues behind a
// build's own WSL work, so progress would arrive late or out of order.
func (s *Service) emitContainers() {
	s.containers.emitMu.Lock()
	defer s.containers.emitMu.Unlock()
	s.emit.Emit(EvtContainers, s.containersInfo())
}

// refreshContainers asks WSL afresh (after a build or a removal), then sends.
func (s *Service) refreshContainers() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s.Containers(ctx)
	s.emitContainers()
}

func (s *Service) containerToken() string { return s.secret(secretContainerToken, "") }

// InstallWSL turns WSL on (one administrator prompt; a restart follows).
func (s *Service) InstallWSL(ctx context.Context) error { return wsl.InstallWSL(ctx) }

func (s *Service) profileAndBase(id string) (ContainerProfile, Base, error) {
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.cfg.Containers {
		if p.ID != id {
			continue
		}
		for _, b := range c.cfg.Bases {
			if b.ID == p.Base {
				return p, b, nil
			}
		}
	}
	return ContainerProfile{}, Base{}, fmt.Errorf("no container %q", id)
}

// BuildContainer builds (or rebuilds) a profile's distro in the background;
// progress and the outcome arrive as EvtContainers.
func (s *Service) BuildContainer(id string) error {
	if s.embedded {
		return errEmbedded
	}
	p, b, err := s.profileAndBase(id)
	if err != nil {
		return err
	}
	c := &s.containers
	c.mu.Lock()
	if c.building[id] != "" {
		c.mu.Unlock()
		return errors.New("that container is already being built")
	}
	c.building[id] = "download"
	delete(c.failed, id)
	c.mu.Unlock()
	s.clearBuildError(id)
	rec := recordFor(p, b)
	s.logBuild(id, "build started: %s, packages %s", rec.Base, strings.Join(rec.Packages, " "))
	s.emitContainers()
	go func() {
		err := s.buildContainer(p, b)
		if err == nil {
			err = s.saveBuildRecord(id, rec)
		}
		c.mu.Lock()
		delete(c.building, id)
		if err != nil {
			c.failed[id] = err.Error()
		}
		c.mu.Unlock()
		if err != nil {
			s.saveBuildError(id, err.Error())
			s.logBuild(id, "failed: %v", err)
		} else {
			s.logBuild(id, "built")
		}
		s.refreshContainers()
	}()
	return nil
}

func (s *Service) buildContainer(p ContainerProfile, b Base) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	step := func(name string) {
		s.logBuild(p.ID, "step: %s", name)
		s.containers.mu.Lock()
		s.containers.building[p.ID] = name
		delete(s.containers.percent, p.ID)
		s.containers.mu.Unlock()
		s.emitContainers()
	}
	// Downloads say how far they've got, a whole percent at a time.
	progress := func(done, total int64) {
		if total <= 0 {
			return
		}
		pct := int(done * 100 / total)
		s.containers.mu.Lock()
		changed := s.containers.percent[p.ID] != pct
		s.containers.percent[p.ID] = pct
		s.containers.mu.Unlock()
		if changed {
			s.emitContainers()
		}
	}
	rootfs, err := fetchVerified(ctx, b.URL, b.SHA256, filepath.Join(s.Paths.Cache, "wsl", b.ID+".tar.gz"), progress)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", b.Label, err)
	}
	// The CLIs' Linux builds aren't part of it: they're fetched meanwhile, so
	// a session's first message needn't wait for its own.
	go s.fetchGuests(s.life, b.System)
	name := wsl.DistroName(p.ID)
	step("remove") // a rebuild starts from scratch: its sessions stop first
	if s.Sessions != nil {
		s.Sessions.StopIn(session.RuntimeWSL, p.ID)
	}
	s.closeRuntime(p.ID)
	if err := wsl.Remove(ctx, name); errors.Is(err, wsl.ErrUnresponsive) {
		return err
	}
	dir := filepath.Join(s.Paths.Config, "wsl", p.ID)
	_ = os.RemoveAll(dir)
	_ = os.Remove(s.snapshotPath(p.ID)) // copies wait for the new one
	if err := buildDistro(ctx, wsl.Spec{Name: name, Dir: dir, System: b.System, RootFS: rootfs, Packages: p.Packages, Setup: p.Setup}, step); err != nil {
		return err
	}
	step("snapshot") // what sessions' own copies are made from
	return snapshotContainer(ctx, p.ID, s.snapshotPath(p.ID))
}

// stopContainer stops a container gently (WSL is shared with other tools:
// Docker, Podman, dev containers): its sessions' CLIs are asked to end,
// then the process holding it up, then WSL's own terminate of that distro
// alone. Nothing is killed by name and no other distro is touched.
func (s *Service) stopContainer(ctx context.Context, id string) error {
	if s.Sessions != nil {
		s.Sessions.StopIn(session.RuntimeWSL, id)
	}
	s.closeRuntime(id)
	return terminateDistro(ctx, wsl.DistroName(id))
}

// StopContainers stops UNCLI's own containers, for when one is stuck or
// before Windows restarts WSL. It never runs wsl --shutdown, which would
// stop every other tool's distros and containers too.
func (s *Service) StopContainers(ctx context.Context) error {
	st, _ := checkWSL(ctx)
	var errs []error
	for _, d := range st.Distros {
		id := strings.TrimPrefix(d, "uncli-")
		if _, ok := s.profile(id); ok {
			errs = append(errs, s.stopContainer(ctx, id))
		}
	}
	errs = append(errs, s.stopCopies(ctx, st.Distros))
	s.refreshContainers()
	return errors.Join(errs...)
}

// RemoveContainer deletes a profile's distro and everything in it.
func (s *Service) RemoveContainer(ctx context.Context, id string) error {
	if _, _, err := s.profileAndBase(id); err != nil {
		return err
	}
	if s.Sessions != nil {
		s.Sessions.StopIn(session.RuntimeWSL, id)
	}
	s.closeRuntime(id)
	// A distro WSL no longer has is removed already: its folder still goes.
	if err := wsl.Remove(ctx, wsl.DistroName(id)); err != nil && !errors.Is(err, wsl.ErrNotBuilt) {
		return err
	}
	_ = os.RemoveAll(filepath.Join(s.Paths.Config, "wsl", id))
	_ = os.Remove(s.snapshotPath(id))
	s.refreshContainers()
	return nil
}

// reloadContainers reads containers.yaml again, so an edit shows without
// restarting UNCLI (a broken file keeps the last good one, and says why).
// What a profile shares applies from its sessions' next start.
func (s *Service) reloadContainers() {
	defaults, _ := fs.Sub(config.Defaults, "defaults")
	cfg, err := loadContainers(defaults, s.Paths.Config)
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
	if err != nil {
		return
	}
	c.cfg = cfg
}

// profile is a container profile as configured now.
func (s *Service) profile(id string) (ContainerProfile, bool) {
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.cfg.Containers {
		if p.ID == id {
			return p, true
		}
	}
	return ContainerProfile{}, false
}

// runtimeFor is session.Deps.Runtimes: the runtime of a container profile,
// one per profile, kept while UNCLI runs; or, for a session with a copy of
// the container to itself (own, its id), the runtime of that copy.
func (s *Service) runtimeFor(id, ref, own string) (core.Runtime, error) {
	r, err := s.containerRuntime(id, ref, own)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) containerRuntime(id, ref, own string) (*wsl.Runtime, error) {
	if id != session.RuntimeWSL || s.embedded {
		return nil, fmt.Errorf("this session runs in %s, which this UNCLI can't start", id)
	}
	p, _, err := s.profileAndBase(ref)
	if err != nil {
		return nil, err
	}
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	// A build removes the old distro first, so until it's done there's
	// nothing to start: say so, rather than WSL's error for a missing distro.
	key := ref
	if own != "" {
		key = copyKey(ref, own)
	}
	if own == "" && c.building[ref] != "" {
		return nil, fmt.Errorf("%s is being built. It takes a few minutes; send again once Settings → Containers says it's built (its conversations are kept)", p.Label)
	}
	if r := c.runtimes[key]; r != nil {
		return r, nil
	}
	r := wsl.New(ref)
	if own != "" {
		r.Distro = wsl.CopyName(ref, own)
		r.Ensure = func(ctx context.Context) error { return s.ensureCopy(ctx, ref, own) }
	}
	for _, p := range c.cfg.Containers {
		if p.ID == ref {
			r.Briefing = func() string { q, _ := s.profile(ref); return containerBrief(q, r.Mounts()) }
			r.Local = func() []string { q, _ := s.profile(ref); return localPaths(q.Local) }
			r.InternetOnly = func() bool { q, _ := s.profile(ref); return q.Network == NetworkInternet }
		}
	}
	c.runtimes[key] = r
	return r, nil
}

func (s *Service) closeRuntime(id string) {
	c := &s.containers
	c.mu.Lock()
	r := c.runtimes[id]
	delete(c.runtimes, id)
	c.mu.Unlock()
	if r != nil {
		r.Close()
	}
}

func (s *Service) closeContainers() {
	s.markInterruptedBuilds()
	c := &s.containers
	c.mu.Lock()
	rs := c.runtimes
	c.runtimes = map[string]*wsl.Runtime{}
	c.mu.Unlock()
	var wg sync.WaitGroup
	for _, r := range rs {
		wg.Add(1)
		go func() { defer wg.Done(); r.Close() }()
	}
	wg.Wait()
}

// fetchVerified downloads url to dest unless dest already holds a file with
// the expected SHA-256, and checks what it downloaded.
func fetchVerified(ctx context.Context, url, sum, dest string, progress func(done, total int64)) (string, error) {
	if ok, _ := hasSum(dest, sum); ok {
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := fetchClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, &counter{total: resp.ContentLength, report: progress}), io.LimitReader(resp.Body, 2<<30))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, sum) {
		os.Remove(tmp)
		return "", errors.New("the download doesn't match its pinned checksum")
	}
	return dest, os.Rename(tmp, dest)
}

func hasSum(path, sum string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sum), nil
}

// fetchClient gives up on a download that stalls instead of waiting forever.
var fetchClient = &http.Client{Timeout: 15 * time.Minute, Transport: &http.Transport{
	Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 15 * time.Second,
}}

// counter reports how much of a download has been written.
type counter struct {
	done, total int64
	report      func(done, total int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.report != nil {
		c.report(c.done, c.total)
	}
	return len(p), nil
}
