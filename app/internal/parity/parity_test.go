// Package parity holds UNCLI to being a provider-agnostic tool: every
// feature against every provider, built in and in the plugin hub.
package parity

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/adapter/antigravity"
	"github.com/harvey-withington/uncli/app/internal/adapter/claude"
	"github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/hub"
	"github.com/harvey-withington/uncli/app/internal/remote"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
)

type nopEmitter struct{}

func (nopEmitter) Emit(string, any) {}

type world struct {
	svc       *app.Service
	manifests map[string]*manifest.Manifest // the plugins'
}

// feature is something a user does with a provider. works asks UNCLI
// itself, as its screens do; none of it runs a CLI.
type feature struct {
	name  string
	works func(w world, p app.Provider) bool
}

var features = []feature{
	{"sign in inside UNCLI", func(_ world, p app.Provider) bool { return p.SignIn == "link" || p.SignIn == "device" }},
	{"sign in from the phone", func(_ world, p app.Provider) bool {
		return (p.SignIn == "link" || p.SignIn == "device") && slices.Contains(remote.RPCMethods(), "StartSignIn")
	}},
	{"choose a model before the first chat", func(w world, p app.Provider) bool {
		if m := w.manifests[p.ID]; m != nil {
			return m.Models.Line != ""
		}
		_, lists := any(antigravity.New(nil, "")).(interface {
			ParseModels([]byte) []core.ModelInfo
		})
		return p.ID != "antigravity" || lists // Claude Code's are its aliases
	}},
	{"run in a container", func(_ world, p app.Provider) bool {
		return p.Containers != nil && slices.Contains(p.Containers.Systems, wsl.Ubuntu)
	}},
	{"quick tasks", func(w world, p app.Provider) bool {
		prefs := w.svc.Preferences()
		prefs.QuickTaskModel = app.ModelRef{Provider: p.ID, Model: "m"}
		if _, err := w.svc.SetPreferences(prefs); err != nil {
			return false
		}
		_, _, err := w.svc.RunTextTask(context.Background(), core.TextTask{Prompt: "hi"})
		return err == nil || !strings.Contains(err.Error(), "can't run quick tasks")
	}},
	{"a light model for quick tasks", func(w world, p app.Provider) bool {
		if m := w.manifests[p.ID]; m != nil {
			return len(m.Models.Light) > 0
		}
		return p.ID == "claude" || len(antigravity.New(nil, "").LightModels()) > 0 // Claude Code's is an alias
	}},
	{"keep limits on its own tools", func(w world, p app.Provider) bool {
		switch {
		case w.manifests[p.ID] != nil:
			return len(w.manifests[p.ID].Tools.Limits) == len(core.Limits())
		case p.ID == "claude":
			return len(claude.New(nil).ToolLimits()) == len(core.Limits())
		}
		return len(antigravity.New(nil, "").ToolLimits()) == len(core.Limits())
	}},
	{"seen to ask before it writes", func(_ world, p app.Provider) bool { return seenToAsk[p.ID] != "" }},
	{"attach images", func(_ world, p app.Provider) bool { return p.Capabilities.Takes("image/png") }},
	{"attach PDFs", func(_ world, p app.Provider) bool { return p.Capabilities.Takes("application/pdf") }},
}

// mechanisms are capabilities that say how, not what: no gap without them.
var mechanisms = []string{"hookApprovals", "mcpOwnAuth", "attachments"}

// withCapabilities adds a feature for each capability a provider can have,
// so a new one is asked of every provider at once.
func withCapabilities(fs []feature) []feature {
	out := slices.Clone(fs)
	c := reflect.TypeFor[core.Capabilities]()
	for i := range c.NumField() {
		name := strings.Split(c.Field(i).Tag.Get("json"), ",")[0]
		if slices.Contains(mechanisms, name) {
			continue
		}
		if c.Field(i).Type.Kind() != reflect.Bool {
			panic("capability " + name + " isn't a yes or no: give it a feature of its own, and list it in mechanisms")
		}
		out = append(out, feature{name, func(_ world, p app.Provider) bool { return reflect.ValueOf(p.Capabilities).Field(i).Bool() }})
	}
	return out
}

func open(t *testing.T) world {
	t.Helper()
	dir := t.TempDir()
	w := world{manifests: map[string]*manifest.Manifest{}}
	for _, e := range hub.NewClient(t.TempDir()).Current().Index.Plugins {
		d := filepath.Join(dir, "config", "providers", e.ID)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range e.Files {
			if err := os.WriteFile(filepath.Join(d, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		m, err := manifest.Parse([]byte(e.Files[manifest.File]))
		if err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
		w.manifests[e.ID] = m
	}
	var err error
	w.svc, err = app.New(app.Paths{Config: filepath.Join(dir, "config"), Cache: filepath.Join(dir, "cache"), Scratch: filepath.Join(dir, "scratch")}, nopEmitter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.svc.Close)
	// All at once: enabling one doesn't lose another.
	var wg sync.WaitGroup
	for _, p := range w.svc.Providers() {
		if p.Plugin == nil {
			continue
		}
		if p.Plugin.Error != "" {
			t.Fatalf("%s: %s", p.ID, p.Plugin.Error)
		}
		wg.Go(func() {
			if err := w.svc.EnablePlugin(p.ID, p.Plugin.Hash); err != nil {
				t.Errorf("%s: %v", p.ID, err)
			}
		})
	}
	wg.Wait()
	for _, p := range w.svc.Providers() {
		if p.Plugin != nil && !p.Plugin.Enabled {
			t.Errorf("%s isn't enabled", p.ID)
		}
	}
	return w
}

func TestParity(t *testing.T) {
	w := open(t)
	ps := w.svc.Providers()
	if want := len(hub.Builtin) + len(w.manifests); len(ps) != want {
		t.Fatalf("%d providers, want %d", len(ps), want)
	}
	var table strings.Builder
	for _, f := range withCapabilities(features) {
		fmt.Fprintf(&table, "%-38s", f.name)
		for _, p := range ps {
			ok := f.works(w, p)
			g := gapFor(f.name, p.ID)
			switch {
			case ok && g != nil:
				t.Errorf("%s works on %s now: take it off the gaps", f.name, p.ID)
			case !ok && g == nil:
				t.Errorf("%s doesn't work on %s: make it work there, or list the gap with whose it is and why", f.name, p.ID)
			}
			mark := "yes"
			if !ok {
				if mark = "?"; g != nil {
					mark = string(g.whose)
				}
			}
			fmt.Fprintf(&table, "%-12s", mark)
		}
		table.WriteByte('\n')
	}
	head := fmt.Sprintf("%-38s", "")
	for _, p := range ps {
		head += fmt.Sprintf("%-12s", p.ID)
	}
	t.Logf("every feature on every provider (TODO: UNCLI's to build; unchecked: nobody has shown the CLI can't; limit: shown)\n%s\n%s", head, table.String())
}
