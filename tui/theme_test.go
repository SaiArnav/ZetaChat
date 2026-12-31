package tui

import (
	"testing"

	"github.com/SaiArnav/ZetaChat/settings"
)

func eachTheme(f func(t *Theme)) {
	for _, n := range settings.Themes {
		for _, mode := range settings.Modes {
			f(newTheme(n, mode, "auto"))
		}
	}
}

func TestWordsAreReadableInEveryTheme(t *testing.T) {
	eachTheme(func(th *Theme) {
		check := func(what string, c Color, least float64, on ...Color) {
			for i, bg := range on {
				if r := contrast(c, bg); r < least {
					t.Errorf("%s %s: %s on plane %d is %.1f, needs %.1f", th.Name, th.Mode, what, i, r, least)
				}
			}
		}
		planes := []Color{th.Bg, th.Surface, th.Raised, th.Sel, th.Bar, th.Mine, th.Theirs}
		check("text", th.Text, 4.5, planes...)
		check("muted", th.Muted, 4.5, planes...)
		check("accent as text", th.accentText(), 4.5, planes...)
		check("good", th.Good, 4.5, planes...)
		check("warn", th.Warn, 4.5, planes...)
		check("bad", th.Bad, 4.5, planes...)
		check("link", th.Link, 4.5, planes...)
		check("accent mark", th.Accent, 3, th.Bg)
		check("on accent", th.OnAccent, 4.5, th.Accent)
		for _, p := range platformsInOrder {
			check("platform "+string(p), th.platformWord(p), 4.5, planes...)
		}
		for _, n := range []string{"Mina", "Tomas", "Leo", "Asha", "Kei", "Sam"} {
			check("sender "+n, th.sender(n), 4.5, th.Bg, th.Surface, th.Theirs)
			check("initials "+n, rgb(0xffffff), 4, th.avatar(n))
		}
	})
}

func TestAccentChangesOnlyTheAccent(t *testing.T) {
	a, b := newTheme("ledger", "light", "auto"), newTheme("ledger", "light", "ice")
	if a.Accent == b.Accent {
		t.Fatal("the accent did not change")
	}
	if a.Bg != b.Bg || a.Text != b.Text || a.Link != b.Link || a.Border != b.Border {
		t.Fatal("more than the accent changed")
	}
}

func TestUnknownThemeIsAurora(t *testing.T) {
	if th := newTheme("nope", "dusk", "?"); th.Name != "aurora" || th.Light {
		t.Fatalf("%+v", th)
	}
}

// Sixel knows only whole percents of a colour. A background between two of them
// leaves a box around every round picture.
func TestBackgroundsBlendWithPictures(t *testing.T) {
	for _, l := range looks() {
		th := newTheme(l.theme, l.mode, "")
		for _, c := range []Color{th.Bg, th.Surface, th.Raised, th.Sel, th.Bar, th.Mine, th.Theirs} {
			r, g, b := c.parts()
			for _, v := range []int{r, g, b} {
				if back := v * 100 / 255 * 255 / 100; v-back > 1 { // one step is not to be seen
					t.Errorf("%v: %d becomes %d", l, v, back)
				}
			}
		}
	}
}
