// Package hub is UNCLI's plugin hub: the community repository of provider
// plugins (uncli-cli-plugins), its index and how UNCLI reads it (decision
// 0039). The repository's own tooling (cmd/uncli-plugin) builds the index
// with this package, so the two can't disagree about its format.
package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
)

// Repo is the hub's repository.
const Repo = "https://github.com/harvey-withington/uncli-cli-plugins"

// IndexURL is the index, published as an asset of the repository's rolling
// "latest" release whenever its plugins change.
const IndexURL = Repo + "/releases/download/latest/index.json"

// Format is the index's format; a newer one is read as far as UNCLI can.
const Format = 1

// InfoFile is a plugin's own description in the repository, beside its
// manifest.
const InfoFile = "plugin.json"

// Index is what the hub offers.
type Index struct {
	Format  int     `json:"format"`
	Plugins []Entry `json:"plugins"`
}

// Entry is one plugin in the index: what its plugin.json says, its status
// from its reports, and its files (the manifest, and an npm plugin's
// lockfile), with the manifest's hash.
type Entry struct {
	Info
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Protocol   string            `json:"protocol"`   // lines or acp
	Install    string            `json:"install"`    // download, archive or npm
	CLIVersion string            `json:"cliVersion"` // the CLI version it pins
	Platforms  []string          `json:"platforms"`  // goos/goarch it has builds for; npm: every Node platform
	Status     string            `json:"status"`     // tested, untested or broken (Status)
	Hash       string            `json:"hash"`       // sha256 of provider.yaml, as UNCLI hashes it when enabling
	Files      map[string]string `json:"files"`      // name → content
}

// Info is a plugin's plugin.json: what the manifest doesn't say.
type Info struct {
	Description string   `json:"description"`
	Homepage    string   `json:"homepage,omitempty"`
	Maintainers []string `json:"maintainers,omitempty"` // GitHub logins
	Reports     []Report `json:"reports,omitempty"`
}

// Report is someone saying how the plugin went, made from a report issue.
type Report struct {
	Works        bool   `json:"works"`
	Hash         string `json:"hash"`         // the manifest it was about
	CLIVersion   string `json:"cliVersion"`   // the CLI version that ran
	UNCLIVersion string `json:"uncliVersion"` // the UNCLI that ran it
	Platform     string `json:"platform"`     // goos/goarch
	Date         string `json:"date"`         // YYYY-MM-DD
	By           string `json:"by"`           // a GitHub login
	Issue        int    `json:"issue,omitempty"`
	Notes        string `json:"notes,omitempty"`
}

// Status is what the reports for the manifest as it is (hash) say: broken
// when the newest says it didn't work, tested when one says it did, else
// untested. A changed manifest starts untested again.
func Status(reports []Report, hash string) string {
	var latest *Report
	tested := false
	for i := range reports {
		r := &reports[i]
		if !strings.EqualFold(r.Hash, hash) {
			continue
		}
		if latest == nil || r.Date >= latest.Date {
			latest = r
		}
		tested = tested || r.Works
	}
	switch {
	case latest != nil && !latest.Works:
		return "broken"
	case tested:
		return "tested"
	}
	return "untested"
}

// Hash is a manifest's hash as UNCLI keeps it (manifest.Load).
func Hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ReadPlugin reads a plugin's folder in the repository as an index entry,
// checking it as UNCLI would load it. builtin are the ids plugins can't use.
func ReadPlugin(dir string, builtin []string) (Entry, error) {
	id := filepath.Base(dir)
	src, err := os.ReadFile(filepath.Join(dir, manifest.File))
	if err != nil {
		return Entry{}, err
	}
	m, err := manifest.Parse(src)
	if err != nil {
		return Entry{}, err
	}
	if m.ID != id {
		return Entry{}, fmt.Errorf("its id is %q but its folder is %q: they must be the same", m.ID, id)
	}
	if slices.Contains(builtin, id) {
		return Entry{}, fmt.Errorf("%q is a built-in provider's id", id)
	}
	e := Entry{ID: id, Name: m.Name, Protocol: m.Protocol, CLIVersion: m.Install.Pinned, Hash: Hash(src),
		Files: map[string]string{manifest.File: string(src)}}
	if e.Protocol == "" {
		e.Protocol = "lines"
	}
	if raw, err := os.ReadFile(filepath.Join(dir, InfoFile)); err != nil {
		return Entry{}, fmt.Errorf("%s: %w", InfoFile, err)
	} else if err := decodeStrict(raw, &e.Info); err != nil {
		return Entry{}, fmt.Errorf("%s: %w", InfoFile, err)
	}
	if strings.TrimSpace(e.Description) == "" {
		return Entry{}, fmt.Errorf("%s: a description is needed", InfoFile)
	}
	switch {
	case m.Install.NPM != nil:
		e.Install, e.Platforms = "npm", []string{"windows/amd64", "windows/arm64", "linux/amd64", "darwin/arm64"}
		lock, err := os.ReadFile(filepath.Join(dir, manifest.LockFile))
		if err != nil {
			return Entry{}, err
		}
		if !strings.EqualFold(Hash(lock), m.Install.NPM.Lock) {
			return Entry{}, fmt.Errorf("%s isn't the one install.npm.lock names", manifest.LockFile)
		}
		e.Files[manifest.LockFile] = string(lock)
	default:
		e.Install = "download"
		for plat, b := range m.Install.Builds[m.Install.Pinned] {
			e.Platforms = append(e.Platforms, plat)
			if b.Archive != "" || b.Path != "" {
				e.Install = "archive"
			}
		}
		sort.Strings(e.Platforms)
	}
	e.Status = Status(e.Reports, e.Hash)
	return e, nil
}

// BuildIndex reads every plugin folder in dir; all must be sound.
func BuildIndex(dir string, builtin []string) (Index, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Index{}, err
	}
	idx := Index{Format: Format, Plugins: []Entry{}}
	var errs []error
	for _, d := range entries {
		if !d.IsDir() {
			continue
		}
		e, err := ReadPlugin(filepath.Join(dir, d.Name()), builtin)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d.Name(), err))
			continue
		}
		idx.Plugins = append(idx.Plugins, e)
	}
	sort.Slice(idx.Plugins, func(i, j int) bool { return idx.Plugins[i].ID < idx.Plugins[j].ID })
	return idx, errors.Join(errs...)
}

// Builtin are the built-in providers' ids, which plugins can't take.
var Builtin = []string{"claude", "antigravity"}

// ParseIndex reads an index. A newer format is read as far as this UNCLI
// can; each manifest is checked again when it's installed.
func ParseIndex(b []byte) (Index, error) {
	var idx Index
	if err := json.Unmarshal(b, &idx); err != nil {
		return Index{}, fmt.Errorf("the plugin hub's index: %w", err)
	}
	if idx.Format < 1 {
		return Index{}, errors.New("the plugin hub's index has no format")
	}
	return idx, nil
}

func decodeStrict(b []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
