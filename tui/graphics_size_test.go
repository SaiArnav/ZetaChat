package tui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestParseCellSizeResponse(t *testing.T) {
	if w, h, ok := ParseCellSizeResponse("\x1b[6;20;10t", 160, 45); !ok || w != 10 || h != 20 {
		t.Fatalf("16t: %d %d %v", w, h, ok)
	}
	if w, h, ok := ParseCellSizeResponse("\x1b[4;900;1600t", 160, 45); !ok || w != 10 || h != 20 {
		t.Fatalf("14t: %d %d %v", w, h, ok)
	}
	if _, _, ok := ParseCellSizeResponse("hello", 160, 45); ok {
		t.Fatal("garbage parsed")
	}
}

// Images must fit their cell footprint at every real cell size:
// overflow is what made Windows Terminal scroll/stack in crab-v4.
func TestGraphicsFitFootprint(t *testing.T) {
	defer SetCellPixelSize(12, 24)
	th := newTheme("aurora", "dark", "auto")
	now := time.Unix(3000, 0)
	for _, cell := range [][2]int{{8, 16}, {10, 20}, {12, 24}, {14, 28}, {9, 17}} {
		if !SetCellPixelSize(cell[0], cell[1]) {
			t.Fatalf("set %v", cell)
		}
		for _, wh := range [][2]int{{12, 6}, {8, 4}, {9, 4}, {10, 5}} {
			img := logoImage(core.PlatformTelegram, wh[0], wh[1], th)
			b := img.Bounds()
			if b.Dx() > wh[0]*cell[0] || b.Dy() > wh[1]*cell[1] || b.Dy()%6 != 0 {
				t.Fatalf("cell %v logo %v: image %v overflows", cell, wh, b)
			}
			p := newPet(now)
			pimg := p.image(wh[0], wh[1], th, now)
			pb := pimg.Bounds()
			if pb.Dx() > wh[0]*cell[0] || pb.Dy() > wh[1]*cell[1] || pb.Dy()%6 != 0 {
				t.Fatalf("cell %v pet %v: image %v overflows", cell, wh, pb)
			}
		}
	}
}

func TestSixelTransparentAndNoScrollCache(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 18))
	for y := 0; y < 18; y++ {
		for x := 0; x < 20; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	if s := sixelImage(img); !strings.HasPrefix(s, "\x1bP0;1;0q\"1;1;20;18") {
		t.Fatalf("sixel header %.30q", s)
	}
	c := newCanvas(40, 10, rgb(0x101010))
	c.graphic(Rect{2, 2, 2, 1}, img, "sixel", Rect{2, 2, 2, 1}, rgb(0x101010))
	var b strings.Builder
	c.encodeGraphics(&b)
	out := b.String()
	for _, want := range []string{"\x1b7", "\x1b[?80l", "\x1b[?80h", "\x1b8"} {
		if !strings.Contains(out, want) {
			t.Fatalf("encodeGraphics missing %q", want)
		}
	}
	if strings.Contains(out, "\n") {
		t.Fatal("graphics emitted newline (scroll risk)")
	}
	// Unchanged graphic is not re-emitted inside the cache window.
	var b2 strings.Builder
	c.encodeGraphics(&b2)
	if strings.Contains(b2.String(), "\x1bP") {
		t.Fatal("unchanged graphic re-emitted")
	}
	// Changed image is emitted.
	img.SetRGBA(0, 0, color.RGBA{0, 255, 0, 255})
	var b3 strings.Builder
	c.encodeGraphics(&b3)
	if !strings.Contains(b3.String(), "\x1bP0;1;0q") {
		t.Fatal("changed graphic not emitted")
	}
}
