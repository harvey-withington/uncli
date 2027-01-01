// Package session owns session lifecycles: one CLI process per session at
// a time, a reader goroutine feeding the adapter's parser, the activity
// state machine, and page assembly into the store.
package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/artifacts"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/gitinfo"
	"github.com/harvey-withington/uncli/app/internal/profile"
	"github.com/harvey-withington/uncli/app/internal/smartmark"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// BinaryFunc resolves a provider's CLI binary to run and its version.
type BinaryFunc func(ctx context.Context, provider string) (path, version string, err error)

// HookServer gives a CLI process a way to ask UNCLI about tool calls
// (internal/hook): a handler for its calls, and the environment that leads
// its hooks to it.
type HookServer interface {
	Register(h func(ctx context.Context, event string, payload []byte) ([]byte, error)) (env map[string]string, unregister func())
}

// HostServers is a host's own MCP servers for a session (decision 0047):
// Config as --mcp-config values, Names theirs, Reconnect those the user
// may reconnect (nothing else is offered on a host's server), and Replace,
// which says whether one of the user's own servers is replaced by the
// host's, and why: such a server is left out of the session.
type HostServers struct {
	Config    []string
	Names     []string
	Tools     map[string][]string // their tools, for the servers whose host lists them
	Reconnect []string
	Replace   func(core.UserMCPServer) (reason string, replaced bool)
}

type Deps struct {
	Store *store.Store
	// Adapter is the first provider, for sessions that don't name one;
	// Others are the rest. A session uses the one its record names.
	Adapter core.Adapter
	Others  []core.Adapter
	// Hooks carries hook calls for adapters that ask through one
	// (HookApprovals); nil: such sessions can't approve tool calls.
	Hooks   HookServer
	Runtime core.Runtime
	// Runtimes finds the runtime of a session that doesn't run locally, by
	// its runtime id and ref (a container profile), and its own id when it
	// has a copy of that place to itself; nil: local only.
	Runtimes func(id, ref, own string) (core.Runtime, error)
	// Guests runs providers' CLIs in containers (guest.go); nil: a runtime
	// from Runtimes starts the CLI as it's started here.
	Guests     Guests
	Profiles   *profile.Set
	Binary     BinaryFunc
	Sink       Sink
	ScratchDir string // chat sessions get <ScratchDir>/<session id>
	// Artifacts keeps the versions of what session types with artifacts
	// put in their artifacts folder; nil keeps none.
	Artifacts *artifacts.Store
	// Judge asks the app's decision model about commands UNCLI doesn't
	// recognise, and Unknown says what the user wants done with them
	// (UnknownModel, UnknownInside, UnknownAsk). DeciderKey names the
	// current decision model (core.DeciderInfo.Key), so answers cached from
	// another one are asked again. Any may be nil.
	Judge JudgeFunc
	// JudgeTools asks about several tools of one MCP server at once
	// (judging.go); nil judges each tool on its own as it is used.
	JudgeTools JudgeToolsFunc
	Unknown    func() string
	DeciderKey func() string
	// NeverAllowsWaiting is whether switching to the level Never also allows
	// what is already waiting for the user; nil: it waits for their answer.
	NeverAllowsWaiting func() bool
	// Online fails when the machine is clearly offline, so a turn stops
	// at once instead of the CLI retrying and then blaming the sign-in;
	// nil: no check.
	Online func(ctx context.Context) error
	// PromptCache is the user's conversation cache lifetime for the next
	// launch ("" = provider default, "5m", "1h"); nil: provider default.
	PromptCache func() string
	// MCPApps is whether MCP servers' views are shown (decision 0044), read
	// at each launch; nil: they are.
	MCPApps func() bool
	// SmartBookmark is the user's Smart Bookmark setting, read as each page
	// finishes (smartmark.go); nil: off.
	SmartBookmark func() smartmark.Settings
	// HostMCP is a host's own MCP servers for a session (decision 0027),
	// as --mcp-config values, asked for each time its CLI starts: a host
	// can give each session the servers for what it's about, with a
	// current token. nil: none.
	HostMCP func(sessionID string) HostServers
	// HostTool is an embedding host's own decision on a tool of one of its
	// MCP servers (decision 0027), asked at each call so a mode switch on
	// the host's side takes effect at once. The host checks the server is
	// its own; UNCLI asks only about MCP tools. nil: never asked.
	HostTool func(HostToolCall) HostDecision
	// ToolLimits are the limits a host puts on a session's CLI's own tools
	// (limits.go), asked each time it starts and before each turn. nil: none.
	ToolLimits func(sessionID string) ToolLimits
	// ListedModels is what a provider's CLI lists as the account's models,
	// for CLIs that list them (the Antigravity CLI); empty when it isn't
	// known. A session whose model isn't listed any more (the provider
	// retired it) starts on the CLI's default instead of failing every
	// turn. nil: never checked.
	ListedModels func(provider string) []core.ModelInfo
	// SignedOut asks a provider's CLI, afresh, whether it's signed out, when
	// it hasn't answered (silence.go). nil: never asked.
	SignedOut func(provider string) bool
	// ReportedModels is told the models a provider other than the first
	// reported as its session started (an ACP agent lists them then), for
	// CLIs whose sign-in check can't. nil: not kept.
	ReportedModels func(provider string, models []core.ModelInfo)
	// FolderProblem says why a folder can't be one of a session's folders
	// (folders.go), or "" if it can: the app refuses those that would undo
	// a container's isolation. nil: none is refused.
	FolderProblem func(path string) string
}

// HostToolCall is one call of an MCP tool, put to the host (Deps.HostTool).
type HostToolCall struct {
	SessionID, Server, Tool string
	Input                   json.RawMessage // the call's arguments, as the CLI gave them
}

// HostDecision is the host's word on a call: Decision is actionRun (run
// it), actionBlock (refuse it, Reason told to the model), actionPrompt (ask
// the user even where UNCLI wouldn't, the card showing Prompt when given),
// or "" to leave it to UNCLI.
type HostDecision struct {
	Decision, Reason string
	Prompt           *HostPrompt
}

// HostPrompt is what a host's approval card says, in the host's words, in
// place of the tool's name and arguments: what the call does ("Update
// checklist 'Preparation to Leave'") and what it changes.
type HostPrompt struct {
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

// RuntimeWSL is the runtime of sessions in a container (a WSL distro).
const RuntimeWSL = "wsl"

// runtime is where a session's CLI runs.
func (m *Manager) runtime(rec store.Session) (core.Runtime, error) {
	if rec.Runtime == "" || rec.Runtime == m.d.Runtime.ID() {
		return m.d.Runtime, nil
	}
	if m.d.Runtimes == nil {
		return nil, fmt.Errorf("this session runs in %s, which this UNCLI can't start", rec.Runtime)
	}
	own := ""
	if rec.OwnCopy {
		own = rec.ID
	}
	return m.d.Runtimes(rec.Runtime, rec.RuntimeRef, own)
}

// adapterNamed is a provider's adapter; empty is the first provider.
func (m *Manager) adapterNamed(id string) (core.Adapter, error) {
	if id == "" || id == m.d.Adapter.ID() {
		return m.d.Adapter, nil
	}
	for _, a := range m.others() {
		if a.ID() == id {
			return a, nil
		}
	}
	return nil, fmt.Errorf("no AI provider %q", id)
}

// others are the providers' adapters but the first's, as they are now.
func (m *Manager) others() []core.Adapter {
	m.othersMu.RLock()
	defer m.othersMu.RUnlock()
	return m.d.Others
}

// SetOthers changes the providers' adapters but the first's, when plugins
// are installed or removed. A session's next start uses its provider's
// adapter as it is then; one whose provider has gone can't start.
func (m *Manager) SetOthers(others []core.Adapter) {
	m.othersMu.Lock()
	m.d.Others = others
	m.othersMu.Unlock()
}

// adapterOf is the adapter a session runs on. One whose provider this UNCLI
// no longer has keeps the first, and fails to start with a clear error.
func (m *Manager) adapterOf(rec store.Session) core.Adapter {
	if a, err := m.adapterNamed(rec.Adapter); err == nil {
		return a
	}
	return missingAdapter{m.d.Adapter, rec.Adapter}
}

// ErrNoCLI means the CLI isn't installed yet; the UI shows the setup screen.
var ErrNoCLI = errors.New("the CLI is not installed yet")

type Manager struct {
	d        Deps
	othersMu sync.RWMutex // d.Others (SetOthers)

	mu       sync.Mutex
	sessions map[string]*Session
	focused  string
	viewing  map[string]string // paired device id → the session it shows
	counting bool              // watchUncommitted's loop runs
	models   []core.ModelInfo
	usage    *core.UsageLimit
	judge    judging
	git      *gitinfo.Reader // each session folder's git branch

	cutOff []string // sessions whose turn UNCLI's last stop cut off (cutoff.go)

	mcpOffMu sync.Mutex
	mcpOff   map[string][]string // MCP servers the user turned off, by provider (mcpoff.go)
	own      ownAuth             // UNCLI's own MCP sign-ins (ownauth.go)

	// InterruptGrace is how long an interrupt waits for the CLI before the
	// process is killed instead.
	InterruptGrace time.Duration
	// Silence is how long a CLI may say nothing about a turn before UNCLI
	// checks that it's signed in (silence.go).
	Silence time.Duration
}

const modelsSetting = "claude.models"

func NewManager(d Deps) (*Manager, error) {
	m := &Manager{d: d, sessions: map[string]*Session{}, viewing: map[string]string{}, InterruptGrace: 5 * time.Second, Silence: time.Minute, git: gitinfo.NewReader(),
		judge: judging{inFlight: map[string]bool{}, failed: map[string]bool{}}}
	m.own.client.Name = "UNCLI"
	if err := m.loadCutOff(); err != nil {
		return nil, err
	}
	if err := d.Store.MarkOpenPages("interrupted"); err != nil {
		return nil, err
	}
	recs, err := d.Store.ListSessions()
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		m.sessions[r.ID] = newSession(m, r)
	}
	m.clearTasks()
	if raw, _ := d.Store.Setting(modelsSetting); raw != "" {
		_ = json.Unmarshal([]byte(raw), &m.models)
	}
	return m, nil
}

func (m *Manager) get(id string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("no session %s", id)
	}
	return s, nil
}

// List returns every session, newest first. A host's tasks aren't among
// them (Tasks).
func (m *Manager) List() []View { return m.views(false) }

// Tasks are the host's tasks running now (task.go), newest first.
func (m *Manager) Tasks() []View { return m.views(true) }

func (m *Manager) views(tasks bool) []View {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		if (s.task != nil) == tasks {
			all = append(all, s)
		}
	}
	m.mu.Unlock()
	out := make([]View, 0, len(all))
	for _, s := range all {
		out = append(out, s.View())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder > out[j].SortOrder
		}
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}

func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Create makes a new session. The process starts with the first turn.
func (m *Manager) Create(profileID, workdir, model string) (View, error) {
	return m.CreateIn(profileID, workdir, model, "")
}

// CreateIn creates a session whose CLI runs in a container profile's WSL
// distro (decision 0011); an empty container runs it on this machine.
func (m *Manager) CreateIn(profileID, workdir, model, container string) (View, error) {
	return m.CreateWith(NewSession{Profile: profileID, Workdir: workdir, Model: model, Container: container})
}

// NewSession is what a new session starts from.
type NewSession struct {
	Profile, Workdir, Model string
	Container               string // a container profile; empty: this machine
	Provider                string // the AI provider (an adapter's id); empty: the first
	// Shares is what it shares of the user's own (shares.go); nil: what its
	// type does.
	Shares []string
	// Folders are more folders it sees beside its own, for a session in a
	// container (folders.go).
	Folders []store.Folder
	// Worktree: Workdir is a git worktree made for this session, of this
	// repository on this branch (worktree.go); the app makes it.
	Worktree *store.Worktree
	// OwnCopy: in a container, the session gets a copy of it made for it
	// alone instead of the one its other sessions share.
	OwnCopy bool
	// Meta is an embedding host's own word on what the session is for (a
	// card, say), kept with it and given back by Meta, so the host knows it
	// from the session's first start (decision 0027).
	Meta string
	// Title names it from the start (an embedding host's own name for it);
	// blank: the first question names it, as ever. The user can rename it.
	Title string
}

// modelFor is the model a new session of a type starts on, given the one
// asked for ("": none).
func (m *Manager) modelFor(ad core.Adapter, p profile.Profile, asked string) string {
	if asked == "" && ad == m.d.Adapter {
		return p.Model
	}
	return asked
}

// CreateWith makes a new session on a provider. A profile's model is the
// first provider's; another starts on its CLI's own default unless given one.
func (m *Manager) CreateWith(n NewSession) (View, error) {
	profileID, workdir, model, container := n.Profile, n.Workdir, n.Model, n.Container
	p, ok := m.d.Profiles.Profile(profileID)
	if !ok {
		return View{}, fmt.Errorf("unknown profile %q", profileID)
	}
	ad, err := m.adapterNamed(n.Provider)
	if err != nil {
		return View{}, err
	}
	model = m.modelFor(ad, p, model)
	if container != "" && m.d.Guests != nil {
		if err := m.d.Guests.Problem(ad.ID(), container); err != nil {
			return View{}, err
		}
	}
	id := NewID()
	if p.Folder == "scratch" || workdir == "" {
		if p.Folder != "scratch" {
			return View{}, errors.New("choose a folder for this session")
		}
		workdir = filepath.Join(m.d.ScratchDir, id)
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		return View{}, err
	}
	if p.Folder == "scratch" {
		_ = os.MkdirAll(filepath.Join(workdir, artifacts.Folder), 0o755)
	}
	rec := store.Session{ID: id, Adapter: ad.ID(), Runtime: m.d.Runtime.ID(), ProfileID: p.ID,
		Workdir: workdir, Model: model, Modifiers: append([]string{}, p.ModifiersOn...), Title: strings.TrimSpace(n.Title), Meta: n.Meta}
	if container != "" {
		if m.d.Runtimes == nil {
			return View{}, errors.New("containers aren't available here")
		}
		if _, err := m.d.Runtimes(RuntimeWSL, container, ""); err != nil {
			return View{}, err
		}
		rec.Runtime, rec.RuntimeRef, rec.OwnCopy = RuntimeWSL, container, n.OwnCopy
	}
	if n.Shares != nil {
		if err := checkShares(n.Shares, m.shareable(rec, ad.Capabilities())); err != nil {
			return View{}, err
		}
		rec.ShareChoice = slices.Clone(n.Shares)
	}
	if rec.Folders, err = m.checkFolders(rec, n.Folders); err != nil {
		return View{}, err
	}
	if n.Worktree != nil {
		w := *n.Worktree
		rec.Worktree = &w
	}
	if err := m.d.Store.CreateSession(&rec); err != nil {
		return View{}, err
	}
	s := newSession(m, rec)
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	v := s.View()
	m.d.Sink.SessionChanged(v)
	return v, nil
}

// Meta is what the host said the session is for when it was created
// (NewSession.Meta); empty for any other session.
func (m *Manager) Meta(id string) string {
	s, err := m.get(id)
	if err != nil {
		return ""
	}
	return s.rec.Meta // never changes
}

// View is one session as the UI sees it.
func (m *Manager) View(id string) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.View(), nil
}

func (m *Manager) Pages(id string) ([]store.Page, error) { return m.d.Store.ListPages(id) }

func (m *Manager) Send(ctx context.Context, id, text string, files ...core.Attachment) error {
	return m.SendWith(ctx, id, text, "", files...)
}

// SendWith starts a turn with an embedding host's context for it (what is
// on the host's screen now, decision 0026): told to the model with the
// turn, hidden in the chat like the other directives.
func (m *Manager) SendWith(ctx context.Context, id, text, hostContext string, files ...core.Attachment) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	if m.d.Online != nil {
		if err := m.d.Online(ctx); err != nil {
			return err
		}
	}
	if err := m.guestReady(ctx, s); err != nil {
		return err
	}
	return s.Send(ctx, text, files, hostContext)
}

// AnswerAsk answers a waiting question or plan (Session.AnswerAsk).
func (m *Manager) AnswerAsk(id, requestID string, allow bool, answers map[string]string, note string) error {
	return m.AnswerAskFrom(id, requestID, allow, answers, note, "")
}

// AnswerAskFrom is AnswerAsk given on a paired device (its name).
func (m *Manager) AnswerAskFrom(id, requestID string, allow bool, answers map[string]string, note, device string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.AnswerAskFrom(requestID, allow, answers, note, device)
}

// Answer gives the user's decision on a waiting request: allow (once),
// safe (and remember it, in scope "project" or "all") or deny.
func (m *Manager) Answer(id, requestID, decision, scope string) error {
	return m.AnswerFrom(id, requestID, decision, scope, "")
}

// AnswerFrom is Answer given on a paired device (its name), which the
// page's trace records.
func (m *Manager) AnswerFrom(id, requestID, decision, scope, device string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.AnswerFrom(requestID, decision, scope, device)
}

// MarkSafe toggles "This is safe" on a waiting card, then looks again at
// every session's other waiting requests.
func (m *Manager) MarkSafe(id, requestID string, on bool, scope string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	if err := s.MarkSafe(requestID, on, scope); err != nil {
		return err
	}
	m.rejudgeAll()
	return nil
}

// SetUnattended turns a session's unattended mode on or off.
// AnswerElicitation answers an MCP server's waiting request
// (Session.AnswerElicitation).
func (m *Manager) AnswerElicitation(id, requestID, answer string, content map[string]any) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.AnswerElicitation(requestID, answer, content)
}

func (m *Manager) SetUnattended(id string, on bool) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.SetUnattended(on), nil
}

func (m *Manager) Interrupt(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.Interrupt()
}

// Restart stops a session's CLI and starts it again on its conversation.
func (m *Manager) Restart(ctx context.Context, id string) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.Restart(ctx)
}

func (m *Manager) SetModel(id, model string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.SetModel(model)
}

// ToggleModifier switches a modifier on or off for a session, keeping
// groups exclusive. It applies from the next turn.
func (m *Manager) ToggleModifier(id, modifierID string, on bool) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.ToggleModifier(modifierID, on)
}

// SetSortOrder places a session in the list (higher sorts first).
func (m *Manager) SetSortOrder(id string, order float64) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.SetSortOrder(order)
}

func (m *Manager) Rename(id, title string) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.Rename(title)
}

func (m *Manager) SetBookmark(sessionID, pageID string, on bool) (store.Page, error) {
	if err := m.d.Store.SetBookmark(pageID, on); err != nil {
		return store.Page{}, err
	}
	return m.marked(sessionID, pageID, func(s *Session) {
		s.page.Bookmarked, s.page.BookmarkReason = on, ""
		s.userMarked = true // the user's say, so Smart Bookmark leaves it
	})
}

// SetPinned pins or unpins a page (Pinned lists them across sessions).
func (m *Manager) SetPinned(sessionID, pageID string, on bool) (store.Page, error) {
	if err := m.d.Store.SetPinned(pageID, on); err != nil {
		return store.Page{}, err
	}
	return m.marked(sessionID, pageID, func(s *Session) { s.page.Pinned = on })
}

// Pinned lists the pinned pages of every session, newest first.
func (m *Manager) Pinned() ([]store.PinnedPage, error) { return m.d.Store.Pinned() }

// marked applies a bookmark or pin to the session's open page too, when
// it is that page (the session saves and sends its own copy as the answer
// streams), and returns the page as stored.
func (m *Manager) marked(sessionID, pageID string, set func(*Session)) (store.Page, error) {
	if s, err := m.get(sessionID); err == nil {
		s.mu.Lock()
		if s.page != nil && s.page.ID == pageID {
			set(s) // s.page is the page
		}
		s.mu.Unlock()
	}
	p, err := m.d.Store.Page(pageID)
	if err != nil {
		return store.Page{}, err
	}
	m.d.Sink.PageChanged(p)
	return p, nil
}

// Archive archives a session (on) or restores it. Archiving stops its CLI;
// it isn't deleted, and can be read and restored.
func (m *Manager) Archive(id string, on bool) (View, error) {
	s, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	return s.Archive(on)
}

// Focus marks the session the user is looking at; its Unread clears.
func (m *Manager) Focus(id string) {
	m.mu.Lock()
	m.focused = id
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.markRead()
		s.shownOwn()
		s.recount()
	}
}

// Showing marks the session a paired device is showing ("" for none): its
// Unread clears, and a turn that ends while it's shown there stays read.
// The window's focus, and so its notifications, are left alone.
func (m *Manager) Showing(device, id string) {
	m.mu.Lock()
	if id == "" {
		delete(m.viewing, device)
	} else {
		m.viewing[device] = id
	}
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.markRead()
		s.shownOwn()
		s.recount()
	}
}

// Focused says whether the user is looking at a session in the window: it
// is the one shown and UNCLI's window has focus.
func (m *Manager) Focused(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.focused == id
}

// seen says whether the user is looking at a session anywhere: in the
// window or on a paired device.
func (m *Manager) seen(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.focused == id {
		return true
	}
	for _, v := range m.viewing {
		if v == id {
			return true
		}
	}
	return false
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if ok {
		s.stop()
	}
	return m.d.Store.DeleteSession(id)
}

// Stop ends a session's CLI, as stopping a turn and closing it would; its
// next message starts it again.
func (m *Manager) Stop(id string) {
	if s, err := m.get(id); err == nil {
		s.stop()
	}
}

// Models returns the models the CLI last reported, if any.
func (m *Manager) Models() []core.ModelInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]core.ModelInfo(nil), m.models...)
}

func (m *Manager) setModels(models []core.ModelInfo) {
	m.mu.Lock()
	m.models = models
	m.mu.Unlock()
	if b, err := json.Marshal(models); err == nil {
		_ = m.d.Store.SetSetting(modelsSetting, string(b))
	}
}

func (m *Manager) Usage() *core.UsageLimit {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.usage
}

func (m *Manager) setUsage(u core.UsageLimit) {
	m.mu.Lock()
	m.usage = &u
	m.mu.Unlock()
}

// Reconnect stops the idle CLI processes of a provider's sessions after it
// signs in again (or its CLI changes): a running CLI keeps the sign-in it
// started with, so each session's next message starts one that has the new
// sign-in, on the same conversation. A session mid-turn is left to finish.
// It returns how many it stopped.
func (m *Manager) Reconnect(adapterID string) int {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	n := 0
	for _, s := range all {
		s.mu.Lock()
		if s.proc != nil && s.page == nil && s.ad().ID() == adapterID {
			s.stopLocked()
			s.changed()
			n++
		}
		s.mu.Unlock()
	}
	return n
}

// Close stops every CLI process.
func (m *Manager) Close() {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.focused, m.viewing = "", map[string]string{} // nothing is shown: counting ends
	m.mu.Unlock()
	m.noteCutOff(all)
	m.stopRenewing()
	for _, s := range all {
		s.stop()
	}
}
