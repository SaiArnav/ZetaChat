package tui

import (
	"image"
	"strings"
	"testing"

	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// A badge says which service this is, always beside its name.
func TestBadgesStandBesideTheirNames(t *testing.T) {
	for _, l := range looks() {
		for _, size := range []image.Point{{80, 24}, {120, 35}, {150, 45}} {
			g := newGlass(t, graphics.Sixel, size.X, size.Y)
			g.m.setTheme(l.theme, l.mode)
			g.m.goHome()
			g.wait("the badges", func() bool { g.show(); return len(g.s.Placed()) >= 5 })
			g.check(l.theme + " home")
			for _, p := range platformsInOrder {
				g.mustShow(platformTitle(p))
			}
			g.open(wa, "trek")
			g.wait("pictures", func() bool { g.show(); return l.theme != "aurora" || len(g.s.Placed()) >= 1 })
			g.check(l.theme + " chat")
			if g.m.regions().Rail.W > 0 {
				for _, p := range platformsInOrder {
					g.mustShow(platformTitle(p)) // also with unread messages
				}
			}
		}
	}
}

func TestBadgesWithoutPictures(t *testing.T) {
	th := newTheme("aurora", "dark", "")
	draw := func(p core.Platform, size Rect, mono bool) *Canvas {
		c := newCanvas(size.W, size.H, th.Bg)
		c.mono = mono
		c.logo(0, 0, p, size, th)
		return c
	}
	for _, p := range platformsInOrder {
		for _, size := range []Rect{logoLarge, logoMid, logoSmall, logoMini} {
			c := draw(p, size, false)
			if c.cells[0] == (cell{s: " ", st: Style{BG: brand(p)}}) {
				t.Errorf("%s %v: the corner is filled, so it is not round", p, size)
			}
			if size.H < 4 {
				if all := c.encode(termenv.TrueColor); !strings.Contains(all, badges[p].Initial()) {
					t.Errorf("%s %v: no initial", p, size)
				}
			}
			if mono := draw(p, size, true).encode(termenv.Ascii); !strings.ContainsAny(mono, "█▟▙▛▜▄▀▌▐") || strings.Contains(mono, "38;") {
				t.Errorf("%s %v without colour: %q", p, size, mono)
			}
		}
	}
}

func TestAboutSaysWhoWeAreNot(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.open(wa, "trek")
	a.m.edit.set("/about")
	a.keys("enter")
	a.mustShow("Unofficial client. Not affiliated with", "part of the Telegram ecosystem", "trademarks belong to their owners")
}

// Nobody is a square between round photos.
func TestPeopleWithoutPhotoAreRoundToo(t *testing.T) {
	th := newTheme("aurora", "light", "")
	c := newCanvas(6, 3, th.Bg)
	c.initials(c.all(), "Priya N", "", th)
	bg := th.avatar("Priya N")
	if c.cells[0] == (cell{s: " ", st: Style{BG: bg}}) || c.cells[1*6+3].st.BG != bg {
		t.Errorf("the corner is filled, or the middle is not: %+v %+v, %x", c.cells[0], c.cells[9], bg)
	}
	if !strings.Contains(c.encode(termenv.TrueColor), "PN") {
		t.Error("no initials")
	}
	if initials("नमस्ते") != "न" {
		t.Errorf("%q", initials("नमस्ते"))
	}
}

// The owner saw "Connected as M" with the rest of the name on the next line.
func TestLongNamesOnTheHomeCards(t *testing.T) {
	for _, l := range looks() {
		for _, size := range []image.Point{{80, 24}, {120, 35}, {150, 45}} {
			a := newApp(t, size.X, size.Y, allPlatforms...)
			a.m.setTheme(l.theme, l.mode)
			a.m.names[core.PlatformTelegram] = "Mo Longname"
			a.m.goHome()
			a.mustShow("Mo Longname")
			a.m.names[core.PlatformTelegram] = "Maximiliane Wolfeschlegelsteinhausenbergerdorff the Third"
			a.mustShow("Maximiliane", "…")
		}
	}
}

// The sign at the corner of a photo is part of the picture, with the photo
// around it, not a square of its own.
func TestSignIsPartOfThePhoto(t *testing.T) {
	g := newGlass(t, graphics.Sixel, 120, 35)
	g.keys("1")
	l := g.m.regions().List
	at := faceIn(Rect{l.X, l.Y, l.W, rowHeight})
	g.wait("one picture with the sign", func() bool {
		c := g.m.draw()
		a, b := c.at(at.X, at.Y).pic, c.at(at.X+5, at.Y+2).pic
		return a != 0 && a == b
	})
}

func TestHeaderNamesOnlyTrouble(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	if s := strings.SplitN(a.screen(), "\n", 2)[0]; strings.Contains(s, "WhatsApp") {
		t.Fatal(s)
	}
	a.m.conn[wa] = connState{known: true}
	if s := strings.SplitN(a.screen(), "\n", 2)[0]; !strings.Contains(s, "WhatsApp offline") || strings.Contains(s, "Discord") {
		t.Fatal(s)
	}
}

// Four services that connect at the same time have no room beside the rest.
func TestHeaderNotesKeepTheirPlace(t *testing.T) {
	for _, w := range []int{60, 80, 100, 120, 150} {
		a := newApp(t, w, 35, allPlatforms...)
		a.open(wa, "trek")
		before := strings.SplitN(a.screen(), "\n", 2)[0]
		left := strings.TrimRight(before, " ")
		for _, p := range allPlatforms {
			a.m.conn[p] = connState{}
		}
		if s := strings.SplitN(a.screen(), "\n", 2)[0]; !strings.HasPrefix(s, left+"  ") || !strings.Contains(s, "connecting") {
			t.Errorf("%d: %q, before %q", w, s, left)
		}
	}
}
