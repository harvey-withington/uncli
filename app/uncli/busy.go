package uncli

import "github.com/harvey-withington/uncli/app/internal/session"

// BusySession is a session that closing UNCLI now would interrupt.
type BusySession struct {
	ID    string
	Meta  string // what the host said it's for (SessionMeta)
	Title string
	State BusyState
	Task  bool // it's a task (RunTask), not a chat
}

// BusyState is what a busy session is doing.
type BusyState string

const (
	// Working: a turn is running.
	Working BusyState = "working"
	// Waiting: its turn has stopped for the user, on an approval, a question
	// or an MCP server's request. That can last for days.
	Waiting BusyState = "waiting"
	// Background: no turn is running, but something it started is: a
	// command, or an agent.
	Background BusyState = "background"
)

// Busy lists the sessions with something in progress, for a host that wants
// to restart or update itself: with none, Close cuts nothing off. A turn can
// start right after, so have the host carry on what was cut off, too
// (ResumeCutOff). Tasks are listed too; one that's cut off is over.
func (c *Core) Busy() []BusySession {
	out := []BusySession{}
	for _, v := range c.svc.Sessions.List() {
		if st := busyState(v); st != "" {
			out = append(out, BusySession{ID: v.ID, Meta: v.Meta, Title: v.Title, State: st})
		}
	}
	for _, v := range c.svc.Sessions.Tasks() {
		out = append(out, BusySession{ID: v.ID, Meta: v.Meta, Title: v.Title, State: Working, Task: true})
	}
	return out
}

func busyState(v session.View) BusyState {
	if len(v.Elicitations) > 0 {
		return Waiting
	}
	for _, a := range v.Approvals {
		if !a.Judging { // the decision model's to settle first
			return Waiting
		}
	}
	switch {
	case v.Busy:
		return Working
	case v.Running && len(v.Background) > 0:
		return Background
	}
	return ""
}

// ResumeCutOff carries on the turns that were cut off when this UNCLI last
// stopped, one at a time, each told it was interrupted. Call it once after
// Start, when the host can answer for those sessions (MCPServers is asked
// about them, and their CLIs connect to its servers), if that's what the
// host's user wants. Calling it again does nothing. It returns at once.
func (c *Core) ResumeCutOff() {
	c.resumed.Do(func() { go c.svc.CarryOnCutOff() })
}
