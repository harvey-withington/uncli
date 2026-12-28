package uncli

import (
	"context"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
)

// Session is one of this UNCLI's chats.
type Session struct {
	ID       string
	Meta     string // what the host said it's for, as it was made
	Title    string
	Provider string // the provider's id
	Model    string // "" where the CLI picks
	Archived bool
	Busy     bool // a turn is running
	Created  time.Time
	// LastMessage is when its newest turn started; zero with none.
	LastMessage time.Time
}

// SessionFilter picks sessions; the zero value, all of them.
type SessionFilter struct {
	Meta string // those made with exactly this
}

// Sessions lists this UNCLI's chats in the order its pages do, archived
// ones too. Tasks aren't among them.
func (c *Core) Sessions(f SessionFilter) []Session {
	out := []Session{}
	for _, v := range c.svc.Sessions.List() {
		if f.Meta != "" && v.Meta != f.Meta {
			continue
		}
		s := Session{ID: v.ID, Meta: v.Meta, Title: v.Title, Provider: v.Adapter, Model: v.Model, Archived: v.Archived, Busy: v.Busy,
			Created: time.UnixMilli(v.CreatedAt)}
		if v.LastMessageAt > 0 {
			s.LastMessage = time.UnixMilli(v.LastMessageAt)
		}
		out = append(out, s)
	}
	return out
}

// DeleteSession deletes a chat and its pages, stopping it if it's running.
// Pages showing it hear at once (uncli-deleted). Its folder stays, as when
// the user deletes it.
func (c *Core) DeleteSession(ctx context.Context, id string) error {
	if _, err := c.svc.Sessions.View(id); err != nil {
		return err
	}
	return c.svc.DeleteSession(ctx, id)
}

// Turn is one turn of a chat, ended.
type Turn struct {
	Session  string // its session's id
	Meta     string // the session's
	Provider string
	Model    string // the model it ran on, as the CLI names it
	Status   TurnStatus
	Error    string // with TurnFailed
	Usage    Usage
	Started  time.Time
	Ended    time.Time
}

// TurnStatus is how a turn ended.
type TurnStatus string

const (
	TurnDone    TurnStatus = "done"
	TurnStopped TurnStatus = "stopped" // by the user, or this UNCLI closing
	TurnFailed  TurnStatus = "failed"
)

func onTurnEnd(f func(Turn)) func(app.TurnEnd) {
	if f == nil {
		return nil
	}
	return func(e app.TurnEnd) {
		p := e.Page
		t := Turn{Session: p.SessionID, Meta: e.Session.Meta, Provider: e.Session.Adapter, Model: p.RanOn, Status: TurnDone, Error: p.Error,
			Usage:   Usage{InputTokens: p.InputTokens, OutputTokens: p.OutputTokens, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite, CostUSD: p.CostUSD},
			Started: time.UnixMilli(p.StartedAt), Ended: time.UnixMilli(p.FinishedAt)}
		switch p.Status {
		case "interrupted":
			t.Status = TurnStopped
		case "error":
			t.Status = TurnFailed
		}
		f(t)
	}
}
