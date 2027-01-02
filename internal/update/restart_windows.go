package update

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// Restart starts the program that is in place now and waits for it, so that
// the window stays open. It returns only if that fails.
func (s Store) Restart() error {
	exe, err := s.program()
	if err != nil {
		return err
	}
	signal.Ignore(os.Interrupt) // that is for the new one
	c := exec.Command(exe, os.Args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = c.Run()
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		os.Exit(ended.ExitCode())
	}
	if err == nil {
		os.Exit(0)
	}
	return err
}
