//go:build !windows

package update

import (
	"os"
	"syscall"
)

// Restart starts the program that is in place now. It takes over this process,
// so it returns only if that fails.
func (s Store) Restart() error {
	exe, err := s.program()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), os.Environ())
}
