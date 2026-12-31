package figure

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Scene is the still part of a domain, two by two pixels for every cell of
// text. Its colours are few, so that long runs of cells are the same.
func Scene(k Kind, cols, rows int, bg color.RGBA) *image.RGBA {
	const cw, ch = 6, 12
	b := &brush{im: image.NewRGBA(image.Rect(0, 0, cols*cw, rows*ch)), k: float64(rows*ch) / 100}
	b.ox = float64(cols*cw)/2 - 50*b.k
	draw.Draw(b.im, b.im.Rect, image.NewUniform(bg), image.Point{}, draw.Src)
	half := float64(cols*cw) / b.k / 2 // to the left and right edge from the middle
	if k == King {
		b.shrine(half)
	} else {
		b.hole(half)
	}
	out := image.NewRGBA(image.Rect(0, 0, 2*cols, 2*rows))
	xdraw.BiLinear.Scale(out, out.Rect, b.im, b.im.Rect, xdraw.Src, nil)
	const step = 9
	for i, v := range out.Pix {
		base := int([4]uint8{bg.R, bg.G, bg.B, 255}[i%4])
		d := int(v) - base
		if d < 0 {
			d -= step / 2
		} else {
			d += step / 2
		}
		out.Pix[i] = uint8(max(0, min(255, base+d/step*step)))
	}
	return out
}

func (b *brush) shrine(half float64) {
	dark, edge := rgb(0x040102), rgb(0x3a0a12)
	b.glow(rgb(0x9a1322), 50, 84, 92, .85)
	b.glow(rgb(0xc2301c), 50, 80, 44, .7)
	b.oval(rgb(0x5c0e1a), 50, 32, 25, 25) // a red moon
	b.oval(rgb(0x6e1420), 50, 32, 21, 21)
	// ribs that come out of the ground on both sides
	b.both(func() {
		for i := range 7 {
			x := 4 - float64(i)*15
			if 50-x > half+12 {
				break
			}
			h := 44 - float64(i)*4.5 + 6*math.Sin(float64(i)*2)
			b.path(dark, fmt.Sprintf("M %g 100 C %g %g %g %g %g %g C %g %g %g %g %g 100 Z",
				x-5, x-9, 100-h*.6, x-2, 100-h, x+9, 98-h, x+1, 100-h*.85, x-2, 100-h*.5, x+2))
		}
	})
	// steps and floor
	for i := range 4 {
		w := 30 + 7*float64(i)
		y := 84 + 4*float64(i)
		b.path(dark, fmt.Sprintf("M %g %g L %g %g L %g 101 L %g 101 Z", 50-w, y, 50+w, y, 50+w+3, 50-w-3))
		b.path(edge, fmt.Sprintf("M %g %g L %g %g L %g %g L %g %g Z", 50-w, y, 50+w, y, 50+w, y+.9, 50-w, y+.9))
	}
	// the hall: light inside, pillars before it
	b.path(rgb(0xb3281a), "M 30 62 L 70 62 L 70 84 L 30 84 Z")
	b.path(rgb(0xff7a2e), "M 43 66 L 57 66 L 57 84 L 43 84 Z")
	b.path(rgb(0xffb45c), "M 46.5 71 L 53.5 71 L 53.5 84 L 46.5 84 Z")
	b.both(func() {
		for _, x := range []float64{27, 34, 40.5} {
			b.path(dark, fmt.Sprintf("M %g 60 L %g 60 L %g 85 L %g 85 Z", x-1.7, x+1.7, x+1.7, x-1.7))
		}
		b.glow(rgb(0xff8a33), 21, 72, 7, .9) // lanterns
		b.oval(rgb(0xffa040), 21, 72, 1.8, 2.8)
		b.line(dark, .9, 21, 60, 21, 69)
	})
	// two roofs whose corners turn up, horns on the ridge
	roof := func(y, w, h float64) {
		b.both(func() {
			b.path(dark, fmt.Sprintf("M 50.2 %g L %g %g C %g %g %g %g %g %g C %g %g %g %g 50.2 %g Z",
				y-h, 50-w*.28, y-h, 50-w*.45, y-h*.35, 50-w*.8, y-h*.1, 50-w, y-h*.62,
				50-w*.94, y+h*.2, 50-w*.6, y+h*.32, y+h*.3))
			b.line(edge, .7, 50-w*.97, y-h*.42, 50-w*.72, y-h*.02, 50-w*.42, y-h*.2)
		})
	}
	roof(58, 40, 13)
	b.path(dark, "M 38 40 L 62 40 L 62 50 L 38 50 Z")
	b.path(rgb(0xb3281a), "M 43 42.5 L 47 42.5 L 47 46.5 L 43 46.5 Z M 53 42.5 L 57 42.5 L 57 46.5 L 53 46.5 Z")
	roof(38, 28, 12)
	b.both(func() { b.path(dark, "M 44 27 C 43 20 38 18 36 12 C 42 14 48 19 48.5 27 Z") })
}

func (b *brush) hole(half float64) {
	b.glow(rgb(0x2a1a78), 50-half*.55, 30, 62, .8)
	b.glow(rgb(0x0f3f8c), 50+half*.6, 66, 66, .8)
	b.glow(rgb(0x5a2ab0), 50, 46, 56, .8)
	// light that is drawn in from far away
	for i := range 26 {
		a := float64(i)*2.399 + .3
		s, c := math.Sincos(a)
		from, to := 34+float64(i*17%23), 60+float64(i*29%60)
		col := []color.RGBA{rgb(0x2b3fa8), rgb(0x4a2f9e), rgb(0x1f6aa8)}[i%3]
		b.line(col, .55, 50+from*1.5*c, 46+from*s, 50+to*1.5*c, 46+to*s)
	}
	arc := func(c color.RGBA, w, r, flat, from, to float64) {
		var ps []float64
		for i := range 41 {
			s, co := math.Sincos((from + (to-from)*float64(i)/40) * math.Pi / 180)
			x, y := r*co, r*flat*s
			ps = append(ps, 50+x*.985-y*.17, 46+x*.17+y*.985) // a little turned
		}
		b.line(c, w, ps...)
	}
	arc(rgb(0x3a2a90), 5, 47, .3, 180, 360)
	arc(rgb(0x4d6bff), 2.4, 43, .28, 180, 360)
	b.glow(rgb(0x6fb4ff), 50, 46, 31, .95)
	b.oval(rgb(0xcfe9ff), 50, 46, 19.2, 19.2)
	b.oval(rgb(0x6f6bff), 50, 46, 18.4, 18.4)
	b.oval(rgb(0x010106), 50, 46, 17, 17)
	arc(rgb(0x3a2a90), 6, 48, .3, -4, 184)
	arc(rgb(0x7a5cff), 3.4, 44, .28, -4, 184)
	arc(rgb(0xbfe6ff), 1.3, 41, .27, 4, 176)
	for i := range 60 {
		x, y := 50+half*2*(frac(float64(i)*.6180)-.5), 100*frac(float64(i)*.7549+.2)
		if math.Hypot(x-50, (y-46)*1.6) > 34 {
			b.oval(rgb(0x5a6cb8), x, y, .5, .5)
		}
	}
}

func frac(f float64) float64 { return f - math.Floor(f) }

// Mote is one spark, ember or star of the moving part of a scene. Its place is
// in the pixels of Scene.
type Mote struct {
	X, Y  int
	Color color.RGBA
}

// Loop is how many frames there are before the motes are where they began.
const Loop = 32

// Motes are the moving parts of frame n.
func Motes(k Kind, cols, rows, n int) []Mote {
	w, h := float64(2*cols), float64(2*rows)
	t := float64(n%Loop) / Loop
	var out []Mote
	put := func(x, y float64, c color.RGBA) {
		if x >= 0 && y >= 0 && x < w && y < h {
			out = append(out, Mote{int(x), int(y), c})
		}
	}
	count := max(6, cols*rows/170)
	for i := range count {
		seed, side := frac(float64(i)*.6180+.11), frac(float64(i)*.7549)
		if k == King {
			p := frac(seed + t*float64(1+i%2)) // embers rise
			x := side*w + 3*math.Sin(2*math.Pi*(p*2+seed))
			y := h * (1 - p*(.45+.5*frac(float64(i)*.37)))
			c := []color.RGBA{rgb(0xffb45c), rgb(0xff5a24), rgb(0x8c1a1a)}[min(2, int(p*3))]
			put(x, y, c)
			continue
		}
		if i%3 == 0 { // some go round the middle
			s, c := math.Sincos(2 * math.Pi * (seed + t))
			r := w * (.2 + .06*float64(i%4))
			x, y := r*c, r*.14*s
			if s < 0 && math.Abs(c) < .75 {
				continue // behind it
			}
			put(w/2+x*.985-y*.17, h*.46+x*.1+y, rgb(0xbfe6ff))
			continue
		}
		light := math.Sin(2 * math.Pi * (seed + t*float64(1+i%3))) // the others twinkle
		if light > -.2 {
			c := rgb(0x7f8fe0)
			if light > .6 {
				c = rgb(0xf0f6ff)
			}
			put(side*w, frac(seed*7.3)*h, c)
		}
	}
	return out
}

// Around is a picture of the owner's own in place of the figure, in the same
// fire or light.
func Around(k Kind, p Pose, photo image.Image, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	b := &brush{im: out, k: float64(min(w, h)) / 100}
	b.ox, b.oy = (float64(w)-100*b.k)/2, float64(h)-100*b.k
	strong := float64(p.Level) / 3
	if k == King {
		b.glow(rgb(0xff3a1c), 50, 60, 52+14*strong, .4+.45*strong)
		b.flames(20+62*strong, p.Flick)
	} else {
		b.glow(blueOrb, 50, 56, 52+14*strong, .4+.4*strong)
		b.rings(1+p.Level*2/3, p.Flick)
	}
	r := photo.Bounds()
	pw, ph := w*96/100, h*96/100
	if r.Dx()*ph > r.Dy()*pw {
		ph = max(1, pw*r.Dy()/r.Dx())
	} else {
		pw = max(1, ph*r.Dx()/r.Dy())
	}
	at := image.Rect(0, 0, pw, ph).Add(image.Pt((w-pw)/2, h-ph))
	xdraw.BiLinear.Scale(out, at, photo, r, xdraw.Over, nil)
	if k == King {
		b.flames(9+9*strong, 1-p.Flick)
	} else {
		for i := range 3 + 2*p.Level {
			a := float64(i)*2.4 + float64(p.Flick)*.4
			b.star(iceL, 50+44*math.Cos(a), 50+42*math.Sin(a), 2+1.5*float64((i+p.Flick)%2))
		}
	}
	return out
}
