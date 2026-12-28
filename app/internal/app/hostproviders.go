package app

import (
	"context"
	"fmt"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// What a host learns about its UNCLI's AI providers (decision 0027): which
// a session can run on now and why not, and the models of each, for the
// host's own settings ("Claude Code · Sonnet"). It needs no page open.

// HostProvider is a provider as a host sees it.
type HostProvider struct {
	ID     string
	Name   string // the CLI's name: Claude Code
	Ready  bool   // a session can start on it now
	Reason string // why not, when it can't: in a sentence the host can show
	// Updating: not ready only until the CLI version this UNCLI pins is
	// downloaded.
	Updating  bool
	Version   string   // the CLI's version its sessions run
	HostTools bool     // its sessions get the host's MCP servers (core.Capabilities)
	CostLimit bool     // it can be given a limit on what it spends
	Limits    []string // the limits on its own tools it keeps (core.ToolLimiter)
	Models    []core.ModelInfo
	Light     map[string]bool // which of the models, by id, are light ones
	// DefaultModel is what a new session on it starts on when it's given
	// none: for the default profile (chat) on the first provider, that
	// profile's model; "" where the CLI picks.
	DefaultModel string
}

// HostProviders lists the providers with whether each is ready, and its
// models. Checking a CLI's sign-in can take a few seconds the first time.
func (s *Service) HostProviders(ctx context.Context) []HostProvider {
	out := []HostProvider{}
	for _, p := range s.Providers() {
		hp := HostProvider{ID: p.ID, Name: p.Name}
		st := CLIStatus{}
		hp.Reason, st = s.notReady(ctx, p)
		hp.Ready, hp.Updating, hp.Version = hp.Reason == "", st.Updating, st.Version
		if p.ID == s.Adapter.ID() {
			if chat, ok := s.Profiles.Profile("chat"); ok {
				hp.DefaultModel = chat.Model
			}
		}
		hp.Models = st.Models
		c, err := s.cli(p.ID)
		if err == nil {
			if _, ok := c.adapter.(core.ModelAliaser); ok {
				hp.Models = s.knownModels(ctx, c)
			}
		}
		var listed []core.ModelInfo
		for _, m := range hp.Models {
			if m.Value != "default" { // the CLI's own pick, which DefaultModel "" stands for
				listed = append(listed, m)
			}
		}
		hp.Models = listed
		if err == nil {
			caps := c.adapter.Capabilities()
			hp.HostTools, hp.CostLimit, hp.Light = caps.HostTools, caps.CostLimit, map[string]bool{}
			if l, ok := c.adapter.(core.ToolLimiter); ok {
				hp.Limits = l.ToolLimits()
			}
			for _, m := range listed {
				hp.Light[m.Value] = core.IsLight(c.adapter, m)
			}
		}
		out = append(out, hp)
	}
	return out
}

// knownModels are the models a provider's CLI has said it has, asking it if
// it hasn't been asked yet.
func (s *Service) knownModels(ctx context.Context, c *cliProvider) []core.ModelInfo {
	if a, ok := c.adapter.(core.ModelAliaser); ok {
		if ms := s.Sessions.Models(); len(ms) > 0 { // kept there, for the CLI with aliases
			return ms
		}
		return a.ModelAliases()
	}
	c.mu.Lock()
	ms, asked := c.models, c.auth != nil
	if len(ms) == 0 {
		ms = s.reportedOf(c)
	}
	c.mu.Unlock()
	if len(ms) == 0 && !asked {
		ms = s.ProviderStatus(ctx, c.adapter.ID(), false).Models
	}
	return ms
}

// RunHostTask runs a host's task on a provider (empty: the first). One that
// can't run now says why at once.
func (s *Service) RunHostTask(ctx context.Context, t session.Task) (session.TaskResult, error) {
	if t.Provider == "" {
		c, err := s.cli("")
		if err != nil {
			return session.TaskResult{}, err
		}
		t.Provider = c.adapter.ID()
	}
	if err := s.providerReady(ctx, t.Provider); err != nil {
		return session.TaskResult{}, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.life, cancel)() // UNCLI closing stops it
	return s.Sessions.RunTask(ctx, t)
}

// notReady says why a session can't start on a provider now ("" when it
// can), with the CLI's status as checked.
func (s *Service) notReady(ctx context.Context, p Provider) (string, CLIStatus) {
	if err := s.pluginAllowed(p.ID); err != nil {
		return err.Error(), CLIStatus{}
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	st := s.ProviderStatus(ctx, p.ID, false)
	switch {
	case st.Updating:
		return fmt.Sprintf("%s is being updated to version %s", p.Name, st.Version), st
	case !st.Installed:
		return fmt.Sprintf("%s isn't installed in this UNCLI yet", p.Name), st
	case st.Error != "":
		return fmt.Sprintf("%s can't be used now: %s", p.Name, st.Error), st
	case !st.LoggedIn:
		return fmt.Sprintf("%s isn't signed in", p.Name), st
	}
	return "", st
}

// providerReady is notReady as an error, for a host choosing a provider
// for a new session; an unknown one says so.
func (s *Service) providerReady(ctx context.Context, id string) error {
	for _, p := range s.Providers() {
		if p.ID == id {
			if why, _ := s.notReady(ctx, p); why != "" {
				return fmt.Errorf("can't start a session on %s: %s", p.Name, why)
			}
			return nil
		}
	}
	return fmt.Errorf("no AI provider %q in this UNCLI", id)
}
