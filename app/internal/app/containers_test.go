package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/config"
)

func TestContainerProfiles(t *testing.T) {
	defaults, _ := fs.Sub(config.Defaults, "defaults")
	c, err := loadContainers(defaults, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Containers) != 2 || c.Containers[0].ID != "sandbox" || c.Containers[0].Brain != BrainShared || c.Containers[0].MCP != MCPShared || c.Containers[0].Connectors != ConnectorsShared || c.Containers[1].Connectors != ConnectorsNone ||
		c.Containers[1].Brain != BrainSandboxed || len(c.Bases) == 0 || len(c.Bases[0].SHA256) != 64 {
		t.Fatalf("built-in = %+v", c)
	}

	dir := t.TempDir()
	user := "containers:\n  - id: sandbox\n    label: My sandbox\n    base: alpine-3.24\n    packages: [go]\n  - id: node-dev\n    label: Node\n    base: alpine-3.24\n    packages: [nodejs, npm]\n"
	if err := os.WriteFile(filepath.Join(dir, "containers.yaml"), []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err = loadContainers(defaults, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Containers) != 3 || c.Containers[0].Label != "My sandbox" || c.Containers[1].ID != "isolated" || c.Containers[2].ID != "node-dev" {
		t.Errorf("merged = %+v", c.Containers)
	}

	for _, bad := range []string{
		"containers:\n  - id: Bad Name\n    base: alpine-3.24\n",
		"containers:\n  - id: nobase\n    base: debian-99\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "containers.yaml"), []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadContainers(defaults, dir); err == nil || !strings.Contains(err.Error(), "container") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

// While a container is being built (a rebuild removes the old distro first),
// a session there is told so, not given WSL's error for a missing distro.
func TestSessionsWaitForAContainerBeingBuilt(t *testing.T) {
	s := newTestService(t)
	p, _, err := s.profileAndBase("sandbox")
	if err != nil {
		t.Fatal(err)
	}
	s.containers.mu.Lock()
	s.containers.building["sandbox"] = "import"
	s.containers.mu.Unlock()
	if _, err := s.runtimeFor("wsl", "sandbox"); err == nil || !strings.Contains(err.Error(), p.Label+" is being built") {
		t.Fatalf("while building: %v", err)
	}
	s.containers.mu.Lock()
	delete(s.containers.building, "sandbox")
	s.containers.mu.Unlock()
	if _, err := s.runtimeFor("wsl", "sandbox"); err != nil {
		t.Fatalf("once built: %v", err)
	}
}

// A build's failure is kept across restarts (build-error.txt) and cleared by
// the next build; a build UNCLI quits in the middle of is recorded as
// stopped once past its downloads, since the old distro is gone by then; and
// each build's steps and outcome go to logs/containers.log.
func TestBuildFailuresOutliveARestart(t *testing.T) {
	s := newTestService(t)
	infoErr := func() string {
		for _, c := range s.containersInfo().Containers {
			if c.ID == "sandbox" {
				return c.Error
			}
		}
		t.Fatal("no sandbox")
		return ""
	}
	if got := infoErr(); got != "" {
		t.Fatalf("before any build: %q", got)
	}

	// UNCLI quits while the Sandbox is importing and the Isolated is still downloading.
	s.containers.mu.Lock()
	s.containers.building["sandbox"] = "import"
	s.containers.building["isolated"] = "download"
	s.containers.mu.Unlock()
	if names := s.buildingLabels(); len(names) != 2 {
		t.Fatalf("building = %v", names)
	}
	s.markInterruptedBuilds()
	s.containers.mu.Lock()
	s.containers.building = map[string]string{}
	s.containers.mu.Unlock()
	if got := infoErr(); !strings.Contains(got, "stopped when UNCLI quit (at import)") {
		t.Errorf("after an interrupted import: %q", got)
	}
	if got := s.lastBuildError("isolated"); got != "" {
		t.Errorf("a build stopped while downloading left the container as it was, but says %q", got)
	}

	// A new build clears it as it starts.
	s.clearBuildError("sandbox")
	if got := infoErr(); got != "" {
		t.Errorf("after starting again: %q", got)
	}

	log, err := os.ReadFile(s.containersLogPath())
	if err != nil || !strings.Contains(string(log), "sandbox stopped: UNCLI quit during the build (at import)") || !strings.Contains(string(log), "isolated stopped: UNCLI quit while downloading") {
		t.Errorf("log = %q, %v", log, err)
	}
}

func TestQuitDuringBuildAsks(t *testing.T) {
	if q := quitDuringBuild([]string{"Sandbox"}); q != "Sandbox is being built. Quitting now stops the build and leaves it unbuilt until you build it again. Quit anyway?" {
		t.Errorf("one: %q", q)
	}
	if q := quitDuringBuild([]string{"Sandbox", "Node"}); !strings.HasPrefix(q, "Sandbox, Node are being built.") {
		t.Errorf("two: %q", q)
	}
}
