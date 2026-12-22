package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// MCP servers' views (MCP Apps, decision 0044). A tool of an MCP server
// may come with a view: a ui:// resource of HTML that shows its result.
// When the session's CLI offers them (Capabilities.MCPApps and the user's
// setting), a tool call whose tool has one carries a store.ToolView on its
// trace item, with the call's arguments and, once done, its whole result.
// The UI reads the view through the CLI (ReadView), shows it in a
// sandboxed frame, and passes on what the view asks: calls to tools of its
// own server (CallViewTool), decided as the model's calls are, and what it
// wants the model to know with the next turn (SetViewContext).

const (
	viewReadWait    = 30 * time.Second // how long the CLI has to read a view
	viewCallWait    = 10 * time.Minute // a view's tool call may wait on an approval
	viewConnectWait = 20 * time.Second // how long a starting CLI has to connect the view's server
	maxViewContext  = 4000             // characters of a view's word kept for the model
)

var (
	errViewsOff   = errors.New("MCP servers' views are turned off (Settings, MCP servers)")
	errNotRunning = errors.New("the session's CLI isn't running")
)

// viewContext is what a view asked the model to know: its server and its
// text, sent with the next turn.
type viewContext struct {
	server, text string
}

// toolViewLocked is the view for a call of the tool, or nil when it has
// none or views aren't offered. Caller holds s.mu.
func (s *Session) toolViewLocked(tool string, input json.RawMessage) *store.ToolView {
	if !s.procApps {
		return nil
	}
	h, ok := s.hints[tool]
	if !ok || h.View == "" {
		return nil
	}
	return &store.ToolView{Server: h.Server, URI: h.View, Input: input}
}

// viewsFromHintsLocked gives the open page's tool calls their views when
// the hints came after the calls started. Caller holds s.mu.
func (s *Session) viewsFromHintsLocked() {
	if s.page == nil || !s.procApps {
		return
	}
	changed := false
	for i := range s.page.Trace {
		it := &s.page.Trace[i]
		if it.View == nil && !it.Done {
			if it.View = s.toolViewLocked(it.Name, nil); it.View != nil {
				changed = true
			}
		}
	}
	if changed {
		s.savePage()
	}
}

// ReadView reads a ui:// resource of one of the session's MCP servers, for
// its view: MCP's ReadResourceResult ({contents: [{uri, mimeType, text or
// blob, _meta}]}). The session's CLI is started if it isn't running.
func (m *Manager) ReadView(ctx context.Context, id, server, uri string) (json.RawMessage, error) {
	s, err := m.viewSession(ctx, id, server)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(uri, "ui://") {
		return nil, fmt.Errorf("a view can only read ui:// resources, not %q", uri)
	}
	return s.viewAsk(ctx, core.Control{Kind: core.CtlReadView, Server: server, URI: uri}, viewReadWait)
}

// CallViewTool calls a tool of the view's own server for it: MCP's
// CallToolResult. The tool is its name on the server; one only the model
// may call (visibility without "app") is refused, and so is a tool of any
// other server. The CLI decides the call as it would the model's, so it
// may ask first (an approval, as for any call).
func (m *Manager) CallViewTool(ctx context.Context, id, server, tool string, args json.RawMessage) (json.RawMessage, error) {
	s, err := m.viewSession(ctx, id, server)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	name, ok := s.viewToolLocked(server, tool)
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("%s has no tool %q that its views may call", server, tool)
	}
	// While it waits, the CLI may ask about it with no turn open.
	s.mu.Lock()
	if s.viewCalls == nil {
		s.viewCalls = map[string]int{}
	}
	s.viewCalls[name]++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.viewCalls[name]--; s.viewCalls[name] <= 0 {
			delete(s.viewCalls, name)
		}
		s.mu.Unlock()
	}()
	return s.viewAsk(ctx, core.Control{Kind: core.CtlCallViewTool, Server: server, Tool: name, Arguments: args}, viewCallWait)
}

// SetViewContext keeps what a view wants the model to know, sent with the
// session's next turn; it replaces what that view said before. key tells
// views apart (the tool call's id); empty text forgets it.
func (m *Manager) SetViewContext(id, key, server, text string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewContext == nil {
		s.viewContext = map[string]viewContext{}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		delete(s.viewContext, key)
		return nil
	}
	if r := []rune(text); len(r) > maxViewContext {
		text = string(r[:maxViewContext]) + "…"
	}
	s.viewContext[key] = viewContext{server: server, text: text}
	return nil
}

// viewDirectivesLocked is what views asked the model to know, for the turn
// being sent, said once. Caller holds s.mu.
func (s *Session) viewDirectivesLocked() []string {
	var out []string
	for _, c := range s.viewContext {
		out = append(out, fmt.Sprintf("The user's view of the %s MCP server's result shows: %s", c.server, c.text))
	}
	s.viewContext = nil
	return out
}

// viewToolLocked is the CLI's name for the server's tool, if its views may
// call it. Caller holds s.mu.
func (s *Session) viewToolLocked(server, tool string) (string, bool) {
	for name, h := range s.hints {
		if h.Server == server && h.Name == tool && !h.ViewHidden {
			return name, true
		}
	}
	return "", false
}

// viewSession is the session, with its CLI running, offering views, and the
// server connected.
func (m *Manager) viewSession(ctx context.Context, id, server string) (*Session, error) {
	s, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if !s.ad().Capabilities().MCPApps {
		return nil, errors.New("this session's CLI can't show MCP servers' views")
	}
	if m.d.MCPApps != nil && !m.d.MCPApps() {
		return nil, errViewsOff
	}
	if err := s.warm(ctx); err != nil {
		return nil, err
	}
	return s, s.waitConnected(ctx, server)
}

// waitConnected waits for the CLI to report the server connected: a CLI
// just started connects its servers after it starts.
func (s *Session) waitConnected(ctx context.Context, server string) error {
	deadline := time.Now().Add(viewConnectWait)
	for asked := false; ; asked = true {
		s.mu.Lock()
		if s.proc == nil {
			s.mu.Unlock()
			return errNotRunning
		}
		status, settled := "", len(s.mcp) > 0
		for _, sv := range s.mcp {
			if sv.Name == server {
				status = sv.Status
			}
			settled = settled && sv.Status != core.MCPPending
		}
		if status == "" && settled {
			s.mu.Unlock()
			return fmt.Errorf("this session has no MCP server %q", server)
		}
		if status == core.MCPConnected {
			s.mu.Unlock()
			return nil
		}
		if !asked {
			if b, ok := s.encodeControl(core.Control{Kind: core.CtlToolHints}); ok {
				_, _ = s.proc.Stdin().Write(b)
			}
			s.watchLocked("", mcpSettle)
		}
		s.mu.Unlock()
		if status != "" && status != core.MCPPending {
			return fmt.Errorf("the %s MCP server isn't connected (%s)", server, status)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the %s MCP server didn't connect", server)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// viewAsk sends a request for a view and waits for the CLI's answer.
func (s *Session) viewAsk(ctx context.Context, c core.Control, wait time.Duration) (json.RawMessage, error) {
	c.RequestID = NewID()
	ch := make(chan core.ControlAnswer, 1)
	s.mu.Lock()
	if s.proc == nil {
		s.mu.Unlock()
		return nil, errNotRunning
	}
	b, ok := s.encodeControl(c)
	if !ok {
		s.mu.Unlock()
		return nil, errors.New("this session's CLI can't do that for a view")
	}
	if s.viewAnswers == nil {
		s.viewAnswers = map[string]chan core.ControlAnswer{}
	}
	s.viewAnswers[c.RequestID] = ch
	_, err := s.proc.Stdin().Write(b)
	s.mu.Unlock()
	forget := func() {
		s.mu.Lock()
		delete(s.viewAnswers, c.RequestID)
		s.mu.Unlock()
	}
	if err != nil {
		forget()
		return nil, err
	}
	select {
	case a := <-ch:
		if a.Error != "" {
			return nil, errors.New(a.Error)
		}
		return a.Result, nil
	case <-ctx.Done():
		forget()
		return nil, ctx.Err()
	case <-time.After(wait):
		forget()
		return nil, errors.New("the CLI didn't answer")
	}
}

// failViewsLocked answers every waiting view request: the CLI they went
// to has stopped. Caller holds s.mu.
func (s *Session) failViewsLocked() {
	for id, ch := range s.viewAnswers {
		ch <- core.ControlAnswer{RequestID: id, Error: errNotRunning.Error()}
	}
	s.viewAnswers = nil
}
