package graphics

import (
	"bytes"
	"fmt"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// What moves is often a few cells in a row of 150. This file finds them, so
// that a frame costs the terminal only what is new in it.

type kind int

const (
	equal       kind = iota
	cellsDiffer      // only these cells, no picture
	partDiffers      // draw the part again, pictures included
)

type change struct {
	kind  kind
	cells []glyph
	first int   // column of cells[0]
	at    []int // which of them are new
}

// glyph is one cell of the text of a part.
type glyph struct {
	s, style string
	// doubt: terminals draw it with different widths. When one comes or goes
	// what is beside it is not known, so then the whole row is drawn.
	doubt bool
}

// glyphs reads the text of a part again. It knows only what the interface
// writes: styles, columns to jump to, and characters.
func glyphs(buf []glyph, text string, x0 int) ([]glyph, bool) {
	out, style, x := buf[:0], "", 0
	wide := false // the next character: what lies under it was cleared first
	for i := 0; i < len(text); {
		if text[i] == 0x1b {
			n := i + 2
			for n < len(text) && (text[n] < 0x40 || text[n] > 0x7e) {
				n++
			}
			if n >= len(text) || text[i+1] != '[' {
				return nil, false
			}
			switch text[n] {
			case 'm':
				style = text[i : n+1]
			case 'G':
				col, err := strconv.Atoi(text[i+2 : n])
				to := col - 1 - x0
				if err != nil || to < 0 {
					return nil, false
				}
				wide, x = to < x, to
			default:
				return nil, false
			}
			i = n + 1
			continue
		}
		r, size := rune(text[i]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(text[i:])
			if unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc, unicode.Cf) && x > 0 && x <= len(out) {
				out[x-1].s, out[x-1].doubt = out[x-1].s+text[i:i+size], true
				i += size
				continue
			}
		}
		for len(out) <= x {
			out = append(out, glyph{})
		}
		out[x] = glyph{text[i : i+size], style, wide || r >= 0x1100 && (r < 0x2000 || r >= 0x2600)}
		wide = false
		x++
		i += size
	}
	return out, true
}

// compare says for each part what is to be done. few is false when the row
// must be drawn whole.
func (s *Screen) compare(old, now []part, y int) (how []change, few bool) {
	if len(old) != len(now) {
		return nil, false
	}
	how = make([]change, len(now))
	for i := range now {
		if old[i].x != now[i].x {
			return nil, false
		}
		if old[i].s == now[i].s {
			continue
		}
		was, wasPics := s.split(old[i].s, y)
		is, pics := s.split(now[i].s, y)
		keep := len(wasPics) == len(pics)
		for k := 0; keep && k < len(pics); k++ {
			keep = s.sameStrip(wasPics[k], pics[k], y)
		}
		if !keep {
			how[i].kind = partDiffers
		}
		if was == is {
			if keep {
				how[i].kind = equal
			}
			continue
		}
		a, ok1 := glyphs(s.was, was, old[i].x)
		b, ok2 := glyphs(nil, is, now[i].x)
		if !ok1 || !ok2 || len(a) != len(b) {
			return nil, false
		}
		s.was = a
		c := change{cells: b, first: now[i].x}
		for x := range b {
			if a[x] == b[x] {
				continue
			}
			if a[x].doubt || b[x].doubt {
				return nil, false
			}
			c.at = append(c.at, x)
		}
		if !keep {
			continue
		}
		// Under a picture nothing shows, and text there would wipe it away.
		c.at = under(c.at, pics, c.first)
		if c.kind = cellsDiffer; len(c.at) == 0 {
			c.kind = equal
		}
		how[i] = c
	}
	return how, true
}

func under(at []int, pics []Placement, first int) []int {
	if len(pics) == 0 {
		return at
	}
	out := at[:0]
next:
	for _, x := range at {
		for _, p := range pics {
			if x+first >= p.X && x+first < p.X+p.W {
				continue next
			}
		}
		out = append(out, x)
	}
	return out
}

// sameStrip: do two tags put the same picture on the glass?
func (s *Screen) sameStrip(a, b Placement, y int) bool {
	if a.X != b.X || a.W != b.W || a.over != b.over {
		return false
	}
	if a.ID == b.ID {
		return a.From == b.From
	}
	p, q := s.byID[a.ID], s.byID[b.ID]
	return s.Proto != Kitty && p != nil && q != nil && p.rows[a.From] == q.rows[b.From]
}

// send writes the new cells. style is what the terminal writes in.
func (c change) send(out *bytes.Buffer, y int, style string) string {
	pen := -1
	for _, x := range c.at {
		if pen >= 0 && x > pen && x-pen <= 4 { // passing over a few costs less than a jump
			ok := true
			for i := pen; i < x; i++ {
				ok = ok && !c.cells[i].doubt && c.cells[i].style == style && c.cells[i].s != ""
			}
			if ok {
				for i := pen; i < x; i++ {
					out.WriteString(c.cells[i].s)
				}
				pen = x
			}
		}
		if x != pen {
			fmt.Fprintf(out, "\x1b[%d;%dH", y+1, c.first+x+1)
		}
		g := c.cells[x]
		if g.style != style {
			out.WriteString(g.style)
			style = g.style
		}
		if g.s == "" {
			g.s = " "
		}
		out.WriteString(g.s)
		pen = x + 1
	}
	return style
}
