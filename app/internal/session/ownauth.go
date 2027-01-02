package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/mcpauth"
	"github.com/harvey-withington/uncli/app/internal/oauthcatch"
)

// MCP sign-in done by UNCLI (decision 0048), for a CLI that can't do it
// headless (MCPOwnAuth): it neither reports its servers nor signs them in.
// UNCLI lists the servers the CLI is given (core.MCPLister), asks each how
// it is (with the token it holds for it, if any), and shows them as the
// CLI's own report would be shown. Sign in runs the OAuth sign-in itself
// (internal/mcpauth), the browser coming back to a loopback address of
// UNCLI's (oauthcatch) or pasted; the token is kept in UNCLI's settings,
// by the server's address, and renewed before it runs out. The CLI gets
// it at launch (LaunchSpec.MCPTokens): a new or renewed token, a sign-out
// or a server turned off changes what it's launched with, so the next
// message starts it again with that (sharesKey).

const (
	mcpAuthSetting = "mcp.auth"       // JSON: server address → mcpauth.Token
	mcpProbeWait   = 10 * time.Second // how long a server has to answer
	mcpRenewAhead  = 10 * time.Minute // renew a token this long before it runs out
	mcpRenewEvery  = 2 * time.Minute  // how often tokens are looked at
	mcpListAgain   = 30 * time.Second // a session shown again within this isn't asked again
)

// ownAuth is what the manager keeps for UNCLI's own MCP sign-ins.
type ownAuth struct {
	client mcpauth.Client
	mu     sync.Mutex
	tokens map[string]mcpauth.Token // by server address; nil until read
	once   sync.Once
	stop   chan struct{} // closed when the manager closes
	closed sync.Once
}

// ownAuth: UNCLI signs in to the session's MCP servers itself.
func (s *Session) ownAuth() bool { return s.ad().Capabilities().MCPOwnAuth }

// tokensLocked is the saved sign-ins, read once. Caller holds a.mu.
func (m *Manager) tokensLocked() map[string]mcpauth.Token {
	a := &m.own
	if a.tokens == nil {
		a.tokens = map[string]mcpauth.Token{}
		if v, err := m.d.Store.Setting(mcpAuthSetting); err == nil && v != "" {
			_ = json.Unmarshal([]byte(v), &a.tokens)
		}
	}
	return a.tokens
}

func (m *Manager) saveTokensLocked() error {
	b, err := json.Marshal(m.own.tokens)
	if err != nil {
		return err
	}
	return m.d.Store.SetSetting(mcpAuthSetting, string(b))
}

// token is UNCLI's sign-in to a server, if it has one.
func (m *Manager) token(server string) (mcpauth.Token, bool) {
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	t, ok := m.tokensLocked()[server]
	return t, ok
}

func (m *Manager) setToken(server string, t *mcpauth.Token) error {
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	all := m.tokensLocked()
	if t == nil {
		delete(all, server)
	} else {
		all[server] = *t
	}
	return m.saveTokensLocked()
}

// accessTokens is every access token UNCLI holds, by server address, for
// a launch.
func (m *Manager) accessTokens() map[string]string {
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	out := map[string]string{}
	for addr, t := range m.tokensLocked() {
		out[addr] = t.Access
	}
	return out
}

// renewTokens renews the tokens running out soon, every few minutes for
// as long as UNCLI runs. One the server won't renew is dropped: its
// server asks to be signed in to again.
func (m *Manager) renewTokens() {
	m.own.once.Do(func() {
		m.own.stop = make(chan struct{})
		go func() {
			t := time.NewTicker(mcpRenewEvery)
			defer t.Stop()
			for {
				m.renewDue(context.Background())
				select {
				case <-t.C:
				case <-m.own.stop:
					return
				}
			}
		}()
	})
}

// stopRenewing ends the renewing, as the manager closes.
func (m *Manager) stopRenewing() {
	m.own.once.Do(func() {}) // none started now can start after
	m.own.closed.Do(func() {
		if m.own.stop != nil {
			close(m.own.stop)
		}
	})
}

func (m *Manager) renewDue(ctx context.Context) {
	m.own.mu.Lock()
	due := map[string]mcpauth.Token{}
	for addr, t := range m.tokensLocked() {
		if t.Expiring(time.Now(), mcpRenewAhead) {
			due[addr] = t
		}
	}
	m.own.mu.Unlock()
	for addr, t := range due {
		_, _ = m.renew(ctx, addr, t)
	}
}

// renew renews one token and saves what comes of it.
func (m *Manager) renew(ctx context.Context, addr string, t mcpauth.Token) (mcpauth.Token, error) {
	rctx, cancel := context.WithTimeout(ctx, mcpProbeWait)
	defer cancel()
	next, err := m.own.client.Refresh(rctx, t)
	if err != nil {
		if strings.Contains(err.Error(), "refused") || t.Refresh == "" {
			_ = m.setToken(addr, nil)
		}
		return mcpauth.Token{}, err
	}
	return next, m.setToken(addr, &next)
}

// tokensKey says which tokens a launch has, without saying them.
func tokensKey(tokens map[string]string) string {
	var parts []string
	for _, addr := range slices.Sorted(maps.Keys(tokens)) {
		sum := sha256.Sum256([]byte(tokens[addr]))
		parts = append(parts, addr+"="+hex.EncodeToString(sum[:6]))
	}
	return strings.Join(parts, ",")
}

// ownLaunchLocked adds UNCLI's sign-ins to a launch, and leaves out the
// servers the user turned off. Caller holds s.mu.
func (s *Session) ownLaunchLocked(spec *core.LaunchSpec) {
	if !s.ownAuth() {
		return
	}
	s.m.renewTokens()
	spec.MCPTokens = s.m.accessTokens()
	if lister, ok := s.ad().(core.MCPLister); ok {
		for _, sv := range lister.MCPServersOf(*spec) {
			if s.m.MCPOff(s.ad().ID(), sv.Name) && !slices.Contains(spec.HideMCP, sv.Name) {
				spec.HideMCP = append(spec.HideMCP, sv.Name)
			}
		}
	}
}

// listOwn asks each of the session's servers how it is and shows them,
// as a CLI's report would be shown. The launch is the one the CLI was
// started with, servers turned off included.
func (s *Session) listOwn(spec core.LaunchSpec) {
	lister, ok := s.ad().(core.MCPLister)
	if !ok {
		return
	}
	spec.HideMCP = slices.DeleteFunc(slices.Clone(spec.HideMCP), func(n string) bool { return s.m.MCPOff(s.ad().ID(), n) })
	listed := lister.MCPServersOf(spec)
	out := make([]core.MCPServer, len(listed))
	addrs := map[string]string{}
	var wg sync.WaitGroup
	for i, sv := range listed {
		out[i] = core.MCPServer{Name: sv.Name, Status: core.MCPConnected, Tools: sv.Tools, Uncounted: sv.Tools == 0}
		_, signedIn := s.m.token(sv.URL)
		out[i].NoSignIn = !signedIn
		switch {
		case sv.Disabled:
			out[i].Status = core.MCPDisabled
		case sv.Transport != "stdio" && sv.URL != "":
			addrs[sv.Name] = sv.URL
			wg.Add(1)
			go func() {
				defer wg.Done()
				out[i].Status = s.m.probe(sv.URL)
			}()
		}
	}
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mcpURLs = addrs
	s.ownListed = time.Now()
	s.mcpServersLocked(out)
}

// probe is how a server is, with UNCLI's token for it: one the server
// refuses is renewed once and tried again.
func (m *Manager) probe(addr string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*mcpProbeWait)
	defer cancel()
	t, has := m.token(addr)
	st, _ := m.own.client.Probe(ctx, addr, t.Access)
	if st == mcpauth.NeedsAuth && has {
		if next, err := m.renew(ctx, addr, t); err == nil {
			st, _ = m.own.client.Probe(ctx, addr, next.Access)
		}
	}
	switch st {
	case mcpauth.Connected:
		return core.MCPConnected
	case mcpauth.NeedsAuth:
		return core.MCPNeedsAuth
	}
	return core.MCPFailed
}

// relistOwn lists the session's servers again: with what its CLI was
// started with, or, before it has started, what it would be.
func (s *Session) relistOwn() {
	s.mu.Lock()
	spec := s.procSpec
	if s.proc == nil {
		var err error
		if spec, err = s.launchSpecLocked(); err != nil {
			s.mu.Unlock()
			return
		}
	}
	s.ownListed = time.Now()
	s.mu.Unlock()
	s.listOwn(spec)
}

// shownOwn lists a session's servers as it's shown, so they're there
// before its CLI starts; not again within mcpListAgain.
func (s *Session) shownOwn() {
	if !s.ownAuth() {
		return
	}
	s.mu.Lock()
	recent := time.Since(s.ownListed) < mcpListAgain
	s.mu.Unlock()
	if !recent {
		go s.relistOwn()
	}
}

// relistOwnElsewhere lists again in the other running sessions of the
// same CLI that have the server: a sign-in or sign-out is UNCLI's, so
// it's theirs too.
func (m *Manager) relistOwnElsewhere(from *Session, server string) {
	adapter := from.ad().ID()
	m.mu.Lock()
	others := make([]*Session, 0, len(m.sessions))
	for _, o := range m.sessions {
		if o != from {
			others = append(others, o)
		}
	}
	m.mu.Unlock()
	for _, o := range others {
		o.mu.Lock()
		has := o.proc != nil && o.ad().ID() == adapter && o.mcpURLs[server] != ""
		o.mu.Unlock()
		if has {
			go o.relistOwn()
		}
	}
}

// ownSignIn starts a sign-in: the link to open in the browser, which
// comes back to UNCLI: at from.Back when there is one and the server takes
// it, else on loopback.
func (m *Manager) ownSignIn(ctx context.Context, s *Session, server string, from MCPFrom) (MCPSignIn, error) {
	s.mu.Lock()
	addr := s.mcpURLs[server]
	s.mu.Unlock()
	if addr == "" {
		return MCPSignIn{}, fmt.Errorf("%s isn't a server UNCLI can sign in to", server)
	}
	bctx, cancel := context.WithTimeout(ctx, 2*mcpProbeWait)
	defer cancel()
	var flow *mcpauth.Flow
	if from.Back != "" {
		flow, _ = m.own.client.Begin(bctx, addr, from.Back) // refused: loopback, below
	}
	took := flow != nil
	var catcher *oauthcatch.Catcher
	if !took {
		var err error
		if catcher, err = oauthcatch.Start(); err != nil {
			return MCPSignIn{}, fmt.Errorf("couldn't wait for the browser: %w", err)
		}
		if flow, err = m.own.client.Begin(bctx, addr, catcher.URL); err != nil {
			catcher.Close()
			s.mcpFailed(server, err.Error())
			return MCPSignIn{}, err
		}
	}
	s.mu.Lock()
	s.awaitReturnLocked(server, flow.URL, from, took, catcher)
	s.mcpFlows[server] = flow
	s.mcpSigning[server] = true
	s.mcpErrors[server] = ""
	s.watchOwnLocked(server)
	s.changed()
	s.mu.Unlock()
	if catcher != nil {
		go func() {
			wctx, cancel := context.WithTimeout(context.Background(), mcpSignInWait)
			defer cancel()
			u, err := catcher.Wait(wctx)
			catcher.Close()
			if err == nil {
				_ = m.ownCallback(s, server, u)
			}
		}()
	}
	return MCPSignIn{URL: flow.URL}, nil
}

// watchOwnLocked gives up on a sign-in the browser never came back from.
// Caller holds s.mu.
func (s *Session) watchOwnLocked(server string) {
	flow := s.mcpFlows[server]
	time.AfterFunc(mcpSignInWait, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.mcpFlows[server] == flow && s.mcpSigning[server] {
			s.stopSigningLocked(server)
			s.mcpErrors[server] = "The sign-in wasn't finished in time."
			s.changed()
		}
	})
}

// ownCallback finishes a sign-in with the address the browser came back
// to (caught, or pasted): the token is kept, and the session's servers
// are asked again.
func (m *Manager) ownCallback(s *Session, server, back string) error {
	s.mu.Lock()
	flow, addr := s.mcpFlows[server], s.mcpURLs[server]
	s.mu.Unlock()
	if flow == nil {
		return errors.New("no sign-in is waiting for that server; choose Sign in again")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*mcpProbeWait)
	defer cancel()
	t, err := m.own.client.Finish(ctx, flow, back)
	if err == nil {
		err = m.setToken(addr, &t)
	}
	if err != nil {
		s.mcpFailed(server, err.Error())
		return err
	}
	s.mu.Lock()
	s.stopSigningLocked(server)
	s.mu.Unlock()
	s.relistOwn()
	go m.relistOwnElsewhere(s, server)
	return nil
}

// ownSignOut forgets UNCLI's sign-in to a server, for every session.
func (m *Manager) ownSignOut(s *Session, server string) error {
	s.mu.Lock()
	addr := s.mcpURLs[server]
	s.mu.Unlock()
	if addr == "" {
		return fmt.Errorf("%s isn't a server UNCLI signed in to", server)
	}
	if err := m.setToken(addr, nil); err != nil {
		return err
	}
	s.relistOwn()
	go m.relistOwnElsewhere(s, server)
	return nil
}
