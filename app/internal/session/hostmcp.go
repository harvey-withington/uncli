package session

import (
	"errors"
	"maps"
	"slices"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// An embedding host's own MCP servers in a session (decisions 0027, 0047).
// They're the host's: the user can't turn one off, sign in to or out of it
// (only reconnect it, where the host allows), and a saved Turn off for a
// server of that name doesn't apply. The user's own servers that a host's
// replace (the same server added to the CLI by the user: no session token,
// no host policy) are left out of the session, and listed as left out,
// with the host's reason.

// hostServer is one of the host's servers in a session.
type hostServer struct {
	reconnect bool // the user may reconnect it
}

// errHostServer: an action the host doesn't allow on its own server.
var errHostServer = errors.New("this MCP server is the app's: only the app can change it")

// hostOnly refuses an action on a host's server, but a reconnect the host
// allows.
func (s *Session) hostOnly(server string, reconnect bool) error {
	s.mu.Lock()
	h, host := s.hostMCP[server]
	s.mu.Unlock()
	if host && !(reconnect && h.reconnect) {
		return errHostServer
	}
	return nil
}

// replaced is which of the user's own servers the session would be given
// (core.MCPSharer) the host's replace, by name, with the host's reason. A
// name the host gives itself isn't the user's in this session.
func replaced(ad core.Adapter, spec core.LaunchSpec, h HostServers) map[string]string {
	sharer, ok := ad.(core.MCPSharer)
	if !ok || h.Replace == nil {
		return nil
	}
	out := map[string]string{}
	for _, u := range sharer.SharedMCP(spec) {
		if slices.Contains(h.Names, u.Name) {
			continue
		}
		if reason, ok := h.Replace(u); ok {
			out[u.Name] = reason
		}
	}
	return out
}

// hostViewLocked marks a host's server in the view, and a replaced one
// the CLI still reports (one it loads from its own settings, whose tools
// it's told to refuse). Caller holds s.mu.
func (s *Session) hostViewLocked(v *MCPServerView) {
	if h, ok := s.hostMCP[v.Name]; ok {
		v.Host, v.Reconnect, v.Off = true, h.reconnect, false
	}
	if reason, ok := s.replacedMCP[v.Name]; ok {
		v.Replaced, v.Reason = true, reason
	}
}

// withReplacedLocked adds the replaced servers the CLI doesn't report
// (left out of what it was given), so the user sees why theirs is
// missing. Caller holds s.mu.
func (s *Session) withReplacedLocked(out []MCPServerView) []MCPServerView {
	for _, name := range slices.Sorted(maps.Keys(s.replacedMCP)) {
		if !slices.ContainsFunc(out, func(v MCPServerView) bool { return v.Name == name }) {
			out = append(out, MCPServerView{MCPServer: core.MCPServer{Name: name, Status: core.MCPDisabled},
				Replaced: true, Reason: s.replacedMCP[name]})
		}
	}
	return out
}

// replacedRefused is told to the model when it calls a tool of a server
// the host's replace.
const replacedRefused = "This chat's app gives it its own copy of this MCP server: use that one's tools instead."

// replacedVerdict refuses the tools of a replaced server, should the CLI
// still offer them: a belt to the adapters' braces.
func (s *Session) replacedVerdict(a core.ToolAction) (verdict, bool) {
	if a.Kind != core.ActMCP || len(s.replacedMCP) == 0 {
		return verdict{}, false
	}
	server, _, ok := mcpTool(a.Tool)
	if !ok {
		return verdict{}, false
	}
	for name := range s.replacedMCP {
		if core.MCPServerToolName(name) == core.MCPServerToolName(server) {
			return verdict{action: actionBlock, reason: replacedRefused, why: []store.TraceReason{{By: "host", Note: replacedRefused}}}, true
		}
	}
	return verdict{}, false
}
