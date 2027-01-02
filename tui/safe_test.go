package tui

import (
	"testing"
	"unicode/utf8"
)

// Some rare letters join with whatever follows, also with a byte that is an
// order on old terminals.
func TestEveryPartOfACharacterIsChecked(t *testing.T) {
	for _, s := range []string{"\u0d4e\x9b2J", "\u0d4e\u009b2J", "a\u200d\x9b", "e\u0301\x9b", "👍\u200d\x1b[2J"} {
		eachGlyph(s, func(g string, _ int) bool {
			for _, r := range g {
				if r == utf8.RuneError || r < 0x20 || r >= 0x7f && r < 0xa0 {
					t.Errorf("%q: %q reaches the terminal", s, g)
				}
			}
			return true
		})
	}
}

func TestCopiedTextCannotStartACommand(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	var got string
	a.m.opt.Copy = func(s string) { got = s }
	a.run(a.m.copyText("ls\x1b[2J\x03\r\nsecond line\r\n"))
	if got != "ls[2J\nsecond line" {
		t.Fatalf("%q", got)
	}
}
