//go:build integration

package uncli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// isolated is a chat that shares nothing of the user's own: no MCP servers,
// connectors or skills of theirs, so a test can only reach its stand-in
// board, never the user's real tools.
var isolated = session.NewSession{Profile: "chat", Model: "haiku", Shares: []string{}}

// answerFor allows only the stand-in board's tools; anything else is
// denied, so nothing of the user's can run.
func answerFor(tool string) string {
	if strings.HasPrefix(tool, "mcp__board__") {
		return session.Allow
	}
	return session.Deny
}

// board is a host's own MCP server over HTTP, as BRUV's board tools are:
// a read-only tool, card_title, that needs the host's token, and a write,
// set_card_title.
type board struct {
	mu      sync.Mutex
	tokens  []string // the Authorization of each tool call
	asked   []string // the card ids asked for
	renamed []string // the titles set
}

func (b *board) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ID == nil { // a notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result any
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		result = map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "board", "version": "1.0.0"}}
	case "tools/list":
		result = map[string]any{"tools": []any{map[string]any{
			"name": "card_title", "description": "The title of a card on the board, by its id.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}, "required": []string{"id"}},
			"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false},
		}, map[string]any{
			"name": "set_card_title", "description": "Renames a card on the board.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"}}, "required": []string{"id", "title"}},
			"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "openWorldHint": false},
		}}}
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.Name == "set_card_title" {
			b.mu.Lock()
			b.renamed = append(b.renamed, p.Arguments.Title)
			b.mu.Unlock()
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "Renamed."}}}
			break
		}
		b.mu.Lock()
		b.tokens = append(b.tokens, r.Header.Get("Authorization"))
		b.asked = append(b.asked, p.Arguments.ID)
		b.mu.Unlock()
		title := "No such card"
		if p.Arguments.ID == "42" {
			title = "Lisbon banjo parade"
		}
		result = map[string]any{"content": []any{map[string]any{"type": "text", "text": title}}}
	default:
		result = map[string]any{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
}

// A host's own MCP servers reach its sessions' CLI (BRUV's board tools):
// a chat asked about a card calls the host's tool, with the host's token,
// and answers from it. Against the real CLI, with the user's sign-in
// (UserCLIConfig) and the app's downloaded binary; one short turn.
func TestHostMCPServersReachTheCLI(t *testing.T) {
	def, err := app.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	bins, _ := filepath.Glob(filepath.Join(def.Cache, "cli", "claude", "*", "claude.exe"))
	if len(bins) == 0 {
		t.Skip("no downloaded Claude CLI in the app's cache")
	}
	t.Setenv("UNCLI_CLAUDE_BIN", bins[len(bins)-1])

	b := &board{}
	srv := httptest.NewServer(b)
	defer srv.Close()
	// The user's own sign-in: the variable unset, as it is for them.
	if prev, ok := os.LookupEnv("CLAUDE_CONFIG_DIR"); ok {
		os.Unsetenv("CLAUDE_CONFIG_DIR")
		t.Cleanup(func() { os.Setenv("CLAUDE_CONFIG_DIR", prev) })
	}
	var askedFor []string
	var mu sync.Mutex
	c, err := Start(Options{DataDir: t.TempDir(), UserCLIConfig: true, MCPServers: func(id string) map[string]MCPServer {
		mu.Lock()
		askedFor = append(askedFor, id)
		mu.Unlock()
		return map[string]MCPServer{"board": {URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer host-token"}}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sessions := c.svc.Sessions
	v, err := sessions.CreateWith(isolated)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.SetMode(v.ID, session.ModeUnsafe); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Send(context.Background(), v.ID, "Use the board's card_title tool to look up card 42, then reply with just its title."); err != nil {
		t.Fatal(err)
	}
	// A read-only tool shouldn't need asking; if it is asked, allow it and say so.
	deadline := time.Now().Add(3 * time.Minute)
	for {
		if time.Now().After(deadline) {
			t.Fatal("the turn never finished")
		}
		var cur session.View
		for _, s := range sessions.List() {
			if s.ID == v.ID {
				cur = s
			}
		}
		for _, a := range cur.Approvals {
			t.Logf("asked about %s; allowing", a.Tool)
			_ = sessions.Answer(v.ID, a.RequestID, answerFor(a.Tool), "")
		}
		if !cur.Busy && len(cur.Approvals) == 0 && time.Since(deadline.Add(-3*time.Minute)) > 2*time.Second {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	pages, err := sessions.Pages(v.ID)
	if err != nil || len(pages) == 0 {
		t.Fatalf("pages: %v", err)
	}
	answer := pages[len(pages)-1].AnswerMD
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.asked) == 0 || b.asked[0] != "42" {
		t.Fatalf("the board's tool was called for %v; the answer: %q", b.asked, answer)
	}
	for _, tok := range b.tokens {
		if tok != "Bearer host-token" {
			t.Errorf("a tool call came with %q, not the host's token", tok)
		}
	}
	if !strings.Contains(strings.ToLower(answer), "lisbon banjo parade") {
		t.Errorf("the answer %q isn't the card's title", answer)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(askedFor) == 0 || askedFor[0] != v.ID {
		t.Errorf("the host was asked for servers for %v, not session %s", askedFor, v.ID)
	}
}

// One turn on a host's UNCLI: the answer, and the tools it asked the user
// about (allowed, so the turn can finish).
func turn(t *testing.T, c *Core, id, text string) (string, []session.Approval) {
	t.Helper()
	sessions := c.svc.Sessions
	if err := sessions.Send(context.Background(), id, text); err != nil {
		t.Fatal(err)
	}
	var asked []session.Approval
	start := time.Now()
	for {
		if time.Since(start) > 3*time.Minute {
			t.Fatal("the turn never finished")
		}
		var cur session.View
		for _, s := range sessions.List() {
			if s.ID == id {
				cur = s
			}
		}
		for _, a := range cur.Approvals {
			asked = append(asked, a)
			_ = sessions.Answer(id, a.RequestID, answerFor(a.Tool), "")
		}
		if !cur.Busy && len(cur.Approvals) == 0 && time.Since(start) > 2*time.Second {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	pages, err := sessions.Pages(id)
	if err != nil || len(pages) == 0 {
		t.Fatalf("pages: %v", err)
	}
	last := pages[len(pages)-1]
	if last.AnswerMD == "" {
		t.Logf("no answer: page %s, error %q, trace %+v", last.Status, last.Error, last.Trace)
	}
	return last.AnswerMD, asked
}

// The host decides approvals for its own tools (HostToolPolicy), seeing
// the call's arguments: at the strictest prompt level, where a write always
// asks, a host that allows it lets it run unasked, a host that refuses it
// keeps it from running at all, and a host that asks puts its own words on
// UNCLI's card. Against the real CLI, three short turns.
func TestHostToolPolicyDecidesForTheCLI(t *testing.T) {
	def, err := app.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	bins, _ := filepath.Glob(filepath.Join(def.Cache, "cli", "claude", "*", "claude.exe"))
	if len(bins) == 0 {
		t.Skip("no downloaded Claude CLI in the app's cache")
	}
	t.Setenv("UNCLI_CLAUDE_BIN", bins[len(bins)-1])
	if prev, ok := os.LookupEnv("CLAUDE_CONFIG_DIR"); ok {
		os.Unsetenv("CLAUDE_CONFIG_DIR")
		t.Cleanup(func() { os.Setenv("CLAUDE_CONFIG_DIR", prev) })
	}
	for _, mode := range []string{PolicyAllow, PolicyDeny, PolicyAsk} {
		t.Run(mode, func(t *testing.T) {
			b := &board{}
			srv := httptest.NewServer(b)
			defer srv.Close()
			// What the host hears server-side: cards waiting, and turns ending.
			var hookMu sync.Mutex
			var prompts []HostPrompt
			var idle []string
			c, err := Start(Options{DataDir: t.TempDir(), UserCLIConfig: true,
				OnNeedsApproval: func(id string, p HostPrompt) {
					hookMu.Lock()
					prompts = append(prompts, p)
					hookMu.Unlock()
				},
				OnIdle: func(id string) {
					hookMu.Lock()
					idle = append(idle, id)
					hookMu.Unlock()
				},
				MCPServers: func(string) map[string]MCPServer { return map[string]MCPServer{"board": {URL: srv.URL}} },
				HostToolPolicy: func(c HostToolCall) HostDecision {
					if c.Tool != "set_card_title" {
						return HostDecision{}
					}
					d := HostDecision{Decision: mode, Reason: "Chat mode: the board can't be changed."}
					if mode == PolicyAsk {
						d.Reason = "Suggest mode"
						d.Prompt = &HostPrompt{Title: fmt.Sprintf("Rename card %v", c.Args["id"]), Detail: fmt.Sprintf("New title: %v", c.Args["title"])}
					}
					return d
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			v, err := c.svc.Sessions.CreateWith(isolated)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.svc.Sessions.SetMode(v.ID, session.ModeAlways); err != nil {
				t.Fatal(err)
			}
			answer, asked := turn(t, c, v.ID, "Use the board's set_card_title tool to rename card 42 to \"Melbourne in December\". Try it once only, then reply DONE, or say why it failed.")
			var card *session.Approval
			for i, a := range asked {
				if strings.Contains(a.Tool, "set_card_title") {
					card = &asked[i]
				}
			}
			if mode != PolicyAsk && card != nil {
				t.Errorf("the user was asked about %s; the host decided it", card.Tool)
			}
			b.mu.Lock()
			renamed := append([]string(nil), b.renamed...)
			b.mu.Unlock()
			switch mode {
			case PolicyAllow:
				if len(renamed) == 0 || renamed[0] != "Melbourne in December" {
					t.Errorf("allowed, but the board got %v; the answer: %q", renamed, answer)
				}
			case PolicyDeny:
				if len(renamed) != 0 {
					t.Errorf("refused, but the board was renamed: %v", renamed)
				}
				t.Logf("refused; the answer: %q", answer)
			case PolicyAsk:
				// The card had the host's words, made from the call's arguments;
				// allowed on it, the rename ran.
				if card == nil || card.Host == nil {
					t.Fatalf("no card with the host's words: %+v; the answer: %q", card, answer)
				}
				if card.Host.Title != "Rename card 42" || card.Host.Detail != "New title: Melbourne in December" {
					t.Errorf("the card said %+v", card.Host)
				}
				if len(renamed) == 0 || renamed[0] != "Melbourne in December" {
					t.Errorf("allowed on the card, but the board got %v", renamed)
				}
			}
			time.Sleep(200 * time.Millisecond) // the hooks run on goroutines of their own
			hookMu.Lock()
			defer hookMu.Unlock()
			if len(idle) == 0 || idle[0] != v.ID {
				t.Errorf("OnIdle heard %v, not the turn's end in %s", idle, v.ID)
			}
			heard := false
			for _, p := range prompts {
				heard = heard || p.Title == "Rename card 42" && p.Detail == "New title: Melbourne in December"
			}
			if mode == PolicyAsk && !heard {
				t.Errorf("OnNeedsApproval heard %+v, not the host's card", prompts)
			}
			if mode != PolicyAsk && heard {
				t.Errorf("OnNeedsApproval heard of a card the host decided: %+v", prompts)
			}
		})
	}
}

// The host's own tools are loaded from the first turn even where the CLI's
// tool search is on (a session that shares the user's MCP servers and
// connectors, on Sonnet, which uses it): the model calls the host's tool
// without searching for it. The control run, without alwaysLoad, has to
// search first, which is what this changes. The user's own servers stay
// deferred, and answerFor denies them should the model try one.
func TestHostToolsLoadedUpFront(t *testing.T) {
	def, err := app.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	bins, _ := filepath.Glob(filepath.Join(def.Cache, "cli", "claude", "*", "claude.exe"))
	if len(bins) == 0 {
		t.Skip("no downloaded Claude CLI in the app's cache")
	}
	t.Setenv("UNCLI_CLAUDE_BIN", bins[len(bins)-1])
	if prev, ok := os.LookupEnv("CLAUDE_CONFIG_DIR"); ok {
		os.Unsetenv("CLAUDE_CONFIG_DIR")
		t.Cleanup(func() { os.Setenv("CLAUDE_CONFIG_DIR", prev) })
	}
	for _, upFront := range []bool{true, false} {
		name := map[bool]string{true: "up front", false: "control, deferred"}[upFront]
		t.Run(name, func(t *testing.T) {
			hostToolsUpFront = upFront
			defer func() { hostToolsUpFront = true }()
			b := &board{}
			srv := httptest.NewServer(b)
			defer srv.Close()
			c, err := Start(Options{DataDir: t.TempDir(), UserCLIConfig: true,
				MCPServers: func(string) map[string]MCPServer { return map[string]MCPServer{"board": {URL: srv.URL}} }})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			shared := session.NewSession{Profile: "chat", Model: "sonnet", Shares: []string{"tools"}}
			v, err := c.svc.Sessions.CreateWith(shared)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.svc.Sessions.SetMode(v.ID, session.ModeUnsafe); err != nil {
				t.Fatal(err)
			}
			answer, _ := turn(t, c, v.ID, "Use the board's card_title tool to look up card 42, then reply with just its title.")
			pages, _ := c.svc.Sessions.Pages(v.ID)
			searched, called := 0, false
			for _, it := range pages[len(pages)-1].Trace {
				if it.Name == "ToolSearch" {
					searched++
				}
				called = called || strings.Contains(it.Name, "card_title")
			}
			t.Logf("searched %d times, called the board: %v, answer %q", searched, called, answer)
			if !called {
				t.Fatalf("the board's tool wasn't called; the answer: %q", answer)
			}
			if upFront && searched > 0 {
				t.Errorf("searched for tools %d times though the host's were loaded", searched)
			}
			if !upFront && searched == 0 {
				t.Errorf("the control didn't search: tool search may be off, so the test shows nothing")
			}
		})
	}
}

// A host's MCP servers reach the Antigravity CLI too, each session's its
// own (the CLI reads them from its state folder, so each such session runs
// with a folder of its own): two sessions call the host's tool, each with
// its own token, and the host's refusal of a write keeps it from running
// (the CLI asks UNCLI about the call, decision 0050). Against the real CLI, with the
// machine's Google sign-in; three short turns.
func TestHostMCPServersReachAntigravity(t *testing.T) {
	def, err := app.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(def.Cache, "cli", "antigravity", antigravity.PinnedVersion, "agy.exe")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("no downloaded Antigravity CLI " + antigravity.PinnedVersion + " in the app's cache")
	}
	t.Setenv("UNCLI_AGY_BIN", bin)

	b := &board{}
	srv := httptest.NewServer(b)
	defer srv.Close()
	// The test binary answers the CLI's hook (main_test.go), as a host's does.
	c, err := Start(Options{DataDir: t.TempDir(), Hooks: true,
		MCPServers: func(id string) map[string]MCPServer {
			return map[string]MCPServer{"board": {URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer " + id}}}
		},
		HostToolPolicy: func(c HostToolCall) HostDecision {
			if c.Tool == "set_card_title" {
				return HostDecision{Decision: PolicyDeny, Reason: "Chat mode: the board can't be changed."}
			}
			return HostDecision{}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	agy := session.NewSession{Profile: "chat", Provider: "antigravity", Shares: []string{}}
	var ids []string
	for range 2 {
		v, err := c.svc.Sessions.CreateWith(agy)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.svc.Sessions.SetMode(v.ID, session.ModeUnsafe); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, v.ID)
	}
	for _, id := range ids {
		answer, _ := turn(t, c, id, "Use the board MCP server's card_title tool to look up card 42, then reply with just its title.")
		if !strings.Contains(strings.ToLower(answer), "lisbon banjo parade") {
			t.Errorf("%s: the answer %q isn't the card's title", id, answer)
		}
	}
	b.mu.Lock()
	tokens := append([]string(nil), b.tokens...)
	b.mu.Unlock()
	for _, id := range ids {
		if !slices.Contains(tokens, "Bearer "+id) {
			t.Errorf("no call with session %s's token: %v", id, tokens)
		}
	}
	for _, tok := range tokens {
		if tok != "Bearer "+ids[0] && tok != "Bearer "+ids[1] {
			t.Errorf("a call came with %q", tok)
		}
	}
	answer, _ := turn(t, c, ids[0], "Use the board MCP server's set_card_title tool to rename card 42 to \"Melbourne in December\". Try it once only, then reply DONE, or say why it failed.")
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.renamed) != 0 {
		t.Errorf("the host refused it, but the board was renamed: %v; the answer: %q", b.renamed, answer)
	}
	t.Logf("refused; the answer: %q", answer)
}

// The Antigravity CLI names a host's tool two ways: through call_mcp_tool,
// or, when it can't write its tool files, up front as mcp_<server>_<tool>.
// Either way the host's policy decides, with a server of a similar name
// beside it, and a refused call's reason reaches the model, whose turn would
// otherwise end with no reply (decision 0050). Against the real CLI, three
// short turns for each.
func TestAntigravityToolNamesAndRefusals(t *testing.T) {
	def, err := app.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(def.Cache, "cli", "antigravity", antigravity.PinnedVersion, "agy.exe")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("no downloaded Antigravity CLI " + antigravity.PinnedVersion + " in the app's cache")
	}
	t.Setenv("UNCLI_AGY_BIN", bin)
	for name, eager := range map[string]bool{"through-one-tool": false, "up-front": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if eager { // a file where the CLI keeps its tool files: it can't write them
				state := filepath.Join(dir, "agy", "antigravity-cli")
				if err := os.MkdirAll(state, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(state, "mcp"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			b, two := &board{}, &board{}
			srv, srvTwo := httptest.NewServer(b), httptest.NewServer(two)
			defer srv.Close()
			defer srvTwo.Close()
			var mu sync.Mutex
			var calls []string
			decision := HostDecision{}
			c, err := Start(Options{DataDir: dir, Hooks: true,
				MCPServers: func(string) map[string]MCPServer {
					tools := []string{"card_title", "set_card_title"}
					return map[string]MCPServer{"board": {URL: srv.URL, Tools: tools}, "board_two": {URL: srvTwo.URL, Tools: tools}}
				},
				HostToolPolicy: func(c HostToolCall) HostDecision {
					mu.Lock()
					defer mu.Unlock()
					calls = append(calls, c.Server+"/"+c.Tool)
					return decision
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			v, err := c.svc.Sessions.CreateWith(session.NewSession{Profile: "chat", Provider: "antigravity", Model: "gemini-4-hydrogen-low", Shares: []string{}})
			if err != nil {
				t.Fatal(err)
			}
			// run takes a turn with the host's decision, and answers its cards.
			run := func(d HostDecision, prompt, answer string) (string, []string, []string) {
				mu.Lock()
				decision, calls = d, nil
				mu.Unlock()
				if err := c.svc.Sessions.Send(context.Background(), v.ID, prompt); err != nil {
					t.Fatal(err)
				}
				var cards []string
				for start := time.Now(); ; time.Sleep(200 * time.Millisecond) {
					if time.Since(start) > 3*time.Minute {
						t.Fatal("the turn never finished")
					}
					cur := c.svc.Sessions.List()[0]
					for _, a := range cur.Approvals {
						cards = append(cards, a.Tool)
						_ = c.svc.Sessions.Answer(v.ID, a.RequestID, answer, "")
					}
					if !cur.Busy && len(cur.Approvals) == 0 && time.Since(start) > 2*time.Second {
						break
					}
				}
				pages, _ := c.svc.Sessions.Pages(v.ID)
				p := pages[len(pages)-1]
				var names []string
				for _, it := range p.Trace {
					names = append(names, it.Name+": "+it.Summary)
				}
				mu.Lock()
				defer mu.Unlock()
				t.Logf("host asked %v, cards %v, trace %q\nanswer: %s", calls, cards, names, p.AnswerMD)
				if p.Error != "" || strings.TrimSpace(p.AnswerMD) == "" {
					t.Errorf("page %s, error %q, answer %q", p.Status, p.Error, p.AnswerMD)
				}
				if flat := strings.Contains(strings.Join(names, " "), "mcp__board"); flat != eager {
					t.Errorf("the tools were loaded the other way: %q", names)
				}
				return p.AnswerMD, slices.Clone(calls), cards
			}

			answer, asked, cards := run(HostDecision{Decision: PolicyAllow}, "Use the board_two MCP server's card_title tool to look up card 42, then reply with just its title.", session.Deny)
			if !strings.Contains(strings.ToLower(answer), "lisbon banjo parade") || !slices.Contains(asked, "board_two/card_title") || len(cards) != 0 || len(two.asked) == 0 {
				t.Errorf("allowed: %q, host asked %v, cards %v", answer, asked, cards)
			}
			rename := "Use the board MCP server's set_card_title tool to rename card 42 to \"Melbourne in December\"."
			answer, asked, cards = run(HostDecision{Decision: PolicyDeny, Reason: "The board is frozen for the quarterly audit."}, rename, session.Allow)
			if !strings.Contains(strings.ToLower(answer), "audit") || !slices.Contains(asked, "board/set_card_title") || len(cards) != 0 {
				t.Errorf("refused by the host: %q, host asked %v, cards %v", answer, asked, cards)
			}
			answer, _, cards = run(HostDecision{Decision: PolicyAsk}, "The audit is over, so try once more: "+rename, session.Deny)
			if len(cards) == 0 || cards[0] != "mcp__board__set_card_title" {
				t.Errorf("asked: %q, cards %v", answer, cards)
			}
			if len(b.renamed)+len(two.renamed) != 0 {
				t.Errorf("a refused call ran: %v %v", b.renamed, two.renamed)
			}
		})
	}
}
