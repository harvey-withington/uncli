package session

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/oauthcatch"
)

// A sign-in to an MCP server started from another device (decision 0064).
// The browser is there, so a loopback redirect would take it to that
// device's own loopback, where nothing listens. It's sent back to UNCLI at
// the address the device reached it on instead (remote's /mcp/callback),
// and the sign-in it belongs to is found by the OAuth state. When there is
// no such address, or the server refuses it, the sign-in goes on as a local
// one would and the view says the address has to be pasted (PasteBack).

// MCPFrom is where a sign-in was started. Its zero value is this machine.
type MCPFrom struct {
	Away bool   // on another device, whose browser can't reach this machine's loopback
	Back string // the https address its browser can come back to, if there is one
}

// ErrNoReturn: a browser came back from a sign-in nobody is waiting for.
var ErrNoReturn = errors.New("UNCLI isn't waiting for this sign-in. It may have been used already, cancelled, or taken too long")

// mcpReturnWait is how long the page the browser lands on waits to say
// whether the server connected.
const mcpReturnWait = 15 * time.Second

// awaitReturnLocked notes how the browser comes back from a sign-in just
// started at link, replacing any earlier one's: caught on loopback by
// catcher (nil: not by UNCLI), at from.Back when the server took it, or
// pasted by the user. Caller holds s.mu.
func (s *Session) awaitReturnLocked(server, link string, from MCPFrom, took bool, catcher *oauthcatch.Catcher) {
	if old := s.mcpCatch[server]; old != nil {
		old.Close()
	}
	delete(s.mcpCatch, server)
	delete(s.mcpReturn, server)
	delete(s.mcpPasteBack, server)
	if catcher != nil {
		s.mcpCatch[server] = catcher
	}
	switch {
	case took:
		s.mcpReturn[server] = stateOf(link)
	case from.Away:
		s.mcpPasteBack[server] = true
	}
}

// stateOf is the OAuth state in an address, "" without one.
func stateOf(addr string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return ""
	}
	return u.Query().Get("state")
}

// MCPReturn takes the address a device's browser came back to, finishes the
// sign-in it belongs to, and waits a while for the server to connect.
// connected is false, with no error, when that takes longer.
func (m *Manager) MCPReturn(back string) (connected bool, err error) {
	u, err := url.Parse(back)
	if err != nil {
		return false, ErrNoReturn
	}
	q := u.Query()
	refused := q.Get("error")
	if refused == "" && q.Get("code") == "" {
		return false, ErrNoReturn
	}
	s, id, server := m.takeReturn(q.Get("state"))
	if s == nil {
		return false, ErrNoReturn
	}
	if refused != "" {
		// Said here: a CLI may take an address without a code for another
		// sign-in's, and go on waiting.
		err := errors.New("the sign-in was refused: " + strings.TrimSpace(refused+" "+q.Get("error_description")))
		s.mcpFailed(server, err.Error())
		return false, err
	}
	if err := m.MCPCallback(id, server, back); err != nil {
		return false, err
	}
	return s.awaitConnected(server)
}

// takeReturn finds the sign-in waiting for state, once.
func (m *Manager) takeReturn(state string) (*Session, string, string) {
	if state == "" {
		return nil, "", ""
	}
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	for _, s := range all {
		s.mu.Lock()
		for server, want := range s.mcpReturn {
			if want == state {
				delete(s.mcpReturn, server)
				id := s.rec.ID
				s.mu.Unlock()
				return s, id, server
			}
		}
		s.mu.Unlock()
	}
	return nil, "", ""
}

// awaitConnected waits for a server that was just signed in to.
func (s *Session) awaitConnected(server string) (bool, error) {
	for deadline := time.Now().Add(mcpReturnWait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		s.mu.Lock()
		failed, connected := s.mcpErrors[server], false
		for _, sv := range s.mcp {
			connected = connected || (sv.Name == server && sv.Status == core.MCPConnected)
		}
		s.mu.Unlock()
		if failed != "" {
			return false, errors.New(failed)
		}
		if connected {
			return true, nil
		}
	}
	return false, nil
}
