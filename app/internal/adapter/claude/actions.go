package claude

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// What Claude Code's tools do, as provider-neutral actions (core.ToolAction).
// Everything UNCLI needs to know about Claude's tool names and inputs to
// decide when to prompt lives here.

var toolKinds = map[string]string{
	"Bash": core.ActShell, "PowerShell": core.ActShell,
	"Read": core.ActRead, "NotebookRead": core.ActRead, "BashOutput": core.ActRead, "ReadMcpResourceTool": core.ActRead,
	"Grep": core.ActSearch, "Glob": core.ActSearch, "LS": core.ActSearch, "ListMcpResourcesTool": core.ActSearch,
	"Write": core.ActWrite,
	"Edit":  core.ActEdit, "MultiEdit": core.ActEdit, "NotebookEdit": core.ActEdit,
	"WebSearch": core.ActWeb, "WebFetch": core.ActWeb,
	"AskUserQuestion": core.ActQuestion, "ExitPlanMode": core.ActPlan,
	"Task": core.ActAgent, "Agent": core.ActAgent, "Workflow": core.ActAgent,
	"TodoWrite": core.ActInternal, "TodoRead": core.ActInternal, "Skill": core.ActInternal, "ToolSearch": core.ActInternal,
	"EnterPlanMode": core.ActInternal, "SubagentHandback": core.ActInternal, "SendMessage": core.ActInternal,
	"ListAgents": core.ActInternal, "TaskCreate": core.ActInternal, "TaskGet": core.ActInternal, "TaskList": core.ActInternal,
	"TaskUpdate": core.ActInternal, "TaskStop": core.ActInternal, "TaskOutput": core.ActInternal, "Monitor": core.ActInternal,
	"ScheduleWakeup": core.ActInternal, "EnterWorktree": core.ActInternal, "ExitWorktree": core.ActInternal,
	"ReportFindings": core.ActInternal, "KillShell": core.ActInternal, "SlashCommand": core.ActInternal,
}

// limitTools are the tools each limit on them takes away (core.Limits):
// denied to the CLI as it starts, which then never offers them to the model
// or to its agents. Monitor runs a command in the background. Reading
// outside the session's folders can't be told from other reading by a
// tool's name: the CLI asks UNCLI about it.
var limitTools = map[string][]string{
	core.LimitWeb:    {"WebSearch", "WebFetch"},
	core.LimitShell:  {"Bash", "PowerShell", "Monitor"},
	core.LimitWrite:  {"Write", "Edit", "MultiEdit", "NotebookEdit"},
	core.LimitAgents: {"Task", "Agent", "Workflow"},
}

func limitedTools(limits []string) []string {
	var out []string
	for _, l := range limits {
		out = append(out, limitTools[l]...)
	}
	return out
}

// ToolLimits: all of them (TestToolLimitsOnRealCLIs).
func (a *Adapter) ToolLimits() []string { return core.Limits() }

// ActionOf says what a Claude Code tool use does.
func ActionOf(tool string, input json.RawMessage) core.ToolAction {
	a := core.ToolAction{Kind: toolKinds[tool], Tool: tool, Input: input}
	if strings.HasPrefix(tool, "mcp__") {
		a.Kind = core.ActMCP
	}
	if a.Kind == "" {
		a.Kind = core.ActOther
	}
	var in struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Path         string `json:"path"`
		Pattern      string `json:"pattern"`
	}
	_ = json.Unmarshal(input, &in)
	switch a.Kind {
	case core.ActShell:
		a.Command = in.Command
		a.Dialect = "bash"
		if tool == "PowerShell" {
			a.Dialect = "powershell"
		}
	case core.ActRead, core.ActWrite, core.ActEdit, core.ActSearch:
		a.Path = in.FilePath
		if a.Path == "" {
			a.Path = in.NotebookPath
		}
		if a.Path == "" {
			a.Path = in.Path
		}
		if tool == "Glob" {
			a.Path = globFolder(in.Path, in.Pattern)
		}
	}
	return a
}

// globFolder is the folder a Glob looks in: its pattern can name one of its
// own ("C:/Users/**", "../*"), whatever its path says.
func globFolder(path, pattern string) string {
	p := filepath.ToSlash(pattern)
	if i := strings.IndexAny(p, "*?[{"); i >= 0 {
		p = p[:i]
	}
	p = p[:strings.LastIndex(p, "/")+1]
	switch {
	case p == "" || !filepath.IsAbs(p) && !strings.HasPrefix(p, "/") && !strings.Contains(p, ".."):
		return path
	case filepath.IsAbs(p) || strings.HasPrefix(p, "/"):
		return p
	}
	return filepath.Join(path, p)
}
