package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/adapter/statefile"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// The CLI asks UNCLI before the calls its ask rules cover, but starts a
// web search or a sub-agent without asking, and has no permission for
// either (1.6.4, seen in a real session). A PreToolUse hook that always
// says no holds those two (decision 0062). A session that has one runs
// with a state folder of its own (stateFor): hooks.json is a whole state
// folder's.

// unasked are the limits the CLI doesn't ask about, and the kind of tool
// each turns off.
var unasked = map[string]string{core.LimitWeb: core.ActWeb, core.LimitAgents: core.ActAgent}

// denial is the hook's answer. The hook is only the shell's own echo: the
// CLI lets a call through when a hook fails, so there's nothing to fail.
const denial = `{"decision":"deny","reason":"The app this session runs in has turned this tool off."}`

// ToolLimits: those kept by asking (acp.yaml), and those kept by a hook.
func (a *Adapter) ToolLimits() []string {
	out := slices.Clone(a.acp.ToolLimits())
	for limit := range unasked {
		if !slices.Contains(out, limit) {
			out = append(out, limit)
		}
	}
	slices.Sort(out)
	return out
}

// deniedTools are the names of the tools a session's limits need a hook
// for, as the hook's matcher takes them.
func deniedTools(limits []string) []string {
	var out []string
	for _, limit := range limits {
		kind, ok := unasked[limit]
		if !ok {
			continue
		}
		for name, k := range acpManifest().Tools.Kinds {
			if k == kind {
				out = append(out, name)
			}
		}
		if limit == core.LimitWeb {
			out = append(out, "browser_.*") // the tools of its browser
		}
	}
	slices.Sort(out)
	return out
}

// writeHooks gives a state folder the hook its session's limits need, or
// removes the one that's there: an older UNCLI's (1.5.23, decision 0012)
// ran a command that's gone.
func (a *Adapter) writeHooks(state string, limits []string) error {
	path := filepath.Join(state, "config", hooksFile)
	tools := deniedTools(limits)
	if len(tools) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	command := "echo '" + denial + "'"
	if runtime.GOOS == "windows" && a.guest == nil {
		command = "echo " + denial // cmd prints quotes as they are
	}
	b, err := json.MarshalIndent(map[string]any{"uncli-limits": map[string]any{
		"PreToolUse": []any{map[string]any{
			"matcher": strings.Join(tools, "|"),
			"hooks":   []any{map[string]any{"type": "command", "command": command}},
		}},
	}}, "", "  ")
	if err != nil {
		return err
	}
	return statefile.Write(path, b, 0o644)
}
