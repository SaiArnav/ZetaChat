package tui

import (
	"math"
	"time"
)

// The Sukuna theme: every edge burns. Flames are block characters on the
// cells where other themes draw a line, so they move nothing.
const (
	cursed   = "sukuna"
	fireStep = 170 * time.Millisecond
)

// flames is the fire of one frame: what burns depends only on the place and
// on the phase, so any frame can be drawn again and checked.
type flames struct {
	phase float64
	calm  Color // edges in this colour burn low
}

// heat is the colour of a flame, from its tip (0) to its heart (1).
func heat(v float64) Color {
	all := []Color{rgb(0x4a0710), rgb(0x8c0f1d), rgb(0xd3122a), rgb(0xff4a1c), rgb(0xff8a33), rgb(0xffc870)}
	n := math.Round(max(0, min(1, v))*15) / 3 // 16 steps: neighbours often share one
	i := min(4, int(n))
	return mix(all[i], all[i+1], n-float64(i))
}

// flames of this moment, nil in the other themes. They stand still without
// focus and with reduced motion.
func (m *Model) fire() *flames {
	if m.theme.Border != BorderFire {
		return nil
	}
	if !m.burning() {
		return &flames{7, m.theme.Faint}
	}
	return &flames{float64(m.now().UnixMilli() / fireStep.Milliseconds() % 100_000), m.theme.Faint}
}

// burning: are there flames on the screen that move?
func (m *Model) burning() bool {
	return m.theme.Border == BorderFire && m.focused && !m.set.ReducedMotion && m.w >= minW && m.h >= minH
}

func lattice(x, y int) float64 {
	h := uint32(x)*0x9e3779b1 ^ uint32(y)*0x85ebca77
	h = (h ^ h>>15) * 0x2c1b3c6d
	h = (h ^ h>>12) * 0x297a2d39
	return float64(h>>8) / (1 << 24)
}

// noise is smooth in both directions, from 0 to 1.
func noise(x, y float64) float64 {
	xi, yi := math.Floor(x), math.Floor(y)
	soft := func(v float64) float64 { return v * v * (3 - 2*v) }
	fx, fy := soft(x-xi), soft(y-yi)
	i, j := int(xi), int(yi)
	top := lattice(i, j)*(1-fx) + lattice(i+1, j)*fx
	low := lattice(i, j+1)*(1-fx) + lattice(i+1, j+1)*fx
	return top*(1-fy) + low*fy
}

// tongue is how high the fire is at column x of a line, from 0 to 1.
func (f *flames) tongue(x, line int) float64 {
	a := noise(float64(x)*.36, f.phase*.21+float64(line)*9)
	b := noise(float64(x)*.95+40, f.phase*.45+float64(line)*5)
	return a*.72 + b*.28
}

const (
	rising   = " ▁▂▃▄▅▆▇█"
	sideways = " ▏▎▍▌▋▊▉█"
)

func eighths(of string, n int) string { return string([]rune(of)[max(0, min(8, n))]) }

// flameH is a line of fire. A calm one is for parts without the focus.
func (c *Canvas) flameH(x, y, w int, hot bool) {
	for i := x; i < x+w; i++ {
		v := c.fire.tongue(i, y)
		n, col := 1+int(v*4), heat(v*.5)
		if hot {
			n, col = 1+int(v*7), heat(.15+v*.85)
		}
		c.put(i, y, eighths(rising, n), 1, Style{FG: col})
	}
}

// flameV climbs a side; the fire comes from the outer edge.
func (c *Canvas) flameV(x, y, h int, right, hot bool) {
	for j := y; j < y+h; j++ {
		v := noise(float64(j)*.5+c.fire.phase*.4, float64(x)*3.7)*.7 + noise(float64(j)*1.4+c.fire.phase*.9, float64(x)*1.3)*.3
		n, col := 1+int(v*3), heat(v*.5)
		if hot {
			n, col = 1+int(v*5), heat(.15+v*.85)
		}
		g := eighths(sideways, n)
		if right { // there are only two of these
			if g = "▐"; n < 3 {
				g = "▕"
			}
		}
		c.put(x, j, g, 1, Style{FG: col})
	}
	c.cuts = append(c.cuts, x, x+1) // what is beside it is not sent again
}

func (c *Canvas) flameBox(r Rect, hot bool) {
	c.flameH(r.X, r.Y, r.W, hot)
	c.flameV(r.X, r.Y+1, r.H-2, false, hot)
	c.flameV(r.X+r.W-1, r.Y+1, r.H-2, true, hot)
	c.flameH(r.X, r.Y+r.H-1, r.W, hot)
}

// blaze burns on the lowest rows of r that are free, around the crab.
func (c *Canvas) blaze(r Rect, t *Theme) {
	if c.fire == nil || c.mono {
		return
	}
	var pet Rect
	for _, z := range c.zones {
		if z.ID == "pet" {
			pet = z.Rect
		}
	}
	for y := r.Y + r.H - 1; y >= r.Y; y-- { // only below everything else
		for x := r.X; x < r.X+r.W; x++ {
			if c.cells[y*c.W+x].s != " " && !pet.in(x, y) {
				r = Rect{r.X, y + 1, r.W, r.Y + r.H - 1 - y}
				break
			}
		}
	}
	for x := r.X; x < r.X+r.W; x++ {
		v := c.fire.tongue(x, 99)
		high := int(v * v * v * float64(r.H*17)) // in eighths of a row
		for j := range r.H {
			p := c.at(x, r.Y+r.H-1-j)
			n := high - 8*j
			if p == nil || n <= 0 || p.s != " " || p.st.BG != t.Bg || p.pic != 0 {
				continue
			}
			col := heat(.1 + float64(n)/22 - float64(j)*.12)
			c.put(x, r.Y+r.H-1-j, eighths(rising, n), 1, Style{FG: col})
		}
	}
}
