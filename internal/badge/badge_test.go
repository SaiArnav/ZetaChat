package badge

import (
	"image"
	"image/color"
	"math"
	"testing"
)

var white = color.RGBA{255, 255, 255, 255}

// ink measures the glyph: its outline and the middle of its mass, in units of
// the disc's diameter from its middle.
func ink(k Kind, size int) (w, h, midX, midY, massX, massY float64) {
	im := Draw(k, size, size, color.RGBA{A: 255}, white, false)
	x0, y0, x1, y1 := size, size, 0, 0
	var n, sx, sy float64
	for y := range size {
		for x := range size {
			v := float64(im.RGBAAt(x, y).R) / 255
			if v > .5 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
			n, sx, sy = n+v, sx+v*(float64(x)+.5), sy+v*(float64(y)+.5)
		}
	}
	s := float64(size)
	return float64(x1-x0) / s, float64(y1-y0) / s, float64(x0+x1)/2/s - .5, float64(y0+y1)/2/s - .5, sx/n/s - .5, sy/n/s - .5
}

func TestGlyphsFillTheDiscEvenly(t *testing.T) {
	for _, k := range Kinds {
		for _, size := range []int{400, 60, 40} {
			w, h, bx, by, mx, my := ink(k, size)
			slack := 1 / float64(size)
			if big := max(w, h); big < .56-slack || big > .64+slack {
				t.Errorf("%s at %d: the glyph takes %.3f of the disc", k.Initial(), size, big)
			}
			if x, y := (bx+mx)/2, (by+my)/2; math.Abs(x) > .02+slack/2 || math.Abs(y) > .02+slack/2 {
				t.Errorf("%s at %d: off the middle by %.3f, %.3f", k.Initial(), size, x, y)
			}
		}
	}
}

// Round whatever the shape of the cells, with a soft edge and nothing around.
func TestDiscIsRoundAndCornersAreClear(t *testing.T) {
	for _, size := range []image.Point{{120, 120}, {96, 102}, {60, 48}, {54, 60}} {
		im := Draw(Telegram, size.X, size.Y, Telegram.Brand(), white, false)
		b := image.Rectangle{Min: size}
		soft := 0
		for y := range size.Y {
			for x := range size.X {
				switch a := im.RGBAAt(x, y).A; {
				case a > 127:
					b = b.Union(image.Rect(x, y, x+1, y+1))
					b.Min.X, b.Min.Y = min(b.Min.X, x), min(b.Min.Y, y)
				case a > 0:
					soft++
				}
			}
		}
		if d := b.Dx() - b.Dy(); d < -1 || d > 1 {
			t.Errorf("%v: the disc is %dx%d", size, b.Dx(), b.Dy())
		}
		if soft == 0 {
			t.Errorf("%v: the edge is not smooth", size)
		}
		for _, p := range []image.Point{{0, 0}, {size.X - 1, 0}, {0, size.Y - 1}, {size.X - 1, size.Y - 1}} {
			if im.RGBAAt(p.X, p.Y) != (color.RGBA{}) {
				t.Errorf("%v: corner %v is not clear", size, p)
			}
		}
	}
}

func TestInitials(t *testing.T) {
	disc := color.RGBA{A: 255}
	for _, s := range []string{"AR", "W", "Ж", "Ñ"} {
		im, ok := Initials(s, 60, 60, disc, white)
		n := 0
		for i := 0; ok && i < len(im.Pix); i += 4 {
			if im.Pix[i] > 127 {
				n++
			}
		}
		if !ok || n < 100 || n > 1200 || im.RGBAAt(0, 0).A != 0 {
			t.Errorf("%s: %v, %d light pixels", s, ok, n)
		}
	}
	if _, ok := Initials("न", 60, 60, disc, white); ok {
		t.Error("the font has no such letter: it would be an empty box")
	}
}

func BenchmarkDraw(b *testing.B) {
	for b.Loop() {
		Draw(Local, 120, 120, Local.Brand(), white, false)
	}
}

func TestBadgesDiffer(t *testing.T) {
	for _, size := range []int{60, 40} {
		for i, a := range Kinds {
			for _, b := range Kinds[i+1:] {
				x, y := Draw(a, size, size, color.RGBA{A: 255}, white, false), Draw(b, size, size, color.RGBA{A: 255}, white, false)
				n := 0
				for j := range x.Pix {
					if x.Pix[j]>>7 != y.Pix[j]>>7 {
						n++
					}
				}
				if n < size*size/6 {
					t.Errorf("%s and %s look alike at %d: %d", a.Initial(), b.Initial(), size, n)
				}
			}
		}
	}
}
