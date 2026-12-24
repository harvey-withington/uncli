package session

import (
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// A CLI that's signed out usually says so. One that doesn't (Kilo Code
// 7.8.32 opens the turn and says nothing more) would leave the session
// waiting for good, so when a CLI has said nothing about a turn for a while,
// UNCLI asks whether it's signed in. Signed out, the turn ends as a sign-in
// that failed; signed in, or not known, it's only slow, and carries on.

// setup are the events a CLI sends about itself, not about the turn.
var setup = map[core.EventKind]bool{
	core.EvSessionReady: true, core.EvAccount: true, core.EvCommands: true,
	core.EvToolHints: true, core.EvControlAnswer: true, core.EvMCPServers: true,
}

// watchSilenceLocked starts the wait for the open turn. Caller holds s.mu.
func (s *Session) watchSilenceLocked() {
	s.spoke = false
	// A container's CLI has a sign-in of its own, which the check can't see.
	if s.m.d.SignedOut == nil || s.rec.RuntimeRef != "" {
		return
	}
	page, provider := s.page, s.ad().ID()
	silent := func() bool { return s.page == page && !s.spoke }
	time.AfterFunc(s.m.Silence, func() {
		s.mu.Lock()
		check := silent()
		s.mu.Unlock()
		if !check || !s.m.d.SignedOut(provider) { // runs the CLI: not under the lock
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if silent() {
			s.stopLocked()
			s.closePage("error", core.ErrAuthFailed+": The CLI didn't answer, and it isn't signed in: sign in under Settings → AI Providers.")
		}
	})
}
