package badge

import (
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// The ZetaChat mark: two speech bubbles that talk to each other. Each one's
// tail runs along the other's, lightning goes between them, and together they
// are a Z.

type shade struct {
	from, to color.RGBA // from the upper left to the lower right
}

var (
	ember = shade{color.RGBA{0xff, 0x3d, 0x6e, 255}, color.RGBA{0xff, 0xa6, 0x2b, 255}}
	tide  = shade{color.RGBA{0x12, 0xd6, 0xc5, 255}, color.RGBA{0x2f, 0x6b, 0xff, 255}}
	spark = shade{color.RGBA{0xff, 0xe4, 0x6b, 255}, color.RGBA{0xff, 0xb2, 0x1a, 255}}
)

var bolt = []pt{{.37, -.74}, {-.25, .09}, {.01, .09}, {-.37, .74}, {.25, -.09}, {-.01, -.09}}

// Mood is which colours the mark has.
type Mood int

const (
	Plain  Mood = iota
	Cursed      // blood and fire
	Void        // deep space
)

// Mark draws the logo in the middle of w by h pixels, clear around it.
func Mark(w, h int, mood Mood) *image.RGBA {
	ember, tide, spark := ember, tide, spark
	switch mood {
	case Void:
		ember = shade{color.RGBA{0x6f, 0xe0, 0xff, 255}, color.RGBA{0x3d, 0x6b, 0xff, 255}}
		tide = shade{color.RGBA{0x4a, 0x2f, 0xd0, 255}, color.RGBA{0xb0, 0x5c, 0xff, 255}}
		spark = shade{color.RGBA{255, 255, 255, 255}, color.RGBA{0xbf, 0xe6, 0xff, 255}}
	case Cursed:
		ember = shade{color.RGBA{0xff, 0x2a, 0x2a, 255}, color.RGBA{0xff, 0x9a, 0x3d, 255}}
		tide = shade{color.RGBA{0x7a, 0x06, 0x18, 255}, color.RGBA{0xe0, 0x16, 0x2b, 255}}
	}
	W, H := w*super, h*super
	r := float64(min(W, H)) / 2 * .97
	out := image.NewRGBA(image.Rect(0, 0, W, H))
	layer := func(s shade, draw func(p *pen)) {
		mask := image.NewRGBA(out.Rect)
		white := color.RGBA{255, 255, 255, 255}
		draw(&pen{im: mask, cx: float64(W) / 2, cy: float64(H) / 2, r: r, on: white})
		for y := range H {
			for x := range W {
				a := uint32(mask.Pix[mask.PixOffset(x, y)+3])
				if a == 0 {
					continue
				}
				t := ((float64(x)-float64(W)/2)/r + (float64(y)-float64(H)/2)/r*.9 + 1.5) / 3
				c := blend(s.from, s.to, min(1, max(0, t)))
				i := out.PixOffset(x, y)
				for k, v := range []uint8{c.R, c.G, c.B, 255} {
					out.Pix[i+k] = uint8((uint32(v)*a + uint32(out.Pix[i+k])*(255-a)) / 255)
				}
			}
		}
	}
	wipe := func(draw func(p *pen)) {
		mask := image.NewRGBA(out.Rect)
		draw(&pen{im: mask, cx: float64(W) / 2, cy: float64(H) / 2, r: r, on: color.RGBA{255, 255, 255, 255}})
		for i := 3; i < len(mask.Pix); i += 4 {
			for k := range 4 {
				out.Pix[i-k] = uint8(uint32(out.Pix[i-k]) * uint32(255-mask.Pix[i]) / 255)
			}
		}
	}
	bubble := func(p *pen, s float64) { // s = -1 turns it round
		at := func(x, y float64) pt { return pt{s * x, s * y} }
		x0, y0, x1, y1 := -.94, -.92, .94, -.36
		if s < 0 {
			x0, y0, x1, y1 = -x1, -y1, -x0, -y0
		}
		p.box(x0, y0, x1, y1, .2)
		// The tail leaves the round corner without a kink and ends beside the bolt.
		const cx, cy, r = .74, -.56, .2
		tip := pt{-.17, .34}
		dx, dy := cx-tip.x, cy-tip.y
		a := math.Atan2(dy, dx) + math.Asin(r/math.Hypot(dx, dy))
		l := math.Sqrt(dx*dx + dy*dy - r*r)
		p.poly(at(.25, -.5), at(cx, cy), at(tip.x+l*math.Cos(a), tip.y+l*math.Sin(a)), at(tip.x, tip.y))
	}
	layer(ember, func(p *pen) { bubble(p, 1) })
	small := min(w, h) < 40
	gap := .06
	if small {
		gap = .1
	}
	layer(tide, func(p *pen) { bubble(p, -1) })
	wipe(func(p *pen) {
		p.line(2*gap, append(append([]pt{}, bolt...), bolt[0])...)
		p.poly(bolt...)
	})
	layer(spark, func(p *pen) { p.poly(bolt...) })
	if !small {
		wipe(func(p *pen) { // someone is writing
			for i := range 3 {
				p.dot(-.62+float64(i)*.24, -.64, .075)
			}
		})
	}
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(im, im.Rect, out, out.Rect, xdraw.Src, nil)
	return im
}

func blend(a, b color.RGBA, t float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
