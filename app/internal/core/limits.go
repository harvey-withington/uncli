package core

import "slices"

// Limits on a CLI's own tools, which an embedding host puts on a session or
// a task (decision 0062). They only ever take away: whatever the prompt
// level, the safe list or a session type's allowlist would let run, a tool
// under a limit doesn't.
const (
	LimitWeb         = "web"          // searching and reading the web
	LimitShell       = "shell"        // running commands
	LimitWrite       = "write"        // creating, changing and deleting files
	LimitReadOutside = "read-outside" // reading files outside the session's folders
	LimitAgents      = "agents"       // starting agents of its own
)

// Limits are all there are.
func Limits() []string {
	return []string{LimitWeb, LimitShell, LimitWrite, LimitReadOutside, LimitAgents}
}

// ToolLimiter is an adapter that can say which limits its CLI has been seen
// to keep: it starts without those tools (LaunchSpec.Limits), or asks UNCLI
// before each use of one, which is then refused. Optional; without it none
// is known to be kept.
type ToolLimiter interface {
	ToolLimits() []string
}

// UnkeptLimits are those of the limits given that a provider isn't known to
// keep.
func UnkeptLimits(ad Adapter, limits []string) []string {
	var kept []string
	if l, ok := ad.(ToolLimiter); ok {
		kept = l.ToolLimits()
	}
	return slices.DeleteFunc(slices.Clone(limits), func(l string) bool { return slices.Contains(kept, l) })
}

// OwnReader is an adapter whose CLI has to read some files of its own to
// work, outside the session's folders (the Antigravity CLI: its MCP tools'
// descriptions): LimitReadOutside leaves those. Optional.
type OwnReader interface {
	OwnRead(path string) bool // an absolute path, cleaned
}

// Forgetter is an adapter that keeps files for a session which should go
// with it (LaunchSpec.Session). Optional.
type Forgetter interface {
	Forget(session string) error
}

// ErrCostLimit is the code of a turn that ended because it reached
// LaunchSpec.MaxCostUSD.
const ErrCostLimit = "cost_limit"
