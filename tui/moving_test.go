package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// twoColours is a sticker that is green for a while and then blue.
func twoColours(t *testing.T) string {
	g := &gif.GIF{}
	for _, c := range []color.RGBA{{0, 250, 0, 255}, {0, 0, 250, 255}} {
		im := image.NewPaletted(image.Rect(0, 0, 100, 100), color.Palette{c})
		g.Image, g.Delay = append(g.Image, im), append(g.Delay, 50)
	}
	p := filepath.Join(t.TempDir(), "s.gif")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := gif.EncodeAll(f, g); err != nil {
		t.Fatal(err)
	}
	return p
}

// shows is the colour of the sticker on the screen now.
func shows(a *app) string {
	green, blue := 0, 0
	for _, c := range a.m.draw().cells {
		switch _, g, b := c.st.BG.parts(); {
		case g > 230 && b < 30:
			green++
		case b > 230 && g < 30:
			blue++
		}
	}
	switch {
	case green > 8 && blue == 0:
		return "green"
	case blue > 8 && green == 0:
		return "blue"
	}
	return "nothing"
}

func moving(t *testing.T) *app {
	a, s := chatWithPicture(t, core.Attachment{Kind: core.KindSticker, Width: 100, Height: 100})
	s.file, s.kind = twoColours(t), core.PreviewFile
	a.m.reload()
	a.m.stage.busyAt = time.Time{}
	a.m.tick()
	a.wait("the sticker", func() bool { return shows(a) == "green" })
	a.wait("its frames", func() bool { shows(a); return a.m.reels.soon > 0 })
	return a
}

func changes(a *app, n int) int {
	a.wait("the frames in its new colours", func() bool { // made beside the interface
		shows(a)
		a.m.reels.mu.Lock()
		defer a.m.reels.mu.Unlock()
		return len(a.m.reels.busy) == 0
	})
	was, k := shows(a), 0
	for range n {
		a.pass(250 * time.Millisecond)
		if is := shows(a); is != was {
			was = is
			k++
		}
	}
	return k
}

// A sticker moves three times and rests. It moves again when it is chosen.
func TestStickersMove(t *testing.T) {
	a := moving(t)
	if n := changes(a, 40); n < 5 || n > 6 {
		t.Fatalf("it changed %d times in three rounds", n)
	}
	if n := changes(a, 40); n != 0 || shows(a) != "green" {
		t.Fatalf("it does not rest: %d", n)
	}
	if a.m.reels.soon != 0 {
		t.Fatal("the timer goes on for a sticker at rest")
	}
	a.keys("up")
	if n := changes(a, 40); n < 5 {
		t.Fatalf("chosen, but it changed %d times", n)
	}
}

func TestStickersWaitForTyping(t *testing.T) {
	a := moving(t)
	was := shows(a)
	for range 20 {
		a.typeText("a")
		a.clock = a.clock.Add(200 * time.Millisecond)
		a.m.tick()
		if shows(a) != was {
			t.Fatal("it moved between two keys")
		}
	}
	if n := changes(a, 20); n < 2 {
		t.Fatal("it does not go on after typing")
	}
}

func TestStickersCanStandStill(t *testing.T) {
	for _, how := range []string{"off", "reduced"} {
		a := moving(t)
		a.m.set.Animation = how
		a.m.reels.began, a.m.reels.rested = map[string]time.Duration{}, map[string]bool{}
		if n := changes(a, 20); n != 0 {
			t.Errorf("%s: it changed %d times", how, n)
		}
		a.keys("up")
		if n := changes(a, 20); (n > 0) != (how == "reduced") {
			t.Errorf("%s: chosen, it changed %d times", how, n)
		}
	}
}

// The frames are real pictures in terminals that can show them, and each one
// stays in its place.
func TestStickersMoveAsPictures(t *testing.T) {
	for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.Kitty, graphics.ITerm2} {
		g := newGlass(t, proto, 120, 35)
		s := &smallPics{Adapter: g.demo[wa], file: twoColours(t), kind: core.PreviewFile}
		g.m.plats[wa] = s
		g.open(wa, "priya")
		_ = g.m.store.SaveMessages([]core.Message{{ID: "pic", Platform: wa, ChatID: "priya", Timestamp: g.clock, Attachments: []core.Attachment{{Kind: core.KindSticker, Width: 100, Height: 100}}}})
		g.m.reload()
		g.m.stage.busyAt = time.Time{}
		g.m.tick()
		g.wait("the sticker", func() bool { g.show(); return g.m.reels.soon > 0 })
		// Something goes and comes back at one place: the first frame.
		back, there := 0, map[[2]int][]int{}
		for range 12 {
			g.pass(250 * time.Millisecond)
			g.show()
			g.check("a moving sticker")
			for _, p := range g.s.Placed() {
				at := [2]int{p.X, p.Y}
				if ids := there[at]; len(ids) == 0 || ids[len(ids)-1] != p.ID {
					if slices.Contains(ids, p.ID) {
						back++
					}
					there[at] = append(ids, p.ID)
				}
			}
		}
		if back < 2 {
			t.Errorf("%v: a frame came back %d times", proto, back)
		}
	}
}

// Stickers that were left while they moved must not keep others from moving.
func TestLeftStickersFreeTheirPlace(t *testing.T) {
	a := moving(t)
	for i := range reelsLive {
		a.m.reels.began[fmt.Sprint("left ", i)] = a.m.stage.at
	}
	_ = a.m.draw()
	_ = a.m.draw()
	if n := changes(a, 40); n < 5 {
		t.Fatalf("it changed %d times", n)
	}
	if n := len(a.m.reels.began); n > 1 {
		t.Fatalf("%d are remembered", n)
	}
}

// Frames that made room for other pictures are made again.
func TestForgottenFramesAreMadeAgain(t *testing.T) {
	g := newGlass(t, graphics.Sixel, 120, 35)
	g.m.plats[wa] = &smallPics{Adapter: g.demo[wa], file: twoColours(t), kind: core.PreviewFile}
	g.open(wa, "priya")
	_ = g.m.store.SaveMessages([]core.Message{{ID: "pic", Platform: wa, ChatID: "priya", Timestamp: g.clock, Attachments: []core.Attachment{{Kind: core.KindSticker, Width: 100, Height: 100}}}})
	g.m.reload()
	g.m.stage.busyAt = time.Time{}
	g.m.tick()
	g.wait("the sticker", func() bool { g.show(); return g.m.reels.soon > 0 })
	g.m.loading.Wait()
	g.m.reels.mu.Lock()
	for k := range g.m.reels.ready {
		g.m.opt.Screen.Forget(k + " #")
	}
	g.m.reels.mu.Unlock()
	g.pass(remakeAfter + time.Second)
	g.show()
	g.m.reels.soon = 0
	clear(g.m.reels.rested)
	clear(g.m.reels.began)
	g.wait("the sticker again", func() bool { g.show(); return g.m.reels.soon > 0 })
}
