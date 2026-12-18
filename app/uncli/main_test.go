package uncli

import (
	"os"
	"testing"
)

// The test binary is its own host's program: run for a CLI's hook
// (Options.Hooks), it answers it, as a host's main does.
func TestMain(m *testing.M) {
	RunHook()
	os.Exit(m.Run())
}
