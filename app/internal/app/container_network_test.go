package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
)

// A container restricted to the internet (decision 0042): Isolated is,
// as it ships; one saved so keeps it and one saved otherwise is full; a
// running container's runtime follows the setting from its next start;
// and the model is told.
func TestContainerNetwork(t *testing.T) {
	svc := editService(t)
	ctx := context.Background()
	isolated, _ := find(svc.Containers(ctx), "isolated")
	sandbox, _ := find(svc.Containers(ctx), "sandbox")
	if isolated.Network != NetworkInternet || sandbox.Network != "" {
		t.Fatalf("isolated %q, sandbox %q", isolated.Network, sandbox.Network)
	}

	rt, err := svc.runtimeFor("wsl", "sandbox", "")
	if err != nil {
		t.Fatal(err)
	}
	r := rt.(*wsl.Runtime)
	if r.InternetOnly == nil || r.InternetOnly() {
		t.Fatal("sandbox starts restricted")
	}
	p := sandbox.ContainerProfile
	p.Network = NetworkInternet
	if err := svc.SaveContainer(p); err != nil {
		t.Fatal(err)
	}
	if !r.InternetOnly() {
		t.Error("the runtime doesn't follow the saved setting")
	}
	b, _ := os.ReadFile(filepath.Join(svc.Paths.Config, "containers.yaml"))
	if !strings.Contains(string(b), "network: internet") {
		t.Errorf("file = %s", b)
	}
	p.Network = NetworkFull // the default, so left out
	if err := svc.SaveContainer(p); err != nil {
		t.Fatal(err)
	}
	if got, _ := find(svc.Containers(ctx), "sandbox"); got.Network != "" || r.InternetOnly() {
		t.Errorf("network %q", got.Network)
	}

	if err := validProfile(ContainerProfile{ID: "dev", Base: "alpine-3.24", Network: "lan"}, []Base{{ID: "alpine-3.24"}}); err == nil {
		t.Error("network: lan is accepted")
	}
	if b := containerBrief(isolated.ContainerProfile, nil); !strings.Contains(b, "internet only") {
		t.Errorf("brief = %s", b)
	}
	if b := containerBrief(sandbox.ContainerProfile, nil); strings.Contains(b, "internet only") {
		t.Errorf("brief = %s", b)
	}
}
