package tui

import "testing"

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
	for _, p := range platformsInOrder {
		check("large "+string(p), logoLarge[p])
		check("small "+string(p), logoSmall[p])
	}
	check("zeta", logoZeta)
	for s, a := range crabText {
		for _, l := range a {
			if width(l) != width(a[0]) {
				t.Errorf("text crab %d is ragged", s)
			}
		}
	}
}

// The crab strip must stand out from the ice around it, in both modes.
func TestCrabStripStandsOut(t *testing.T) {
	eachTheme(func(th *Theme) {
		for _, sky := range []Color{th.SkyTop, th.SkyLow, th.Aurora} {
			if r := contrast(th.Ink, sky); r < 2.5 {
				t.Errorf("%s %s: the back is %.1f against the sky", th.Name, th.Mode, r)
			}
		}
		if contrast(th.Ice, th.Bg) < 1.8 {
			t.Errorf("%s %s: the outline disappears", th.Name, th.Mode)
		}
		if contrast(th.Ice, th.Ink) < 4 {
			t.Errorf("%s %s: the outline is too close to the back", th.Name, th.Mode)
		}
	})
}
