package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSavedFilesCarryTheMark(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	markForeign(p)
	b := make([]byte, 200)
	n, err := unix.Getxattr(p, quarantine, b)
	if err != nil || !strings.HasPrefix(string(b[:max(0, n)]), "0081;") {
		t.Fatal(err, n)
	}
}
