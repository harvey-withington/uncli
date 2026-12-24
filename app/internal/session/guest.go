package session

import (
	"context"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// A session in a container runs its provider's CLI there, whichever it is:
// that CLI's Linux build, with the adapter as it is for that place
// (core.GuestAdapter; decision 0052). The app knows the containers and
// fetches the builds (Guests).

// Guests is the app's word on providers' CLIs in containers.
type Guests interface {
	// Problem says why a provider can't run in a container; nil: it can.
	Problem(provider, container string) error
	// Ready waits for the CLI's Linux build to be there, fetching it if it
	// isn't. It may take a while: no session is locked meanwhile.
	Ready(ctx context.Context, provider, container string) error
	// CLI is the session's CLI in its container. It never waits: a build
	// that isn't there yet is an error.
	CLI(rec store.Session) (GuestCLI, error)
}

// GuestCLI is a provider's CLI in a container: the adapter as it is there,
// the runtime that starts it, its program and version.
type GuestCLI struct {
	Adapter      core.Adapter
	Runtime      core.Runtime
	Bin, Version string
}

// cliLocked is what a session's CLI starts with: ad on this computer, or as
// it is in the session's container. Caller holds s.mu.
func (s *Session) cliLocked(ctx context.Context, ad core.Adapter) (GuestCLI, error) {
	if s.contained() && s.m.d.Guests != nil {
		return s.m.d.Guests.CLI(s.rec)
	}
	bin, version, err := s.m.d.Binary(ctx, ad.ID())
	if err != nil {
		return GuestCLI{}, err
	}
	rt, err := s.m.runtime(s.rec)
	return GuestCLI{Adapter: ad, Runtime: rt, Bin: bin, Version: version}, err
}

// contained: the session's CLI runs in a container.
func (s *Session) contained() bool {
	return s.rec.Runtime != "" && s.rec.Runtime != s.m.d.Runtime.ID()
}

// guestReady waits for a session's CLI to be ready in its container.
func (m *Manager) guestReady(ctx context.Context, s *Session) error {
	if m.d.Guests == nil || !s.contained() { // where it runs never changes
		return nil
	}
	return m.d.Guests.Ready(ctx, s.rec.Adapter, s.rec.RuntimeRef)
}

// atHome is a tool use with the file it names as this computer has it, for
// a CLI that sees the session folder at another path, so it's judged as the
// file it is. A path only the CLI's own system has stays as it is, which
// is outside the session folder. Caller holds s.mu.
func (s *Session) atHome(a core.ToolAction) core.ToolAction {
	if a.Path != "" && s.contained() {
		if p, ok := s.hostPath(a.Path); ok {
			a.Path = p
		}
	}
	return a
}

// statePaths are the folders the CLIs keep their own files in, the
// session's own CLI's in its container among them. Caller holds s.mu.
func (s *Session) statePaths() []string {
	out := s.m.statePaths()
	if s.contained() {
		if sp, ok := s.procAd.(core.StatePather); ok {
			out = append(out, sp.StatePaths()...)
		}
	}
	return out
}
