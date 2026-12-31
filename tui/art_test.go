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
	check("zeta", logoZeta)
	check("mail", mailIcon)
	for _, k := range []string{"pebble", "ziggy", "bloc"} {
		for size, set := range map[string]map[string]perchedArt{"small": penguinPerched, "large": penguinPerchedLarge} {
			a := set[k]
			for pose, s := range map[string]sprite{"awake": a.awake, "blink": a.blink, "squeak": a.squeak, "asleep": a.asleep, "slide": a.slide} {
				check(size+" "+k+" "+pose, s)
			}
		}
	}
	for s, a := range penguinText {
		for _, l := range a {
			if width(l) != width(a[0]) {
				t.Errorf("text penguin %d is ragged", s)
			}
		}
	}
}

// The penguin must stand out from the theme, in both modes.
func TestPenguinStandsOut(t *testing.T) {
	eachTheme(func(th *Theme) {
		if contrast(th.Ice, th.Bg) < 1.8 {
			t.Errorf("%s %s: the outline disappears", th.Name, th.Mode)
		}
		if contrast(th.Ice, th.Ink) < 4 {
			t.Errorf("%s %s: the outline is too close to the back", th.Name, th.Mode)
		}
	})
}
