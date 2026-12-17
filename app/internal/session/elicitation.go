package session

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/elicit"
)

// Elicitations: an MCP server's tool can ask the user for something while
// it runs (MCP elicitation, decision 0043), a form to fill in or a link to
// open. The CLI passes the request on and the tool waits for the answer, so
// the session keeps it on a card, as it does a tool use waiting for
// approval, at every prompt level: Accept (with the form; for a link, once
// it's opened), Decline, or Cancel (dismissed, the turn stopped, or nobody
// there to answer: Unattended). It's always answered, since an unanswered
// request holds its tool call for good, unless the CLI withdraws it
// (EvRequestWithdrawn: its server cancelled it, or the call ended), when
// the card just goes. An accepted link waits, without asking anything,
// until its server says the user finished there (EvElicitationDone) or its
// tool call ends.

// Elicitation is an MCP server's request waiting for the user's answer.
type Elicitation struct {
	RequestID string         `json:"requestId"`
	Server    string         `json:"server"`
	Message   string         `json:"message"`
	Mode      string         `json:"mode"`          // core.ElicitForm or core.ElicitURL
	Fields    []elicit.Field `json:"fields"`        // a form's, in order
	URL       string         `json:"url,omitempty"` // a link's, http or https only
	// Unreadable says why the request can't be shown (a form UNCLI can't
	// hold, a link that isn't a web address): it can only be declined.
	Unreadable string `json:"unreadable,omitempty"`
	AskedAt    int64  `json:"askedAt"`
	// Waiting: an accepted link, the user finishing on its site. Nothing is
	// asked of them; it goes when they're done there or its call ends.
	Waiting bool `json:"waiting,omitempty"`

	elicitationID string // the server's id for it (a link's)
	toolUseID     string // the tool call that asked, when the page shows it
}

// askElicitLocked takes an MCP server's request. Caller holds s.mu. It
// reports whether the request now waits for the user.
func (s *Session) askElicitLocked(e core.ElicitationAsked) bool {
	if s.page == nil && s.proc != nil && len(s.background) > 0 {
		s.continueLocked() // a background task's tool asks: as askLocked
	}
	if s.proc == nil {
		return false
	}
	if s.unattended { // nobody there to answer
		_ = s.elicitReplyLocked(e.RequestID, core.ElicitCancel, nil)
		return false
	}
	el := Elicitation{RequestID: e.RequestID, Server: e.Server, Message: e.Message, Mode: e.Mode, Fields: []elicit.Field{},
		AskedAt: time.Now().UnixMilli(), elicitationID: e.ElicitationID, toolUseID: s.runningToolOfLocked(e.Server)}
	switch e.Mode {
	case core.ElicitForm:
		fields, err := elicit.Parse(e.Schema, e.Order)
		if err != nil {
			el.Unreadable = err.Error()
		} else {
			el.Fields = fields
		}
	case core.ElicitURL:
		if u, err := url.Parse(e.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			el.Unreadable = "the link isn't a web address"
		} else {
			el.URL = u.String()
		}
	default:
		el.Unreadable = "it asks in a way UNCLI doesn't know (" + e.Mode + ")"
	}
	s.elicits = append(s.elicits, el)
	return true
}

// AnswerElicitation gives the user's answer to a waiting request: accept
// (a form's content, checked against its fields; a link's once the user
// has opened it), decline, or cancel (dismissed).
func (s *Session) AnswerElicitation(requestID, answer string, content map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.elicits, func(e Elicitation) bool { return e.RequestID == requestID && !e.Waiting })
	if i < 0 {
		return errors.New("that request is no longer waiting for an answer")
	}
	e := s.elicits[i]
	var sent map[string]any
	switch answer {
	case core.ElicitAccept:
		if e.Unreadable != "" {
			return errors.New("this request can only be declined: " + e.Unreadable)
		}
		if e.Mode == core.ElicitForm {
			var err error
			if sent, err = elicit.Check(e.Fields, content); err != nil {
				return err
			}
		}
	case core.ElicitDecline, core.ElicitCancel:
	default:
		return errors.New("unknown answer " + answer)
	}
	if err := s.elicitReplyLocked(requestID, answer, sent); err != nil {
		return err
	}
	if answer == core.ElicitAccept && e.Mode == core.ElicitURL && (e.elicitationID != "" || e.toolUseID != "") {
		s.elicits[i].Waiting = true // until the server says they're done there, or the call ends
	} else {
		s.elicits = slices.Delete(s.elicits, i, i+1)
	}
	s.resumeLocked()
	s.changed()
	return nil
}

// endElicitsLocked cancels every request still asking (the turn is
// stopped, or nobody's there to answer) and forgets the accepted links
// waiting. Caller holds s.mu.
func (s *Session) endElicitsLocked() {
	for _, e := range s.elicits {
		if !e.Waiting {
			_ = s.elicitReplyLocked(e.RequestID, core.ElicitCancel, nil)
		}
	}
	s.elicits = nil
}

// askingElicitsLocked reports whether a request asks the user now.
func (s *Session) askingElicitsLocked() bool {
	return slices.ContainsFunc(s.elicits, func(e Elicitation) bool { return !e.Waiting })
}

// dropElicitsLocked forgets the requests gone, without answering (the CLI
// no longer waits on them). It reports whether any went.
func (s *Session) dropElicitsLocked(gone func(Elicitation) bool) bool {
	n := len(s.elicits)
	s.elicits = slices.DeleteFunc(s.elicits, gone)
	return len(s.elicits) != n
}

// runningToolOfLocked is the call of server's tools running now on the
// page, the one asking (the CLI doesn't say which), or "".
func (s *Session) runningToolOfLocked(server string) string {
	if s.page == nil {
		return ""
	}
	want := mcpName(server)
	for i := len(s.page.Trace) - 1; i >= 0; i-- {
		it := s.page.Trace[i]
		if sv, _, ok := mcpTool(it.Name); ok && !it.Done && sv == want {
			return it.ID
		}
	}
	return ""
}

// mcpName is a server's name as the CLI puts it in its tools' names: what
// isn't a letter, digit, - or _ becomes _.
func mcpName(server string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') {
			return r
		}
		return '_'
	}, server)
}

func (s *Session) elicitReplyLocked(requestID, answer string, content map[string]any) error {
	b, ok := s.encodeControl(core.Control{Kind: core.CtlElicitation, RequestID: requestID, Answer: answer, Content: content})
	if !ok || s.proc == nil {
		return errors.New("the CLI isn't running")
	}
	_, err := s.proc.Stdin().Write(b)
	return err
}
