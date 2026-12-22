package local

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

func TestEnvDropsAndOverrides(t *testing.T) {
	base := []string{"PATH=/bin", "CLAUDE_CODE_ENTRYPOINT=claude-vscode", "ClaudeCode=1", "CLAUDECODE=1", "HOME=/h",
		"DISABLE_AUTOUPDATER=0", "CLAUDE_EFFORT=max", "CLAUDE_CONFIG_DIR=/cfg"}
	got := Env(base, core.Command{
		Env:     map[string]string{"DISABLE_AUTOUPDATER": "1"},
		EnvDrop: []string{"CLAUDE_CODE_", "CLAUDECODE", "CLAUDE_EFFORT"},
	})
	slices.Sort(got)
	want := []string{"CLAUDE_CONFIG_DIR=/cfg", "DISABLE_AUTOUPDATER=1", "HOME=/h", "PATH=/bin"}
	if !slices.Equal(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestStartNamesAMissingFolder(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	_, err := (&Runtime{}).Start(context.Background(), core.Command{Path: os.Args[0]}, gone)
	if err == nil || !strings.Contains(err.Error(), gone) || !strings.Contains(err.Error(), "isn't there") {
		t.Fatalf("err = %v, want one naming the missing folder", err)
	}
}
