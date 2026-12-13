package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
)

// Plugins reach the hub as issues, filled in by UNCLI's Share and Report
// buttons (or by hand): the repository's workflow hands the issue's body
// to cmd/uncli-plugin, which turns it into a change to the plugin's folder
// with these, and a pull request a maintainer merges. Nothing in the issue
// is ever run.

// Issue form fields, as the repository's forms name them (their ids) and
// GitHub renders them (their labels, as ### headings).
const (
	FieldManifest    = "Manifest"
	FieldDescription = "What it is"
	FieldHomepage    = "Homepage"
	FieldContext     = "How it was tried"
	FieldPlugin      = "Plugin"
	FieldWorks       = "Did it work?"
	FieldHash        = "Manifest hash"
	FieldCLIVersion  = "CLI version"
	FieldUNCLI       = "UNCLI version"
	FieldPlatform    = "Platform"
	FieldNotes       = "What happened"
)

// Fields reads an issue form's body: each "### Label" heading's text, a
// fenced block's content without its fences, "_No response_" as empty.
func Fields(body string) map[string]string {
	out := map[string]string{}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	parts := strings.Split("\n"+body, "\n### ")
	for _, p := range parts[1:] {
		label, text, _ := strings.Cut(p, "\n")
		text = strings.TrimSpace(text)
		if fenced := fenceRE.FindStringSubmatch(text); fenced != nil {
			text = fenced[1]
		}
		if text == "_No response_" {
			text = ""
		}
		out[strings.TrimSpace(label)] = text
	}
	return out
}

var fenceRE = regexp.MustCompile("(?s)^```[a-zA-Z]*\n(.*?)\n?```$")

// Submission is a plugin shared through the submission form.
type Submission struct {
	Manifest    []byte
	Description string
	Homepage    string
	By          string // the issue's author
}

// ApplySubmission writes a submitted plugin into plugins (a new folder, or
// an update of one), and returns its id and whether it was new. An npm
// plugin's lockfile is made afterwards (Lock), since an issue can't carry
// one: the lock the manifest names is then the one made.
func ApplySubmission(plugins string, s Submission) (string, bool, error) {
	m, err := manifest.Parse(s.Manifest)
	if err != nil {
		return "", false, err
	}
	for _, b := range Builtin {
		if m.ID == b {
			return "", false, fmt.Errorf("%q is a built-in provider's id", m.ID)
		}
	}
	dir := filepath.Join(plugins, m.ID)
	info := Info{}
	isNew := true
	if raw, err := os.ReadFile(filepath.Join(dir, InfoFile)); err == nil {
		isNew = false
		if err := json.Unmarshal(raw, &info); err != nil {
			return "", false, fmt.Errorf("%s/%s: %w", m.ID, InfoFile, err)
		}
	}
	if d := strings.TrimSpace(s.Description); d != "" {
		info.Description = d
	}
	if info.Description == "" {
		return "", false, errors.New("say what the CLI is, under \"What it is\"")
	}
	if h := strings.TrimSpace(s.Homepage); h != "" {
		if !strings.HasPrefix(h, "https://") {
			return "", false, errors.New("the homepage must be an https link")
		}
		info.Homepage = h
	}
	if s.By != "" && !containsFold(info.Maintainers, s.By) {
		info.Maintainers = append(info.Maintainers, s.By)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false, err
	}
	if err := os.WriteFile(filepath.Join(dir, manifest.File), s.Manifest, 0o644); err != nil {
		return "", false, err
	}
	return m.ID, isNew, writeInfo(dir, info)
}

// ApplyReport adds a report to its plugin's plugin.json.
func ApplyReport(plugins string, fields map[string]string, by string, issue int, today time.Time) (string, Report, error) {
	id := strings.TrimSpace(fields[FieldPlugin])
	dir := filepath.Join(plugins, id)
	if !idRE.MatchString(id) {
		return "", Report{}, fmt.Errorf("%q isn't a plugin's id", id)
	}
	raw, err := os.ReadFile(filepath.Join(dir, InfoFile))
	if err != nil {
		return "", Report{}, fmt.Errorf("there's no plugin %q in the hub", id)
	}
	var info Info
	if err := json.Unmarshal(raw, &info); err != nil {
		return "", Report{}, err
	}
	var works bool
	switch w := strings.ToLower(strings.TrimSpace(fields[FieldWorks])); {
	case strings.HasPrefix(w, "yes"):
		works = true
	case strings.HasPrefix(w, "no"):
	default:
		return "", Report{}, errors.New("say whether it worked: Yes or No")
	}
	hash := strings.ToLower(strings.TrimSpace(fields[FieldHash]))
	if !hashRE.MatchString(hash) {
		return "", Report{}, errors.New("the manifest hash is the 64 characters UNCLI fills in")
	}
	r := Report{Works: works, Hash: hash, CLIVersion: short(fields[FieldCLIVersion], 40), UNCLIVersion: short(fields[FieldUNCLI], 40),
		Platform: short(fields[FieldPlatform], 40), Date: today.Format("2006-01-02"), By: by, Issue: issue, Notes: short(fields[FieldNotes], 500)}
	info.Reports = append(info.Reports, r)
	return id, r, writeInfo(dir, info)
}

var (
	idRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)
	hashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func short(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func containsFold(l []string, s string) bool {
	for _, x := range l {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

func writeInfo(dir string, info Info) error {
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, InfoFile), append(b, '\n'), 0o644)
}
