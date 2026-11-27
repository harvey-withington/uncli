package wsl

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// WSL 3 ends every error with the same footer, after the cause: the cause is
// what's kept, and a distro WSL doesn't have says the container isn't built.
func TestWSLErrorKeepsTheCause(t *testing.T) {
	exit := &exec.ExitError{}
	footer := "If this error was unexpected, please consider searching for existing issues or filing a new issue at https://github.com/microsoft/WSL/issues."

	err := wslError(exit, "There is no distribution with the supplied name.\r\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND\r\n"+footer+"\r\n")
	if !errors.Is(err, ErrNotBuilt) || !strings.Contains(err.Error(), "Settings → Containers") {
		t.Errorf("missing distro: %v", err)
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Error("lost the exit error")
	}

	err = wslError(exit, "The virtual machine could not be started.\r\nError code: Wsl/Service/CreateInstance/E_FAIL\r\n"+footer)
	if got := err.Error(); !strings.Contains(got, "The virtual machine could not be started. Error code: Wsl/Service/CreateInstance/E_FAIL") || strings.Contains(got, "If this error") {
		t.Errorf("other failure: %q", got)
	}

	if err := wslError(exit, ""); err != exit {
		t.Errorf("no message: %v", err)
	}
}
