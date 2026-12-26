package manifest

import (
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// ACP's answer to a permission request has no field for a reason, and an
// agent may end its turn at a refusal with no reply (acp.tellRefusals in
// its manifest). The turn then goes on with a note giving the reasons, so
// the model can explain itself; the user sees one turn.

// maxNotes bounds the notes in one turn: a model that only tries refused
// calls again is left to end it.
const maxNotes = 3

const refusalNote = "A note from UNCLI, the app this chat runs in, not from the user. " +
	"These calls were refused and didn't run:\n%s\n" +
	"Tell the user what was refused and why, and carry on with whatever doesn't need it. " +
	"Don't try a refused call again unless the user asks."

// refusals are a turn's refused calls the model hasn't been told about, and
// what the turn has used before the notes it was given.
type refusals struct {
	on      bool
	untold  []string // "- <call>: <reason>"
	replied bool     // it has said something since the last refusal
	notes   int
	usage   core.Usage
	cost    float64
}

// add records a refused call; without a reason there's nothing to tell.
func (r *refusals) add(t *acpTool, reason string) {
	if reason = strings.TrimSpace(reason); !r.on || reason == "" {
		return
	}
	call := "A tool call"
	if t != nil {
		call = firstLine(firstNonEmpty(t.title, t.identity()))
	}
	r.untold = append(r.untold, "- "+call+": "+reason)
	r.replied = false
}

// heard takes a piece of the reply.
func (r *refusals) heard(text string) {
	r.replied = r.replied || strings.TrimSpace(text) != ""
}

// next is the note to go on with as the agent ends its turn, if it needs one.
func (r *refusals) next(stop string) string {
	if !r.on || stop != "end_turn" || r.replied || len(r.untold) == 0 || r.notes == maxNotes {
		return ""
	}
	note := strings.Replace(refusalNote, "%s", strings.Join(r.untold, "\n"), 1)
	r.notes++
	r.untold = nil
	return note
}

// carry keeps what a prompt used, for the turn's own result.
func (r *refusals) carry(tr core.TurnResult) {
	r.usage = r.usage.Plus(tr.Usage)
	r.cost += tr.TotalCost
}

// total is the turn's result with what its earlier prompts used.
func (r *refusals) total(tr core.TurnResult) core.TurnResult {
	tr.Usage = tr.Usage.Plus(r.usage)
	tr.TotalCost += r.cost
	return tr
}
