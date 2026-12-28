package uncli

import "github.com/harvey-withington/uncli/app/internal/session"

// ToolKind is a kind of tool the CLIs have of their own.
type ToolKind string

const (
	// ToolWeb: searching the web and reading pages.
	ToolWeb ToolKind = "web"
	// ToolShell: running commands. A command can do what any of the others
	// do, so a limit on them holds only with this one too.
	ToolShell ToolKind = "shell"
	// ToolWrite: creating, changing and deleting files.
	ToolWrite ToolKind = "write"
	// ToolReadOutside: reading files outside the session's folder.
	ToolReadOutside ToolKind = "read-outside"
	// ToolAgents: starting agents of the CLI's own.
	ToolAgents ToolKind = "agents"
)

// ToolLimits are the kinds of the CLI's own tools a session or a task does
// without. The model isn't offered them where the CLI can leave them out,
// and any use of one is refused before the prompt level, the safe list or
// anything else is asked. With a limit on, a tool UNCLI can't place is
// refused too. They don't reach MCP servers' tools: HostToolPolicy decides
// on yours, and a session's Shares on the user's.
type ToolLimits struct {
	No []ToolKind
	// BestEffort lets it run on a CLI that isn't known to keep all of them
	// (Provider.CanLimit), which may then use such a tool without asking.
	// Otherwise it doesn't start there, and says why.
	BestEffort bool
}

func (l ToolLimits) toSession() session.ToolLimits {
	out := session.ToolLimits{BestEffort: l.BestEffort}
	for _, k := range l.No {
		out.No = append(out.No, string(k))
	}
	return out
}

func toolLimits(f func(string) ToolLimits) func(string) session.ToolLimits {
	if f == nil {
		return nil
	}
	return func(id string) session.ToolLimits { return f(id).toSession() }
}

func toolKinds(names []string) []ToolKind {
	out := []ToolKind{}
	for _, n := range names {
		out = append(out, ToolKind(n))
	}
	return out
}
