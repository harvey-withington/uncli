package claude

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// after is what follows a flag, up to the next one.
func after(args []string, flag string) []string {
	i := slices.Index(args, flag)
	if i < 0 {
		return nil
	}
	rest := args[i+1:]
	if j := slices.IndexFunc(rest, func(a string) bool { return len(a) > 1 && a[:2] == "--" }); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// A tool under a limit isn't among those the CLI starts with, whatever the
// session type gives it, and is denied by name as well.
func TestLimitsTakeToolsAway(t *testing.T) {
	spec := core.LaunchSpec{Tools: []string{"Read", "WebSearch", "WebFetch", "Bash"}, AllowedTools: []string{"WebSearch"}, DisallowedTools: []string{"WebFetch"},
		Limits: []string{core.LimitWeb, core.LimitAgents}}
	cmd, err := New(nil).BuildCommand("x", spec)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(strings.Join(after(cmd.Args, "--tools"), ","), ","); slices.Contains(got, "WebSearch") || slices.Contains(got, "WebFetch") || !slices.Contains(got, "Bash") {
		t.Errorf("--tools %q", got)
	}
	denied := after(cmd.Args, "--disallowedTools")
	for _, tool := range []string{"WebSearch", "WebFetch", "Agent", "Task"} {
		if n := len(slices.DeleteFunc(slices.Clone(denied), func(d string) bool { return d != tool })); n != 1 {
			t.Errorf("%s is denied %d times: %q", tool, n, denied)
		}
	}
	if slices.Contains(denied, "Bash") {
		t.Errorf("denied %q", denied)
	}
	if !slices.Equal(spec.Tools, []string{"Read", "WebSearch", "WebFetch", "Bash"}) {
		t.Errorf("the session type's own list changed: %q", spec.Tools)
	}
}

func TestATasksFlags(t *testing.T) {
	cmd, _ := New(nil).BuildCommand("x", core.LaunchSpec{MaxCostUSD: 0.05, Ephemeral: true})
	if got := after(cmd.Args, "--max-budget-usd"); !slices.Equal(got, []string{"0.05"}) || !slices.Contains(cmd.Args, "--no-session-persistence") {
		t.Errorf("args %q", cmd.Args)
	}
	cmd, _ = New(nil).BuildCommand("x", core.LaunchSpec{})
	if slices.Contains(cmd.Args, "--max-budget-usd") || slices.Contains(cmd.Args, "--no-session-persistence") {
		t.Errorf("a session's args %q", cmd.Args)
	}
}

func TestOutOfBudget(t *testing.T) {
	evs, err := New(nil).NewParser().Feed([]byte(`{"type":"result","subtype":"error_max_budget_usd","is_error":false,"total_cost_usd":0.02,"usage":{"output_tokens":5}}`))
	if err != nil || len(evs) != 1 {
		t.Fatalf("%v %v", evs, err)
	}
	var r core.TurnResult
	if err := json.Unmarshal(evs[0].Data, &r); err != nil {
		t.Fatal(err)
	}
	if !r.IsError || r.ErrorCode != core.ErrCostLimit {
		t.Errorf("%+v", r)
	}
}

// A Glob's folder is the one it looks in, which its pattern can name.
func TestGlobsFolder(t *testing.T) {
	work := filepath.Join(t.TempDir(), "work")
	abs := filepath.ToSlash(t.TempDir())
	for _, c := range []struct{ path, pattern, want string }{
		{"", "**/*.go", ""},
		{work, "src/*.go", work},
		{work, "", work},
		{"", abs + "/x/**", abs + "/x/"},
		{work, abs + "/*", abs + "/"},
		{work, "../other/*", filepath.Join(work, "../other")},
		{work, "src/../../*", filepath.Join(work, "..")},
		{"", "/etc/*", "/etc/"},
	} {
		in, _ := json.Marshal(map[string]string{"path": c.path, "pattern": c.pattern})
		if got := ActionOf("Glob", in).Path; got != c.want {
			t.Errorf("Glob %q in %q looks in %q, want %q", c.pattern, c.path, got, c.want)
		}
	}
}
