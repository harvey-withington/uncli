package core

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// UNCLI is a provider-agnostic tool. Shared code (everything but the
// adapters) neither names a CLI nor reaches for "the first provider": it
// asks for a provider by id, or by capability. TestProviderNeutral finds
// what does, in the Go, the frontend and its text.
//
// debts is what was there when this test was written: places that work on
// Claude only, or by luck. IT ONLY SHRINKS. When a count here is too high,
// lower it; when it's too low, the change being made has favoured one CLI:
// fix the change, never the number.
var debts = map[string]int{
	// Containers run Claude Code only: its download, sign-in, folders and path inside.
	"internal/app/container_account.go": 5,
	"internal/app/container_folders.go": 2,
	"internal/app/container_share.go":   20,
	"internal/app/container_signin.go":  3,
	"internal/app/containers.go":        4,
	"internal/runtime/wsl/distro.go":    1,
	"internal/runtime/wsl/setup.go":     1,
	"internal/runtime/wsl/wsl.go":       1,
	// The first provider in the app's own service: sign-in, quick tasks, importing, settings.
	"internal/app/clis.go":          1,
	"internal/app/explain.go":       2,
	"internal/app/hostproviders.go": 1,
	"internal/app/import.go":        3,
	"internal/app/plugins.go":       2,
	"internal/app/service.go":       25,
	"internal/app/tasks.go":         3,
	"internal/profile/profile.go":   1,
	// Sessions: the first provider's models, and containers refused to the rest.
	"internal/session/import.go":         1,
	"internal/session/manager.go":        7,
	"internal/session/manager_access.go": 1,
	"internal/session/session.go":        1,
	// The frontend: sign-in, models and containers offered for the first provider.
	"frontend/packages/chat/src/components/SignInFailed.svelte": 1,
	"frontend/packages/chat/src/embed/element.svelte.ts":        1,
	"frontend/packages/chat/src/locales/en.json":                1,
	"frontend/packages/chat/src/stores/chat.svelte.ts":          2,
	"frontend/packages/client/src/chat/client.ts":               2,
	"frontend/src/components/NewSessionDialog.svelte":           5,
	"frontend/src/components/ProviderSection.svelte":            2,
	"frontend/src/stores/place.svelte.ts":                       2,
}

// exempt are the places a CLI's name belongs, and why.
var exempt = map[string]string{
	"cmd/uncli-record/":                  "records each CLI's own fixtures: a recorder per CLI",
	"internal/hub/hub.go":                "the built-in providers' ids, which plugins can't take",
	"internal/ide/ide.go":                "Antigravity the editor, not the CLI",
	"internal/app/files.go":              "Antigravity the editor, not the CLI",
	"internal/session/risk.go":           "names a credentials folder as sensitive, whichever CLI runs",
	"frontend/packages/client/src/mock/": "the mock backend's canned providers",
}

var (
	cliName  = regexp.MustCompile(`(?i)claude|anthropic|antigravity|gemini|codex|copilot|opencode|\bgrok\b|\bqwen|\bcline\b`)
	firstGo  = regexp.MustCompile(`\b(?:s|svc|service)\.(?:Adapter|Installer)\b|\bd\.Adapter\b|\ballCLIs\(\)\[|\bclis\[0\]`)
	firstTS  = regexp.MustCompile(`\bproviders(?:\?\.|!)?\[0\]|\bproviders(?:\?)?\.at\(0\)`)
	tsRemark = regexp.MustCompile(`(?s)/\*.*?\*/|<!--.*?-->|(?m-s:(?:^|\s)//.*$)`)
)

func TestProviderNeutral(t *testing.T) {
	found := map[string]int{}
	root := filepath.Join("..", "..")
	for _, top := range []string{"internal", "cmd", "main.go", "frontend/src", "frontend/packages"} {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(top)), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if slices.Contains([]string{"node_modules", "dist", "testdata"}, d.Name()) || rel == "internal/adapter" {
					return filepath.SkipDir
				}
				return nil
			}
			for p := range exempt {
				if rel == p || strings.HasSuffix(p, "/") && strings.HasPrefix(rel, p) {
					return nil
				}
			}
			if n := favours(t, path, rel); n > 0 {
				found[rel] = n
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for file, n := range found {
		if n > debts[file] {
			t.Errorf("%s favours one CLI in %d places (%d allowed): UNCLI is provider-agnostic. Ask for the provider by id or capability, and keep a CLI's own details in its adapter", file, n, debts[file])
		}
	}
	for file, n := range debts {
		if found[file] < n {
			t.Errorf("%s favours one CLI in %d places now, not %d: lower its number in debts", file, found[file], n)
		}
	}
}

// favours counts the places a file names a CLI or takes the first provider.
func favours(t *testing.T, path, rel string) int {
	t.Helper()
	ext := filepath.Ext(rel)
	text := ext == ".json" && strings.Contains(rel, "/locales/")
	if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, ".test.") || !text && !slices.Contains([]string{".go", ".ts", ".svelte"}, ext) {
		return 0
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case ext == ".go":
		code := goCode(b)
		return len(cliName.FindAllString(code, -1)) + len(firstGo.FindAllString(code, -1))
	case text:
		return len(cliName.FindAllString(string(b), -1))
	}
	code := tsRemark.ReplaceAllString(string(b), "")
	return len(cliName.FindAllString(code, -1)) + len(firstTS.FindAllString(code, -1))
}

// goCode is a Go file without its comments, a statement a line.
func goCode(src []byte) string {
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("", fset.Base(), len(src)), src, nil, 0) // comments are skipped
	var out strings.Builder
	word := false
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return out.String()
		}
		if tok == token.SEMICOLON {
			out.WriteByte('\n')
			word = false
			continue
		}
		isWord := tok.IsKeyword() || tok.IsLiteral()
		if isWord && word {
			out.WriteByte(' ')
		}
		if word = isWord; lit == "" {
			lit = tok.String()
		}
		out.WriteString(lit)
	}
}

// The test sees what it should: a planted shortcut of each kind counts, a
// comment doesn't.
func TestProviderNeutralSees(t *testing.T) {
	for _, c := range []struct {
		name, code string
		want       int
	}{
		{"a.go", "package a\nfunc f() { x := s.Adapter }", 1},
		{"a.go", "package a\nfunc f() { x := s.allCLIs()[0] }", 1},
		{"a.go", "package a\nvar x = \"claude\"", 1},
		{"a.go", "package a\nvar x = claude.New(nil)", 1},
		{"a.go", "package a\n// Claude, s.Adapter\nvar x = v.Adapter", 0},
		{"a.svelte", "{#if p.id === boot?.providers[0]?.id}", 1},
		{"a.ts", "const x = 'gemini' // claude\n/* codex */", 1},
		{"a.ts", "// providers[0]\nconst x = 'https://uncli.dev'", 0},
		{"a.ts", "// one\nconst x = providers[0] // two\nconst y = 1", 1},
		{"src/locales/en.json", `{"a": "Ask Claude"}`, 1},
		{"a.test.ts", "const x = 'claude'", 0},
	} {
		p := filepath.Join(t.TempDir(), "f")
		_ = os.WriteFile(p, []byte(c.code), 0o644)
		if n := favours(t, p, c.name); n != c.want {
			t.Errorf("%s %q: %d, want %d", c.name, c.code, n, c.want)
		}
	}
}
