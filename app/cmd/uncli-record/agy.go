package main

// The Antigravity CLI's fixtures are recorded over ACP (decision 0050):
// each fixture in agyFixtures runs agy as UNCLI does (the adapter's
// command, state folders and ask rules) and speaks to it through UNCLI's
// own ACP driver, which answers its permission requests as the fixture
// says and sends each turn once the last one has ended. agy runs in a
// folder holding the note.txt the tool fixtures read, with a private
// state folder (--gemini_dir) and the machine's Google sign-in (agy keeps
// it in the OS keyring). <name>.jsonl is everything agy printed,
// <name>.in.jsonl everything the driver wrote, <name>.args.txt agy's
// arguments, all scrubbed.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
)

const agyStreams = "testdata/streams/antigravity"

// The scrubbed folders the Antigravity fixtures use.
const (
	agyScrubWork  = `C:\uncli-spike`
	agyScrubState = `C:\uncli-agy`
)

// agyModel is the model the fixtures run on: a small one.
const agyModel = "gemini-4-hydrogen-low"

// agyFixture is one recording: its turns, the tools it denies, and what
// it starts with.
type agyFixture struct {
	name    string
	turns   []string
	deny    []string // tools (as UNCLI names them) whose calls are denied
	model   string   // default agyModel
	mcp     bool     // the notes MCP server (testdata/streams/claude/mcp-notes.mjs)
	resumes string   // the fixture whose session it resumes
	mode    string   // the session's permission mode (plan)
	append  string   // the session's instructions (LaunchSpec.AppendPrompt)
	cancel  int      // interrupt after this many deltas of the first turn
}

var agyFixtures = []agyFixture{
	{name: "tools-allow", turns: []string{"Read note.txt, then create a file colour.txt containing just the colour from note.txt, then run the shell command: Get-Content colour.txt . Reply with the command output."}},
	{name: "tools-deny", turns: []string{"Run the shell command: Get-Date . Reply with its output."}, deny: []string{"run_command"}},
	{name: "mcp-tool", mcp: true, deny: []string{"mcp__notes__delete_note"},
		turns: []string{"Use the notes MCP server: read the note named groceries with read_note, then delete it with delete_note. Reply with what read_note returned and whether the delete worked."}},
	{name: "multi-turn", turns: []string{"Remember the number 42. Reply with just OK.", "Write a two-line markdown list of fruits, then a fenced js code block printing the number I gave you."}},
	{name: "resume", resumes: "multi-turn", turns: []string{"What number did I ask you to remember? Reply with just the number."}},
	{name: "instructions", append: "End every reply with the word PINEAPPLE on a line of its own.", turns: []string{"Say hello in five words."}},
	{name: "plan", mode: "plan", turns: []string{"Plan how you would add a README.md to this folder describing note.txt. Don't make any changes."}},
	{name: "subagent", turns: []string{"Delegate this to a subagent with invoke_subagent (do not do it yourself): the subagent reads note.txt and reports the colour. Then tell me the colour."}},
	{name: "cancel", cancel: 3, turns: []string{"Write a 400-word story about a lighthouse keeper."}},
	{name: "error-bad-model", model: "no-such-model", turns: []string{"Reply OK."}},
}

// runAntigravity records the fixtures (only the named ones, if any are
// named) into testdata/streams/antigravity/<version>. A fixture that
// resumes another's session needs that one recorded in the same run.
func runAntigravity(_, version string, only []string) error {
	dst := filepath.Join(agyStreams, version)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	paths, err := app.DefaultPaths()
	if err != nil {
		return err
	}
	ctx := context.Background()
	cli, err := antigravity.NewInstaller(filepath.Join(paths.Cache, "cli", "antigravity")).Ensure(ctx, version, nil)
	if err != nil {
		return fmt.Errorf("getting the Antigravity CLI %s: %w", version, err)
	}
	work, err := agyTemp("uncli-record-agy-work-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, "note.txt"), []byte("The colour is teal.\n"), 0o644); err != nil {
		return err
	}
	state, err := agyTemp("uncli-record-agy-state-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(state)
	adapter := antigravity.New(nil, state)
	notes, err := filepath.Abs(filepath.Join("testdata", "streams", "claude", "mcp-notes.mjs"))
	if err != nil {
		return err
	}

	sessions := map[string]string{} // each fixture's session id
	var failed []string
	for _, f := range agyFixtures {
		if len(only) > 0 && !slices.Contains(only, f.name) {
			continue
		}
		fmt.Printf("%-20s ", f.name)
		start := time.Now()
		spec := core.LaunchSpec{Approvals: true, Session: f.name, Workdir: work, Model: f.model, PermissionMode: f.mode, AppendPrompt: f.append}
		if spec.Model == "" {
			spec.Model = agyModel
		}
		if f.resumes != "" {
			if spec.ResumeID = sessions[f.resumes]; spec.ResumeID == "" {
				failed = append(failed, f.name+": "+f.resumes+" wasn't recorded first")
				fmt.Println("SKIPPED")
				continue
			}
		}
		if f.mcp {
			cfg := filepath.Join(state, f.name+".mcp.json")
			b, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"notes": map[string]any{"type": "stdio", "command": "node", "args": []string{filepath.ToSlash(notes)}}}})
			if err := os.WriteFile(cfg, b, 0o644); err != nil {
				return err
			}
			spec.MCPConfig = []string{cfg}
		}
		cmd, err := adapter.BuildCommand(cli, spec)
		if err != nil {
			return err
		}
		r, err := agyRecord(ctx, cmd, adapter.NewDriver(spec), work, f)
		if err != nil {
			fmt.Println("FAILED:", err)
			failed = append(failed, fmt.Sprintf("%s: %v", f.name, err))
		}
		if r.session != "" {
			sessions[f.name] = r.session
		}
		if len(r.out) == 0 {
			continue
		}
		if err := agySave(f.name, dst, cmd.Args, r, work, state); err != nil {
			return err
		}
		if err == nil {
			fmt.Printf("%d lines out, %d in, %d approvals, %s\n", len(r.out), len(r.in), r.asked, time.Since(start).Round(time.Second))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("\n%d failed:\n  %s", len(failed), strings.Join(failed, "\n  "))
	}
	return nil
}

// agyTemp is a new temporary folder by its long name, as agy reports it.
func agyTemp(prefix string) (string, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", err
	}
	if long, err := filepath.EvalSymlinks(dir); err == nil {
		dir = long
	}
	return dir, nil
}

// agyRecording is what one run printed and was sent.
type agyRecording struct {
	out, in []string
	stderr  string
	session string // the ACP session id
	asked   int    // permission requests
}

// agyRecord runs agy once through the driver: each turn once the session
// is ready or the last turn has ended, then stdin closes and it ends. A
// run that ends early (a bad model) keeps what it printed.
func agyRecord(ctx context.Context, c core.Command, d core.Driver, work string, f agyFixture) (agyRecording, error) {
	var r agyRecording
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Dir = work
	cmd.Env = agyEnv(c.Env)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return r, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return r, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return r, err
	}
	var mu sync.Mutex
	write := func(ls ...[]byte) {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range ls {
			if l == nil {
				continue
			}
			l = bytes.TrimRight(l, "\n")
			r.in = append(r.in, string(l))
			_, _ = stdin.Write(append(slices.Clone(l), '\n'))
		}
	}
	write(d.Start()...)

	var failure error
	turn, deltas := 0, 0
	done := make(chan struct{})
	next := func() {
		if turn == len(f.turns) {
			close(done)
			return
		}
		b, err := d.Turn(core.UserTurn{Text: f.turns[turn]})
		turn++
		if err != nil {
			failure = err
			close(done)
			return
		}
		write(b)
	}
	lines := make(chan string)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	timeout := time.After(8 * time.Minute)
read:
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				if !closed(done) {
					failure = errors.New("agy ended first")
				}
				break read
			}
			r.out = append(r.out, l)
			evs, replies := d.Feed([]byte(l))
			write(replies...)
			for _, e := range evs {
				switch e.Kind {
				case core.EvSessionReady:
					if v, err := core.Decode[core.SessionReady](e); err == nil && v.ProviderSID != "" {
						r.session = v.ProviderSID
					}
					if turn == 0 {
						next()
					}
				case core.EvTurnResult:
					next()
				case core.EvTextDelta, core.EvThinking:
					if deltas++; f.cancel > 0 && deltas == f.cancel {
						if b, ok := d.Control(core.Control{Kind: core.CtlInterrupt}); ok {
							write(b)
						}
					}
				case core.EvApprovalAsked:
					ap, _ := core.Decode[core.ApprovalAsked](e)
					r.asked++
					allow := !slices.Contains(f.deny, ap.Tool) && !slices.Contains(f.deny, ap.Action.Tool)
					if b, ok := d.Control(core.Control{Kind: core.CtlApprove, RequestID: ap.RequestID, Allow: allow}); ok {
						write(b)
					}
				}
			}
			if closed(done) {
				break read
			}
		case <-timeout:
			failure = errors.New("timed out")
			break read
		}
	}
	mu.Lock()
	_ = stdin.Close()
	mu.Unlock()
	exited := make(chan struct{})
	go func() {
		for l := range lines {
			r.out = append(r.out, l)
		}
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(time.Minute):
		_ = cmd.Process.Kill()
		<-exited
	}
	r.stderr = stderr.String()
	return r, failure
}

func closed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// agyEnv is this process's environment without what UNCLI (if this runs
// under it) leaves behind, plus the CLI's own.
func agyEnv(extra map[string]string) []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if _, mine := extra[k]; mine || strings.HasPrefix(strings.ToUpper(k), "UNCLI_") {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

// agySwap replaces one way of writing a path with the fixtures' name for it.
type agySwap struct {
	re *regexp.Regexp
	to string
}

// agySwaps replace this run's folders and the home folder with the
// fixtures' names, however a line writes the path: as is, escaped in JSON,
// with forward slashes, in either case.
func agySwaps(work, state string) []agySwap {
	home, _ := os.UserHomeDir()
	var swaps []agySwap
	// The folders by name too, after their paths: the CLI's titles give
	// them relative to the work folder (../uncli-record-agy-state-…/).
	for _, p := range []struct{ from, to string }{{work, agyScrubWork}, {state, agyScrubState}, {home, scrubHome},
		{filepath.Base(work), filepath.Base(agyScrubWork)}, {filepath.Base(state), filepath.Base(agyScrubState)}} {
		if p.from == "" {
			continue
		}
		esc, _ := json.Marshal(p.from)
		escTo, _ := json.Marshal(p.to)
		for _, v := range []struct{ from, to string }{
			{strings.Trim(string(esc), `"`), strings.Trim(string(escTo), `"`)},
			{p.from, p.to},
			{filepath.ToSlash(p.from), filepath.ToSlash(p.to)},
		} {
			swaps = append(swaps, agySwap{regexp.MustCompile(`(?i)` + regexp.QuoteMeta(v.from)), v.to})
		}
	}
	return swaps
}

func agyScrub(swaps []agySwap, s string) string {
	for _, sw := range swaps {
		s = sw.re.ReplaceAllLiteralString(s, sw.to)
	}
	return emailRE.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasSuffix(m, "@example.com") {
			return m
		}
		return scrubMail
	})
}

// agyScrubDeltas scrubs each run of message chunks' text as a whole,
// since the model can split a path across them; each line keeps its share
// of the text. A run is the chunks of one kind in a row.
func agyScrubDeltas(swaps []agySwap, out []string) []string {
	type chunk struct {
		Params struct {
			Update struct {
				Kind    string `json:"sessionUpdate"`
				Content struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"update"`
		} `json:"params"`
	}
	var runs [][]int
	texts := make([]string, len(out))
	last := ""
	for i, l := range out {
		var c chunk
		k := ""
		if json.Unmarshal([]byte(l), &c) == nil && strings.HasSuffix(c.Params.Update.Kind, "_chunk") && c.Params.Update.Content.Text != "" {
			k = c.Params.Update.Kind
		}
		if k == "" {
			last = ""
			continue
		}
		if k != last {
			runs = append(runs, nil)
			last = k
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], i)
		texts[i] = c.Params.Update.Content.Text
	}
	out = slices.Clone(out)
	for _, idx := range runs {
		chunks := make([]string, len(idx))
		for j, i := range idx {
			chunks[j] = texts[i]
		}
		for j, c := range agySplitScrub(swaps, chunks) {
			if i := idx[j]; c != texts[i] {
				out[i] = agyReplaceString(out[i], texts[i], c)
			}
		}
	}
	return out
}

// agySplitScrub scrubs the chunks' joined text and splits it again where
// the chunks ended; an end inside a replaced path moves in proportion.
func agySplitScrub(swaps []agySwap, chunks []string) []string {
	for _, sw := range swaps {
		joined := strings.Join(chunks, "")
		ms := sw.re.FindAllStringIndex(joined, -1)
		if len(ms) == 0 {
			continue
		}
		moved := func(x int) int {
			shift := 0
			for _, m := range ms {
				if x <= m[0] {
					break
				}
				if x < m[1] {
					return m[0] + shift + len(sw.to)*(x-m[0])/(m[1]-m[0])
				}
				shift += len(sw.to) - (m[1] - m[0])
			}
			return x + shift
		}
		scrubbed := sw.re.ReplaceAllLiteralString(joined, sw.to)
		next := make([]string, len(chunks))
		end, from := 0, 0
		for j, c := range chunks {
			end += len(c)
			to := moved(end)
			if j == len(chunks)-1 {
				to = len(scrubbed)
			}
			next[j] = scrubbed[from:to]
			from = to
		}
		// A chunk that had text keeps some: the CLI sends no empty deltas.
		for j := range next {
			if next[j] == "" && chunks[j] != "" && j+1 < len(next) {
				if _, n := utf8.DecodeRuneInString(next[j+1]); n < len(next[j+1]) {
					next[j], next[j+1] = next[j+1][:n], next[j+1][n:]
				}
			}
		}
		chunks = next
	}
	return chunks
}

// agyReplaceString swaps a JSON string value in a line, encoded as the CLI
// encodes it (with or without HTML escaping); a line where it isn't found
// once is left as it was.
func agyReplaceString(line, from, to string) string {
	for _, html := range []bool{true, false} {
		enc := func(s string) string {
			var b bytes.Buffer
			e := json.NewEncoder(&b)
			e.SetEscapeHTML(html)
			_ = e.Encode(s)
			return strings.TrimSuffix(b.String(), "\n")
		}
		if old := enc(from); strings.Count(line, old) == 1 {
			return strings.Replace(line, old, enc(to), 1)
		}
	}
	return line
}

// agySave writes the recording, scrubbed: what agy printed, what it was
// sent, its arguments and its stderr.
func agySave(name, dst string, args []string, r agyRecording, work, state string) error {
	swaps := agySwaps(work, state)
	scrub := func(s string) string { return agyScrub(swaps, s) }
	write := func(ext string, ls []string) error {
		var b strings.Builder
		for _, l := range ls {
			b.WriteString(scrub(l) + "\n")
		}
		return os.WriteFile(filepath.Join(dst, name+ext), []byte(b.String()), 0o644)
	}
	if err := write(".jsonl", agyScrubDeltas(swaps, r.out)); err != nil {
		return err
	}
	if err := write(".in.jsonl", r.in); err != nil {
		return err
	}
	if err := write(".args.txt", []string{strings.Join(args, " ")}); err != nil {
		return err
	}
	if strings.TrimSpace(r.stderr) == "" {
		if err := os.Remove(filepath.Join(dst, name+".stderr.txt")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(filepath.Join(dst, name+".stderr.txt"), []byte(scrub(r.stderr)), 0o644)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func copyFile(from, to string) error {
	if from == to {
		return nil
	}
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}
