package tui

import (
	"math"
	"time"
)

// The Sukuna theme: every edge burns. Flames are block characters on the
// cells where other themes draw a line, so they move nothing. In the Gojo
// theme light runs along the lines instead.
const (
	cursed    = "sukuna"
	limitless = "gojo"
	fireStep  = 500 * time.Millisecond
)

var (
	fireHeat = []Color{rgb(0x4a0710), rgb(0x8c0f1d), rgb(0xd3122a), rgb(0xff4a1c), rgb(0xff8a33), rgb(0xffc870)}
	voidHeat = []Color{rgb(0x232c78), rgb(0x3446b8), rgb(0x4d6bff), rgb(0x8a63ff), rgb(0x6fd0ff), rgb(0xe2f4ff)}
)

// flames is the fire of one frame: what burns depends only on the place and
// on the phase, so any frame can be drawn again and checked.
type flames struct {
	phase float64
	heat  []Color
	void  bool
	more  float64 // 0 to 1, while someone types
	calm  Color   // edges in this colour burn low
}

// heat is the colour of a flame, from its tip (0) to its heart (1).
func (f *flames) at(v float64) Color {
	all := f.heat
	n := math.Round(max(0, min(1, v))*15) / 3 // 16 steps: neighbours often share one
	i := min(4, int(n))
	return mix(all[i], all[i+1], n-float64(i))
}

// restPhase is how flames look that do not move.
const restPhase = 7

// fire of this moment, nil in the other themes. It moves with the stage, so it
// stands still without focus, with less animation and while someone is busy.
func (m *Model) fire() *flames {
	d := m.theme.Domain
	if d == nil {
		return nil
	}
	f := &flames{phase: restPhase, heat: d.heat, void: m.theme.Border == BorderVoid, calm: m.theme.Faint, more: math.Round(m.levelNow()) / maxLevel}
	if m.set.Animation == "full" {
		f.phase += float64(m.stage.at / fireStep % 100_000)
	}
	return f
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
	f := *c.fire
	if !hot {
		f.phase = restPhase
	}
	for i := x; i < x+w; i++ {
		if f.void {
			g, st := f.light(i, y, hot)
			c.put(i, y, g[0], 1, st)
			continue
		}
		v := f.tongue(i, y)
		n, col := 1+int(v*4), f.at(v*.5)
		if hot {
			v = min(1, v+.4*f.more)
			n, col = 1+int(v*7), f.at(.15+v*.85)
		}
		c.put(i, y, eighths(rising, n), 1, Style{FG: col})
	}
}

// flameV climbs a side; the fire comes from the outer edge.
func (c *Canvas) flameV(x, y, h int, right, hot bool) {
	f := *c.fire
	if !hot {
		f.phase = restPhase
	}
	for j := y; j < y+h; j++ {
		if f.void {
			g, st := f.light(x, j, hot)
			c.put(x, j, g[1], 1, st)
			continue
		}
		v := noise(float64(j)*.5+f.phase*.4, float64(x)*3.7)*.7 + noise(float64(j)*1.4+f.phase*.9, float64(x)*1.3)*.3
		n, col := 1+int(v*3), f.at(v*.5)
		if hot {
			v = min(1, v+.4*f.more)
			n, col = 1+int(v*5), f.at(.15+v*.85)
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

// light is one piece of a line in the void: where a wave of light is, the line
// is thick and bright. The first is for a line across, the second for one up.
func (f *flames) light(x, y int, hot bool) ([2]string, Style) {
	v := noise(float64(x)*.11-f.phase*.35, float64(y)*.23+f.phase*.2)
	if !hot {
		return [2]string{"─", "│"}, Style{FG: f.at(v * .3)}
	}
	v = min(1, v*v*1.35+.12+.35*f.more)
	if v > .55 {
		return [2]string{"━", "┃"}, Style{FG: f.at(v)}
	}
	return [2]string{"─", "│"}, Style{FG: f.at(v)}
}

func (c *Canvas) flameBox(r Rect, hot bool) {
	c.flameH(r.X, r.Y, r.W, hot)
	c.flameV(r.X, r.Y+1, r.H-2, false, hot)
	c.flameV(r.X+r.W-1, r.Y+1, r.H-2, true, hot)
	c.flameH(r.X, r.Y+r.H-1, r.W, hot)
	if c.fire.void {
		for i, g := range []rune("╭╮╰╯") {
			x, y := r.X+i%2*(r.W-1), r.Y+i/2*(r.H-1)
			_, st := c.fire.light(x, y, hot)
			c.put(x, y, string(g), 1, st)
		}
	}
}

// blaze burns on the lowest rows of r that are free, around the figure.
func (c *Canvas) blaze(r Rect, t *Theme) {
	if c.fire == nil || c.mono || c.fire.void {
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
			col := c.fire.at(.1 + float64(n)/22 - float64(j)*.12)
			c.put(x, r.Y+r.H-1-j, eighths(rising, n), 1, Style{FG: col})
		}
	}
}
