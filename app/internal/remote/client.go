package remote

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/push"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
	"github.com/harvey-withington/uncli/app/internal/worktree"
)

// client is what one paired device's RPC calls run on: the app's API, with
// the calls that need to know the device (approval answers record it) or
// that act differently away from the server's screen. Only the methods
// below are reachable; TestRPCMethods pins the list, so adding one is a
// deliberate change.
type client struct {
	*app.API
	svc    *app.Service
	server *Server
	device Device
	host   string          // the name and port the device reached this server at
	from   session.MCPFrom // where its browser is, for an MCP sign-in
}

// rpcMethods is everything a paired device may call. It covers what the
// window does with sessions (decision 0021), setting up the CLIs and their
// plugins (0054), the containers (0033, 0055), who may reach this PC (0057)
// and its settings (0058). Left out: opening things on the server's screen
// (folders, files, editors, links, the clipboard, dropped paths, a terminal
// window), which a client does its own way or shows disabled with the
// reason; turning WSL on (Windows asks for administrator rights on the
// server's screen); and the theme file, as each device has its own look.
// Turning Remote access on and its port stay at the server.
var rpcMethods = []string{
	// Start-up and status.
	"Bootstrap", "CLIStatus", "ProviderStatus", "CLIChannels", "ProviderChannels",
	"Containers", "Editors", "HasDecisionKey", "Usage", "UsageReport",
	// Containers: a project's suggested ones, building, editing, removing
	// and stopping them, and the CLIs' sign-ins for them; said so on this PC
	// (decisions 0033, 0055).
	"SuggestedContainers", "ImportContainer", "BuildContainer",
	"SaveContainer", "RemoveContainer", "RemoveContainerConfig", "StopContainers",
	"StartContainerSignIn", "FinishContainerSignIn", "CancelContainerSignIn", "SignOutContainers",
	"StartContainerAccountSignIn", "FinishContainerAccountSignIn", "CancelContainerAccountSignIn", "SignOutContainerAccount",
	"SignOutGuests",
	// Signing any provider's CLI in, by link and code, when its sign-in
	// expires away from the PC; said so on this PC (decisions 0034, 0051).
	"StartSignIn", "FinishSignIn", "SignInProgress", "StopSignIn",
	// The same for the first provider only, as a UNCLI before 0051 paired
	// with this one asks for it.
	"SignIn", "SubmitLoginCode", "CancelSignIn",
	// The same for a CLI that signs in only in a terminal, which the device
	// shows; each device has its own (decision 0056).
	"StartSignInTerminal", "ReadSignInTerminal", "WriteSignInTerminal", "ResizeSignInTerminal", "CloseSignInTerminal",
	// Setting the CLIs up: installing them, their versions, and plugins with
	// their hub; said so on this PC (decision 0054).
	"InstallCLI", "InstallProvider", "SetCLIVersion", "SetProviderVersion",
	"EnablePlugin", "DisablePlugin", "ReloadPlugins", "PluginHub", "InstallHubPlugin", "RemovePlugin",
	"PluginShareURL", "PluginReportURL",
	// Sessions.
	"CreateSession", "CreateSessionWith", "GitRepo", "Pages", "Send", "SendWith", "Queue", "Unqueue", "SendQueued", "Interrupt", "Restart", "Focus", "Rename", "Delete", "DeleteWith",
	"Archive", "SetSortOrder", "SetModel", "ToggleModifier", "SetShares",
	"SetMode", "SetUnattended", "Search", "SummarisePage", "PageChanges", "ExplainPage", "ExplainSize",
	"SetBookmark", "SetPinned", "Pinned", "Commands",
	"Transcripts", "ImportTranscript",
	// Approvals and the safe list: the same rules as at the server.
	"AnswerApproval", "AnswerAsk", "AnswerElicitation", "ReadView", "CallViewTool", "SetViewContext", "MarkSafe", "SafeList", "SetSafeEntry",
	"DeleteSafeEntry", "SetSafeLabel", "MoveSafeEntry", "Teach",
	"PreviewClasses", "KnownTools", "ExplainCommand", "SessionAllowlist",
	// MCP servers of a session.
	"MCPSignIn", "MCPCallback", "MCPReconnect", "MCPSignOut", "MCPCancel", "MCPToggle",
	// Files, artifacts and folders on the server, read only.
	"WatchFiles", "WatchRead", "ArtifactFiles", "ReadArtifact", "ListFolder",
	"ArtifactLink", "UploadLink", "FileLink",
	// Making a session's folder while picking it: an empty one, or one from
	// a folder template.
	"MakeFolder", "FolderTemplate", "ApplyFolderTemplate",
	// This device's notifications (push).
	"PushKey", "PushState", "PushSubscribe", "PushUnsubscribe", "SetPushNotifications", "TestPush",
	// Who can reach this PC: its devices, pairing and turning it off, each
	// change with the device's screen lock and said on this PC (decision 0057).
	"RemoteStatus", "PairedDevices", "StartPairing", "CancelPairing", "AnswerPairing", "RevokeDevice", "Unpair", "TurnOffRemoteAccess",
	"UnlockStart", "UnlockFinish",
	// UNCLI's own updates (decision 0025): the phone can start one, as a
	// session on the PC could.
	"UpdateStatus", "CheckForUpdates", "InstallUpdate",
	// This PC's preferences and decision model, said so on this PC
	// (decision 0058); the first three are one preference each.
	"SetResumeCutOff", "SetSmartBookmark", "SetAutoSummary",
	"SetPreferences", "SetDecisionKey", "TestDecisionModel", "TestNotification",
	// The servers this PC is paired with (decisions 0031, 0058).
	"RemoteServers", "AddRemoteServer", "CancelAddRemoteServer", "RemoveRemoteServer", "ThisPCName",
}

// EmbeddedMethods is what a host's own UNCLI offers its page (decision
// 0027): a paired device's methods, less push notifications (the host
// notifies its users itself), UNCLI's updates (the host ships its UNCLI
// with its own releases), the PC's preferences (the host's are its own to
// set), containers (they belong to the whole Windows
// user, not one host), and the CLIs' versions and plugins (the host chooses
// what it runs). Installing the CLIs and signing in to them stay: the
// host's page is its users' only way to.
func EmbeddedMethods() []string {
	m := slices.DeleteFunc(slices.Clone(rpcMethods), func(m string) bool {
		return strings.HasPrefix(m, "Push") || m == "SetPushNotifications" || m == "TestPush" ||
			m == "UpdateStatus" || m == "CheckForUpdates" || m == "InstallUpdate" ||
			strings.HasSuffix(m, "SignInTerminal") || m == "SignOutGuests" || (strings.Contains(m, "Container") && m != "Containers") ||
			hostManages[m] || strings.HasSuffix(m, "RemoteServer") || m == "SetCLIVersion" || m == "SetProviderVersion" || strings.Contains(m, "Plugin")
	})
	return m
}

// hostManages is what a host decides for its own UNCLI: who can reach it,
// its preferences, and the servers it's paired with.
var hostManages = map[string]bool{"RemoteStatus": true, "PairedDevices": true, "StartPairing": true, "CancelPairing": true,
	"AnswerPairing": true, "RevokeDevice": true, "Unpair": true, "TurnOffRemoteAccess": true, "UnlockStart": true, "UnlockFinish": true,
	"SetResumeCutOff": true, "SetSmartBookmark": true, "SetAutoSummary": true, "SetPreferences": true,
	"SetDecisionKey": true, "TestDecisionModel": true, "TestNotification": true, "RemoteServers": true, "ThisPCName": true}

// StartSignIn starts a provider's sign-in. The page opens the link in its
// user's browser; the CLI waits for the code, or for the link to be
// approved, past this request. When a paired device signs a CLI in, this PC
// says who did, and as which account (decision 0034): a sign-in to another
// account would send the sessions there.
func (c *client) StartSignIn(id string) (app.SignInStart, error) {
	return c.svc.StartSignIn(context.Background(), id, c.device.Name)
}

// A sign-in's terminal is the device's that started it: another can't read
// it or type in it. Starting one ends with the request; the CLI doesn't.
func (c *client) StartSignInTerminal(id string, cols, rows int) (string, error) {
	return c.svc.StartSignInTerminal(context.Background(), id, c.device.ID, c.device.Name, cols, rows)
}

func (c *client) ReadSignInTerminal(ctx context.Context, key string, from int) (app.TerminalOutput, error) {
	return c.svc.ReadSignInTerminal(ctx, key, c.device.ID, from)
}

func (c *client) WriteSignInTerminal(key, text string) error {
	return c.svc.WriteSignInTerminal(key, c.device.ID, text)
}

func (c *client) ResizeSignInTerminal(key string, cols, rows int) error {
	return c.svc.ResizeSignInTerminal(key, c.device.ID, cols, rows)
}

func (c *client) CloseSignInTerminal(key string) { c.svc.CloseSignInTerminal(key, c.device.ID) }

// What a paired device changes in the CLIs' setup, this PC says (decision
// 0054). A download goes on if the device goes to sleep: the API's calls
// last as long as UNCLI, not the request.
func (c *client) said(provider, did string, err error) {
	if err == nil {
		c.svc.SetUpFrom(c.device.Name, provider, did)
	}
}

func (c *client) InstallCLI() (app.CLIStatus, error) { return c.InstallProvider("") }

func (c *client) InstallProvider(id string) (app.CLIStatus, error) {
	st, err := c.API.InstallProvider(id)
	c.said(st.Provider, "installed "+c.svc.ProviderName(st.Provider)+" "+st.Version, err)
	return st, err
}

func (c *client) SetCLIVersion(version string) (app.CLIStatus, error) {
	return c.SetProviderVersion("", version)
}

func (c *client) SetProviderVersion(id, version string) (app.CLIStatus, error) {
	st, err := c.API.SetProviderVersion(id, version)
	c.said(st.Provider, "changed "+c.svc.ProviderName(st.Provider)+" to "+st.Version, err)
	return st, err
}

// EnablePlugin lets a plugin's program run here: the device's screen lock
// is asked for first (decision 0057).
func (c *client) EnablePlugin(id, hash string) error {
	if err := c.locked(); err != nil {
		return err
	}
	err := c.API.EnablePlugin(id, hash)
	c.said(id, "enabled the "+c.svc.ProviderName(id)+" plugin", err)
	return err
}

func (c *client) DisablePlugin(id string) error {
	err := c.API.DisablePlugin(id)
	c.said(id, "disabled the "+c.svc.ProviderName(id)+" plugin", err)
	return err
}

func (c *client) InstallHubPlugin(id string) ([]app.Provider, error) {
	ps, err := c.API.InstallHubPlugin(id)
	c.said(id, "installed the "+c.svc.ProviderName(id)+" plugin from the hub", err)
	return ps, err
}

func (c *client) RemovePlugin(id string) ([]app.Provider, error) {
	name := c.svc.ProviderName(id) // gone once it's removed
	ps, err := c.API.RemovePlugin(id)
	c.said(id, "uninstalled the "+name+" plugin", err)
	return ps, err
}

// SignIn, SubmitLoginCode and CancelSignIn sign in the first provider, for
// an older UNCLI paired with this one.
func (c *client) SignIn() (app.SignInStart, error) { return c.StartSignIn("") }

func (c *client) SubmitLoginCode(code string) (app.CLIStatus, error) {
	return c.svc.FinishSignIn(context.Background(), "", code)
}

func (c *client) CancelSignIn() { c.svc.StopSignIn("") }

var rpcNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range rpcMethods {
		m[n] = true
	}
	return m
}()

// RPCMethods lists the methods a paired device may call, sorted.
func RPCMethods() []string {
	out := append([]string(nil), rpcMethods...)
	sort.Strings(out)
	return out
}

// AnswerApproval records which device answered (decision 0022).
func (c *client) AnswerApproval(sessionID, requestID, decision, scope string) error {
	return c.svc.Sessions.AnswerFrom(sessionID, requestID, decision, scope, c.device.Name)
}

func (c *client) AnswerAsk(sessionID, requestID string, allow bool, answers map[string]string, note string) error {
	return c.svc.Sessions.AnswerAskFrom(sessionID, requestID, allow, answers, note, c.device.Name)
}

// Focus is the session the device shows ("" for none): it is read, and a
// turn ending there stays read, without taking the window's focus (the
// window's notifications still follow what's shown there). It's forgotten
// when the device's last event stream closes.
func (c *client) Focus(sessionID string) {
	c.svc.Sessions.Showing(c.device.ID, sessionID)
}

// Send takes attachments uploaded to the server or pasted images, never a
// path on the server chosen by the client.
func (c *client) Send(sessionID, text string, attachments []app.AttachmentRef) error {
	return c.SendWith(sessionID, text, attachments, app.SendOptions{})
}

// SendWith is Send with the turn's options (an embedding host's context).
func (c *client) SendWith(sessionID, text string, attachments []app.AttachmentRef, opts app.SendOptions) error {
	for _, r := range attachments {
		if r.Path != "" {
			return errors.New("attach files by uploading them")
		}
	}
	return c.API.SendWith(sessionID, text, attachments, opts)
}

// Queue takes attachments as Send does: uploaded, never a path.
func (c *client) Queue(sessionID, text string, attachments []app.AttachmentRef, opts app.SendOptions) error {
	for _, r := range attachments {
		if r.Path != "" {
			return errors.New("attach files by uploading them")
		}
	}
	return c.API.Queue(sessionID, text, attachments, opts)
}

// A device browses and starts sessions in folders on the server's own
// drives, never on a network path: reaching one makes Windows connect out
// and offer the user's credentials to whatever answers.
var errNetworkPath = errors.New("choose a folder on this PC's own drives, not a network path")

func networkPath(p string) bool {
	p = strings.TrimSpace(p)
	slash := func(b byte) bool { return b == '\\' || b == '/' } // Windows takes either, mixed too
	return len(p) > 1 && slash(p[0]) && slash(p[1])
}

func (c *client) ListFolder(path string) (app.FolderListing, error) {
	if networkPath(path) {
		return app.FolderListing{}, errNetworkPath
	}
	return c.API.ListFolder(path)
}

// MakeFolder, FolderTemplate and ApplyFolderTemplate work on the server's
// own drives, as ListFolder browses them; a template is applied only where
// it makes its folder on them too.
func (c *client) MakeFolder(parent, name string) (string, error) {
	if networkPath(parent) {
		return "", errNetworkPath
	}
	return c.API.MakeFolder(parent, name)
}

func (c *client) FolderTemplate(path string) (app.FolderTemplate, error) {
	if networkPath(path) {
		return app.FolderTemplate{}, errNetworkPath
	}
	return c.API.FolderTemplate(path)
}

func (c *client) ApplyFolderTemplate(path string, values map[string]string) (string, error) {
	tpl, err := c.FolderTemplate(path)
	if err != nil {
		return "", err
	}
	if networkPath(tpl.Target) {
		return "", errNetworkPath
	}
	return c.API.ApplyFolderTemplate(path, values)
}

func (c *client) CreateSession(profileID, workdir, model, container, provider string, shares []string) (app.CreatedSession, error) {
	if networkPath(workdir) {
		return app.CreatedSession{}, errNetworkPath
	}
	return c.API.CreateSession(profileID, workdir, model, container, provider, shares)
}

// GitRepo looks at a folder on the server's own drives.
func (c *client) GitRepo(folder string) worktree.Repo {
	if networkPath(folder) {
		return worktree.Repo{}
	}
	return c.API.GitRepo(folder)
}

// SuggestedContainers reads a project's suggestions in a folder on the
// server's own drives, as ListFolder browses them.
func (c *client) SuggestedContainers(folder string) (app.Suggestions, error) {
	if networkPath(folder) {
		return app.Suggestions{}, errNetworkPath
	}
	return c.API.SuggestedContainers(folder)
}

// ImportContainer and BuildContainer record the device, and the server
// says so (decision 0033).
func (c *client) ImportContainer(ctx context.Context, p app.ContainerProfile, repo, suggestion string) error {
	if networkPath(repo) {
		return errNetworkPath
	}
	return c.svc.ImportContainerFrom(ctx, p, repo, suggestion, c.device.Name)
}

func (c *client) BuildContainer(id string) error { return c.svc.BuildContainerFrom(id, c.device.Name) }

// The rest of what Settings → Containers does (decision 0055), recorded the
// same way. Whatever device saves one, a container's folders must be on a
// drive, never a network path (app's validFolders).
func (c *client) SaveContainer(p app.ContainerProfile) error {
	return c.svc.SaveContainerFrom(p, c.device.Name)
}

func (c *client) RemoveContainer(ctx context.Context, id string) error {
	return c.svc.RemoveContainerFrom(context.WithoutCancel(ctx), id, c.device.Name)
}

func (c *client) RemoveContainerConfig(ctx context.Context, id string) error {
	return c.svc.RemoveContainerConfigFrom(context.WithoutCancel(ctx), id, c.device.Name)
}

func (c *client) StopContainers(ctx context.Context) error {
	return c.svc.StopContainersFrom(context.WithoutCancel(ctx), c.device.Name)
}

// saidOwn is said for the provider with a sign-in made for containers.
func (c *client) saidOwn(did string, err error) {
	for _, p := range c.svc.Providers() {
		if p.Containers != nil && p.Containers.SignIn == "own" {
			c.said(p.ID, fmt.Sprintf(did, p.Name), err)
		}
	}
}

func (c *client) FinishContainerSignIn(code string) error {
	err := c.API.FinishContainerSignIn(code)
	c.saidOwn("signed %s in for containers", err)
	return err
}

func (c *client) SignOutContainers() error {
	err := c.API.SignOutContainers()
	c.saidOwn("signed %s out of containers", err)
	return err
}

func (c *client) FinishContainerAccountSignIn(code string) error {
	err := c.API.FinishContainerAccountSignIn(code)
	c.saidOwn("signed %s in for containers, with the whole account,", err)
	return err
}

func (c *client) SignOutContainerAccount() error {
	err := c.API.SignOutContainerAccount()
	c.saidOwn("signed %s's whole account out of containers", err)
	return err
}

func (c *client) SignOutGuests(id string) error {
	err := c.API.SignOutGuests(id)
	c.said(id, "signed "+c.svc.ProviderName(id)+" out of containers", err)
	return err
}

// CreateSessionWith is CreateSession with its options: a title, more
// folders (on the server's own drives, as its own folder is), and an
// embedding host's meta.
func (c *client) CreateSessionWith(profileID, workdir, model, container, provider string, shares []string, opts app.CreateOptions) (app.CreatedSession, error) {
	if networkPath(workdir) || slices.ContainsFunc(opts.Folders, func(f store.Folder) bool { return networkPath(f.Path) }) {
		return app.CreatedSession{}, errNetworkPath
	}
	return c.API.CreateSessionWith(profileID, workdir, model, container, provider, shares, opts)
}

// ArtifactLink is a signed link to an artifact, to open it in the
// device's browser.
func (c *client) ArtifactLink(sessionID string, ref app.ArtifactRef) (string, error) {
	if _, err := c.svc.ReadArtifact(sessionID, ref); err != nil {
		return "", err
	}
	return c.server.links.artifact(c.device.ID, sessionID, ref), nil
}

// Push (decision 0021): each device subscribes its own browser and picks
// what it's told; nothing here touches another device's.

var errNoPush = errors.New("notifications aren't available on this server")

func (c *client) pusher() (*push.Pusher, error) {
	if c.server.push == nil {
		return nil, errNoPush
	}
	return c.server.push, nil
}

// PushKey is the key the device's browser subscribes with.
func (c *client) PushKey() (string, error) {
	p, err := c.pusher()
	if err != nil {
		return "", err
	}
	return p.PublicKey(), nil
}

func (c *client) PushState() (push.State, error) {
	p, err := c.pusher()
	if err != nil {
		return push.State{}, err
	}
	return p.StateOf(c.device.ID), nil
}

// PushSubscribe subscribes this device's browser. A call that was already
// on its way when the device was revoked doesn't bring the subscription
// back: revoking marks the device before it forgets its subscription.
func (c *client) PushSubscribe(sub push.Subscription) error {
	p, err := c.pusher()
	if err != nil {
		return err
	}
	if err := p.Subscribe(c.device.ID, sub); err != nil {
		return err
	}
	if c.server.links.isRevoked(c.device.ID) {
		_ = p.Forget(c.device.ID)
		return errors.New("this device is no longer paired")
	}
	return nil
}

func (c *client) PushUnsubscribe() error {
	p, err := c.pusher()
	if err != nil {
		return err
	}
	return p.Forget(c.device.ID)
}

// SetPushNotifications sets what this device is told: all, approvals or off.
func (c *client) SetPushNotifications(setting string) error {
	p, err := c.pusher()
	if err != nil {
		return err
	}
	return p.SetSetting(c.device.ID, setting)
}

// TestPush sends this device a sample notification.
func (c *client) TestPush(ctx context.Context) error {
	p, err := c.pusher()
	if err != nil {
		return err
	}
	return p.Test(ctx, c.device.ID, push.Note{Title: "UNCLI", Body: "Notifications are on. You'll get one like this when a session needs you.", Tag: "test"})
}

// UploadLink is a signed link to a file the device uploaded.
func (c *client) UploadLink(id string) (string, error) {
	if _, err := c.svc.UploadPath(id); err != nil {
		return "", err
	}
	return c.server.links.upload(c.device.ID, id), nil
}
