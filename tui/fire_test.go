package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

func burningApp(t *testing.T, w, h int) *app {
	a := newApp(t, w, h, allPlatforms...)
	a.m.setTheme(cursed, "light") // there is only one side
	if a.m.theme.Mode != "dark" || a.m.theme.Border != BorderFire {
		t.Fatalf("%s %s", a.m.theme.Name, a.m.theme.Mode)
	}
	a.m.set.Pet.On = false
	a.m.applySettings()
	return a
}

// Only the edges move: no word, no place to click, nothing beside them.
func TestFireMovesOnlyEdges(t *testing.T) {
	for _, size := range sizes {
		a := burningApp(t, size[0], size[1])
		for _, home := range []bool{true, false} {
			if !home {
				a.open(wa, "trek")
			}
			one := a.m.draw()
			a.clock = a.clock.Add(3 * fireStep)
			two := a.m.draw()
			moved := 0
			for i := range one.cells {
				x, y := one.cells[i], two.cells[i]
				if x == y {
					continue
				}
				moved++
				if !strings.Contains(rising+sideways+"▐▕", x.s) || !strings.Contains(rising+sideways+"▐▕", y.s) {
					t.Fatalf("%v home=%v: %q became %q at %d,%d", size, home, x.s, y.s, i%one.W, i/one.W)
				}
			}
			if moved == 0 {
				t.Fatalf("%v home=%v: nothing burns", size, home)
			}
			if !slices.Equal(zonesOf(one), zonesOf(two)) {
				t.Fatal("places moved")
			}
		}
	}
}

func TestFireStandsStill(t *testing.T) {
	for what, stop := range map[string]func(a *app){
		"reduced motion": func(a *app) { a.m.set.ReducedMotion = true; a.m.applySettings() },
		"no focus":       func(a *app) { a.m.focused = false },
	} {
		a := burningApp(t, 120, 35)
		a.open(wa, "trek")
		if a.m.animate() == nil {
			t.Fatal("no timer")
		}
		stop(a)
		one := a.m.draw()
		a.clock = a.clock.Add(time.Minute)
		if !slices.Equal(one.cells, a.m.draw().cells) {
			t.Errorf("%s: it moves", what)
		}
		if a.m.burning() || a.m.animate() != nil {
			t.Errorf("%s: a timer runs", what)
		}
	}
}

// A frame of fire must not send the photos beside it again, and must be small
// enough for a slow terminal.
func TestFireIsCheap(t *testing.T) {
	g := newGlass(t, graphics.Sixel, 150, 45)
	g.m.setTheme(cursed, "dark")
	g.m.set.Pet.On = false
	g.m.applySettings()
	for _, home := range []bool{true, false} {
		if !home {
			g.open(wa, "trek")
		}
		g.wait("the pictures", func() bool { g.show(); return len(g.s.Placed()) > 8 })
		for range 20 {
			g.show()
			time.Sleep(5 * time.Millisecond)
		}
		most := 0
		for range 10 {
			g.clock = g.clock.Add(fireStep)
			before, pics := g.term.Bytes, g.term.Pictures
			g.show()
			if n := g.term.Pictures - pics; n > 0 {
				t.Fatalf("home=%v: %d pictures were sent again", home, n)
			}
			most = max(most, g.term.Bytes-before)
		}
		t.Logf("home=%v: at most %d bytes a frame", home, most)
		if most == 0 || most > 30_000 {
			t.Errorf("home=%v: %d bytes for one frame", home, most)
		}
		g.check("fire")
	}
}
