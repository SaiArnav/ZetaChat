package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A real program replaces itself and starts again, in a folder whose name
// needs care.
func TestAProgramUpdatesItself(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my [apps] ü")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	build := func(version, name string) string {
		p := filepath.Join(dir, name)
		c := exec.Command("go", "build", "-ldflags", "-X main.version="+version, "-o", p, "./testdata/app")
		c.Env = append(os.Environ(), "CGO_ENABLED=0")
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
		return p
	}
	exe := build("1.0.0", "app.exe")
	state := filepath.Join(dir, "update.json")
	run := func(code int, env ...string) string {
		t.Helper()
		c := exec.Command(exe, "--flag", "a b")
		c.Env = append(append(os.Environ(), "APP_STATE="+state), env...)
		b, _ := c.CombinedOutput()
		if got := c.ProcessState.ExitCode(); got != code {
			t.Fatalf("ended with %d, want %d: %s", got, code, b)
		}
		return string(b)
	}
	has := func(s string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Fatalf("%q is missing in:\n%s", w, s)
			}
		}
	}
	there := func(end string) bool { _, err := os.Stat(exe + end); return err == nil }

	// Updated, and it crashes: the next start can go back.
	has(run(7, "APP_FRESH="+build("1.1.0", "fresh.exe"), "APP_DO=crash"),
		"version 1.0.0 updated=false", `version 1.1.0 updated=true back="" args=["--flag" "a b"]`)
	if !there(".old") {
		t.Fatal("the old version is gone too early")
	}
	has(run(0, "APP_DO=back"), `version 1.1.0 updated=false back="1.0.0"`, `version 1.0.0 updated=false back=""`)
	if s := (Store{Path: state}).Load(); s.Skip != "1.1.0" {
		t.Fatalf("offers the broken one again: %+v", s)
	}
	has(run(0), "version 1.0.0")
	if there(".bad") || there(".old") {
		t.Fatal("leftovers")
	}

	// Updated, and it works.
	has(run(0, "APP_FRESH="+build("1.1.0", "fresh.exe"), "APP_DO=keep"), "version 1.1.0 updated=true")
	has(run(0), `version 1.1.0 updated=false back=""`)
	if there(".old") {
		t.Fatal("the old version stays for ever")
	}
}

func TestAFailedSwapChangesNothing(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "z")
	_ = os.WriteFile(exe, []byte("old"), 0o700)
	s := Store{Path: filepath.Join(dir, "update.json"), Exe: exe}
	if err := s.Install(filepath.Join(dir, "missing"), "1.0.0", "1.1.0"); err == nil {
		t.Fatal("no word about it")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("the program is gone")
	}
	if st := s.Load(); st.To != "" {
		t.Fatalf("%+v", st)
	}
	if err := s.Back(); err == nil {
		t.Fatal("went back to nothing")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("the program is gone")
	}
}

func TestFolderThatCannotBeWritten(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "u"), Exe: filepath.Join(t.TempDir(), "gone", "z")}
	if _, err := s.Folder(); err == nil || !strings.Contains(err.Error(), "by hand") {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s.Exe = filepath.Join(dir, "z")
	if got, err := s.Folder(); err != nil || got != dir {
		t.Fatal(got, err)
	}
	if all, _ := os.ReadDir(dir); len(all) != 0 {
		t.Fatal(all)
	}
}
