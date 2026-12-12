package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTemplate makes a folder template like Harvey's project template:
// _template_{projectName}/{projectName}-{projectVersion}/README.md.ft$.
func writeTemplate(t *testing.T, parent string) string {
	t.Helper()
	tpl := filepath.Join(parent, "_template_{projectName}")
	inner := filepath.Join(tpl, "{projectName}-{projectVersion}")
	for _, d := range []string{filepath.Join(tpl, ".ft"), inner} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	desc := `{"name": "Project", "description": "A new project", "parameters": [
	  {"name": "projectName", "type": "text", "prompt": "Project name", "placeholder": "my-app", "replaceInFileNames": true, "replaceInFiles": true},
	  {"name": "projectVersion", "type": "text", "prompt": "Version", "defaultValue": "1.0", "replaceInFileNames": true},
	  {"name": "year", "type": "text", "defaultValue": "2026", "replaceInFiles": true},
	  {"name": "", "match": "^_template_", "replaceInFileNames": true}
	]}`
	files := map[string]string{
		filepath.Join(tpl, ".ft", "template.json"): desc,
		filepath.Join(inner, "README.md.ft$"):      "# {{$projectName}} ({{$year}})",
	}
	for p, s := range files {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return tpl
}

func TestFolderTemplates(t *testing.T) {
	dir := t.TempDir()
	tplDir := writeTemplate(t, dir)
	if err := os.Mkdir(filepath.Join(dir, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := ListFolder(dir)
	if err != nil || len(got.Folders) != 2 {
		t.Fatalf("listing = %+v, %v", got, err)
	}
	if !got.Folders[0].Template || got.Folders[1].Template { // _template_… sorts first
		t.Errorf("templates marked = %+v", got.Folders)
	}

	a := &API{}
	form, err := a.FolderTemplate(tplDir)
	if err != nil {
		t.Fatal(err)
	}
	// The internal year and the unnamed renaming rule aren't asked for.
	if form.Name != "Project" || form.Target != dir || len(form.Params) != 2 ||
		form.Params[0] != (TemplateParam{Name: "projectName", Prompt: "Project name", Placeholder: "my-app"}) ||
		form.Params[1].Default != "1.0" {
		t.Errorf("form = %+v", form)
	}

	made, err := a.ApplyFolderTemplate(tplDir, map[string]string{"projectName": "foo", "projectVersion": "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if made != filepath.Join(dir, "foo") {
		t.Errorf("made %q", made)
	}
	readme, err := os.ReadFile(filepath.Join(made, "foo-1.0", "README.md"))
	if err != nil || string(readme) != "# foo (2026)" {
		t.Errorf("README = %q, %v", readme, err)
	}
	if _, err := os.Stat(filepath.Join(made, ".ft")); !os.IsNotExist(err) {
		t.Error("the template's .ft folder was copied")
	}

	// Never into a folder that's already there.
	if _, err := a.ApplyFolderTemplate(tplDir, map[string]string{"projectName": "foo"}); err == nil || !strings.Contains(err.Error(), "already there") {
		t.Errorf("applied over foo: %v", err)
	}
	if _, err := a.FolderTemplate(filepath.Join(dir, "plain")); err == nil {
		t.Error("a plain folder read as a template")
	}
}

func TestMakeFolder(t *testing.T) {
	dir := t.TempDir()
	a := &API{}
	p, err := a.MakeFolder(dir, "  new one ")
	if err != nil || p != filepath.Join(dir, "new one") {
		t.Fatalf("made %q, %v", p, err)
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		t.Errorf("not a folder: %v", err)
	}
	if _, err := a.MakeFolder(dir, "new one"); err == nil || !strings.Contains(err.Error(), "already there") {
		t.Errorf("made it twice: %v", err)
	}
	for _, bad := range []string{"", "..", `a\b`, "a/b", "what?", "dot."} {
		if _, err := a.MakeFolder(dir, bad); err == nil {
			t.Errorf("made %q", bad)
		}
	}
	if _, err := a.MakeFolder("relative", "x"); err == nil {
		t.Error("made a folder in a relative path")
	}
}
