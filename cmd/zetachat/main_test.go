package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/internal/safe"
	"github.com/SaiArnav/ZetaChat/internal/update"
	"github.com/SaiArnav/ZetaChat/settings"
)

// What strangers wrote goes to the terminal as it is with the commands that
// print. It must not be able to give the terminal orders or swap letters.
func TestLineIsOnlyText(t *testing.T) {
	for in, want := range map[string]string{
		"hello":                        "hello",
		"a\x1b]52;c;aGk=\x07b\x1b[2Jc": "a]52;c;aGk=b[2Jc",
		"a\u009b2Jb\u202Ecod.exe":      "a2Jbcod.exe",
		"one\ntwo\tthree\r":            "one two three ",
		"👨‍👩‍👧 ❤️ नमस्ते e\u0301": "👨‍👩‍👧 ❤️ नमस्ते e\u0301",
		"می\u200cخواهم":           "می\u200cخواهم",
		"bad \xff byte":           "bad  byte",
	} {
		if got := safe.Line(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestLocalNeedsAYes(t *testing.T) {
	for _, x := range []struct {
		enabled, forced bool
		set             string
		want            bool
	}{{true, false, "", false}, {true, false, "off", false}, {true, false, "on", true}, {false, false, "on", false}, {true, true, "off", true}} {
		if got := localOn(&config.Config{LocalEnabled: x.enabled, LocalForced: x.forced}, &settings.Settings{Local: x.set}); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
	}
}

func TestGoingBackIsAsked(t *testing.T) {
	st := update.Store{Path: filepath.Join(t.TempDir(), "update.json"), Exe: filepath.Join(t.TempDir(), "z")}
	_ = os.WriteFile(st.Exe, []byte("new"), 0o700)
	_ = os.WriteFile(st.Exe+".old", []byte("old"), 0o700)
	for _, x := range []struct{ answer, now string }{{"\n", "new"}, {"", "new"}, {"y\n", "old"}} {
		var out strings.Builder
		yes, err := goBack(st, "1.0.0", strings.NewReader(x.answer), &out)
		b, _ := os.ReadFile(st.Exe)
		if err != nil || yes != (x.now == "old") || string(b) != x.now || !strings.Contains(out.String(), "Go back to 1.0.0?") {
			t.Fatalf("%q: %v %v %s %q", x.answer, yes, err, b, out.String())
		}
	}
}
