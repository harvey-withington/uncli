package antigravity

import (
	"os/exec"
	"syscall"
)

// setCommandLine gives cmd the command as written: Go would escape the
// quotes in it, which cmd doesn't undo.
func setCommandLine(c *exec.Cmd, sh, flag, command string) {
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: sh + " " + flag + " " + command}
}
