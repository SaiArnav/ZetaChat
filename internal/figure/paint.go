// Package figure draws the two small characters of the special themes from
// plain shapes. They are our own: a cursed king and a sorcerer of the void,
// with big heads and short legs. Nobody's artwork is used or copied.
package figure

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// brush draws on a field of 100 by 100, the ground at 100. Behind 0 and 100 at
// the sides there is more room when the picture is wider than high.
type brush struct {
	im       *image.RGBA
	k, ox    float64 // pixels per unit, where 0 is
	oy       float64
	dx, dy   float64 // everything is moved by this
	mirrored bool
}

func rgb(hex uint32) color.RGBA {
	return color.RGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

func alpha(c color.RGBA, a float64) color.RGBA {
	return color.RGBA{uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), uint8(255 * a)}
}

func (b *brush) at(x, y float64) (float32, float32) {
	x += b.dx
	if b.mirrored {
		x = 100 - x
	}
	return float32(b.ox + x*b.k), float32(b.oy + (y+b.dy)*b.k)
}

// outline is a shape before it is filled: points, three for each piece.
type outline struct {
	ops []byte
	ps  [][6]float32
}

func (o *outline) add(op byte, p ...float32) {
	var q [6]float32
	copy(q[:], p)
	o.ops, o.ps = append(o.ops, op), append(o.ps, q)
}

func (o *outline) MoveTo(x, y float32)             { o.add(1, x, y) }
func (o *outline) LineTo(x, y float32)             { o.add(2, x, y) }
func (o *outline) QuadTo(a, b, c, d float32)       { o.add(4, a, b, c, d) }
func (o *outline) CubeTo(a, b, c, d, e, f float32) { o.add(6, a, b, c, d, e, f) }
func (o *outline) ClosePath()                      { o.add(0) }

// fill paints a shape. Only the box around it is worked on.
func (b *brush) fill(o *outline, c color.RGBA) {
	x0, y0, x1, y1 := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for i, p := range o.ps {
		n := int(o.ops[i])
		if n == 1 {
			n = 2
		}
		for k := 0; k < n; k += 2 {
			x0, x1 = min(x0, p[k]), max(x1, p[k])
			y0, y1 = min(y0, p[k+1]), max(y1, p[k+1])
		}
	}
	r := b.im.Rect
	at := image.Rectangle{Min: image.Pt(int(x0)-1, int(y0)-1), Max: image.Pt(int(x1)+2, int(y1)+2)}.Intersect(r)
	if at.Empty() {
		return
	}
	dx, dy := float32(at.Min.X), float32(at.Min.Y)
	z := vector.NewRasterizer(at.Dx(), at.Dy())
	for i, p := range o.ps {
		for k := range p {
			if k%2 == 0 {
				p[k] -= dx
			} else {
				p[k] -= dy
			}
		}
		switch o.ops[i] {
		case 1:
			z.MoveTo(p[0], p[1])
		case 2:
			z.LineTo(p[0], p[1])
		case 4:
			z.QuadTo(p[0], p[1], p[2], p[3])
		case 6:
			z.CubeTo(p[0], p[1], p[2], p[3], p[4], p[5])
		default:
			z.ClosePath()
		}
	}
	z.ClosePath()
	z.Draw(b.im, at, image.NewUniform(c), image.Point{})
}

// path fills a shape written as in SVG, with M, L, Q, C and Z, absolute.
func (b *brush) path(c color.RGBA, d string) {
	var z outline
	f := strings.Fields(d)
	for i := 0; i < len(f); {
		op := f[i]
		i++
		n := map[string]int{"M": 1, "L": 1, "Q": 2, "C": 3}[op]
		for {
			var p [6]float32
			for k := range n {
				x, _ := strconv.ParseFloat(f[i], 64)
				y, _ := strconv.ParseFloat(f[i+1], 64)
				p[2*k], p[2*k+1] = b.at(x, y)
				i += 2
			}
			switch op {
			case "M":
				z.MoveTo(p[0], p[1])
			case "L":
				z.LineTo(p[0], p[1])
			case "Q":
				z.QuadTo(p[0], p[1], p[2], p[3])
			case "C":
				z.CubeTo(p[0], p[1], p[2], p[3], p[4], p[5])
			case "Z":
				z.ClosePath()
			}
			if n == 0 || op == "M" || i >= len(f) || f[i][0] >= 'A' {
				break
			}
		}
	}
	b.fill(&z, c)
}

func (b *brush) oval(c color.RGBA, x, y, rx, ry float64) {
	var z outline
	for i := range 40 {
		s, co := math.Sincos(float64(i) / 40 * 2 * math.Pi)
		px, py := b.at(x+rx*co, y+ry*s)
		if i == 0 {
			z.MoveTo(px, py)
		} else {
			z.LineTo(px, py)
		}
	}
	b.fill(&z, c)
}

// line has round ends.
func (b *brush) line(c color.RGBA, w float64, ps ...float64) {
	for i := 0; i+1 < len(ps); i += 2 {
		b.oval(c, ps[i], ps[i+1], w/2, w/2)
		if i == 0 {
			continue
		}
		x0, y0, x1, y1 := ps[i-2], ps[i-1], ps[i], ps[i+1]
		l := math.Hypot(x1-x0, y1-y0)
		if l == 0 {
			continue
		}
		nx, ny := (y1-y0)/l*w/2, (x0-x1)/l*w/2
		var z outline
		for k, q := range [4][2]float64{{x0 + nx, y0 + ny}, {x1 + nx, y1 + ny}, {x1 - nx, y1 - ny}, {x0 - nx, y0 - ny}} {
			px, py := b.at(q[0], q[1])
			if k == 0 {
				z.MoveTo(px, py)
			} else {
				z.LineTo(px, py)
			}
		}
		b.fill(&z, c)
	}
}

// glow is light that fades to nothing at r.
func (b *brush) glow(c color.RGBA, x, y, r, strength float64) {
	cx, cy := b.at(x, y)
	R := r * b.k
	box := image.Rect(int(float64(cx)-R), int(float64(cy)-R), int(float64(cx)+R)+1, int(float64(cy)+R)+1).Intersect(b.im.Rect)
	for py := box.Min.Y; py < box.Max.Y; py++ {
		for px := box.Min.X; px < box.Max.X; px++ {
			d := math.Hypot(float64(px)-float64(cx), float64(py)-float64(cy)) / R
			if d >= 1 {
				continue
			}
			b.over(px, py, c, strength*(1-d)*(1-d))
		}
	}
}

func (b *brush) over(px, py int, c color.RGBA, a float64) {
	if !(image.Point{X: px, Y: py}).In(b.im.Rect) {
		return
	}
	i := b.im.PixOffset(px, py)
	for k, v := range [4]float64{float64(c.R), float64(c.G), float64(c.B), 255} {
		b.im.Pix[i+k] = uint8(min(255, v*a+float64(b.im.Pix[i+k])*(1-a)))
	}
}

// both draws the same on the other side too.
func (b *brush) both(f func()) {
	f()
	b.mirrored = !b.mirrored
	f()
	b.mirrored = !b.mirrored
}

// Kind is which of the two it is.
type Kind int

const (
	King Kind = iota
	Void
)

// Mood is what the face says.
type Mood int

const (
	Calm Mood = iota
	Blink
	Asleep
	Glad   // something has arrived, or has been sent
	Startl // poked
	Low    // no connection
)

// Pose is one picture. Level is how far the domain is open: 0 stands, 1 brings
// the hands together, 2 makes the sign, 3 has opened it.
type Pose struct {
	Level int
	Mood  Mood
	Flick int // which of two pictures of the fire or the light around it
}

// Draw paints a figure at the lower edge of w by h pixels, clear around it.
func Draw(k Kind, p Pose, w, h int) *image.RGBA {
	const super = 2
	W, H := w*super, h*super
	b := &brush{im: image.NewRGBA(image.Rect(0, 0, W, H)), k: float64(H) / 100}
	if W < H {
		b.k = float64(W) / 100
	}
	b.ox, b.oy = (float64(W)-100*b.k)/2, float64(H)-100*b.k
	if k == King {
		b.king(p)
	} else {
		b.void(p)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(out, out.Rect, b.im, b.im.Rect, xdraw.Src, nil)
	return out
}
