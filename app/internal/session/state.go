package session

import (
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/gitinfo"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// State is a session's activity, as shown in the sidebar.
type State string

const (
	Idle          State = "idle"
	Starting      State = "starting"
	Thinking      State = "thinking"
	Writing       State = "writing"
	RunningTools  State = "running_tools"
	NeedsApproval State = "needs_approval"
	Unread        State = "unread"
	Errored       State = "error"
	Exited        State = "exited"
)

// View is what the UI sees of a session.
type View struct {
	store.Session
	State   State  `json:"state"`
	Running bool   `json:"running"` // a CLI process is alive
	Busy    bool   `json:"busy"`    // a turn is in flight
	Error   string `json:"error,omitempty"`
	// SignInFailed: the error is the CLI's sign-in, so the UI offers it.
	SignInFailed bool `json:"signInFailed,omitempty"`
	// Approvals are tool uses waiting for the user's answer, oldest first.
	Approvals []Approval `json:"approvals"`
	// Elicitations are MCP servers' requests for the user's input, oldest
	// first (elicitation.go).
	Elicitations []Elicitation `json:"elicitations"`
	// Unattended: requests that would wait for the user are declined.
	Unattended bool `json:"unattended"`
	// Background is what runs in the background now (sub-agents, shells).
	Background []core.BackgroundTask `json:"background"`
	// Shares is what the session has of the user's own (profile.ShareTools,
	// ShareSkills), and Shareable what it could have (shares.go).
	Shares    []string `json:"shares"`
	Shareable []string `json:"shareable"`
	// MCP is its CLI's MCP servers as last reported, with any sign-in
	// waiting and the last failure (mcp.go); empty until the CLI reports.
	MCP []MCPServerView `json:"mcp"`
	// Queued is a message waiting for the answer to end (queue.go).
	Queued *QueuedView `json:"queued,omitempty"`
	// LastMessageAt is when its newest page started (Unix ms): the last
	// message, the user's or one the CLI carried on with by itself; 0 for a
	// session with none yet.
	LastMessageAt int64 `json:"lastMessageAt,omitempty"`
	// Git is the branch (or detached commit) the session's folder is on,
	// when the folder is in a git repository.
	Git *gitinfo.Head `json:"git,omitempty"`
}

// Sink receives everything the UI needs. Implementations must not call
// back into the manager and must not block.
type Sink interface {
	SessionEvent(sessionID string, ev core.Event)
	SessionChanged(v View)
	PageChanged(p store.Page)
}

// next applies the activity state machine to one event. runningTools is
// the number of tools started but not finished on the open page.
func next(cur State, ev core.EventKind, runningTools int, turnOpen bool) State {
	switch ev {
	case core.EvSessionReady, core.EvTurnStarted, core.EvThinking:
		if !turnOpen {
			return cur
		}
		if cur == Starting || cur == Idle || cur == Unread || cur == Errored {
			return Thinking
		}
		return cur
	case core.EvTextDelta, core.EvTextBlock:
		if turnOpen && runningTools == 0 {
			return Writing
		}
	case core.EvToolStarted:
		return RunningTools
	case core.EvToolFinished:
		if runningTools == 0 {
			return Thinking
		}
		return RunningTools
	case core.EvApprovalAsked:
		return NeedsApproval
	}
	return cur
}
