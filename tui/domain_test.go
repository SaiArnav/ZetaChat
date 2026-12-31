package tui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/figure"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// sceneBlocks are what the scene is made of.
const sceneBlocks = "▘▝▀▖▌▞▛▗▚▐▜▄▙▟█"

func eachDomain(t *testing.T, f func(t *testing.T, name string, size [2]int)) {
	for _, name := range []string{cursed, limitless} {
		for _, size := range sizes {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				f(t, name, size)
			})
		}
	}
}

// With and without the scene every letter is the same and in the same place,
// and it can be read, however far the domain is open.
func TestSceneHurtsNoWord(t *testing.T) {
	eachDomain(t, func(t *testing.T, name string, size [2]int) {
		a := newApp(t, size[0], size[1], allPlatforms...)
		a.m.setTheme(name, "dark")
		dom := a.m.theme.Domain
		for _, where := range []string{"home", "trek", "asha"} {
			switch where {
			case "trek":
				a.open(wa, where)
			case "asha":
				a.open(core.PlatformTelegram, where)
			}
			for _, level := range []float64{0, 3, 8} {
				a.m.stage.level, a.m.stage.keyAt = level, a.clock
				a.m.theme.Domain = nil
				a.m.pet.on = false
				plain := a.m.draw()
				a.m.theme.Domain = dom
				with := a.m.draw()
				if len(plain.cells) != len(with.cells) {
					t.Fatal("another size")
				}
				lit := 0
				for i, p := range plain.cells {
					q := with.cells[i]
					if p.s == " " {
						if q != p {
							lit++
						}
						continue
					}
					if strings.Contains(rising+sideways+sceneBlocks+"▐▕─│━┃╭╮╰╯▌", p.s) {
						continue // edges and small pictures
					}
					if p.s != q.s || p.st.FG != q.st.FG {
						t.Fatalf("%s %v %v: %q became %q at %d,%d", where, size, level, p.s, q.s, i%plain.W, i/plain.W)
					}
					if p.st.BG == a.m.theme.Bg && p.pic == 0 && p.st.FG != a.m.theme.Faint && contrast(q.st.FG, q.st.BG) < 4.5 && contrast(p.st.FG, p.st.BG) >= 4.5 && len([]rune(p.s)) == 1 {
						t.Fatalf("%s %v level %v: %q cannot be read at %d,%d: %.1f", where, size, level, p.s, i%plain.W, i/plain.W, contrast(q.st.FG, q.st.BG))
					}
				}
				if lit < plain.W {
					t.Errorf("%s %v: no scene", where, size)
				}
			}
		}
	})
}

// Typing is what must never wait. The scene does not move on for a key, only
// for its own clock, and that stands still for as long as someone types.
func TestSceneWaitsForTyping(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.setTheme(cursed, "dark")
	a.open(wa, "trek")
	a.pass(2 * time.Second)
	at := a.m.stage.at
	for range 12 {
		a.typeText("a")
		a.clock = a.clock.Add(200 * time.Millisecond)
		a.send(tickMsg{a.m.tickGen})
	}
	if a.m.stage.at != at {
		t.Fatalf("the scene went on by %v", a.m.stage.at-at)
	}
	a.clock = a.clock.Add(busyFor)
	a.send(tickMsg{a.m.tickGen})
	a.clock = a.clock.Add(sceneStep)
	a.send(tickMsg{a.m.tickGen})
	if a.m.stage.at == at {
		t.Fatal("it never goes on")
	}
	at = a.m.stage.at
	for what, stop := range map[string]func(){
		"a popup":  func() { a.keys("ctrl+k") },
		"no focus": func() { a.m.pop = nil; a.m.focused = false },
	} {
		_ = what
		stop()
		a.clock = a.clock.Add(time.Minute)
		a.send(tickMsg{a.m.tickGen})
	}
	if a.m.stage.at != at {
		t.Fatal("it goes on behind a popup or in another window")
	}
}

// Left alone, the scene slows down: a window that is only open costs little.
func TestSceneSlowsDown(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.setTheme(cursed, "dark")
	a.m.touch()
	for _, x := range []struct{ after, step time.Duration }{{busyFor, sceneStep}, {quietAfter - time.Second, sceneStep}, {quietAfter, quietStep}} {
		a.clock = a.m.stage.busyAt.Add(x.after)
		if d := a.m.nextStage(); d != x.step {
			t.Errorf("after %v: %v", x.after, d)
		}
	}
}

// Also in the smallest window the figure is in the chat while someone types.
func TestFigureInASmallChat(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.m.setTheme(limitless, "dark")
	a.open(wa, "mum")
	a.typeText("hello")
	for _, z := range a.m.draw().zones {
		if z.ID == "pet" {
			return
		}
	}
	t.Fatal("nobody is there")
}

// The domain opens while someone types and closes when they stop or send.
func TestTypingOpensTheDomain(t *testing.T) {
	eachDomain(t, func(t *testing.T, name string, size [2]int) {
		if size[0] < 100 {
			return
		}
		a := newApp(t, size[0], size[1], allPlatforms...)
		a.m.setTheme(name, "dark")
		a.open(wa, "mum")
		last := 0.0
		for range 20 {
			a.typeText("x")
			l := a.m.levelNow()
			if l < last {
				t.Fatal("it closes while typing")
			}
			last = l
		}
		if last != maxLevel {
			t.Fatalf("after 20 letters: %v", last)
		}
		before := a.m.regions()
		a.clock = a.clock.Add(settleFor + maxLevel*fallStep + time.Second)
		if l := a.m.levelNow(); l != 0 {
			t.Fatalf("it stays open: %v", l)
		}
		if a.m.regions() != before {
			t.Fatal("the layout moved")
		}
		a.typeText("yyyyyyyyyyyyyyyy")
		a.keys("enter")
		if a.m.now().Sub(a.m.stage.effect) != 0 {
			t.Fatal("sending shows nothing")
		}
		a.m.draw()
		a.clock = a.clock.Add(effectFor + maxLevel*fallStep + time.Second)
		if a.m.levelNow() != 0 || a.m.now().Sub(a.m.stage.effect) < effectFor {
			t.Fatal("sending does not settle it")
		}
		a.m.set.Animation = "off"
		a.m.applySettings()
		a.typeText("zzzzzzzzzzzz")
		if a.m.levelNow() != 0 || a.m.nextStage() != 0 {
			t.Fatal("animation is off, but it moves")
		}
	})
}

// The figure is only in the two themes, and the crab only in the others.
func TestWhoStandsThere(t *testing.T) {
	a := newApp(t, 150, 45, allPlatforms...)
	eachLook(func(name, mode string) {
		a.m.setTheme(name, mode)
		a.m.draw()
		w := 0
		for _, z := range a.m.canvas.zones {
			if z.ID == "pet" {
				w = z.W
			}
		}
		if night(name) != (w > crabCells) || w == 0 {
			t.Errorf("%s: %d columns", name, w)
		}
	})
}

// The owner's own picture takes the place of the figure.
func TestOwnPicture(t *testing.T) {
	for _, kind := range []string{"sukuna.png", "gojo.png", "gojo.txt", "sukuna.png broken"} {
		a := newApp(t, 150, 45, allPlatforms...)
		dir := t.TempDir()
		a.m.opt.Config = &config.Config{DataDir: dir}
		name, broken, _ := strings.Cut(kind, " ")
		im := image.NewRGBA(image.Rect(0, 0, 300, 400))
		for i := range 300 * 400 {
			im.SetRGBA(i%300, i/300, color.RGBA{20, 240, 40, 255})
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if broken == "" {
			_ = png.Encode(f, im)
		} else {
			_, _ = f.WriteString("\x89PNG\r\n\x1a\nnonsense")
		}
		f.Close()
		theme := strings.TrimSuffix(strings.TrimSuffix(name, ".png"), ".txt")
		a.m.setTheme(theme, "dark")
		green := func() int {
			n := 0
			for _, c := range a.m.draw().cells {
				if _, g, b := c.st.BG.parts(); g > 180 && b < 90 {
					n++
				}
			}
			return n
		}
		had := green()
		a.m.loading.Wait()
		want := strings.HasSuffix(kind, ".png")
		if n := green() - had; (n > 20) != want {
			t.Errorf("%s: %d green cells", kind, n)
		}
	}
}

// What a frame of the scene costs in a terminal, and that no picture is sent
// again for it.
func TestSceneIsCheap(t *testing.T) {
	for _, name := range []string{cursed, limitless} {
		g := newGlass(t, graphics.Sixel, 150, 45)
		g.m.setTheme(name, "dark")
		for _, home := range []bool{true, false} {
			if !home {
				g.open(wa, "trek")
			}
			g.wait("the pictures", func() bool { g.show(); return len(g.s.Placed()) > 8 })
			for range 5 { // one picture can ask for the next
				g.show()
				g.m.loading.Wait()
			}
			most, all := 0, 0
			for range figure.Loop {
				g.pass(sceneStep)
				before, pics := g.term.Bytes, g.term.Pictures
				g.show()
				if n := g.term.Pictures - pics; n > 12 { // it may blink, and that is 12 rows
					t.Fatalf("%s home=%v: %d pictures were sent again", name, home, n)
				}
				most, all = max(most, g.term.Bytes-before), all+g.term.Bytes-before
			}
			t.Logf("%s home=%v: at most %d bytes a frame, %d a second", name, home, most, all*4/figure.Loop)
			if all == 0 || all*4/figure.Loop > 60_000 {
				t.Errorf("%s home=%v: %d bytes a second", name, home, all*4/figure.Loop)
			}
			g.check(name)
		}
	}
}
