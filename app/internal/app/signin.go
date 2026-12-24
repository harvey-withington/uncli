package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
)

// Signing a provider's CLI in, any provider's, from UNCLI's own screens:
// the CLI runs hidden, prints a link, and either takes back the code its
// page shows (signin: link) or waits for the link to be approved, with a
// code to compare when it has one (signin: device; decision 0014). It runs
// with the environment its sessions have, so it signs in the same state
// folder. A paired device may start one too (decision 0051); a CLI that
// signs in only in its own terminal is SignInTerminal's.
// Every attempt is logged to <config>/logs/signin.log.

// SignInStart is a sign-in that has begun: the link to open, and for a
// device sign-in the code shown there, if it has one. SignedIn: the CLI
// needed neither (the machine is signed in elsewhere).
type SignInStart struct {
	URL      string    `json:"url,omitempty"`
	Code     string    `json:"code,omitempty"`
	Approve  bool      `json:"approve,omitempty"` // approved at the link: there's no code to paste back
	SignedIn bool      `json:"signedIn"`
	Status   CLIStatus `json:"status"`
}

// SignInState is how a sign-in is getting on: Waiting for the user, or
// ended, with what went wrong if it did.
type SignInState struct {
	Waiting bool      `json:"waiting"`
	Error   string    `json:"error,omitempty"`
	Status  CLIStatus `json:"status"`
}

// deviceSigner is an adapter whose CLI can sign in with nothing pasted back.
type deviceSigner interface {
	DeviceSignIn(out []byte) (url, code string, ok bool)
}

// login is one sign-in in progress.
type login struct {
	proc *local.Interactive
	from string // the paired device that started it; empty: this PC
}

// StartSignIn starts a provider's sign-in and returns its link. from names
// the paired device that asked, for this PC to say who signed in.
func (s *Service) StartSignIn(ctx context.Context, id, from string) (SignInStart, error) {
	provider, contained := inContainers(id)
	c, err := s.cli(provider)
	if err != nil {
		return SignInStart{}, err
	}
	if id = c.adapter.ID(); contained {
		id += containersSuffix
	}
	if err := c.check(); err != nil {
		return SignInStart{}, err
	}
	how := s.signInOf(c.adapter.ID())
	if how != "link" && how != "device" {
		return SignInStart{}, fmt.Errorf("%s signs in in a terminal, on the PC it runs on", id)
	}
	s.StopSignIn(id)
	cmd, done, err := s.loginCommand(ctx, id)
	if err != nil {
		return SignInStart{}, err
	}
	p, err := local.StartInteractive(cmd)
	if err != nil {
		done()
		s.logSignIn("%s: start failed: %v", id, err)
		return SignInStart{}, err
	}
	go func() { <-p.Done(); done() }()
	l := &login{proc: p, from: from}
	s.loginMu.Lock()
	if s.logins == nil {
		s.logins, s.loginErrs = map[string]*login{}, map[string]string{}
	}
	s.logins[id] = l
	delete(s.loginErrs, id)
	s.loginMu.Unlock()
	s.logSignIn("%s: started %s %s", id, cmd.Path, strings.Join(cmd.Args, " "))

	shown := func() (SignInStart, bool) {
		if how == "device" {
			ds, ok := c.adapter.(deviceSigner)
			if !ok {
				return SignInStart{}, false
			}
			u, code, ok := ds.DeviceSignIn(p.Output())
			return SignInStart{URL: u, Code: code, Approve: true}, ok
		}
		u, ok := c.adapter.LoginURL(p.Output())
		return SignInStart{URL: u}, ok
	}
	deadline := time.After(60 * time.Second)
	for {
		if start, ok := shown(); ok {
			s.logSignIn("%s: link shown", id)
			go s.watchSignIn(id, l)
			return start, nil
		}
		select {
		case <-p.Done():
			s.logSignIn("%s: exited before a link: %v\noutput: %q", id, p.Err(), p.Output())
			st := s.endSignIn(id, l)
			// Still signed in from before says nothing about this one.
			if st.LoggedIn && p.Err() == nil {
				return SignInStart{SignedIn: true, Status: st}, nil
			}
			return SignInStart{}, fmt.Errorf("the CLI's sign-in stopped without showing a link (%s). Details are in %s",
				describeExit(p), s.signInLogPath())
		case <-deadline:
			s.logSignIn("%s: no link after 60 s; output: %q", id, p.Output())
			s.StopSignIn(id)
			return SignInStart{}, fmt.Errorf("sign-in didn't start within a minute. Details are in %s", s.signInLogPath())
		case <-ctx.Done():
			s.StopSignIn(id)
			return SignInStart{}, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// loginCommand is what signs a provider in, on this PC or (its id marked
// containersSuffix) for its containers, and what to do once it has ended.
func (s *Service) loginCommand(ctx context.Context, id string) (core.Command, func(), error) {
	if provider, ok := inContainers(id); ok {
		return s.guestLogin(ctx, provider)
	}
	none := func() {}
	c, err := s.cli(id)
	if err != nil {
		return core.Command{}, none, err
	}
	bin, _, err := s.binaryOf(ctx, id)
	if err != nil {
		return core.Command{}, none, err
	}
	return c.adapter.LoginCommand(bin), none, nil
}

// signInStatus is whether a sign-in is there: the CLI's own word on this PC,
// or for containers, the files it left.
func (s *Service) signInStatus(ctx context.Context, id string, fresh bool) CLIStatus {
	if provider, ok := inContainers(id); ok {
		return CLIStatus{Provider: id, Installed: true, LoggedIn: s.guestSignedIn(provider)}
	}
	return s.ProviderStatus(ctx, id, fresh)
}

// tellSignIn tells the UI about a sign-in that ended.
func (s *Service) tellSignIn(st CLIStatus) {
	if _, ok := inContainers(st.Provider); ok {
		s.emitContainers()
		return
	}
	s.emitStatus(st)
}

// signInOf is how a provider's CLI signs in (Provider.SignIn).
func (s *Service) signInOf(id string) string {
	for _, p := range s.Providers() {
		if p.ID == id {
			return p.SignIn
		}
	}
	return ""
}

// take ends UNCLI's hold on a sign-in; false when it was already another's
// to end (FinishSignIn, StopSignIn or a newer one took it over).
func (s *Service) take(id string, l *login) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.logins[id] != l {
		return false
	}
	delete(s.logins, id)
	return true
}

// endSignIn is a sign-in whose CLI has finished: the CLI's own check says
// whether it worked, the UI is told, and this PC too when a paired device
// did it.
func (s *Service) endSignIn(id string, l *login) CLIStatus {
	st := s.signInStatus(context.Background(), id, true)
	if !s.take(id, l) {
		return st
	}
	s.tellSignIn(st)
	if st.LoggedIn && l.proc.Err() == nil && l.from != "" {
		s.SignedInFrom(l.from, st)
	}
	return st
}

// watchSignIn notices when the CLI finishes by itself: its link approved,
// or signed in before any code is pasted.
func (s *Service) watchSignIn(id string, l *login) {
	select {
	case <-l.proc.Done():
	case <-time.After(signInWatch):
		l.proc.Kill()
		<-l.proc.Done()
	}
	s.loginMu.Lock()
	mine := s.logins[id] == l
	if mine && l.proc.Err() != nil {
		s.loginErrs[id] = describeExit(l.proc)
	}
	s.loginMu.Unlock()
	if !mine {
		return
	}
	s.logSignIn("%s: exited on its own: %v\noutput: %q", id, l.proc.Err(), l.proc.Output())
	s.endSignIn(id, l)
}

// SignInProgress says how a provider's sign-in is getting on, for a page
// that waits for the link to be approved.
func (s *Service) SignInProgress(ctx context.Context, id string) SignInState {
	s.loginMu.Lock()
	waiting, problem := s.logins[id] != nil, s.loginErrs[id]
	s.loginMu.Unlock()
	if waiting {
		return SignInState{Waiting: true}
	}
	return SignInState{Error: problem, Status: s.signInStatus(ctx, id, false)}
}

// FinishSignIn passes the code from the sign-in page to the CLI. Its own
// check says whether that worked: Claude Code prints "Login successful."
// and exits 0 even for a code it rejects.
func (s *Service) FinishSignIn(ctx context.Context, id, code string) (CLIStatus, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return CLIStatus{}, errors.New("paste the code from the sign-in page")
	}
	if c, err := s.cli(id); err == nil { // "": the first
		id = c.adapter.ID()
	} else if _, ok := inContainers(id); !ok {
		return CLIStatus{}, err
	}
	s.loginMu.Lock()
	l := s.logins[id]
	s.loginMu.Unlock()
	if l == nil {
		// The CLI already stopped (it may have signed in on its own).
		st := s.signInStatus(ctx, id, true)
		s.tellSignIn(st)
		if st.LoggedIn {
			return st, nil
		}
		return st, errors.New("that sign-in attempt has ended; press Sign in to start again")
	}
	p := l.proc
	before := len(p.Output())
	s.logSignIn("%s: code submitted (%d characters)", id, len(code))
	if err := p.Send(code); err != nil {
		s.logSignIn("%s: couldn't write the code: %v", id, err)
		return CLIStatus{}, fmt.Errorf("couldn't pass the code to the CLI: %w", err)
	}
	if err := s.awaitCode(ctx, id, p, before); err != nil {
		return CLIStatus{}, err
	}
	st := s.endSignIn(id, l)
	s.logSignIn("%s: after the code: exit %v, signed in %v; output: %q", id, p.Err(), st.LoggedIn, p.Output()[before:])
	// Signed in before, and still: the exit says whether this code was taken.
	if !st.LoggedIn || p.Err() != nil {
		msg := "the code wasn't accepted"
		if out := string(p.Output()); len(out) > before {
			if l := loginProblem(out[before:]); l != "" {
				msg = l
			}
		}
		return st, errors.New(msg)
	}
	return st, nil
}

// codeQuiet is how long a CLI that has answered a code may go on without
// another word before it's taken to be asking for the code again.
var codeQuiet = 15 * time.Second

// awaitCode waits for the CLI to finish with the code it was given. Most end
// after one code; one that asks again instead (Claude Code 2.1.354, for a
// code that isn't whole) is stopped, with what it said.
func (s *Service) awaitCode(ctx context.Context, id string, p *local.Interactive, before int) error {
	deadline := time.After(90 * time.Second)
	size, since := before, time.Now()
	for {
		select {
		case <-p.Done():
			return nil
		case <-deadline:
			s.StopSignIn(id)
			return errors.New("the CLI didn't finish signing in within 90 seconds")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		out := p.Output()
		if len(out) != size {
			size, since = len(out), time.Now()
		}
		if size == before || time.Since(since) < codeQuiet {
			continue
		}
		if problem := loginProblem(string(out[before:])); problem != "" {
			s.logSignIn("%s: still running after the code; output: %q", id, out[before:])
			s.StopSignIn(id)
			return errors.New(problem)
		}
	}
}

// StopSignIn stops a provider's sign-in in progress, if any.
func (s *Service) StopSignIn(id string) {
	if c, err := s.cli(id); err == nil {
		id = c.adapter.ID()
	}
	s.loginMu.Lock()
	l := s.logins[id]
	delete(s.logins, id)
	s.loginMu.Unlock()
	if l != nil {
		l.proc.Kill()
	}
}

func (s *Service) stopSignIns() {
	s.loginMu.Lock()
	ls := s.logins
	s.logins = nil
	s.loginMu.Unlock()
	for _, l := range ls {
		l.proc.Kill()
	}
}
