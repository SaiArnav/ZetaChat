package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/config"
)

func TestLogForSupportIsShownFirst(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	dir, down := t.TempDir(), filepath.Join(t.TempDir(), strings.Repeat("long", 30))
	if err := os.Mkdir(down, 0o700); err != nil {
		t.Fatal(err)
	}
	a.m.opt.Config, a.m.set.Downloads = &config.Config{DataDir: dir}, down
	long := strings.Repeat("a long line ", 20) + "its end"
	if err := os.WriteFile(filepath.Join(dir, "zetachat.log"), []byte("first\nno answer from 1234567@s.whatsapp.net\n"+long+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.keys(",")
	a.choosing("Storage")
	a.choosing("Save a log for support")
	a.mustShow("no answer from [id]@s.whatsapp.net", "its end", "Save this text")
	if got, _ := os.ReadDir(down); len(got) != 0 {
		t.Fatal("saved before it was read")
	}
	a.keys("enter")
	got, _ := filepath.Glob(filepath.Join(down, "zetachat-log*.txt"))
	if len(got) != 1 {
		t.Fatal(got)
	}
	b, _ := os.ReadFile(got[0])
	if s := string(b); strings.Contains(s, "1234567") || !strings.Contains(s, "first\n") || !strings.Contains(s, long) || !strings.Contains(s, "ZetaChat ") {
		t.Fatal(s)
	}
	a.mustShow("zetachat-log")
}
