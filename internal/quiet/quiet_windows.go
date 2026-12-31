package quiet

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hide gives the program no window. Otherwise it shares our console, where it
// can write, change the modes that ZetaChat needs, or hide the whole window.
func hide(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}
