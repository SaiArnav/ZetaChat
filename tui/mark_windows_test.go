package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedFilesCarryTheMarkOfTheInternet(t *testing.T) {
	dir := t.TempDir()
	from := filepath.Join(dir, "in")
	_ = os.WriteFile(from, []byte("x"), 0o600)
	to, err := copyInto(filepath.Join(dir, "saved"), "setup.exe", from)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(to + ":Zone.Identifier"); err != nil || !strings.Contains(string(b), "ZoneId=3") {
		t.Fatalf("%q %v", b, err)
	}
}
