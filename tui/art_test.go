package tui

import (
	"fmt"
	"testing"
)

func TestSpritesAreRectangles(t *testing.T) {
	check := func(name string, s sprite) {
		if len(s) == 0 {
			t.Errorf("%s is empty", name)
			return
		}
		for i, r := range s {
			if len(r) != len(s[0]) {
				t.Errorf("%s row %d has %d pixels, row 0 has %d", name, i, len(r), len(s[0]))
			}
		}
	}
	check("shell", crabShell)
	for i, p := range []part{{0, 2, clawLeft}, {crabW - 5, 2, clawRight}, eyesOpen, eyesShut, eyesWide, eyesSad, shades, mouthSmile, mouthSad, mouthOpen, mouthCalm, blush, letter} {
		check(fmt.Sprint("part ", i), p.s)
		if p.x+len(p.s[0]) > crabW || p.y+len(p.s) > crabH {
			t.Errorf("part %d does not fit", i)
		}
	}
	for s, a := range crabText {
		for _, l := range a {
			if width(l) != width(a[0]) {
				t.Errorf("text crab %d is ragged", s)
			}
		}
	}
}

// The crab has its own colours, and they must stand out from each theme.
func TestCrabStandsOut(t *testing.T) {
	eachTheme(func(th *Theme) {
		q := crabColours['O']
		if n := contrast(rgb(uint32(q.R)<<16|uint32(q.G)<<8|uint32(q.B)), th.Bg); n < 2.5 {
			t.Errorf("%s %s: %.1f", th.Name, th.Mode, n)
		}
	})
}
