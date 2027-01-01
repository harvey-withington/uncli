// Package app wires UNCLI together: store, profiles, the Claude adapter and
// installer, the local runtime and the session manager. It knows nothing
// about Wails; the bridge exposes it to the UI.
package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/config"
	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/adapter/claude"
	"github.com/harvey-withington/uncli/app/internal/artifacts"
	"github.com/harvey-withington/uncli/app/internal/attach"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hook"
	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/ide"
	"github.com/harvey-withington/uncli/app/internal/netcheck"
	"github.com/harvey-withington/uncli/app/internal/notify"
	"github.com/harvey-withington/uncli/app/internal/profile"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/smartmark"
	"github.com/harvey-withington/uncli/app/internal/store"
	"github.com/harvey-withington/uncli/app/internal/worktree"

	"golang.org/x/sync/singleflight"
)

// Settings keys.
const (
	SettingCLIVersion = "cli.claude.version" // empty = the pinned version (cliVersionKey)
	SettingCLIPath    = "cli.claude.path"    // a binary to use instead of a managed one (development)
)

// HookCommandEnv runs a different command as the CLIs' hook (tests);
// otherwise it is UNCLI itself in hook mode (main.go).
const HookCommandEnv = "UNCLI_HOOK_COMMAND"

// hookCommand is the command line that runs UNCLI's hook (decision 0012).
func hookCommand() string {
	if c := os.Getenv(HookCommandEnv); c != "" {
		return c
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return `"` + exe + `" hook`
}

// HostServers is a host's own MCP servers for a session, and the user's
// they stand in for (session.HostServers).
type HostServers = session.HostServers

// Options change how the service runs. The zero value is the desktop app.
type Options struct {
	// Embedded runs a host's own UNCLI (decision 0027): no tray or desktop
	// notifications, no start-with-Windows, no self-update and no
	// containers. The host does those, or goes without.
	Embedded bool
	// HookCommand is the command line that runs UNCLI's hook (decision
	// 0012). Empty: this program with "hook" (main.go), except when
	// embedded, where this program is the host's: there, empty means no
	// hook, and Antigravity's sessions don't start.
	HookCommand string
	// CLIConfigDir keeps the first provider's CLI config (sign-in,
	// transcripts, skills, MCP servers) in a folder of UNCLI's own: given
	// to the CLIs it starts, never set in this process's environment.
	// Empty: the user's own.
	CLIConfigDir string
	// HostMCP is a host's own MCP servers for a session, as --mcp-config
	// values, asked for each time its CLI starts (session.Deps.HostMCP).
	HostMCP func(sessionID string) HostServers
	// HostTool is the host's decision on its own MCP servers' tools
	// (session.Deps.HostTool).
	HostTool func(session.HostToolCall) session.HostDecision
	// OnApproval is told of each approval card as a session starts waiting
	// on it (once a decision model has had its say), with what it asks in
	// words (ApprovalPrompt); OnIdle, of each turn's end. Both come whether
	// or not any page is open, for a host's own alerts. Each is called on a
	// goroutine of its own.
	OnApproval func(sessionID string, a session.Approval)
	OnIdle     func(sessionID string)
	// OnTurnEnd is told of each turn as it ends, with what it used. As
	// OnIdle, but once for each turn, of the user's or the CLI's own; a
	// host's tasks aren't among them (RunTask returns what they used).
	OnTurnEnd func(TurnEnd)
	// ToolLimits are the host's limits on a session's CLI's own tools
	// (session.Deps.ToolLimits).
	ToolLimits func(sessionID string) session.ToolLimits
	// ComputerName is what the setup screen calls the computer the CLIs are
	// set up on, for a host whose pages are open on others.
	ComputerName string
	// KeepCLIs leaves a CLI set up here at the version it has when this
	// UNCLI pins another, for the user to download (followPins).
	KeepCLIs bool
}

// errEmbedded refuses what only the desktop app does.
var errEmbedded = errors.New("this UNCLI runs inside another app, which takes care of that")

type Paths struct {
	Config  string // db and user YAML
	Cache   string // downloaded CLIs
	Scratch string // chat session folders
	// Worktrees holds the git worktrees made for sessions (worktree.go);
	// empty: a worktrees folder beside the database.
	Worktrees string
}

// DefaultPaths uses the OS's user config and cache directories.
// UNCLI_DATA_DIR moves the database, user YAML and scratch folders
// elsewhere (development, tests); downloaded CLIs stay in the shared cache.
func DefaultPaths() (Paths, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, err
	}
	base := filepath.Join(cfg, "uncli")
	if d := os.Getenv("UNCLI_DATA_DIR"); d != "" {
		base = d
	}
	return Paths{Config: base, Cache: filepath.Join(cache, "uncli"), Scratch: filepath.Join(base, "scratch")}, nil
}

type Service struct {
	// life ends when the service closes: work it started on its own (quick
	// tasks: safety judgements, summaries) stops with it, not after.
	life    context.Context
	endLife context.CancelFunc

	// summaries are the page summaries being made, by page.
	summaries singleflight.Group

	Paths     Paths
	Store     *store.Store
	Profiles  *profile.Set
	Adapter   *claude.Adapter // the first provider
	Installer *claude.Installer
	Sessions  *session.Manager

	// clis and plugins change when plugins are installed or removed
	// (ReloadPlugins): read them through allCLIs and allPlugins.
	enableMu sync.Mutex // held to change which plugins are enabled
	provMu   sync.RWMutex
	clis     []*cliProvider // every provider's CLI, the first first (clis.go), plugins last
	plugins  []*plugin      // provider plugins, loaded or not (plugins.go)
	hooks    *hook.Server   // where CLIs' hooks ask about tool calls

	// ShowWindow brings UNCLI's window to the front and Quit ends the app
	// (both set by the bridge); clicking a notification or the tray icon
	// uses the first, the tray menu's Quit the second.
	ShowWindow func()
	Quit       func()
	// AskQuit asks the user a yes-or-no question before the tray's Quit
	// goes on (set by the bridge); true to quit.
	AskQuit func(question string) bool

	embedded      bool   // a host's own UNCLI (Options.Embedded)
	computerName  string // Options.ComputerName
	host          hostPrefs
	stagedMu      sync.Mutex
	staged        map[string]string // uploads copied from files as they were attached, to their paths (uploads.go)
	emit          Emitter
	notifier      notify.Notifier
	remoteMu      sync.Mutex
	remoteNotes   NoteSink // notes for paired devices (SetRemoteNotes)
	artifactStore *artifacts.Store
	hub           *hub.Client // the plugin hub's index (hub.go)
	containers    containers
	updates       updates                  // checking for and installing newer releases (updates.go)
	providers     []Provider               // names for the interface (providers.yaml)
	transcripts   *core.TranscriptLocation // where saved conversations are read from; nil: the CLI's own (tests set it)

	signInMu        sync.Mutex
	containerSignIn *containerSignIn // setup-token waiting for its code
	accountLogin    *accountSignIn   // the full account sign-in waiting for its code
	watching        map[string]bool  // providers whose terminal sign-in is being watched for

	loginMu   sync.Mutex
	logins    map[string]*login // sign-ins in progress, by provider (signin.go)
	loginErrs map[string]string // how each provider's last one failed, if it did

	screenMu sync.Mutex
	screens  map[string]*signInScreen // sign-ins in a terminal a device shows, by their id
}

// New starts the desktop app's service.
func New(paths Paths, emit Emitter) (*Service, error) { return NewWith(paths, emit, Options{}) }

// NewWith starts a service run as opts says.
func NewWith(paths Paths, emit Emitter, opts Options) (*Service, error) {
	hookCmd := opts.HookCommand
	if hookCmd == "" && !opts.Embedded {
		hookCmd = hookCommand()
	}
	for _, d := range []string{paths.Config, paths.Cache, paths.Scratch} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := store.Open(filepath.Join(paths.Config, "uncli.db"))
	if err != nil {
		return nil, err
	}
	defaults, _ := fs.Sub(config.Defaults, "defaults")
	set, err := profile.Load(defaults, paths.Config)
	if err != nil {
		db.Close()
		return nil, err
	}
	inst := claude.NewInstaller(filepath.Join(paths.Cache, "cli", "claude"))
	s := &Service{Paths: paths, Store: db, Profiles: set, Installer: inst, Adapter: claude.New(inst).WithSkills(filepath.Join(paths.Cache, "skills", "claude")).WithConfigDir(opts.CLIConfigDir), emit: emit, embedded: opts.Embedded, computerName: opts.ComputerName}
	s.life, s.endLife = context.WithCancel(context.Background())
	agyInst := antigravity.NewInstaller(filepath.Join(paths.Cache, "cli", "antigravity"))
	agy := antigravity.New(agyInst, filepath.Join(paths.Config, "agy"))
	s.clis = []*cliProvider{
		{adapter: s.Adapter, installer: inst, binEnv: "UNCLI_CLAUDE_BIN"},
		{adapter: agy, installer: agyInst, binEnv: "UNCLI_AGY_BIN"},
	}
	s.plugins = s.loadPlugins(s.builtinIDs())
	s.clis = append(s.clis, s.pluginAdapters(s.plugins, nil)...)
	others := s.otherAdapters()
	if s.hooks, err = hook.Listen(); err != nil {
		db.Close()
		return nil, err
	}
	if opts.Embedded {
		s.notifier = notify.None{}
	} else {
		s.notifier = newNotifier(notify.Handlers{Click: s.notifyClicked, Quit: s.quitClicked})
	}
	s.containers.cfg, s.containers.err = loadContainers(defaults, paths.Config)
	if s.providers, err = loadProviders(defaults); err != nil {
		db.Close()
		return nil, err
	}
	s.containers.building, s.containers.failed, s.containers.runtimes = map[string]string{}, map[string]string{}, map[string]*wsl.Runtime{}
	s.containers.percent = map[string]int{}
	s.artifactStore = artifacts.NewStore(filepath.Join(paths.Config, "artifact-store"))
	s.hub = hub.NewClient(filepath.Join(paths.Cache, "hub"))
	go s.clearOldUploads()
	s.initUpdates()
	if !opts.Embedded {
		s.refreshStartup()
		go s.watchUpdates()
	}
	sink := newAttention(newCoalescer(emit, 50*time.Millisecond),
		func(id string) bool { return s.Sessions != nil && s.Sessions.Focused(id) },
		func() string { return s.Preferences().Notifications },
		func(n notify.Note) { go s.showNote(n) })
	sink.remote = s.remoteSink
	sink.onApproval, sink.onIdle, sink.onTurnEnd = opts.OnApproval, opts.OnIdle, opts.OnTurnEnd
	s.Sessions, err = session.NewManager(session.Deps{
		Store: db, Adapter: s.Adapter, Others: others, Hooks: s.hooks,
		Runtime: local.New(), Runtimes: s.runtimeFor, Guests: guests{s}, Profiles: set,
		Binary: s.binaryOf, Sink: sink, ScratchDir: paths.Scratch, Artifacts: s.artifactStore,
		Judge: s.judgeCommand, JudgeTools: s.judgeTools, Unknown: func() string { return s.Preferences().UnknownCommands }, DeciderKey: s.deciderKey,
		Online: netcheck.Online, PromptCache: func() string { return s.Preferences().PromptCacheTTL() },
		MCPApps:            func() bool { return s.Preferences().MCPApps },
		NeverAllowsWaiting: func() bool { return s.Preferences().NeverAllowsWaiting },
		SmartBookmark:      func() smartmark.Settings { return s.Preferences().SmartBookmark }, HostMCP: opts.HostMCP, HostTool: opts.HostTool, ToolLimits: opts.ToolLimits,
		ListedModels: s.listedModels, ReportedModels: s.reportedModels, SignedOut: s.signedOut, FolderProblem: folderProblem,
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	// Sessions of before this start, for a turn that ends before any other
	// news of its session.
	sink.mu.Lock()
	for _, v := range s.Sessions.List() {
		sink.who[v.ID] = v.Session
	}
	sink.mu.Unlock()
	if !opts.KeepCLIs {
		go s.followPins(s.life, s.markRepinned(s.clis))
	}
	if !opts.Embedded {
		go s.followGuestPins(s.life, s.clis)
		go s.sweepCopies(s.life)
	}
	return s, nil
}

func (s *Service) Close() {
	s.endLife()
	s.stopSignIns()
	s.endScreens(func(*signInScreen) bool { return true })
	s.Sessions.Close()
	s.CancelContainerSignIn()
	s.CancelContainerAccountSignIn()
	s.closeContainers()
	s.notifier.Close()
	_ = s.hooks.Close()
	s.Store.Close()
}

// cliVersion is the version the user runs: the pinned one unless they
// chose another at their own risk.
func (s *Service) cliVersion() string { return s.versionOf(s.allCLIs()[0]) }

// binary is the first provider's CLI binary and its version.
func (s *Service) binary(ctx context.Context) (string, string, error) {
	return s.binaryOf(ctx, s.Adapter.ID())
}

type CLIStatus struct {
	Provider     string `json:"provider"` // the provider's id
	Installed    bool   `json:"installed"`
	Updating     bool   `json:"updating,omitempty"` // not installed because the version an update pinned is being downloaded
	Version      string `json:"version"`
	Pinned       string `json:"pinned"`
	Custom       bool   `json:"custom"` // a binary path override is in use
	LoggedIn     bool   `json:"loggedIn"`
	Email        string `json:"email,omitempty"`
	Subscription string `json:"subscription,omitempty"`
	Error        string `json:"error,omitempty"`
	// Models the account can use, for CLIs whose sign-in check lists them.
	Models []core.ModelInfo `json:"models,omitempty"`
}

// CLIStatus reports whether the first provider's CLI is installed and
// signed in (the setup screen's question).
func (s *Service) CLIStatus(ctx context.Context, fresh bool) CLIStatus {
	return s.ProviderStatus(ctx, s.Adapter.ID(), fresh)
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// InstallCLI downloads the first provider's selected CLI version.
func (s *Service) InstallCLI(ctx context.Context) (CLIStatus, error) {
	return s.InstallProvider(ctx, s.Adapter.ID())
}

func describeExit(p *local.Interactive) string {
	out := strings.TrimSpace(string(p.Output()))
	msg := "it exited"
	if err := p.Err(); err != nil {
		msg = err.Error()
	}
	if out == "" {
		return msg + " and printed nothing"
	}
	return msg + ": " + truncate(lastLine(out), 160)
}

func (s *Service) signInLogPath() string {
	return filepath.Join(s.Paths.Config, "logs", "signin.log")
}

func (s *Service) logSignIn(format string, args ...any) {
	path := s.signInLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

// loginProblem picks the CLI's complaint out of its output, skipping the
// "Login successful." it prints regardless.
func loginProblem(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l != "" && !strings.Contains(l, "Login successful") && !strings.HasPrefix(l, "Paste code") && !strings.HasPrefix(l, "Paste the authorization code") {
			return l
		}
	}
	return ""
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// SetCLIVersion selects the first provider's CLI version; empty returns to
// the pinned one.
func (s *Service) SetCLIVersion(ctx context.Context, version string) (CLIStatus, error) {
	return s.SetProviderVersion(ctx, s.Adapter.ID(), version)
}

func (s *Service) CLIChannels(ctx context.Context) (map[string]string, error) {
	return s.ProviderChannels(ctx, s.Adapter.ID())
}

type Bootstrap struct {
	Profiles     []profile.Profile     `json:"profiles"`
	Modifiers    []profile.Modifier    `json:"modifiers"`
	Toolbar      []profile.ToolbarItem `json:"toolbar"`
	Sessions     []session.View        `json:"sessions"`
	Models       []core.ModelInfo      `json:"models"`
	Capabilities core.Capabilities     `json:"capabilities"`
	Platform     string                `json:"platform"`
	LastNew      NewSessionChoices     `json:"lastNewSession"`
	Preferences  Preferences           `json:"preferences"`
	Providers    []Provider            `json:"providers"`
	Editors      []ide.Editor          `json:"editors"`
	// Elevated: UNCLI runs with administrator rights, which it never needs
	// (the UI says so, and how to start it normally).
	Elevated bool `json:"elevated,omitempty"`
	// ComputerName is what a host calls the computer its CLIs are on
	// (Options.ComputerName).
	ComputerName string `json:"computerName,omitempty"`
}

// NewSessionChoices is what the user picked last time in the new-session
// dialog, the best guess for next time: the type, and per type the model
// and folder.
type NewSessionChoices struct {
	ProfileID string            `json:"profileId,omitempty"`
	Models    map[string]string `json:"models"`
	Folders   map[string]string `json:"folders"`
	// Containers is where each profile last ran: a container profile id, or
	// none for this machine.
	Containers map[string]string `json:"containers"`
	Providers  map[string]string `json:"providers"` // the AI provider each profile last ran on
	// Shares is what each isolated profile's last session shared of the
	// user's own (session.View.Shares).
	Shares map[string][]string `json:"shares"`
}

const settingLastNew = "ui.newSession.last"

// CreatedSession is a new session plus the updated remembered choices.
type CreatedSession struct {
	Session session.View      `json:"session"`
	LastNew NewSessionChoices `json:"lastNewSession"`
}

func (s *Service) lastNewSession() NewSessionChoices {
	c := NewSessionChoices{}
	if raw, _ := s.Store.Setting(settingLastNew); raw != "" {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	if c.Models == nil {
		c.Models = map[string]string{}
	}
	if c.Folders == nil {
		c.Folders = map[string]string{}
	}
	if c.Containers == nil {
		c.Containers = map[string]string{}
	}
	if c.Providers == nil {
		c.Providers = map[string]string{}
	}
	if c.Shares == nil {
		c.Shares = map[string][]string{}
	}
	return c
}

// CreateSession creates a session and remembers the choices for next time.
func (s *Service) CreateSession(profileID, workdir, model string) (session.View, NewSessionChoices, error) {
	return s.CreateSessionIn(profileID, workdir, model, "")
}

// CreateSessionIn creates a session that runs in a container profile (empty:
// on this machine) and remembers the choices for next time.
func (s *Service) CreateSessionIn(profileID, workdir, model, container string) (session.View, NewSessionChoices, error) {
	return s.CreateSessionWith(session.NewSession{Profile: profileID, Workdir: workdir, Model: model, Container: container})
}

// CreateSessionWith creates a session on a provider (empty: the first) and
// remembers the choices for next time.
func (s *Service) CreateSessionWith(n session.NewSession) (session.View, NewSessionChoices, error) {
	if err := s.pluginAllowed(n.Provider); err != nil {
		return session.View{}, s.lastNewSession(), err
	}
	// A host that names a provider hears at once if it can't run now (not
	// installed, signed out), rather than at the session's first message.
	if s.embedded && n.Provider != "" {
		if err := s.providerReady(s.life, n.Provider); err != nil {
			return session.View{}, s.lastNewSession(), err
		}
	}
	// A session in a git worktree of its own: the worktree is made first,
	// and taken out again if the session can't be.
	chosen := n.Workdir
	if n.Worktree != nil {
		dir, wt, err := s.makeWorktree(n)
		if err != nil {
			return session.View{}, s.lastNewSession(), err
		}
		n.Workdir, n.Worktree = dir, wt
		chosen = wt.Repo
	}
	v, err := s.Sessions.CreateWith(n)
	if err != nil {
		if n.Worktree != nil {
			_ = worktree.Remove(s.life, n.Worktree.Repo, n.Workdir)
		}
		return v, s.lastNewSession(), err
	}
	if v.Runtime == session.RuntimeWSL {
		go s.fetchForSession(v)
	}
	c := s.lastNewSession()
	c.ProfileID = v.ProfileID
	c.Models[v.ProfileID] = v.Model
	c.Containers[v.ProfileID] = v.RuntimeRef
	c.Providers[v.ProfileID] = v.Adapter
	if len(v.Shareable) > 0 {
		c.Shares[v.ProfileID] = v.Shares
	}
	if p, ok := s.Profiles.Profile(v.ProfileID); ok && p.Folder != "scratch" {
		c.Folders[v.ProfileID] = chosen // the repository, not the worktree made of it
	}
	if b, err := json.Marshal(c); err == nil {
		_ = s.Store.SetSetting(settingLastNew, string(b))
	}
	return v, c, nil
}

func (s *Service) Bootstrap() Bootstrap {
	return Bootstrap{
		Profiles: s.Profiles.Profiles, Modifiers: s.Profiles.Modifiers, Toolbar: s.Profiles.Toolbar,
		Sessions: s.Sessions.List(), Models: s.Sessions.Models(), Capabilities: s.Adapter.Capabilities(),
		Platform: runtime.GOOS, LastNew: s.lastNewSession(),
		Preferences: s.Preferences(), Providers: s.Providers(), Editors: s.Editors(),
		Elevated: elevated(), ComputerName: s.computerName,
	}
}

// DroppedPath is a file or folder dropped onto the window.
type DroppedPath struct {
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Dir   string `json:"dir"` // the folder itself, or the file's folder
}

// DescribePaths says which dropped paths are folders; paths that no longer
// exist are left out.
func DescribePaths(paths []string) []DroppedPath {
	out := []DroppedPath{}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		d := DroppedPath{Path: p, IsDir: st.IsDir(), Dir: p}
		if !d.IsDir {
			d.Dir = filepath.Dir(p)
		}
		out = append(out, d)
	}
	return out
}

// AttachmentRef is a file the UI wants sent with a turn: a path to read,
// an upload from a remote client (uploads.go), or pasted image data
// (base64) with no file behind it.
type AttachmentRef struct {
	Path      string `json:"path,omitempty"`
	Upload    string `json:"upload,omitempty"`
	Name      string `json:"name,omitempty"`
	MediaType string `json:"mediaType,omitempty"`
	Data      string `json:"data,omitempty"`
}

// SendOptions is what can come with a turn beyond its text and files.
type SendOptions struct {
	// Context is an embedding host's word on what the user has in front of
	// them now (decision 0026), told to the model with the turn and hidden in
	// the chat.
	Context string `json:"context,omitempty"`
}

// Send starts a turn in a session, reading its attachments first; one that
// can't be attached stops the turn with the reason.
func (s *Service) Send(ctx context.Context, sessionID, text string, refs []AttachmentRef) error {
	return s.SendWith(ctx, sessionID, text, refs, SendOptions{})
}

// SendWith is Send with the turn's options.
func (s *Service) SendWith(ctx context.Context, sessionID, text string, refs []AttachmentRef, opts SendOptions) error {
	files, err := s.loadAttachments(refs)
	if err != nil {
		return err
	}
	return s.Sessions.SendWith(ctx, sessionID, text, opts.Context, files...)
}

// loadAttachments reads a turn's attachments; the first that can't be
// attached says why.
func (s *Service) loadAttachments(refs []AttachmentRef) ([]core.Attachment, error) {
	files := make([]core.Attachment, 0, len(refs))
	for _, r := range refs {
		var f core.Attachment
		var err error
		switch {
		case r.Upload != "":
			var path string
			if path, err = s.UploadPath(r.Upload); err == nil {
				f, err = attach.Load(path)
			}
			// A copy taken as a file was attached keeps the file's own path
			// on the page.
			if from := s.stagedFrom(r.Upload); err == nil && from != "" {
				f.Path = from
			}
		case r.Path != "":
			f, err = attach.Load(r.Path)
		default:
			var data []byte
			if data, err = base64.StdEncoding.DecodeString(r.Data); err == nil {
				f, err = attach.FromData(r.Name, r.MediaType, data)
			}
		}
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// DescribeAttachments says, for each dropped or pasted path, whether it
// can be attached (and as what) or why not. Each one that can is copied
// into the uploads at once (Info.Upload), and the turn sends the copy: what
// was attached is what goes, even if the file is moved, changed or deleted
// before Send (a screenshot tool that keeps only its latest screenshot). A
// copy that can't be made leaves the file to be read at Send, as before.
func (s *Service) DescribeAttachments(paths []string) []attach.Info {
	out := make([]attach.Info, 0, len(paths))
	for _, p := range paths {
		info := attach.Describe(p)
		if info.Attachable() {
			if id, err := s.stageFile(p, info.Name); err == nil {
				info.Upload = id
			}
		}
		out = append(out, info)
	}
	return out
}

// OpenFolder shows a folder in the OS file manager.
func OpenFolder(path string) error {
	// Explorer opens another folder for one that isn't there.
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return fmt.Errorf("the folder %s isn't there any more", path)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}
