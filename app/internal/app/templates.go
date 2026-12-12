package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	ft "github.com/harvey-withington/folder-templates-2.0/engine"
)

// Making folders while picking one (FolderBrowser): a new empty folder, or
// a folder template applied (Folder Templates 2.0, the engine BRUV uses
// too). A folder is a template when it holds .ft/template.json; applying it
// copies it, renamed and filled in from the values asked for, into its
// target folder (the template's own folder by default).

// FolderTemplate is what applying a template asks for.
type FolderTemplate struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Target      string          `json:"target"` // the folder it's made in
	Params      []TemplateParam `json:"params"`
}

// TemplateParam is one value the template asks for. Internal and unnamed
// parameters (renaming rules) are left out: they take their defaults.
type TemplateParam struct {
	Name        string `json:"name"`
	Prompt      string `json:"prompt"`
	Placeholder string `json:"placeholder"`
	Default     string `json:"default"`
}

func isTemplate(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, ft.ConfigDirName, ft.ConfigFileName))
	return err == nil && !st.IsDir()
}

func loadTemplate(path string) (*ft.Template, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("give a full path")
	}
	tpl, err := ft.Load(path)
	if err != nil {
		return nil, err
	}
	if errs := tpl.Validate(); len(errs) > 0 {
		return nil, fmt.Errorf("the template %q isn't valid: %w", tpl.Name, errors.Join(errs...))
	}
	return tpl, nil
}

// FolderTemplate reads the template in a folder.
func (a *API) FolderTemplate(path string) (FolderTemplate, error) {
	tpl, err := loadTemplate(path)
	if err != nil {
		return FolderTemplate{}, err
	}
	out := FolderTemplate{Name: tpl.Name, Description: tpl.Description, Target: ft.ResolveDefaultTarget(tpl), Params: []TemplateParam{}}
	if out.Name == "" {
		out.Name = filepath.Base(path)
	}
	for _, p := range tpl.Parameters {
		if p.Name == "" || p.Internal() {
			continue
		}
		out.Params = append(out.Params, TemplateParam{Name: p.Name, Prompt: *p.Prompt, Placeholder: deref(p.Placeholder), Default: deref(p.DefaultValue)})
	}
	return out, nil
}

// ApplyFolderTemplate makes a folder from the template in path, in the
// template's target, and returns the folder it made. It never writes into
// a folder that's already there.
func (a *API) ApplyFolderTemplate(path string, values map[string]string) (string, error) {
	tpl, err := loadTemplate(path)
	if err != nil {
		return "", err
	}
	res, err := ft.Generate(tpl, ft.ResolveDefaultTarget(tpl), values, nil, &ft.Options{Conflict: ft.ConflictRefuse})
	if errors.Is(err, ft.ErrTargetExists) {
		return "", errors.New("a folder by that name is already there: choose other values")
	}
	if err != nil {
		return "", err
	}
	return res.RootPath, nil
}

// MakeFolder makes an empty folder in parent and returns its path.
func (a *API) MakeFolder(parent, name string) (string, error) {
	if !filepath.IsAbs(parent) {
		return "", errors.New("give a full path")
	}
	name = strings.TrimSpace(name)
	if err := folderName(name); err != nil {
		return "", err
	}
	p := filepath.Join(filepath.Clean(parent), name)
	if err := os.Mkdir(p, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%s is already there", name)
		}
		return "", err
	}
	return p, nil
}

// folderName refuses a name that isn't one folder, or that Windows can't
// make (UNCLI's servers are mostly Windows, so the rule is the same
// everywhere).
func folderName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("give the folder a name")
	case strings.ContainsAny(name, `<>:"/\|?*`) || strings.ContainsFunc(name, func(r rune) bool { return r < 32 }):
		return fmt.Errorf("a folder's name can't have any of these: < > : \" / \\ | ? *")
	case strings.HasSuffix(name, "."):
		return errors.New("a folder's name can't end in a dot")
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
