package notify

import (
	"strings"
	"testing"
)

// Whatever a stranger writes stays data on every system.
func TestTextCannotBecomeACommand(t *testing.T) {
	evil := `-e "; $(touch /tmp/x) ' & do shell script "id" <b>` + "\n`whoami`\x00"
	for _, goos := range []string{"windows", "darwin", "linux"} {
		c := command(goos, evil, evil, true)
		for i, a := range c.Args {
			script := i > 0 && c.Args[i-1] == "-e" || strings.Contains(a, "Windows.UI")
			if script && strings.Contains(a, "touch") {
				t.Errorf("%s: the text is inside a script: %q", goos, a)
			}
			if strings.HasPrefix(a, "-e ") {
				t.Errorf("%s: the text became an option", goos)
			}
		}
		if goos == "linux" && strings.Contains(c.Args[len(c.Args)-1], "<b>") {
			t.Error("markup is not escaped")
		}
	}
	if c := command("linux", "a", strings.Repeat("ß", 999), false); len([]rune(c.Args[len(c.Args)-1])) > 200 {
		t.Error("long texts are not cut")
	}
}
