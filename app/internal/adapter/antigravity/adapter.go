// Package antigravity is the Antigravity CLI (agy) adapter: installer,
// command builder, the state folders its sessions run with, and its MCP
// servers. The CLI runs over ACP (`agy acp`, decision 0050), spoken by
// UNCLI's ACP driver (internal/adapter/manifest) from acp.yaml: it asks
// UNCLI about each tool call and waits for the answer. Behaviour is pinned
// by the recorded streams in testdata/streams/antigravity/<version>/.
package antigravity

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	plugin "github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/attach"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// PinnedVersion is the Antigravity CLI release this build of UNCLI is tested with.
const PinnedVersion = "1.6.4"

//go:embed acp.yaml
var acpYAML []byte

var acpManifest = sync.OnceValue(func() *plugin.Manifest {
	m, err := plugin.Parse(acpYAML)
	if err != nil {
		panic("antigravity: acp.yaml: " + err.Error())
	}
	return m
})

type Adapter struct {
	installer *Installer
	// StateDir is the CLI's state folder, UNCLI's own (--gemini_dir): its
	// conversations, logs and configuration.
	StateDir string
	acp      *plugin.Adapter // the ACP conversation, from acp.yaml
	// In a container (guest.go): where, and the user's own MCP servers.
	guest *core.GuestPlace
	user  map[string]json.RawMessage
}

func New(installer *Installer, stateDir string) *Adapter {
	return &Adapter{installer: installer, StateDir: stateDir, acp: plugin.New(acpManifest(), nil, stateDir, "")}
}

func (a *Adapter) ID() string { return "antigravity" }

func (a *Adapter) Installer() core.Installer { return a.installer }

// StatePaths: writing to the CLI's own state (its brain, artifacts and
// transcripts) is its bookkeeping, not a change to the user's files.
func (a *Adapter) StatePaths() []string {
	if a.guest != nil {
		return a.acp.StatePaths()
	}
	// A session's own state folder (mcp.go) links to the shared one, and
	// the CLI reads its MCP tools' schemas through it.
	return []string{filepath.Join(a.StateDir, cliData), filepath.Join(a.StateDir, "sessions")}
}

// Capabilities: an ACP agent's (it asks about tool calls, can be stopped
// mid-turn and switches models live), and a session is given MCP servers
// through a state folder of its own (mcp.go).
func (a *Adapter) Capabilities() core.Capabilities {
	c := a.acp.Capabilities()
	c.UsageReporting, c.HostTools = true, true
	// The CLI plays audio and video to the model; a model that can't take
	// them (its Claude ones) is told so and says so.
	c.Attachments = attach.Types()
	// An isolated session (Chat) still gets the user's own MCP servers
	// when it shares them (stateFor: the session's own config holds them,
	// or leaves them out).
	c.SharedTools = true
	// It neither reports its MCP servers nor signs them in while it runs
	// headless (it wants a code pasted into its own window): UNCLI lists
	// them, signs in itself and gives it the token (decision 0048).
	c.MCPSignIn, c.MCPOwnAuth = true, true
	return c
}

// childEnv is applied to every CLI process: the pinned binary must never
// update itself.
func childEnv(extra map[string]string) map[string]string {
	env := map[string]string{"AGY_CLI_DISABLE_AUTO_UPDATE": "true"}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

func (a *Adapter) stateArg() string { return geminiDir(a.seenState(a.StateDir)) }

func geminiDir(dir string) string { return "--gemini_dir=" + dir }

// seenState is a session's state folder as its CLI sees it.
func (a *Adapter) seenState(dir string) string {
	if a.guest != nil {
		return a.guest.GuestState
	}
	return dir
}

// askRules make the CLI ask UNCLI about every kind of call that has a
// permission resource: by default it lets reads and writes in its folder
// through without asking (1.6.1). A bare "*" doesn't match those, so each
// kind is named.
var askRules = []string{"read_file(*)", "write_file(*)", "command(*)", "mcp(*)", "url(*)"}

// BuildCommand starts the CLI as an ACP agent. It asks UNCLI about each
// call the ask rules cover (writeSettings) and waits for the answer: one
// that never comes, or UNCLI gone, runs nothing. Profiles' tool lists and
// permission modes are UNCLI's to apply, as it answers.
func (a *Adapter) BuildCommand(bin string, s core.LaunchSpec) (core.Command, error) {
	if a.StateDir == "" {
		return core.Command{}, errors.New("the Antigravity adapter has no state folder")
	}
	state, err := a.stateFor(s)
	if err != nil {
		return core.Command{}, err
	}
	if err := a.writeSettings(); err != nil {
		return core.Command{}, err
	}
	if state != a.StateDir {
		if err := a.writeHooks(a.StateDir, nil); err != nil {
			return core.Command{}, fmt.Errorf("removing UNCLI's old hooks: %w", err)
		}
	}
	if err := a.writeHooks(state, s.Limits); err != nil {
		return core.Command{}, fmt.Errorf("the hook that keeps the session's limits: %w", err)
	}
	args := []string{geminiDir(a.seenState(state))}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	if s.Effort != "" {
		args = append(args, "--effort", s.Effort)
	}
	return core.Command{Path: bin, Args: append(args, "acp"), Env: childEnv(s.Env)}, nil
}

// writeSettings puts the ask rules into the CLI's settings.json, in the
// shared antigravity-cli folder every session's state folder links to,
// keeping whatever else the CLI keeps there.
func (a *Adapter) writeSettings() error {
	dir := filepath.Join(a.StateDir, cliData)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "settings.json")
	settings := map[string]any{}
	if b, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, &settings); err != nil {
			return fmt.Errorf("the Antigravity CLI's settings.json: %w", err)
		}
	}
	perms, _ := settings["permissions"].(map[string]any)
	if perms == nil {
		perms = map[string]any{}
	}
	perms["ask"] = askRules
	settings["permissions"] = perms
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return writeIfChanged(path, b, 0o644)
}

// NewDriver speaks ACP with one CLI process. Its MCP servers are in its
// state folder's config (stateFor), so session/new names none of them.
func (a *Adapter) NewDriver(spec core.LaunchSpec) core.Driver {
	servers, _, _ := a.serversFor(spec) // on an error the CLI doesn't start (stateFor)
	return a.acp.NewDriverFor(spec, slices.Sorted(maps.Keys(servers)))
}

// AuthStatusCommand lists the models, which needs a signed-in account; the
// CLI has no status command of its own.
func (a *Adapter) AuthStatusCommand(bin string) core.Command {
	return core.Command{Path: bin, Args: []string{a.stateArg(), "models"}, Env: childEnv(nil)}
}

// ParseAuthStatus: a model list means the CLI is signed in.
func (a *Adapter) ParseAuthStatus(out []byte) (core.AuthInfo, error) {
	ms := ParseModels(out)
	return core.AuthInfo{LoggedIn: len(ms) > 0, Method: "Google"}, nil
}

func (a *Adapter) LightModels() []string { return a.acp.LightModels() }

// OwnRead: the CLI has the model read an MCP tool's description from a file
// before it calls it, in <state>/antigravity-cli/mcp, through the session's
// own state folder or the shared one it links to (1.6.4). Nothing else of
// its state: other conversations are in there.
func (a *Adapter) OwnRead(path string) bool {
	rel, err := filepath.Rel(a.StateDir, path)
	if err != nil {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) > 2 && parts[0] == "sessions" {
		parts = parts[2:]
	}
	return len(parts) > 2 && parts[0] == cliData && parts[1] == "mcp"
}

// Forget removes a session's own state folder (mcp.go), whose config can
// hold a host's token. Its links to the shared folders go, not what they
// lead to (os.RemoveAll follows none; a test checks).
func (a *Adapter) Forget(session string) error {
	if session == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(a.StateDir, "sessions", safeName(session)))
}

// ParseModels lists the models from the sign-in check's output.
func (a *Adapter) ParseModels(out []byte) []core.ModelInfo { return ParseModels(out) }

// ParseModels reads "agy models": one model a line, its id and display
// name separated by a tab.
func ParseModels(out []byte) []core.ModelInfo {
	var ms []core.ModelInfo
	for _, l := range strings.Split(string(out), "\n") {
		id, name, ok := strings.Cut(strings.TrimSpace(l), "\t")
		if !ok || id == "" || strings.ContainsAny(id, " :") {
			continue
		}
		ms = append(ms, core.ModelInfo{Value: id, Resolved: id, DisplayName: strings.TrimSpace(name)})
	}
	return ms
}

// LoginCommand prints a link and takes the code its page shows on stdin
// (1.6.1). The sign-in is kept in the OS keyring, shared with the
// Antigravity app.
func (a *Adapter) LoginCommand(bin string) core.Command {
	return core.Command{Path: bin, Args: []string{a.stateArg(), "login", "--no-browser"}, Env: childEnv(nil)}
}

// loginURLRE is the whole link: the line it's on has ended.
var loginURLRE = regexp.MustCompile(`https://accounts\.google\.com/\S+[?&]\S+\s`)

func (a *Adapter) LoginURL(out []byte) (string, bool) {
	u := strings.TrimSpace(string(loginURLRE.Find(out)))
	return u, u != ""
}

// The driver writes the turns and controls; these are for the core's
// interface, which a DriverAdapter's session doesn't use.
func (a *Adapter) EncodeTurn(t core.UserTurn) ([]byte, error)  { return a.acp.EncodeTurn(t) }
func (a *Adapter) EncodeControl(c core.Control) ([]byte, bool) { return a.acp.EncodeControl(c) }
func (a *Adapter) NewParser() core.Parser                      { return a.acp.NewParser() }

// LostConversation: asked to resume a conversation it doesn't have.
func (a *Adapter) LostConversation(stderr string) bool {
	s := strings.ToLower(stderr)
	return strings.Contains(s, "conversation") && (strings.Contains(s, "not found") || strings.Contains(s, "no such"))
}

func writeIfChanged(path string, b []byte, mode os.FileMode) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
