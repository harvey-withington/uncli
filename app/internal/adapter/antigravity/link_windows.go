package antigravity

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// linkDir makes to a junction to the folder from: unlike a symbolic link,
// it needs neither an administrator nor Developer Mode.
func linkDir(from, to string) error {
	cmd := exec.Command("cmd", "/c", "mklink", "/J", to, from)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
