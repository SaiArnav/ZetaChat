//go:build !windows

package quiet

import "os/exec"

func hide(c *exec.Cmd) *exec.Cmd { return c }
