package notify

import (
	"encoding/json"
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
		if goos == "linux" && !strings.Contains(strings.Join(c.Args, " "), "touch") {
			t.Error("the text is missing")
		}
		if goos != "linux" && strings.Contains(strings.Join(c.Args, " "), "touch") {
			t.Errorf("%s: other users can read the text in the list of programs", goos)
		}
		if goos == "darwin" {
			var got []string
			if err := json.NewDecoder(c.Stdin).Decode(&got); err != nil || len(got) != 3 || !strings.Contains(got[1], "touch") || got[2] != "1" {
				t.Errorf("darwin reads %q %v", got, err)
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
