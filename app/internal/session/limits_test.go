package session

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

func hostLimits(m *Manager, l ToolLimits) { m.d.ToolLimits = func(string) ToolLimits { return l } }

// A host's limit holds on every provider, though the prompt level, the safe
// list and the session type would each let the tool run; and the session
// carries on. Lifted, it applies from the next message.
func TestEveryProviderKeepsALimit(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		file := filepath.Join(c.work, "hello.txt")
		hostLimits(c.m, ToolLimits{No: []string{core.LimitWrite}, BestEffort: true})
		if _, err := c.m.SetMode(c.id, ModeNever); err != nil {
			t.Fatal(err)
		}
		c.send("write a file")
		p := c.idle("the refused turn")
		if _, err := os.Stat(file); err == nil {
			t.Fatal("the file was written past the limit")
		}
		if len(p.Trace) != 1 || !p.Trace[0].Denied || len(p.Trace[0].Why) != 1 || p.Trace[0].Why[0].By != "limit" {
			t.Errorf("trace = %+v", p.Trace)
		}
		hostLimits(c.m, ToolLimits{})
		c.send("write it now")
		c.idle("the turn after")
		if _, err := os.Stat(file); err != nil {
			t.Errorf("the limit stayed after the host lifted it: %v", err)
		}
	})
}

// A session with a limit its CLI isn't known to keep doesn't start, unless
// the host says it may; nor does one with a limit UNCLI doesn't know.
func TestEveryProviderUnkeptLimits(t *testing.T) {
	everyone(t, func(t *testing.T, c *conversation) {
		s, _ := c.m.get(c.id)
		all := ToolLimits{No: core.Limits()}
		unkept := core.UnkeptLimits(s.ad(), all.No)
		hostLimits(c.m, all)
		err := c.m.Send(t.Context(), c.id, "hi")
		if (err != nil) != (len(unkept) > 0) {
			t.Errorf("unkept %v, but Send said %v", unkept, err)
		}
		if err == nil {
			c.idle("the answer")
		} else if len(c.cli.started()) != 0 || !strings.Contains(err.Error(), unkept[0]) {
			t.Errorf("%d processes, %v", len(c.cli.started()), err)
		}
		all.BestEffort = true
		hostLimits(c.m, all)
		c.send("hi")
		c.idle("the best effort")
		hostLimits(c.m, ToolLimits{No: []string{"wbe"}, BestEffort: true})
		if err := c.m.Send(t.Context(), c.id, "hi"); err == nil || !strings.Contains(err.Error(), "wbe") {
			t.Errorf("a mistyped limit was passed over: %v", err)
		}
	})
}

func TestWhatLimitsRefuse(t *testing.T) {
	h := newHarness(t, "single-turn")
	v, _ := h.m.Create("chat", "", "haiku")
	s, _ := h.m.get(v.ID)
	outside := t.TempDir()
	in := func(p string) string { return filepath.Join(v.Workdir, p) }
	linkTo(t, outside, in("link"))
	tool := func(name, input string) core.ToolAction { return action(name, json.RawMessage(input)) }
	path := func(name, p string) core.ToolAction {
		b, _ := json.Marshal(map[string]string{"file_path": p, "path": p})
		return action(name, b)
	}
	glob := func(pattern string) core.ToolAction {
		b, _ := json.Marshal(map[string]string{"pattern": pattern})
		return action("Glob", b)
	}
	for _, c := range []struct {
		limit string
		a     core.ToolAction
		want  bool // refused
	}{
		{core.LimitWeb, tool("WebFetch", `{"url":"https://a.example"}`), true},
		{core.LimitWeb, tool("WebSearch", `{}`), true},
		{core.LimitWeb, tool("Bash", `{"command":"ls"}`), false},
		{core.LimitWeb, tool("SomethingNew", `{}`), true}, // it could be the web
		{core.LimitWeb, tool("mcp__board__get", `{}`), false},
		{core.LimitWeb, tool("AskUserQuestion", `{}`), false},
		{core.LimitShell, tool("Bash", `{"command":"ls"}`), true},
		{core.LimitShell, tool("PowerShell", `{"command":"ls"}`), true},
		{core.LimitWrite, path("Edit", in("a.txt")), true},
		{core.LimitWrite, path("Read", in("a.txt")), false},
		{core.LimitAgents, tool("Task", `{}`), true},
		{core.LimitReadOutside, path("Read", in("a.txt")), false},
		{core.LimitReadOutside, path("Read", "a.txt"), false},
		{core.LimitReadOutside, path("Read", filepath.Join(outside, "a.txt")), true},
		{core.LimitReadOutside, path("Read", "../a.txt"), true},
		{core.LimitReadOutside, path("Read", v.Workdir+"-other/a.txt"), true},
		{core.LimitReadOutside, tool("Read", `{}`), true}, // of what, it doesn't say
		{core.LimitReadOutside, tool("Grep", `{"pattern":"x"}`), false},
		{core.LimitReadOutside, path("Grep", outside), true},
		{core.LimitReadOutside, glob("**/*.md"), false},
		{core.LimitReadOutside, glob("notes/../../*"), true},
		{core.LimitReadOutside, glob(filepath.ToSlash(outside) + "/**"), true},
		{core.LimitReadOutside, path("Write", filepath.Join(outside, "a.txt")), false}, // another limit's
	} {
		s.limits = []string{c.limit}
		if v, got := s.limitVerdict(c.a); got != c.want || got && (v.action != actionBlock || v.reason == "") {
			t.Errorf("%s, %s %s: refused %v, want %v", c.limit, c.a.Tool, c.a.Input, got, c.want)
		}
	}
	s.limits = []string{core.LimitReadOutside}
	for _, p := range []string{in("link/a.txt"), in("link/new/b.txt")} {
		if _, got := s.limitVerdict(path("Read", p)); !got {
			t.Errorf("%s leads outside, and was let through", p)
		}
	}
	// It comes before everything that lets a tool run.
	if err := h.m.d.Store.SetSafeEntry(store.SafeEntry{Kind: store.KindTool, Words: "WebFetch", Verdict: store.Safe}); err != nil {
		t.Fatal(err)
	}
	s.rec.Mode = ModeNever
	s.limits = []string{core.LimitWeb}
	if v := s.verdictLocked(s.policyLocked(), tool("WebFetch", `{}`)); v.action != actionBlock {
		t.Errorf("the safe list and Never beat the limit: %+v", v)
	}
	s.limits = nil
	if v := s.verdictLocked(s.policyLocked(), tool("WebFetch", `{}`)); v.action != actionRun {
		t.Errorf("without the limit: %+v", v)
	}
}

// linkTo makes a link to a folder: a junction on Windows, which anyone may
// make and Go's EvalSymlinks doesn't follow.
func linkTo(t *testing.T, to, at string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, to).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

// The CLI starts without the tools it can leave out.
func TestLimitsReachTheLaunch(t *testing.T) {
	h := newHarness(t, "single-turn")
	v, _ := h.m.Create("chat", "", "haiku")
	hostLimits(h.m, ToolLimits{No: []string{core.LimitWeb, core.LimitWeb}})
	s, _ := h.m.get(v.ID)
	spec, err := s.launchSpecLocked()
	if err != nil || !slices.Equal(spec.Limits, []string{core.LimitWeb}) {
		t.Fatalf("limits = %v, %v", spec.Limits, err)
	}
	cmd, err := s.ad().BuildCommand("cli", spec)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Join(cmd.Args, "|")
	if !strings.Contains(args, "--tools|Write,AskUserQuestion") || !strings.Contains(args, "--disallowedTools|WebSearch|WebFetch") {
		t.Errorf("args = %s", args)
	}
}
