package session

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/harvey-withington/uncli/app/internal/artifacts"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/mcpauth"
	"github.com/harvey-withington/uncli/app/internal/oauthcatch"
	"github.com/harvey-withington/uncli/app/internal/profile"
	"github.com/harvey-withington/uncli/app/internal/store"
)

type Session struct {
	uncommitted uncommitted // the repository's changed files (uncommitted.go)

	m *Manager

	mu    sync.Mutex
	rec   store.Session
	state State
	task  *taskRun // it's a host's task, not a chat (task.go); set once, at creation
	// limits are the limits on the CLI's own tools (limits.go), as asked when
	// the CLI was last started or sent a turn.
	limits []string
	ranOn  string // the model the CLI last said it runs
	// changesPage and changes: how much of the page's changes is recorded
	// so far (changes.go).
	changesPage string
	changes     changeBudget
	err         string
	authErr     string // the last error that was the CLI's sign-in (View.SignInFailed while it's err)

	// The running process. gen increases on every spawn and deliberate
	// kill, so output from an old process is ignored.
	gen        int
	proc       core.Proc
	cancel     context.CancelFunc
	procEffort string
	procCache  string  // the PromptCache the process was launched with
	procApps   bool    // the process was launched offering MCP servers' views (views.go)
	procShares string  // what the running CLI was given of the user's own (sharesKey)
	lastCost   float64 // the CLI's running cost total on this process
	// The profile's permission mode, and the one the running CLI is in
	// (they differ in Read-only; approvals.go).
	profileMode, cliMode string
	// What the model was last told about where it runs (place.go), and
	// what it's told with the turn being sent.
	toldPlace, placeBrief string

	commands []core.CommandInfo // the slash commands its CLI reported (slash.go); nil until it has

	// MCP servers (mcp.go): what the CLI last said about them, sign-ins
	// waiting for the browser, the last failure by server, answers being
	// waited for, servers whose status is being watched (until when),
	// redirects being caught, and reconnects whose failure isn't shown.
	mcp        []core.MCPServer
	mcpSigning map[string]bool
	mcpSite    map[string]bool
	mcpErrors  map[string]string
	mcpAnswers map[string]chan core.MCPAuth
	mcpWatch   map[string]time.Time
	mcpTicking bool
	mcpCatch   map[string]*oauthcatch.Catcher
	mcpQuiet   map[string]bool
	// Sign-ins started on another device (mcpreturn.go): the OAuth state its
	// browser comes back with, or that the user must paste the address.
	mcpReturn    map[string]string
	mcpPasteBack map[string]bool
	mcpOffSent   map[string]core.Proc     // servers kept off (mcpoff.go), by the run of the CLI told
	mcpFlows     map[string]*mcpauth.Flow // UNCLI's own sign-ins waiting for the browser (ownauth.go)
	mcpURLs      map[string]string        // the servers UNCLI asks itself, by name: their addresses (ownauth.go)
	procSpec     core.LaunchSpec          // what the running CLI was started with
	procAd       core.Adapter             // its adapter: its container's own there (guest.go)
	ownListed    time.Time                // when UNCLI last asked the servers itself (ownauth.go)

	queued    *Queued // a message waiting for the answer to end (queue.go)
	queueHeld bool    // the last turn didn't finish: it waits for the user

	page         *store.Page // the open page, nil when idle
	closed       *store.Page // the page closed last
	evN          int         // events logged on the open page
	spoke        bool        // the CLI has said something about the open turn (silence.go)
	runningTools int
	notice       string                // last notice on the open page, used if the answer is empty
	pendingModel string                // set_model waiting for the turn to end
	hostMCP      map[string]hostServer // the embedding host's own MCP servers, by name (hostmcp.go)
	replacedMCP  map[string]string     // the user's MCP servers the host's replace, by name: why (hostmcp.go)
	// planned: the CLI asked to approve a plan on the open page; userMarked:
	// the user bookmarked or unbookmarked it while it was open. Both are
	// for Smart Bookmark as the page closes (smartBookmarkLocked).
	planned    bool
	userMarked bool
	finalAt    int // where the open page's last text block starts in its answer
	// earlyMarks are answers' marks for tool uses the trace doesn't have
	// yet, by tool use id (markTraceLocked).
	earlyMarks   map[string][]func(*store.TraceItem)
	interrupting *time.Timer
	lastMods     []string // modifiers sent with the previous turn
	lastSeq      int
	lastAt       int64         // when the newest page started: the last message (View.LastMessageAt)
	pending      []Approval    // tool uses waiting for the user's answer
	elicits      []Elicitation // MCP servers' requests waiting for the user (elicitation.go)
	files        *turnFiles    // what the open page's turn needs to find the files it changed (files.go)
	// background is what runs in the background now (sub-agents, shells).
	// When one finishes the CLI may carry on by itself, in a turn of its own.
	background []core.BackgroundTask
	// Unattended: anything that would wait for the user is declined
	// (approvals.go). In memory only, so it's off after a restart.
	unattended bool
	// What the model was last told about the modes (modeDirectives); an
	// empty toldMode restates the prompt level on the next turn.
	toldUnattended bool
	toldMode       string
	// The profile's allowlist, applied by UNCLI when the CLI routes its
	// prompts here (allowlist.go), and the MCP servers' word on their tools.
	allowlist []allowEntry
	// The shell's dialect and the folder it is in (Claude's cd persists
	// between commands), as far as UNCLI can follow; empty: the session folder.
	shellDialect, shellCwd string
	hints                  map[string]core.ToolHint
	// Hook approvals (hooks.go): the hooks waiting for an answer, by
	// request, the running process's registration with the hook server, and
	// the instructions its hook gives the model before each call.
	// The running process's driver, when its adapter has one (driver.go).
	driver    core.Driver
	hookWaits map[string]chan hookReply
	// Requests for MCP servers' views waiting for the CLI's answer, and
	// what views asked to tell the model with the next turn (views.go).
	viewAnswers  map[string]chan core.ControlAnswer
	viewContext  map[string]viewContext
	viewCalls    map[string]int // views' calls waiting for the CLI, by its tool name
	unhook       func()
	instructions string
}

// unlogged are events kept out of the event log: status, not the page's
// content. The CLI's MCP status reply carries each server's config, request
// headers (tokens) included, and comes every second while a sign-in waits.
var unlogged = map[core.EventKind]bool{core.EvToolHints: true, core.EvMCPServers: true, core.EvMCPAuth: true, core.EvControlAnswer: true}

// ad is the adapter of the session's provider.
func (s *Session) ad() core.Adapter { return s.m.adapterOf(s.rec) }

func newSession(m *Manager, rec store.Session) *Session {
	s := &Session{m: m, rec: rec, state: Idle,
		mcpSigning: map[string]bool{}, mcpSite: map[string]bool{}, mcpErrors: map[string]string{}, mcpAnswers: map[string]chan core.MCPAuth{},
		mcpWatch: map[string]time.Time{}, mcpCatch: map[string]*oauthcatch.Catcher{}, mcpQuiet: map[string]bool{}, mcpOffSent: map[string]core.Proc{}, mcpFlows: map[string]*mcpauth.Flow{},
		mcpReturn: map[string]string{}, mcpPasteBack: map[string]bool{}}
	s.toldLocked()
	if pages, err := m.d.Store.ListPages(rec.ID); err == nil && len(pages) > 0 {
		last := pages[len(pages)-1]
		s.lastMods, s.lastSeq, s.lastAt = last.Modifiers, last.Seq, last.StartedAt
		// A restored conversation may hold notices from older versions (the
		// read-only mode) or an earlier level: restate the level once.
		s.toldMode = ""
	}
	return s
}

func (s *Session) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.viewLocked()
}

func (s *Session) viewLocked() View {
	v := View{Session: s.rec, State: s.state, Running: s.proc != nil, Busy: s.page != nil, Error: s.err, SignInFailed: s.err != "" && s.err == s.authErr,
		Approvals: append([]Approval{}, s.pending...), Elicitations: append([]Elicitation{}, s.elicits...), Unattended: s.unattended, Background: append([]core.BackgroundTask{}, s.background...),
		Shares: s.sharesLocked(), Shareable: s.m.shareable(s.rec, s.ad().Capabilities()), MCP: s.mcpViewLocked(), Queued: s.queuedViewLocked(), LastMessageAt: s.lastAt}
	if h, ok := s.m.git.Head(s.rec.Workdir); ok {
		h.Changed, h.Files = s.uncommitted.n, s.uncommitted.files
		v.Git = &h
	}
	if v.Folders == nil { // the UI gets a list, never null
		v.Folders = []store.Folder{}
	}
	return v
}

func (s *Session) changed() { s.sink().SessionChanged(s.viewLocked()) }

func (s *Session) setState(st State) {
	if s.state != st {
		s.state = st
		s.changed()
	}
}

func (s *Session) savePage() {
	if s.page == nil {
		return
	}
	// The UI gets lists, never null.
	if s.page.Trace == nil {
		s.page.Trace = []store.TraceItem{}
	}
	if s.page.TouchedFiles == nil {
		s.page.TouchedFiles = []store.TouchedFile{}
	}
	if s.page.Modifiers == nil {
		s.page.Modifiers = []string{}
	}
	if s.page.Attachments == nil {
		s.page.Attachments = []store.PageAttachment{}
	}
	if s.page.Artifacts == nil {
		s.page.Artifacts = []store.ArtifactVersion{}
	}
	s.lastAt = max(s.lastAt, s.page.StartedAt)
	if s.task != nil {
		return // kept nowhere
	}
	if err := s.m.d.Store.SavePage(s.page); err != nil {
		s.err = "Could not save the page: " + err.Error()
	}
	s.sink().PageChanged(*s.page)
}

// spawn starts the CLI for this session, resuming its conversation when
// there is one. Caller holds s.mu.
func (s *Session) spawn(ctx context.Context, spec core.LaunchSpec) error {
	cli, err := s.cliLocked(ctx, s.ad())
	if err != nil {
		return err
	}
	ad, rt := cli.Adapter, cli.Runtime
	spec.Session = s.rec.ID
	if s.rec.ProviderSID != "" {
		spec.ResumeID = s.rec.ProviderSID
	} else {
		spec.SessionID = s.rec.ID
	}
	// The user's MCP servers and connectors are this machine's: a session
	// in a container gets what its container profile shares.
	if s.contained() {
		spec.ShareMCP, spec.ShareConnectors, spec.ShareSkills = false, false, false
	}
	s.artifactsEnvLocked(&spec, rt)
	if err := s.hookLocked(&spec, ad); err != nil {
		return err
	}
	cmd, err := ad.BuildCommand(cli.Bin, spec)
	if err != nil {
		s.unhookLocked()
		return err
	}
	pctx, cancel := context.WithCancel(context.Background())
	proc, err := s.startLocked(pctx, rt, cmd)
	if err != nil {
		cancel()
		s.unhookLocked()
		return fmt.Errorf("could not start the CLI: %w", err)
	}
	s.gen++
	s.proc, s.cancel, s.procEffort, s.procCache, s.lastCost = proc, cancel, spec.Effort, spec.PromptCache, 0
	s.procApps = spec.MCPApps
	s.procShares = sharesKey(spec)
	s.procSpec = spec
	s.cliMode = spec.PermissionMode
	s.rec.CLIVersion = cli.Version
	s.procAd = ad
	s.state = Starting
	gen := s.gen
	if spec.Workdir == "" {
		spec.Workdir = s.rec.Workdir
	}
	feed := s.feederFor(ad, spec)
	if s.ownAuth() {
		go s.listOwn(spec) // the CLI won't say how its servers are (ownauth.go)
	}
	stderr := &tail{max: 4096, done: make(chan struct{})}
	go func() { _, _ = io.Copy(stderr, proc.Stderr()); close(stderr.done) }()
	go s.read(gen, proc, feed, stderr)
	for _, b := range s.opening(ad) {
		_, _ = proc.Stdin().Write(b)
	}
	s.changed()
	return nil
}

// stopLocked kills the process without reporting its exit. Caller holds s.mu.
func (s *Session) stopLocked() {
	if s.proc == nil {
		return
	}
	s.gen++
	s.unhookLocked()
	_ = s.proc.Kill()
	s.cancel()
	s.proc, s.cancel = nil, nil
	s.pending, s.elicits = nil, nil
	s.background = nil // they ran in the process
	s.failViewsLocked()
}

func (s *Session) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
	if s.page != nil {
		s.closePage("interrupted", "")
	}
}

// Send starts a turn: the text and any attached files.
// launchSpecLocked is what the session's CLI starts with now: its type,
// model, modifiers, what it shares, and how its tool uses come to UNCLI.
// Caller holds s.mu.
func (s *Session) launchSpecLocked() (core.LaunchSpec, error) {
	set := s.m.d.Profiles
	prof, ok := set.Profile(s.rec.ProfileID)
	if !ok {
		return core.LaunchSpec{}, fmt.Errorf("profile %q no longer exists", s.rec.ProfileID)
	}
	s.dropRetiredModelLocked()
	spec := set.Resolve(prof, s.rec.Model, append([]string{}, s.rec.Modifiers...), s.rec.Workdir)
	profile.ApplyShares(&spec, prof, s.sharesLocked())
	// Tool uses the CLI doesn't allow itself come to UNCLI when the CLI
	// can route them (approvals.go); otherwise the CLI denies them. UNCLI
	// then applies the allowlist itself, after the session mode and rules.
	spec.Approvals = s.ad().Capabilities().Approvals
	s.profileMode = spec.PermissionMode
	if spec.Approvals {
		s.allowlist = parseAllowlist(spec.AllowedTools, s.rec.Workdir)
		spec.AllowedTools = nil
		spec.PermissionMode = s.cliModeLocked(spec.PermissionMode)
	}
	if s.m.d.PromptCache != nil {
		spec.PromptCache = s.m.d.PromptCache()
	}
	if err := s.limitLocked(&spec); err != nil {
		return core.LaunchSpec{}, err
	}
	s.taskSpecLocked(&spec)
	s.replacedMCP, s.hostMCP = nil, nil
	spec.MCPApps = s.ad().Capabilities().MCPApps && (s.m.d.MCPApps == nil || s.m.d.MCPApps())
	if s.m.d.HostMCP != nil && (s.task == nil || s.task.HostTools) {
		h := s.m.d.HostMCP(s.rec.ID)
		spec.MCPConfig = append(slices.Clone(spec.MCPConfig), h.Config...)
		spec.MCPTools = h.Tools
		s.hostMCP = map[string]hostServer{}
		for _, name := range h.Names {
			s.hostMCP[name] = hostServer{reconnect: slices.Contains(h.Reconnect, name)}
		}
		s.replacedMCP = replaced(s.ad(), spec, h)
		spec.HideMCP = slices.Sorted(maps.Keys(s.replacedMCP))
	}
	s.ownLaunchLocked(&spec)
	return spec, nil
}

// dropRetiredModelLocked forgets the session's model when its CLI lists
// the account's models and that one isn't among them any more (the
// Antigravity CLI's Gemini 3.8 models went on 2026-12-03, and every turn
// failed with "not recognized as a known model"). The CLI then starts on
// its default, and the toolbar offers the models it has. Caller holds s.mu.
func (s *Session) dropRetiredModelLocked() {
	if s.rec.Model == "" || s.m.d.ListedModels == nil {
		return
	}
	listed := s.m.d.ListedModels(s.ad().ID())
	if len(listed) == 0 || slices.ContainsFunc(listed, func(m core.ModelInfo) bool { return m.Value == s.rec.Model || m.Resolved == s.rec.Model }) {
		return
	}
	s.rec.Model = ""
	_ = s.m.d.Store.UpdateSession(&s.rec)
	s.changed()
}

// warm starts the session's CLI without a turn, so it reports what it
// reports on starting (its slash commands) before the first message.
// Nothing is sent to the model. It does nothing if the CLI is running or
// the session is archived.
func (s *Session) warm(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc != nil || s.page != nil || s.rec.Archived {
		return nil
	}
	spec, err := s.launchSpecLocked()
	if err != nil {
		return err
	}
	return s.spawn(ctx, spec)
}

func (s *Session) Send(ctx context.Context, text string, files []core.Attachment, hostContext string) error {
	text = strings.TrimSpace(text)
	if text == "" && len(files) == 0 {
		return errors.New("nothing to send")
	}
	if err := checkSlash(text, "This session's CLI", s.ad().Capabilities()); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.page != nil {
		return errors.New("this session is still answering; wait or stop it first")
	}
	if s.rec.Archived {
		return errors.New("this session is archived; restore it to continue")
	}
	set := s.m.d.Profiles
	spec, err := s.launchSpecLocked()
	if err != nil {
		return err
	}
	active := append([]string{}, s.rec.Modifiers...)
	caps := s.ad().Capabilities()

	// Effort, the permission mode, what the session shares and the cache
	// lifetime are launch settings, so a change the CLI can't take live
	// respawns with resume.
	if s.proc != nil && (spec.Effort != s.procEffort || spec.PermissionMode != s.cliMode || sharesKey(spec) != s.procShares || spec.PromptCache != s.procCache || spec.MCPApps != s.procApps ||
		!slices.Equal(spec.Limits, s.procSpec.Limits)) {
		s.stopLocked()
	}
	if s.proc == nil {
		if err := s.spawn(ctx, spec); err != nil {
			s.err = err.Error()
			s.state = Errored
			s.changed()
			return err
		}
	}

	extra := append(s.modeDirectives(), s.placeDirectives()...)
	extra = append(extra, s.viewDirectivesLocked()...)
	if d := hostDirective(hostContext); d != "" {
		extra = append(extra, d)
	}
	directives := set.RenderDirectives(s.rec.Model, active, s.lastMods, extra...)
	// Text goes in the message to a CLI that can't take documents; the page
	// still shows the question as typed and the attachment.
	sendText, sendFiles := inlineText(text, files, slices.Contains(caps.Attachments, "text/plain"))
	for _, f := range sendFiles {
		if !caps.Takes(f.MediaType) {
			return fmt.Errorf("this CLI can't take %s as an attachment", f.Name)
		}
	}
	line, err := s.encodeTurn(core.UserTurn{Text: sendText, Directives: directives, Attachments: sendFiles})
	if err != nil {
		return err
	}
	seq, err := s.m.d.Store.NextSeq(s.rec.ID)
	if err != nil {
		return err
	}
	attached := make([]store.PageAttachment, 0, len(files))
	for _, f := range files {
		attached = append(attached, store.PageAttachment{Name: f.Name, Path: f.Path, MediaType: f.MediaType, Size: int64(len(f.Data))})
	}
	s.page = &store.Page{ID: NewID(), SessionID: s.rec.ID, Seq: seq, Question: text, Directives: directives,
		Model: s.rec.Model, Modifiers: active, Status: "open", StartedAt: time.Now().UnixMilli(), Attachments: attached}
	s.evN, s.runningTools, s.notice, s.err = 0, 0, "", ""
	s.files = s.startFilesLocked()
	s.lastMods, s.lastSeq = active, seq
	s.watchSilenceLocked()
	if s.rec.Title == "" {
		if text != "" {
			s.rec.Title = titleFrom(text)
		} else {
			s.rec.Title = titleFrom(files[0].Name)
		}
	}
	_ = s.m.d.Store.UpdateSession(&s.rec)
	s.savePage()
	// No line: the driver sends the turn once the CLI is ready.
	if len(line) > 0 {
		if _, err := s.proc.Stdin().Write(line); err != nil {
			s.closePage("error", "Could not send to the CLI: "+err.Error())
			s.stopLocked()
			return err
		}
	}
	s.toldLocked()
	// Ask again what the MCP servers say about their tools: servers
	// connect after the CLI starts, and the answer comes before the
	// turn's first tool use.
	if caps.ToolHints {
		if b, ok := s.encodeControl(core.Control{Kind: core.CtlToolHints}); ok {
			_, _ = s.proc.Stdin().Write(b)
		}
	}
	if s.state != Starting {
		s.state = Thinking
	}
	s.changed()
	return nil
}

// startFilesLocked starts looking for the files a turn changes: the
// session folder, and the artifacts folder for a type that keeps them.
func (s *Session) startFilesLocked() *turnFiles {
	root := ""
	if prof, ok := s.m.d.Profiles.Profile(s.rec.ProfileID); ok && prof.Artifacts && s.task == nil {
		root = filepath.Join(s.rec.Workdir, artifacts.Folder)
	}
	return startTurnFiles(s.rec.Workdir, root)
}

// continueLocked opens a page for a turn the CLI started by itself: when a
// background task (a sub-agent, a shell) finishes after the turn that
// started it, the CLI carries on with no user message, and its answer
// would otherwise have nowhere to go. The page has no question; Origin
// says the CLI started it. Caller holds s.mu.
func (s *Session) continueLocked() {
	seq, err := s.m.d.Store.NextSeq(s.rec.ID)
	if err != nil {
		return
	}
	s.page = &store.Page{ID: NewID(), SessionID: s.rec.ID, Seq: seq, Origin: OriginCLI, Model: s.rec.Model,
		Modifiers: append([]string{}, s.rec.Modifiers...), Status: "open", StartedAt: time.Now().UnixMilli()}
	s.evN, s.runningTools, s.notice, s.err = 0, 0, "", ""
	s.lastSeq = seq
	s.files = s.startFilesLocked()
	s.savePage()
}

// OriginCLI marks a page whose turn the CLI started by itself.
const OriginCLI = "cli"

func titleFrom(text string) string {
	// A large paste (the composer's <pasted-text> block) is named, not shown.
	text = pastedBlock.ReplaceAllString(text, " [pasted text] ")
	t := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(t) > 60 {
		r := []rune(t)
		t = strings.TrimSpace(string(r[:59])) + "…"
	}
	return t
}

// Interrupt stops the current turn through the control protocol, killing
// the process if the CLI doesn't finish the turn within the grace period.
func (s *Session) Interrupt() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.page == nil || s.proc == nil {
		return nil
	}
	// A tool use waiting for approval holds the turn: answer it first.
	s.denyPendingLocked("The user stopped this turn.")
	s.endElicitsLocked()
	b, ok := s.encodeControl(core.Control{Kind: core.CtlInterrupt})
	if ok {
		if _, err := s.proc.Stdin().Write(b); err == nil {
			page := s.page
			s.interrupting = time.AfterFunc(s.m.InterruptGrace, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.page == page {
					s.stopLocked()
					s.closePage("interrupted", "")
				}
			})
			return nil
		}
	}
	s.stopLocked()
	s.closePage("interrupted", "")
	return nil
}

// Restart stops the session's CLI and starts it again on the same
// conversation: for a CLI that froze, or to pick up what's only read at
// start (a container's mounts). A turn in progress ends as interrupted and
// a tool use waiting for approval is denied. The CLI is asked to end as
// Interrupt and StopIn do (a container's gets a grace period before it's
// killed). An archived session can't be restarted.
func (s *Session) Restart(ctx context.Context) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec.Archived {
		return View{}, errors.New("this session is archived; restore it first")
	}
	if s.page != nil {
		s.denyPendingLocked("The user restarted the session.")
		s.endElicitsLocked()
		s.closePage("interrupted", "")
	}
	s.stopLocked()
	s.err = ""
	spec, err := s.launchSpecLocked()
	if err == nil {
		err = s.spawn(ctx, spec)
	}
	if err != nil {
		s.state = Exited
		s.changed()
		return s.viewLocked(), err
	}
	return s.viewLocked(), nil
}

// SetModel switches model live when the adapter can, otherwise on the
// next spawn. Mid-turn switches wait for the turn to end.
func (s *Session) SetModel(model string) error {
	if model == "" {
		return errors.New("no model")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rec.Model, s.ranOn = model, ""
	if err := s.m.d.Store.UpdateSession(&s.rec); err != nil {
		return err
	}
	if s.proc != nil {
		if s.page != nil {
			s.pendingModel = model
		} else {
			s.applyModelLocked(model)
		}
	}
	s.changed()
	return nil
}

func (s *Session) applyModelLocked(model string) {
	if s.ad().Capabilities().LiveModelSwitch {
		if b, ok := s.encodeControl(core.Control{Kind: core.CtlSetModel, Model: model}); ok {
			if _, err := s.proc.Stdin().Write(b); err == nil {
				return
			}
		}
	}
	s.stopLocked() // respawn with resume on the next turn
}

func (s *Session) ToggleModifier(id string, on bool) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m.d.Profiles.Modifier(id); !ok {
		return View{}, fmt.Errorf("unknown modifier %q", id)
	}
	s.rec.Modifiers = s.m.d.Profiles.Toggle(s.rec.Modifiers, id, on)
	if err := s.m.d.Store.UpdateSession(&s.rec); err != nil {
		return View{}, err
	}
	s.changed()
	return s.viewLocked(), nil
}

func (s *Session) SetSortOrder(order float64) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rec.SortOrder = order
	if err := s.m.d.Store.UpdateSession(&s.rec); err != nil {
		return View{}, err
	}
	s.changed()
	return s.viewLocked(), nil
}

// Archive archives the session or restores it. A session can't be
// archived while it is answering; archiving stops its CLI.
func (s *Session) Archive(on bool) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on && s.page != nil {
		return View{}, errors.New("this session is still answering; wait or stop it first")
	}
	if on {
		s.stopLocked()
		if s.state != Errored {
			s.state = Idle
		}
	}
	s.rec.Archived = on
	if err := s.m.d.Store.UpdateSession(&s.rec); err != nil {
		return View{}, err
	}
	s.changed()
	return s.viewLocked(), nil
}

func (s *Session) Rename(title string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rec.Title = strings.TrimSpace(title)
	if err := s.m.d.Store.UpdateSession(&s.rec); err != nil {
		return View{}, err
	}
	s.changed()
	return s.viewLocked(), nil
}

func (s *Session) markRead() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Unread {
		s.setState(Idle)
	}
}

// closePage finishes the open page. Caller holds s.mu.
// toolDoneLocked reports whether the open page's trace has the tool call
// finished. Caller holds s.mu.
func (s *Session) toolDoneLocked(toolUseID string) bool {
	if s.page == nil || toolUseID == "" {
		return false
	}
	return slices.ContainsFunc(s.page.Trace, func(it store.TraceItem) bool { return it.ID == toolUseID && it.Done })
}

func (s *Session) closePage(status, errText string) {
	if s.interrupting != nil {
		s.interrupting.Stop()
		s.interrupting = nil
	}
	// A request still waiting as the turn ends, with the CLI still running,
	// is a background task's (a foreground turn can't end with one
	// unanswered): the task waits on it still, so it stays, on a page of the
	// turn the CLI carries on with, as one asked after the turn is
	// (askLocked). Dropped, its card went and the task waited for good. One
	// whose tool call has finished isn't waited on, nor any once the
	// process is gone.
	if s.proc == nil {
		s.pending, s.elicits = nil, nil
	}
	s.pending = slices.DeleteFunc(s.pending, func(a Approval) bool { return s.toolDoneLocked(a.ToolUseID) })
	// An accepted link whose call has ended waits on nothing more.
	s.dropElicitsLocked(func(e Elicitation) bool { return e.Waiting && (e.toolUseID == "" || s.toolDoneLocked(e.toolUseID)) })
	waiting := len(s.pending) > 0 || s.askingElicitsLocked()
	s.releaseHooksLocked("The turn has ended.")
	if s.page == nil {
		return
	}
	p := s.page
	p.Status, p.FinishedAt = status, time.Now().UnixMilli()
	if errText != "" {
		p.Error = errText
	}
	for i := range p.Trace {
		if !p.Trace[i].Done {
			p.Trace[i].Done = true
		}
	}
	p.RanOn = s.ranOn
	if p.RanOn == "" {
		p.RanOn = p.Model
	}
	s.smartBookmarkLocked(p)
	s.planned, s.userMarked, s.finalAt, s.earlyMarks = false, false, 0, nil
	s.savePage()
	if t := s.files; t != nil && t.tools {
		go s.finishFiles(t, p)
	}
	s.page, s.runningTools, s.files = nil, 0, nil
	s.closed = p
	switch {
	case status == "error":
		s.err = errText
		s.state = Errored
	case s.m.seen(s.rec.ID):
		s.state = Idle
	default:
		s.state = Unread
	}
	if s.pendingModel != "" && s.proc != nil {
		s.applyModelLocked(s.pendingModel)
	}
	s.pendingModel = ""
	if waiting {
		s.continueLocked()
		s.state = RunningTools
		if s.waitingForUserLocked() {
			s.state = NeedsApproval
		}
	}
	s.queueAfterLocked(status)
	s.task.turnEnded(p)
	_ = s.m.d.Store.PruneEvents(s.rec.ID)
	s.changed()
}

func (s *Session) read(gen int, proc core.Proc, feed feeder, stderr *tail) {
	sc := bufio.NewScanner(proc.Stdout())
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		evs, replies := feed.feed(sc.Bytes())
		for _, ev := range evs {
			s.handle(gen, ev)
		}
		s.writeBack(gen, proc, replies)
	}
	if err := sc.Err(); err != nil {
		// Can't keep reading (a line over 64 MB, say): report it and stop
		// the process so the turn closes instead of hanging.
		s.handle(gen, core.NewEvent(core.EvError, core.ErrorInfo{Message: "Could not read the CLI's output: " + err.Error()}, nil))
		_ = proc.Kill()
	}
	// What the CLI said on stderr explains how it ended: read all of it.
	select {
	case <-stderr.done:
	case <-time.After(2 * time.Second):
	}
	err := proc.Wait()
	code := 0
	var ec interface{ ExitCode() int }
	if errors.As(err, &ec) {
		code = ec.ExitCode()
	}
	s.exited(gen, code, stderr.String())
}

func (s *Session) exited(gen, code int, stderr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen { // killed on purpose
		return
	}
	s.proc, s.background = nil, nil
	s.failViewsLocked()
	s.unhookLocked()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	ev := core.NewEvent(core.EvExited, core.Exited{Code: code, Stderr: stderr}, nil)
	ev.TurnSeq = s.lastSeq
	s.sink().SessionEvent(s.rec.ID, ev)
	if code != 0 && s.lostConversationLocked(stderr) {
		return
	}
	if s.page != nil {
		msg := "The CLI stopped unexpectedly"
		if t := strings.TrimSpace(stderr); t != "" {
			msg += ": " + lastLine(t)
		}
		s.closePage("error", msg)
		return
	}
	if code != 0 {
		s.err = fmt.Sprintf("The CLI exited with code %d", code)
		s.state = Exited
	}
	s.changed()
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// handle applies one parsed event. Called from the reader goroutine.
func (s *Session) handle(gen int, ev core.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen {
		return
	}
	// A turn starting with no page open is the CLI carrying on by itself.
	if ev.Kind == core.EvTurnStarted && s.page == nil && s.proc != nil {
		s.continueLocked()
	}
	turnOpen := s.page != nil
	ev.TurnSeq = s.lastSeq
	if turnOpen {
		ev.TurnSeq = s.page.Seq
	}
	if !unlogged[ev.Kind] && s.task == nil {
		s.evN++
		_ = s.m.d.Store.AppendEvent(s.rec.ID, ev.TurnSeq, s.evN, string(ev.Kind), ev.At, ev.Data, ev.Raw)
	}

	if !setup[ev.Kind] {
		s.spoke = true
	}

	prev := s.state
	switch ev.Kind {
	case core.EvSessionReady:
		r, _ := core.Decode[core.SessionReady](ev)
		if r.ProviderSID != "" && r.ProviderSID != s.rec.ProviderSID {
			s.rec.ProviderSID = r.ProviderSID
			_ = s.m.d.Store.UpdateSession(&s.rec)
		}
		if r.Model != "" {
			s.ranOn = r.Model
		}
		if s.state == Starting && !turnOpen {
			s.state = Idle
		}
	case core.EvAccount:
		// The CLI answered the handshake. Started with no turn (warm), it
		// says nothing more until the first message, so it's ready now.
		if s.state == Starting && !turnOpen {
			s.state = Idle
		}
		// The models list is the first provider's; another's goes to the
		// app, for CLIs that report theirs only here (ACP agents).
		a, _ := core.Decode[core.Account](ev)
		switch ad := s.ad(); {
		case len(a.Models) == 0:
		case ad == s.m.d.Adapter:
			go s.m.setModels(a.Models)
		case s.m.d.ReportedModels != nil:
			go s.m.d.ReportedModels(ad.ID(), a.Models)
		}
		// The MCP servers connect as the CLI starts: watch until none is pending.
		if s.ad().Capabilities().MCPSignIn && s.proc != nil {
			if b, ok := s.encodeControl(core.Control{Kind: core.CtlToolHints}); ok {
				_, _ = s.proc.Stdin().Write(b)
				s.watchLocked("", mcpSettle)
			}
		}
	case core.EvToolHints:
		h, _ := core.Decode[core.ToolHints](ev)
		s.hints = h.Tools
		s.m.prejudge(s.ad().ID(), h.Tools, s.rec.Workdir)
		s.rejudgeLocked()
		s.viewsFromHintsLocked()
	case core.EvControlAnswer:
		a, _ := core.Decode[core.ControlAnswer](ev)
		if ch, ok := s.viewAnswers[a.RequestID]; ok {
			delete(s.viewAnswers, a.RequestID)
			ch <- a
		}
	case core.EvCommands:
		c, _ := core.Decode[core.Commands](ev)
		s.setCommandsLocked(c)
	case core.EvMCPServers:
		l, _ := core.Decode[core.MCPServers](ev)
		s.mcpServersLocked(l.List)
	case core.EvMCPAuth:
		a, _ := core.Decode[core.MCPAuth](ev)
		s.mcpAuthLocked(a)
	case core.EvBackground:
		b, _ := core.Decode[core.BackgroundTasks](ev)
		s.background = b.Tasks
		s.changed()
	case core.EvUsageLimit:
		u, _ := core.Decode[core.UsageLimit](ev)
		go s.m.setUsage(u)
	case core.EvNotice:
		n, _ := core.Decode[core.Notice](ev)
		switch n.Kind {
		case core.NoticeConversationReset:
			s.rec.ProviderSID = "" // the next init carries the new id
			s.notice = "Conversation cleared."
		case core.NoticeCompacted:
			s.notice = "Conversation compacted."
		case core.NoticeCommandOutput:
			if n.Text != "" {
				s.notice = n.Text
			}
		}
	case core.EvTextBlock:
		if turnOpen {
			b, _ := core.Decode[core.TextBlock](ev)
			if s.page.AnswerMD != "" {
				s.page.AnswerMD += "\n\n"
			}
			s.finalAt = len(s.page.AnswerMD)
			s.page.AnswerMD += b.Text
			s.savePage()
		}
	case core.EvToolStarted:
		if turnOpen {
			t, _ := core.Decode[core.ToolStarted](ev)
			if s.task.over(t.ID) {
				go func() { _ = s.Interrupt() }() // it takes s.mu, held here
			}
			s.page.Trace = append(s.page.Trace, store.TraceItem{ID: t.ID, Name: t.Name, Summary: t.Summary, View: s.toolViewLocked(t.Name, t.Input)})
			s.applyMarksLocked()
			s.runningTools++
			if s.files != nil {
				s.files.tools = true
			}
			s.savePage()
		}
	case core.EvToolFinished:
		t, _ := core.Decode[core.ToolFinished](ev)
		if s.dropElicitsLocked(func(e Elicitation) bool { return e.Waiting && e.toolUseID == t.ID }) {
			s.changed() // an accepted link's call is over
		}
		if turnOpen {
			found := false
			for i := range s.page.Trace {
				if it := &s.page.Trace[i]; it.ID == t.ID && !it.Done {
					it.Done, it.OK, it.Output = true, t.OK, t.Output
					if it.View != nil {
						it.View.Result = t.Result
					}
					it.Denied = it.Denied || t.Denied // a denial on its card already marked it
					found = true
					s.runningTools--
				}
			}
			if !found {
				s.page.Trace = append(s.page.Trace, store.TraceItem{ID: t.ID, Name: "tool", Done: true, OK: t.OK, Denied: t.Denied, Output: t.Output})
			}
			s.savePage()
		}
	case core.EvFileTouched:
		if turnOpen {
			f, _ := core.Decode[core.FileTouched](ev)
			var ok bool
			if f.Path, ok = s.hostPath(f.Path); !ok {
				return // a file only the CLI's own system has
			}
			s.page.TouchedFiles = mergeTouched(s.page.TouchedFiles, store.TouchedFile{Path: f.Path, Line: f.Line, How: f.How, Added: f.Added, Removed: f.Removed, Hunks: s.recordChange(f)})
			s.savePage()
		}
	case core.EvApprovalAsked:
		// The user answers it on an approval card, unless a session rule
		// already does (approvals.go).
		a, _ := core.Decode[core.ApprovalAsked](ev)
		if !s.askLocked(a) {
			s.sink().SessionEvent(s.rec.ID, ev)
			return
		}
		s.changed()
	case core.EvElicitationAsked:
		// The user answers it on its card (elicitation.go).
		e, _ := core.Decode[core.ElicitationAsked](ev)
		if !s.askElicitLocked(e) {
			s.sink().SessionEvent(s.rec.ID, ev)
			return
		}
		s.changed()
	case core.EvElicitationDone:
		d, _ := core.Decode[core.ElicitationDone](ev)
		if s.dropElicitsLocked(func(e Elicitation) bool {
			return e.Waiting && e.Server == d.Server && e.elicitationID == d.ElicitationID
		}) {
			s.changed()
		}
	case core.EvRequestWithdrawn:
		// Its card goes, unanswered: the CLI no longer waits on it.
		w, _ := core.Decode[core.RequestWithdrawn](ev)
		dropped := s.dropElicitsLocked(func(e Elicitation) bool { return e.RequestID == w.RequestID })
		if n := len(s.pending); !dropped {
			s.pending = slices.DeleteFunc(s.pending, func(a Approval) bool { return a.RequestID == w.RequestID })
			dropped = len(s.pending) != n
		}
		if dropped {
			s.resumeLocked()
			s.changed()
		}
	case core.EvTurnResult:
		r, _ := core.Decode[core.TurnResult](ev)
		s.finishTurn(r)
		s.sink().SessionEvent(s.rec.ID, ev)
		return
	case core.EvError:
		e, _ := core.Decode[core.ErrorInfo](ev)
		s.err = e.Message
		if e.Code == core.ErrAuthFailed {
			s.authErr = e.Message
		}
		if e.Fatal {
			// The CLI can't go on (it couldn't start a conversation): end it,
			// so the next message starts it afresh, once the user has put
			// right what it said (a sign-in, say).
			s.stopLocked()
			if s.page != nil {
				s.closePage("error", e.Message)
			}
			s.state = Errored
			s.changed()
			s.sink().SessionEvent(s.rec.ID, ev)
			return
		}
	}
	s.state = next(s.state, ev.Kind, s.runningTools, turnOpen)
	if s.waitingForUserLocked() && s.page != nil {
		s.state = NeedsApproval // still waiting on the user, whatever else arrives
	}
	if s.state != prev {
		s.changed()
	}
	s.sink().SessionEvent(s.rec.ID, ev)
}

func (s *Session) finishTurn(r core.TurnResult) {
	if s.page == nil {
		return
	}
	p := s.page
	cost := r.TotalCost
	if r.CostIsTotal {
		cost = r.TotalCost - s.lastCost
		s.lastCost = r.TotalCost
	}
	if cost < 0 {
		cost = 0
	}
	p.InputTokens, p.OutputTokens = r.Usage.InputTokens, r.Usage.OutputTokens
	p.CacheRead, p.CacheWrite = r.Usage.CacheRead, r.Usage.CacheWrite
	p.CostUSD, p.DurationMS = cost, r.DurationMS
	if p.AnswerMD == "" {
		switch {
		case r.Text != "" && !r.IsError:
			p.AnswerMD = r.Text
		case s.notice != "":
			p.AnswerMD = s.notice
		}
	}
	switch {
	case r.Interrupted:
		s.closePage("interrupted", "")
	case r.IsError:
		msg := r.Text
		if msg == "" {
			msg = "The turn failed"
		}
		s.task.failed(r.ErrorCode)
		if r.ErrorCode != "" {
			msg = r.ErrorCode + ": " + msg
		}
		s.closePage("error", msg)
		if r.ErrorCode == core.ErrAuthFailed {
			// The CLI keeps the sign-in it started with, so signing in
			// again only helps a new process: the next message starts one.
			s.stopLocked()
		}
	default:
		s.closePage("done", "")
	}
}

// tail keeps the last max bytes written to it.
type tail struct {
	mu   sync.Mutex
	max  int
	buf  []byte
	done chan struct{} // closed once the stream ends
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// dialect is the command-line dialect the session's shell commands use:
// the last one its CLI ran, else the platform's usual one.
func (s *Session) dialect() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shellDialect != "" {
		return s.shellDialect
	}
	if runtime.GOOS == "windows" && !s.contained() {
		return DialectPowerShell
	}
	return DialectBash
}

// hostContextMax is the most of a host's turn context told to the model:
// what's on its screen, not a document.
const hostContextMax = 8000

// hostDirective is a host's turn context as a directive (decision 0026):
// the embedding app's own words about what the user is looking at, quoted
// as that, so the model weighs it as context and not as the user's ask.
func hostDirective(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if r := []rune(text); len(r) > hostContextMax {
		text = string(r[:hostContextMax]) + "…"
	}
	return "The app this chat is part of says what the user has in front of them now:\n  " + strings.ReplaceAll(text, "\n", "\n  ")
}
