//go:build !windows

package antigravity

import "os/exec"

func setCommandLine(c *exec.Cmd, _, _, command string) { c.Args = append(c.Args, command) }
