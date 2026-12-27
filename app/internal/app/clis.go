package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// Every AI provider's CLI: its adapter and installer, the version the user
// runs, and whether it is installed and signed in. The first provider is
// also s.Adapter and s.Installer, which containers use.

type cliProvider struct {
	adapter   core.Adapter
	installer core.Installer
	binEnv    string // a binary to use instead of a managed one (development)
	// allowed: nil when the CLI may be downloaded and run (a plugin the
	// user hasn't enabled may not; plugins.go).
	allowed func() error

	mu       sync.Mutex
	auth     *core.AuthInfo
	models   []core.ModelInfo // listed by its sign-in check, for CLIs that do
	authTime time.Time
	// reported: what its sessions last reported (an ACP agent lists its
	// models as a conversation starts), for a CLI whose sign-in check
	// doesn't list them; kept in the store (reportedKey). nil: not read yet.
	reported []core.ModelInfo
	guests   map[string]core.Installer // its builds for containers, by system (guests.go)
	// updating: the version an update pinned is being downloaded (followPins).
	updating atomic.Bool
}

func reportedKey(id string) string { return "cli." + id + ".models" }

// reportedModels keeps the models a provider's session reported, and tells
// the UI, so New session and the model picker offer them.
func (s *Service) reportedModels(provider string, models []core.ModelInfo) {
	c, err := s.cli(provider)
	if err != nil || len(models) == 0 {
		return
	}
	if b, err := json.Marshal(models); err == nil {
		_ = s.Store.SetSetting(reportedKey(provider), string(b))
	}
	c.mu.Lock()
	c.reported = models
	c.mu.Unlock()
	s.emit.Emit(EvtProviderStatus, s.ProviderStatus(context.Background(), provider, false))
}

// learnModels keeps the models a quick task found, for a provider that
// hasn't said what it has yet.
func (s *Service) learnModels(c *cliProvider, models []core.ModelInfo) {
	c.mu.Lock()
	known := len(c.models) > 0 || len(s.reportedOf(c)) > 0
	c.mu.Unlock()
	if !known {
		s.reportedModels(c.adapter.ID(), models)
	}
}

// reportedOf is what the provider's sessions last reported. Caller holds c.mu.
func (s *Service) reportedOf(c *cliProvider) []core.ModelInfo {
	if c.reported == nil {
		c.reported = []core.ModelInfo{}
		if v, _ := s.Store.Setting(reportedKey(c.adapter.ID())); v != "" {
			_ = json.Unmarshal([]byte(v), &c.reported)
		}
	}
	return c.reported
}

// modelLister is an adapter whose sign-in check lists the models the
// account can use (the Antigravity CLI's "models").
type modelLister interface {
	ParseModels(out []byte) []core.ModelInfo
}

// listedModels is what a provider's CLI listed at its last sign-in check;
// nil for CLIs that don't list models, or before the first check.
func (s *Service) listedModels(provider string) []core.ModelInfo {
	c, err := s.cli(provider)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.models
}

func cliVersionKey(id string) string { return "cli." + id + ".version" } // empty = the pinned version
func cliPathKey(id string) string    { return "cli." + id + ".path" }    // a binary instead of a managed one

func (s *Service) cli(id string) (*cliProvider, error) {
	all := s.allCLIs()
	if id == "" {
		return all[0], nil
	}
	for _, c := range all {
		if c.adapter.ID() == id {
			return c, nil
		}
	}
	return nil, fmt.Errorf("no AI provider %q", id)
}

// versionOf is the version the user runs: the pinned one unless they chose
// another at their own risk.
func (s *Service) versionOf(c *cliProvider) string {
	if v, _ := s.Store.Setting(cliVersionKey(c.adapter.ID())); v != "" {
		return v
	}
	return c.installer.Pinned()
}

func (s *Service) overrideOf(c *cliProvider) string {
	if c.binEnv != "" {
		if p := os.Getenv(c.binEnv); p != "" {
			return p
		}
	}
	p, _ := s.Store.Setting(cliPathKey(c.adapter.ID()))
	return p
}

func (c *cliProvider) check() error {
	if c.allowed != nil {
		return c.allowed()
	}
	return nil
}

// binaryOf is a provider's CLI binary and its version (session.Deps.Binary).
func (s *Service) binaryOf(ctx context.Context, id string) (string, string, error) {
	c, err := s.cli(id)
	if err != nil {
		return "", "", err
	}
	if err := c.check(); err != nil {
		return "", "", err
	}
	if p := s.overrideOf(c); p != "" {
		return p, "custom", nil
	}
	v := s.versionOf(c)
	if p, ok := c.installer.Path(v); ok {
		return p, v, nil
	}
	if c.updating.Load() {
		return "", "", errCLIUpdating
	}
	return "", "", session.ErrNoCLI
}

var errCLIUpdating = errors.New("the CLI is being updated: try again in a moment")

// ProviderStatus reports whether a provider's CLI is installed and signed
// in. The sign-in check runs the CLI, so its result is cached briefly.
func (s *Service) ProviderStatus(ctx context.Context, id string, fresh bool) CLIStatus {
	c, err := s.cli(id)
	if err != nil {
		return CLIStatus{Error: err.Error()}
	}
	st := CLIStatus{Provider: c.adapter.ID(), Version: s.versionOf(c), Pinned: c.installer.Pinned(), Custom: s.overrideOf(c) != ""}
	if err := c.check(); err != nil {
		_, st.Installed = c.installer.Path(st.Version)
		st.Error = err.Error()
		return st // not run until it may be
	}
	bin, _, err := s.binaryOf(ctx, c.adapter.ID())
	if err != nil {
		st.Updating = errors.Is(err, errCLIUpdating)
		return st
	}
	st.Installed = true
	if st.Custom {
		st.Version = "custom"
	}
	c.mu.Lock()
	cached, models := c.auth, c.models
	reported := s.reportedOf(c)
	if fresh || cached == nil || time.Since(c.authTime) > 30*time.Second {
		cached = nil
	}
	c.mu.Unlock()
	if cached == nil {
		info, ms, err := s.authStatusOf(ctx, c, bin)
		if err != nil {
			st.Error = err.Error()
			return st
		}
		c.mu.Lock()
		c.auth, c.models, c.authTime = &info, ms, time.Now()
		c.mu.Unlock()
		cached, models = &info, ms
	}
	st.LoggedIn, st.Email, st.Subscription = cached.LoggedIn, cached.Email, cached.Subscription
	st.Models = models
	if len(models) == 0 && st.LoggedIn {
		st.Models = reported
	}
	return st
}

// signedOut asks a provider's CLI now whether it's signed out; false when
// that can't be told.
func (s *Service) signedOut(id string) bool {
	st := s.ProviderStatus(s.life, id, true)
	return st.Installed && st.Error == "" && !st.LoggedIn
}

// authStatusOf asks the CLI whether it is signed in. Some exit 1 when
// signed out but still say so, so the output decides. The first run of a
// freshly downloaded binary can be slow (antivirus scans), so it gets a
// generous timeout and one retry.
func (s *Service) authStatusOf(ctx context.Context, c *cliProvider, bin string) (core.AuthInfo, []core.ModelInfo, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		actx, cancel := context.WithTimeout(ctx, 60*time.Second)
		out, err := local.Run(actx, c.adapter.AuthStatusCommand(bin))
		cancel()
		if info, perr := c.adapter.ParseAuthStatus(out); perr == nil {
			var ms []core.ModelInfo
			if ml, ok := c.adapter.(modelLister); ok {
				ms = ml.ParseModels(out)
			}
			return info, ms, nil
		}
		switch {
		case err != nil:
			lastErr = err
		case len(strings.TrimSpace(string(out))) == 0:
			lastErr = errors.New("it printed nothing")
		default:
			lastErr = fmt.Errorf("unexpected output %q", truncate(string(out), 120))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return core.AuthInfo{}, nil, fmt.Errorf("couldn't check whether the CLI is signed in (%v)", lastErr)
}

// InstallProvider downloads the selected version of a provider's CLI,
// reporting progress.
func (s *Service) InstallProvider(ctx context.Context, id string) (CLIStatus, error) {
	c, err := s.cli(id)
	if err != nil {
		return CLIStatus{}, err
	}
	if err := c.check(); err != nil {
		return CLIStatus{}, err
	}
	return s.install(ctx, c)
}

// install downloads the version of c the user runs and tells the UI.
func (s *Service) install(ctx context.Context, c *cliProvider) (CLIStatus, error) {
	pid := c.adapter.ID()
	_, err := c.installer.Ensure(ctx, s.versionOf(c), func(done, total int64) {
		s.emit.Emit(EvtCLIProgress, Progress{Provider: pid, Done: done, Total: total})
	})
	st := s.ProviderStatus(ctx, pid, true)
	if err != nil {
		return st, err
	}
	s.emitStatus(st)
	return st, nil
}

// followPins downloads the CLIs an update re-pinned. A CLI the user already
// set up here (an older version of it in UNCLI's cache) whose new pin isn't
// downloaded yet gets it in the background, the same checksum-checked
// download Settings makes: without this an update made from the phone left
// UNCLI unable to run anything until someone clicked Download at the PC. Its
// sign-in is kept in its config folder, which doesn't change with the
// version. A CLI never set up, one the user pinned to another version, one
// they run from their own binary, or one not allowed to run is left alone.
// Until its turn is over it's "updating", not "not installed"; a failed
// download leaves the Download button as it was.
func (s *Service) followPins(ctx context.Context, due []*cliProvider) {
	for _, c := range due {
		_, err := s.install(ctx, c)
		c.updating.Store(false)
		if err != nil {
			s.emitStatus(s.ProviderStatus(ctx, c.adapter.ID(), false))
		}
	}
}

// markRepinned finds the CLIs followPins is to update, and marks them so
// before anyone can ask how they are.
func (s *Service) markRepinned(clis []*cliProvider) []*cliProvider {
	var due []*cliProvider
	for _, c := range clis {
		if s.repinned(c) {
			c.updating.Store(true)
			due = append(due, c)
		}
	}
	return due
}

// repinned: a CLI set up at an older pin whose current pin isn't downloaded.
func (s *Service) repinned(c *cliProvider) bool {
	if c.check() != nil || s.overrideOf(c) != "" || s.versionOf(c) != c.installer.Pinned() {
		return false
	}
	if _, ok := c.installer.Path(c.installer.Pinned()); ok {
		return false
	}
	have, err := c.installer.Installed()
	return err == nil && len(have) > 0
}

// emitStatus tells the UI a provider's status changed, after a sign-in or
// an install. Signed in, its sessions' idle CLIs restart at their next
// message, so they use the new sign-in (or version).
func (s *Service) emitStatus(st CLIStatus) {
	id, first := st.Provider, s.allCLIs()[0].adapter.ID()
	if id == "" {
		id = first
	}
	if id == first {
		s.emit.Emit(EvtCLIStatus, st)
	}
	s.emit.Emit(EvtProviderStatus, st)
	if st.LoggedIn && s.Sessions != nil {
		s.Sessions.Reconnect(id)
	}
}

// SetProviderVersion selects a version of a provider's CLI; empty returns
// to the pinned one.
func (s *Service) SetProviderVersion(ctx context.Context, id, version string) (CLIStatus, error) {
	c, err := s.cli(id)
	if err != nil {
		return CLIStatus{}, err
	}
	if err := c.check(); err != nil {
		return CLIStatus{}, err
	}
	version = strings.TrimSpace(version)
	if version == c.installer.Pinned() {
		version = ""
	}
	if err := s.Store.SetSetting(cliVersionKey(c.adapter.ID()), version); err != nil {
		return CLIStatus{}, err
	}
	return s.InstallProvider(ctx, c.adapter.ID())
}

// ProviderChannels reports what a provider's release channels point at.
func (s *Service) ProviderChannels(ctx context.Context, id string) (map[string]string, error) {
	c, err := s.cli(id)
	if err != nil {
		return nil, err
	}
	if err := c.check(); err != nil {
		return nil, err
	}
	return c.installer.Channels(ctx)
}
