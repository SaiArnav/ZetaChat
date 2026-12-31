// Package badge draws the round signs of the services. The glyphs are our own
// drawings from simple shapes, made to be recognised, not copies of anyone's
// logo files.
package badge

import (
	"image"
	"image/color"
	"math"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type Kind int

const (
	Inbox Kind = iota
	Telegram
	WhatsApp
	Local
	Discord
)

// Kinds are all badges.
var Kinds = []Kind{Inbox, Telegram, WhatsApp, Local, Discord}

// Brand is the colour of the disc.
func (k Kind) Brand() color.RGBA {
	return [...]color.RGBA{{0x7c, 0x4d, 0xe8, 255}, {0x22, 0x9e, 0xd9, 255}, {0x25, 0xd3, 0x66, 255}, {0xe0, 0x8a, 0x00, 255}, {0x58, 0x65, 0xf2, 255}}[k]
}

// Initial stands in the disc where no glyph can be drawn.
func (k Kind) Initial() string { return [...]string{"I", "T", "W", "L", "D"}[k] }

const super = 4 // samples per pixel, each way

// Draw makes a badge in the middle of w by h pixels. Around the disc it is
// transparent. The fewer pixels there are, the simpler the glyph; simple is the
// simplest at any size.
func Draw(k Kind, w, h int, disc, glyph color.RGBA, simple bool) *image.RGBA {
	p, d := newDisc(w, h, disc)
	p.on = glyph
	fit := fits[k]
	p.cx, p.cy, p.r = p.cx+fit.x*p.r, p.cy+fit.y*p.r, p.r*fit.scale
	detail := 2
	switch {
	case d < 48 || simple:
		detail = 0
	case d < 75:
		detail = 1
	}
	glyphs[k](p, detail)
	return p.small(w, h)
}

// Disc is a badge without a glyph.
func Disc(w, h int, c color.RGBA) *image.RGBA {
	p, _ := newDisc(w, h, c)
	return p.small(w, h)
}

func newDisc(w, h int, c color.RGBA) (*pen, float64) {
	big := image.NewRGBA(image.Rect(0, 0, w*super, h*super))
	d := float64(min(w, h)) - .5 // half a pixel, or the edge is cut flat
	p := &pen{im: big, cx: float64(w*super) / 2, cy: float64(h*super) / 2, r: d / 2 * super, on: c, off: c}
	p.dot(0, 0, 1)
	return p, d
}

func (p *pen) small(w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(out, out.Rect, p.im, p.im.Rect, xdraw.Src, nil)
	return out
}

var bold = sync.OnceValue(func() *sfnt.Font {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		panic(err) // the font is part of the program
	}
	return f
})

// Can says whether the font has all these letters.
func Can(s string) bool {
	for _, r := range s {
		if i, err := bold().GlyphIndex(nil, r); err != nil || i == 0 {
			return false
		}
	}
	return true
}

// Initials makes a disc with letters. ok is false for letters that the font
// does not have.
func Initials(s string, w, h int, disc, ink color.RGBA) (im *image.RGBA, ok bool) {
	p, d := newDisc(w, h, disc)
	size := d * super * .5
	if len([]rune(s)) > 1 {
		size = d * super * .4
	}
	if !Can(s) {
		return nil, false
	}
	face, err := opentype.NewFace(bold(), &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return nil, false
	}
	defer face.Close()
	b, _ := font.BoundString(face, s)
	dot := fixed.Point26_6{X: fixed.Int26_6(p.cx*64) - (b.Min.X+b.Max.X)/2, Y: fixed.Int26_6(p.cy*64) - (b.Min.Y+b.Max.Y)/2}
	(&font.Drawer{Dst: p.im, Src: image.NewUniform(ink), Face: face, Dot: dot}).DrawString(s)
	return p.small(w, h), true
}

// pen draws in units of the disc: its middle is 0,0 and its edge is at 1.
type pen struct {
	im        *image.RGBA
	cx, cy, r float64
	on, off   color.RGBA
	cut       bool // draw with the colour of the disc
}

type pt struct{ x, y float64 }

func (p *pen) poly(ps ...pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	at := make([]pt, len(ps))
	for i, q := range ps {
		q = pt{p.cx + q.x*p.r, p.cy + q.y*p.r}
		x0, y0, x1, y1 = min(x0, q.x), min(y0, q.y), max(x1, q.x), max(y1, q.y)
		at[i] = q
	}
	b := image.Rect(int(x0), int(y0), int(x1)+1, int(y1)+1).Intersect(p.im.Rect)
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	for i, q := range at {
		x, y := float32(q.x-float64(b.Min.X)), float32(q.y-float64(b.Min.Y))
		if i == 0 {
			z.MoveTo(x, y)
		} else {
			z.LineTo(x, y)
		}
	}
	z.ClosePath()
	c := p.on
	if p.cut {
		c = p.off
	}
	z.Draw(p.im, b, image.NewUniform(c), image.Point{})
}

// curve is a closed shape of cubic pieces: a start, then three points each.
func (p *pen) curve(ps ...pt) {
	out := []pt{ps[0]}
	for i := 1; i+2 < len(ps); i += 3 {
		a, b, c, d := ps[i-1], ps[i], ps[i+1], ps[i+2]
		for n := 1; n <= 12; n++ {
			t := float64(n) / 12
			u := 1 - t
			k := [4]float64{u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t}
			out = append(out, pt{k[0]*a.x + k[1]*b.x + k[2]*c.x + k[3]*d.x, k[0]*a.y + k[1]*b.y + k[2]*c.y + k[3]*d.y})
		}
	}
	p.poly(out...)
}

func (p *pen) oval(x, y, rx, ry float64) {
	ps := make([]pt, 64)
	for i := range ps {
		s, c := math.Sincos(float64(i) / 64 * 2 * math.Pi)
		ps[i] = pt{x + rx*c, y + ry*s}
	}
	p.poly(ps...)
}

func (p *pen) dot(x, y, r float64) { p.oval(x, y, r, r) }

// line has round ends and corners.
func (p *pen) line(w float64, ps ...pt) {
	for i, q := range ps {
		p.dot(q.x, q.y, w/2)
		if i == 0 {
			continue
		}
		o := ps[i-1]
		l := math.Hypot(q.x-o.x, q.y-o.y)
		if l == 0 {
			continue
		}
		nx, ny := (q.y-o.y)/l*w/2, (o.x-q.x)/l*w/2
		p.poly(pt{o.x + nx, o.y + ny}, pt{q.x + nx, q.y + ny}, pt{q.x - nx, q.y - ny}, pt{o.x - nx, o.y - ny})
	}
}

// arc goes from one angle to another, in degrees; 0 is right, 90 is down.
func (p *pen) arc(w, x, y, r, from, to float64) {
	var ps []pt
	for i := 0; i <= 32; i++ {
		s, c := math.Sincos((from + (to-from)*float64(i)/32) * math.Pi / 180)
		ps = append(ps, pt{x + r*c, y + r*s})
	}
	p.line(w, ps...)
}

func (p *pen) box(x0, y0, x1, y1, r float64) {
	p.poly(pt{x0 + r, y0}, pt{x1 - r, y0}, pt{x1 - r, y1}, pt{x0 + r, y1})
	p.poly(pt{x0, y0 + r}, pt{x1, y0 + r}, pt{x1, y1 - r}, pt{x0, y1 - r})
	for _, q := range []pt{{x0 + r, y0 + r}, {x1 - r, y0 + r}, {x0 + r, y1 - r}, {x1 - r, y1 - r}} {
		p.dot(q.x, q.y, r)
	}
}

// without draws in the colour of the disc: holes and gaps.
func (p *pen) without(f func()) {
	p.cut = true
	f()
	p.cut = false
}

// fits brings each glyph to the same weight and to where the eye sees the
// middle: between the middle of its outline and that of its mass.
var fits = [...]struct{ scale, x, y float64 }{
	Inbox:    {1, 0, 0},
	Telegram: {1, -.025, -.01},
	WhatsApp: {1, 0, 0},
	Local:    {.93, 0, .055},
	Discord:  {.96, 0, -.015},
}

// glyphs draw with detail 2 (much), 1 or 0 (little).
var glyphs = [...]func(p *pen, detail int){
	Inbox: func(p *pen, detail int) {
		w := []float64{.17, .13, .09}[detail]
		p.box(-.62, -.42, .62, .42, .1)
		p.without(func() {
			p.line(w, pt{-.66, -.34}, pt{0, .1}, pt{.66, -.34})
			if detail == 2 { // the lower folds
				p.line(w*.6, pt{-.56, .36}, pt{-.2, .02})
				p.line(w*.6, pt{.56, .36}, pt{.2, .02})
			}
		})
	},
	Telegram: func(p *pen, detail int) {
		// A folded paper dart that flies up to the right.
		nose, wing, tip := pt{.58, -.5}, pt{-.66, -.02}, pt{.34, .52}
		p.poly(nose, wing, pt{-.27, .14}, pt{-.16, .54}, pt{.05, .31}, tip)
		p.without(func() { // the fold
			g := []float64{.07, .05, .03}[detail]
			p.poly(pt{-.27 + g, .15 + g}, pt{.36, -.3}, pt{-.1, .19}, pt{-.16, .54 - g})
		})
	},
	WhatsApp: func(p *pen, detail int) {
		ring := []float64{0, .13, .1}[detail]
		// The bubble with its tail at the lower left.
		p.dot(.03, -.03, .6)
		p.poly(pt{-.62, .64}, pt{-.5, .2}, pt{-.18, .52})
		if detail > 0 {
			p.without(func() {
				p.dot(.03, -.03, .6-ring)
				p.poly(pt{-.62 + ring*1.35, .64 - ring*1.35}, pt{-.5 + ring, .2}, pt{-.18, .52 - ring})
			})
		}
		phone := func() { // the handset, lying on its back
			w := []float64{.2, .17, .15}[detail]
			p.curve(pt{-.3, -.2}, pt{-.24, .06}, pt{0, .3}, pt{.27, .33}, pt{.33, .3}, pt{.3, .2}, pt{.22, .16}, pt{.06, .12}, pt{-.1, -.04}, pt{-.14, -.2}, pt{-.18, -.32}, pt{-.28, -.32}, pt{-.3, -.2})
			p.line(w, pt{-.2, -.26}, pt{-.13, -.12})
			p.line(w, pt{.13, .16}, pt{.28, .24})
		}
		if detail > 0 {
			phone()
		} else {
			p.without(phone)
		}
	},
	Local: func(p *pen, detail int) {
		w := []float64{.19, .13, .12}[detail]
		y := .42
		p.dot(0, y-.02, []float64{.15, .12, .11}[detail])
		if detail == 0 {
			p.arc(w, 0, y, .45, -138, -42)
			p.arc(w, 0, y, .83, -132, -48)
			return
		}
		for _, r := range []float64{.34, .6, .86} {
			p.arc(w, 0, y, r, -134, -46)
		}
	},
	Discord: func(p *pen, detail int) {
		// A friendly controller: ears above, feet below, two eyes.
		half := []pt{{0, -.36}, {.1, -.36}, {.14, -.35}, {.2, -.34}, {.23, -.4}, {.24, -.44}, {.28, -.44}, {.36, -.42}, {.44, -.38}, {.48, -.33}, {.6, -.12}, {.66, .1}, {.64, .3}, {.54, .4}, {.42, .46}, {.33, .47}, {.29, .44}, {.26, .38}, {.24, .33}, {.1, .37}, {.05, .37}, {0, .37}}
		ps := append([]pt{}, half...)
		for i := len(half) - 2; i >= 0; i-- {
			ps = append(ps, pt{-half[i].x, half[i].y})
		}
		p.curve(ps...)
		r := []float64{.16, .14, .125}[detail]
		p.without(func() {
			p.oval(-.23, .06, r*.92, r)
			p.oval(.23, .06, r*.92, r)
		})
	},
}
