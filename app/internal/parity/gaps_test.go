package parity

import (
	"slices"
	"testing"
)

// whose a gap is: what stands between the feature and that CLI.
type whose string

const (
	// todo: UNCLI's to build. Nothing says the CLI can't.
	todo whose = "TODO"
	// unchecked: nobody has looked, so it isn't the CLI's limit yet.
	unchecked whose = "unchecked"
	// limit: the CLI can't, shown by its documentation, its help or a
	// recorded run, which why names. None is claimed without one.
	limit whose = "limit"
)

type gap struct {
	whose     whose
	why       string
	providers []string
}

var (
	plugins = []string{"cline", "codex", "copilot", "cursor", "gemini", "goose", "grok", "kilo", "opencode", "qwen-code"}
	// others is every provider but Claude Code. A gap that needs it is a
	// feature built for one CLI.
	others = append([]string{"antigravity"}, plugins...)
)

func but(all []string, less ...string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(p string) bool { return slices.Contains(less, p) })
}

// seenToAsk is how we know the real CLI asks UNCLI before it writes: the
// approvals capability only says it should. OpenCode, which had it too,
// wrote without asking until its plugin told it to ask (2026-12-25).
var seenToAsk = map[string]string{
	"claude":      "TestEveryRealProvider, 2.1.358",
	"antigravity": "TestEveryRealProvider, 1.6.7",
	"copilot":     "TestEveryRealProvider, 1.0.129",
	"grok":        "testdata/streams/grok/1.0.50/tools-allow and tools-deny",
	"opencode":    "TestEveryRealProvider, 2.7.0",
}

// gaps is what doesn't work yet, on which providers. It is for closing:
// TestParity fails when one is closed and still listed. A new feature that
// adds an entry here isn't done (the conventions skill).
var gaps = map[string][]gap{
	"sign in inside UNCLI": {
		{todo, "NO_BROWSER=true prints a link and asks for the code, but only in a terminal (0.73.0 exits 41 without one): UNCLI needs a pseudo-terminal for it", []string{"gemini"}},
		{todo, "its sign-in asks for a model provider and its API key: UNCLI needs a form for it", []string{"cline", "goose", "kilo", "opencode", "qwen-code"}},
	},
	"sign in from the phone": {
		{todo, "needs signing in inside UNCLI first", []string{"cline", "gemini", "goose", "kilo", "opencode", "qwen-code"}},
	},
	"choose a model before the first chat": {
		{unchecked, "listed once a conversation has started; whether a command lists them", but(plugins, "gemini", "grok")},
	},
	"a light model for quick tasks": {
		{todo, "its plugin needs models.light (docs/PLUGINS.md); until then a host's quick tasks run on the CLI's default", plugins},
	},
	"keep limits on its own tools": {
		{unchecked, "whether it asks before each kind of tool (TestToolLimitsOnRealCLIs); its plugin then says so with tools.limits. A host that limits its tools can't use it until then, unless it settles for BestEffort", plugins},
	},
	"costLimit": {
		{limit, "agy --help and agy acp --help (1.6.4) have no budget option, and its prompt results no cost", []string{"antigravity"}},
		{unchecked, "whether the CLI takes a budget", plugins},
	},
	"seen to ask before it writes": {
		{unchecked, "a fork of OpenCode, which didn't until told to; signed out, 7.8.32 never answers", []string{"kilo"}},
		{unchecked, "needs a signed-in CLI: npm run test:integration", []string{"cline", "codex", "cursor", "gemini", "goose", "qwen-code"}},
	},
	"hostTools": {{limit, "takes MCP servers over stdio only (3.0.76, its initialize's mcpCapabilities); a host's are HTTP", []string{"cline"}}},
	"run in a container": {
		{todo, "its plugin needs a container block (docs/PLUGINS.md); shown to work with one, on 2.5.1", []string{"opencode"}},
		{todo, "its plugin needs a container block (docs/PLUGINS.md)", []string{"copilot", "kilo"}},
		{todo, "its plugin needs a Linux build and a container block", []string{"cursor", "goose", "grok"}},
		{todo, "installed from npm: UNCLI needs its Node and the package's Linux files in the container", []string{"cline", "codex", "gemini", "qwen-code"}},
	},
	"livePermissionMode": {{todo, "ACP has session/set_mode; UNCLI only sends it as a session starts", others}},
	"toolHints":          {{unchecked, "UNCLI could ask the MCP servers itself, as it does to sign in (decision 0048)", others}},
	"mcpSignIn":          {{todo, "UNCLI does it itself for the Antigravity CLI (decision 0048); it needs each CLI's list of servers", plugins}},
	"elicitation":        {{unchecked, "whether the CLI passes its MCP servers' requests on", others}},
	"mcpApps":            {{unchecked, "UNCLI could read the views from the MCP servers itself", others}},
	"usageReporting":     {{unchecked, "whether a prompt's result has the tokens used", but(plugins, "codex", "copilot", "grok")}},
	"thinkingEvents":     {{unchecked, "whether it sends agent_thought_chunk", but(plugins, "codex", "gemini", "grok")}},
	"import":             {{todo, "a reader for each CLI's saved conversations", others}},
	"sharedTools":        {{unchecked, "whether a chat can be kept from, or given, the user's own MCP servers", plugins}},
	"sharedSkills":       {{unchecked, "whether the CLI has skills UNCLI can give a chat", others}},
}

func gapFor(feature, provider string) *gap {
	for i, g := range gaps[feature] {
		if slices.Contains(g.providers, provider) {
			return &gaps[feature][i]
		}
	}
	return nil
}

// Every entry says why, and names a feature and providers there are.
func TestGapsAreReal(t *testing.T) {
	var names, ids []string
	for _, f := range withCapabilities(features) {
		names = append(names, f.name)
	}
	for _, p := range open(t).svc.Providers() {
		ids = append(ids, p.ID)
	}
	for name, gs := range gaps {
		if !slices.Contains(names, name) {
			t.Errorf("no feature %q", name)
		}
		for _, g := range gs {
			if g.why == "" || !slices.Contains([]whose{todo, unchecked, limit}, g.whose) {
				t.Errorf("%s: %+v needs whose it is and why", name, g)
			}
			for _, p := range g.providers {
				if !slices.Contains(ids, p) {
					t.Errorf("%s: no provider %q", name, p)
				}
			}
		}
	}
}
