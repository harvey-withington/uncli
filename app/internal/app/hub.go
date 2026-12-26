package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/buildinfo"
	"github.com/harvey-withington/uncli/app/internal/hub"
)

// The plugin hub (decision 0039): the community repository of provider
// plugins, listed in Settings → AI Providers. Installing one writes its
// files into the plugins folder and loads it at once; it starts disabled,
// like any plugin, until the user enables it as it is. Sharing a plugin
// and reporting how one went are issues on the hub's repository, filled in
// here and opened in the browser, so UNCLI needs no GitHub account.

// hubMark is kept in a plugin's folder when it came from the hub: the
// manifest's hash as installed, so an update can be told from local edits.
const hubMark = ".hub.json"

// HubListing is what Settings shows of the hub.
type HubListing struct {
	Repo    string      `json:"repo"`
	Plugins []HubPlugin `json:"plugins"`
	Fetched string      `json:"fetched,omitempty"` // when the index was last read from the hub (RFC 3339); "" for UNCLI's own copy
	Error   string      `json:"error,omitempty"`   // why the last refresh failed
}

// HubPlugin is a plugin in the hub, and how it stands here.
type HubPlugin struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Homepage    string   `json:"homepage,omitempty"`
	Maintainers []string `json:"maintainers,omitempty"`
	Status      string   `json:"status"` // tested, untested or broken
	Works       int      `json:"works"`  // reports that it worked, for its manifest as it is
	Broken      int      `json:"broken"` // and that it didn't
	CLIVersion  string   `json:"cliVersion"`
	Protocol    string   `json:"protocol"`
	Install     string   `json:"install"` // download, archive or npm
	Fits        bool     `json:"fits"`    // it has a build for this computer
	// Installed: "" (not here), "same" (as the hub has it), "update" (the
	// hub has a newer one), "edited" (changed here since it was installed)
	// or "local" (a plugin of the same id that didn't come from the hub).
	Installed string `json:"installed"`
}

type hubMarkFile struct {
	Hash      string `json:"hash"`
	Installed string `json:"installed"`
}

func platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

// PluginHub lists the hub's plugins: from the copy UNCLI has, or read from
// the hub afresh when refresh is set.
func (s *Service) PluginHub(ctx context.Context, refresh bool) HubListing {
	cp := s.hub.Current()
	if refresh {
		cp = s.hub.Refresh(ctx)
	}
	out := HubListing{Repo: hub.Repo, Plugins: []HubPlugin{}, Error: cp.Error}
	if !cp.Fetched.IsZero() {
		out.Fetched = cp.Fetched.UTC().Format(time.RFC3339)
	}
	for _, e := range cp.Index.Plugins {
		p := HubPlugin{ID: e.ID, Name: e.Name, Description: e.Description, Homepage: e.Homepage, Maintainers: e.Maintainers,
			Status: e.Status, CLIVersion: e.CLIVersion, Protocol: e.Protocol, Install: e.Install,
			Fits: slices.Contains(e.Platforms, platform()), Installed: s.hubInstalled(e)}
		for _, r := range e.Reports {
			if strings.EqualFold(r.Hash, e.Hash) {
				if r.Works {
					p.Works++
				} else {
					p.Broken++
				}
			}
		}
		out.Plugins = append(out.Plugins, p)
	}
	return out
}

func (s *Service) hubInstalled(e hub.Entry) string {
	dir := filepath.Join(s.pluginsDir(), e.ID)
	src, err := os.ReadFile(filepath.Join(dir, manifest.File))
	if err != nil {
		return ""
	}
	have := hub.Hash(src)
	var mark hubMarkFile
	raw, err := os.ReadFile(filepath.Join(dir, hubMark))
	fromHub := err == nil && json.Unmarshal(raw, &mark) == nil
	switch {
	case strings.EqualFold(have, e.Hash):
		return "same"
	case !fromHub:
		return "local"
	case !strings.EqualFold(have, mark.Hash):
		return "edited"
	}
	return "update"
}

// InstallHubPlugin installs a plugin from the hub, or updates one: its
// files replace the folder's, and it's loaded at once. It starts disabled
// (an update too: the user looks at what changed and enables it again).
func (s *Service) InstallHubPlugin(id string) ([]Provider, error) {
	var entry *hub.Entry
	for _, e := range s.hub.Current().Index.Plugins {
		if e.ID == id {
			entry = &e
			break
		}
	}
	if entry == nil {
		return nil, fmt.Errorf("the plugin hub has no plugin %q", id)
	}
	src := []byte(entry.Files[manifest.File])
	if !strings.EqualFold(hub.Hash(src), entry.Hash) {
		return nil, errors.New("the plugin hub's copy of this plugin is damaged: refresh the list and try again")
	}
	m, err := manifest.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("this UNCLI can't use the plugin: %w", err)
	}
	if m.ID != id || slices.Contains(s.builtinIDs(), id) || !validPluginID(id) {
		return nil, fmt.Errorf("the plugin hub's %q isn't a plugin this UNCLI can install", id)
	}
	files := map[string][]byte{manifest.File: src}
	if m.Install.NPM != nil {
		lock := []byte(entry.Files[manifest.LockFile])
		if !strings.EqualFold(hub.Hash(lock), m.Install.NPM.Lock) {
			return nil, fmt.Errorf("the plugin hub's %s for this plugin isn't the one it names", manifest.LockFile)
		}
		files[manifest.LockFile] = lock
	}
	mark, _ := json.Marshal(hubMarkFile{Hash: entry.Hash, Installed: time.Now().UTC().Format(time.RFC3339)})
	files[hubMark] = mark
	if err := os.MkdirAll(s.pluginsDir(), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(s.pluginsDir(), ".install-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), b, 0o644); err != nil {
			return nil, err
		}
	}
	dir := filepath.Join(s.pluginsDir(), id)
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return nil, err
	}
	return s.ReloadPlugins(), nil
}

// RemovePlugin uninstalls a plugin: it's disabled, and its folder and the
// CLI it downloaded are deleted. Its sessions keep their pages and an answer
// in progress is left to finish; what the CLI keeps for itself (its sign-in)
// stays, for installing it again.
func (s *Service) RemovePlugin(id string) ([]Provider, error) {
	p, ok := s.plugin(id)
	if !ok || !validPluginID(id) {
		return nil, fmt.Errorf("no plugin %q", id)
	}
	if err := s.setPluginEnabled(id, ""); err != nil {
		return nil, err
	}
	// A folder that took a built-in's id never ran: that CLI isn't its own.
	s.provMu.RLock()
	own := !contains(s.builtinIDs(), id)
	s.provMu.RUnlock()
	if own && s.Sessions != nil {
		s.Sessions.Reconnect(id) // its idle CLIs end, and let go of their files
	}
	if err := os.RemoveAll(p.folder); err != nil {
		return nil, err
	}
	if own {
		removeDownload(filepath.Join(s.Paths.Cache, "cli", id))
	}
	return s.ReloadPlugins(), nil
}

// removeDownload deletes a CLI's download, whole or not at all: moved aside
// first, which Windows refuses while the CLI runs. One still in use after a
// moment stays in the cache, where installing the plugin again finds it.
func removeDownload(dir string) {
	gone := dir + ".removed"
	_ = os.RemoveAll(gone) // left by one that couldn't be deleted whole
	for try := 0; try < 8; try++ {
		err := os.Rename(dir, gone)
		if err == nil {
			_ = os.RemoveAll(gone)
			return
		}
		if os.IsNotExist(err) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// validPluginID: a folder name in the plugins folder, never a path.
func validPluginID(id string) bool {
	return id != "" && !strings.ContainsAny(id, `/\:.`) && filepath.Base(id) == id
}

// PluginShareURL is the hub's submission form, filled in with a plugin's
// manifest: opened in the browser, it becomes an issue that the hub's
// workflow turns into a pull request.
func (s *Service) PluginShareURL(id string) (string, error) {
	p, ok := s.plugin(id)
	if !ok {
		return "", fmt.Errorf("no plugin %q", id)
	}
	src, err := os.ReadFile(filepath.Join(p.folder, manifest.File))
	if err != nil {
		return "", err
	}
	name := id
	if p.m != nil {
		name = p.m.Name
	}
	q := url.Values{"template": {"plugin.yml"}, "title": {"Plugin: " + name}, "manifest": {strings.TrimSpace(string(src))}}
	if raw, err := os.ReadFile(filepath.Join(p.folder, hub.InfoFile)); err == nil {
		var info hub.Info
		if json.Unmarshal(raw, &info) == nil {
			q.Set("description", info.Description)
			q.Set("homepage", info.Homepage)
		}
	}
	return hub.Repo + "/issues/new?" + q.Encode(), nil
}

// PluginReportURL is the hub's report form, filled in with how a plugin
// went here: the plugin, its manifest's hash, the CLI and UNCLI versions
// and this computer's platform. The user adds what happened.
func (s *Service) PluginReportURL(id string, works bool) (string, error) {
	p, ok := s.plugin(id)
	if !ok || p.err != nil {
		return "", fmt.Errorf("no plugin %q that loads", id)
	}
	answer, how := "Yes", "works"
	if !works {
		answer, how = "No", "doesn't work"
	}
	version := p.m.Install.Pinned
	if c, err := s.cli(id); err == nil {
		version = s.versionOf(c)
	}
	q := url.Values{"template": {"report.yml"}, "title": {fmt.Sprintf("Report: %s %s", id, how)},
		"plugin": {id}, "works": {answer}, "hash": {p.hash}, "cli-version": {version},
		"uncli-version": {buildinfo.Version}, "platform": {platform()}}
	return hub.Repo + "/issues/new?" + q.Encode(), nil
}
