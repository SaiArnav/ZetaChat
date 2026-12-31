// Package quiet starts other programs so that they cannot touch our terminal.
package quiet

import (
	"context"
	"os/exec"
)

func Command(name string, args ...string) *exec.Cmd {
	return hide(exec.Command(name, args...))
}

func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return hide(exec.CommandContext(ctx, name, args...))
}
