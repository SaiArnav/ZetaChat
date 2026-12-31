package tui

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// Color is 0 for "inherit", otherwise 0x1RRGGBB.
type Color uint32

func rgb(hex uint32) Color { return Color(1<<24 | hex) }

func (c Color) parts() (r, g, b int) { return int(c >> 16 & 255), int(c >> 8 & 255), int(c & 255) }

// mix blends a towards b; t=0 is a.
func mix(a, b Color, t float64) Color {
	ar, ag, ab := a.parts()
	br, bg, bb := b.parts()
	f := func(x, y int) uint32 { return uint32(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return rgb(f(ar, br)<<16 | f(ag, bg)<<8 | f(ab, bb))
}

func (c Color) light() bool {
	r, g, b := c.parts()
	return r*299+g*587+b*114 > 140_000
}

type Style struct {
	FG, BG                         Color
	Bold, Dim, Italic, Under, Strk bool
	// Mark survives without colour: it becomes reverse video.
	Mark bool
}

func (s Style) on(bg Color) Style { s.BG = bg; return s }
func (s Style) bold() Style       { s.Bold = true; return s }
func (s Style) italic() Style     { s.Italic = true; return s }
func (s Style) under() Style      { s.Under = true; return s }
func (s Style) marked() Style     { s.Mark = true; return s }
func fg(c Color) Style            { return Style{FG: c} }

type cell struct {
	s    string // one grapheme; "" continues the wide cell to the left
	st   Style
	wide bool
	pic  int // number of the picture shown here, 0 = none
}

type Rect struct{ X, Y, W, H int }

func (r Rect) in(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

func (r Rect) inset(dx, dy int) Rect { return Rect{r.X + dx, r.Y + dy, r.W - 2*dx, r.H - 2*dy} }

func (r Rect) cross(o Rect) Rect {
	x, y := max(r.X, o.X), max(r.Y, o.Y)
	return Rect{x, y, max(0, min(r.X+r.W, o.X+o.W)-x), max(0, min(r.Y+r.H, o.Y+o.H)-y)}
}

func (r Rect) splitLeft(w int) (Rect, Rect) {
	w = max(0, min(w, r.W))
	return Rect{r.X, r.Y, w, r.H}, Rect{r.X + w, r.Y, r.W - w, r.H}
}

func (r Rect) splitTop(h int) (Rect, Rect) {
	h = max(0, min(h, r.H))
	return Rect{r.X, r.Y, r.W, h}, Rect{r.X, r.Y + h, r.W, r.H - h}
}

func (r Rect) splitRight(w int) (Rect, Rect) { return r.splitLeft(r.W - w) }

func (r Rect) splitBottom(h int) (Rect, Rect) { return r.splitTop(r.H - h) }

func (r Rect) center(w, h int) Rect {
	w, h = min(w, r.W), min(h, r.H)
	return Rect{r.X + (r.W-w)/2, r.Y + (r.H-h)/2, w, h}
}

// Zone is a clickable area. It is registered while the thing itself is
// drawn, so what is clickable always matches what is visible.
type Zone struct {
	Rect
	ID  string
	Arg int
}

// Canvas is one frame: a grid of styled cells plus its clickable zones.
type Canvas struct {
	W, H   int
	cells  []cell
	clip   Rect
	zones  []Zone
	mono   bool
	pics   []placed
	pane   string  // what is being drawn now
	made   *loader // makes the badges, nil = only blocks
	fire   *flames // edges burn, nil = they are lines
	square bool    // boxes have straight corners
	cuts   []int   // columns where rows may be cut into parts, see graphics.Seg
}

func newCanvas(w, h int, bg Color) *Canvas {
	c := &Canvas{W: w, H: h, cells: make([]cell, w*h), clip: Rect{0, 0, w, h}}
	for i := range c.cells {
		c.cells[i] = cell{s: " ", st: Style{BG: bg}}
	}
	return c
}

func (c *Canvas) all() Rect { return Rect{0, 0, c.W, c.H} }

// within limits drawing and clicks to r while f runs.
func (c *Canvas) within(r Rect, f func()) {
	old := c.clip
	c.clip = c.clip.cross(r)
	f()
	c.clip = old
}

func (c *Canvas) at(x, y int) *cell {
	if !c.clip.in(x, y) {
		return nil
	}
	return &c.cells[y*c.W+x]
}

// release blanks the other half of a wide character that is overdrawn.
func (c *Canvas) release(x, y int) {
	p := &c.cells[y*c.W+x]
	if p.s == "" && x > 0 {
		c.cells[y*c.W+x-1].s = " "
		c.cells[y*c.W+x-1].wide = false
	}
	if p.wide && x+1 < c.W {
		c.cells[y*c.W+x+1].s = " "
	}
	p.wide = false
}

func (c *Canvas) put(x, y int, s string, w int, st Style) {
	p := c.at(x, y)
	if p == nil || w == 2 && c.at(x+1, y) == nil {
		if w == 2 && p != nil { // half a wide character would spill over
			c.put(x, y, " ", 1, st)
		}
		return
	}
	c.release(x, y)
	if st.BG == 0 {
		st.BG = p.st.BG
	}
	*p = cell{s: s, st: st, wide: w == 2}
	if w == 2 {
		c.release(x+1, y)
		n := &c.cells[y*c.W+x+1]
		*n = cell{s: "", st: st}
	}
}

func (c *Canvas) fill(r Rect, bg Color) {
	r = r.cross(c.clip)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.put(x, y, " ", 1, Style{BG: bg})
		}
	}
}

// text draws one line and returns the columns used. Control characters
// and escape sequences in s are shown as nothing, never executed.
func (c *Canvas) text(x, y int, s string, st Style) int {
	start := x
	eachGlyph(s, func(g string, w int) bool {
		c.put(x, y, g, w, st)
		x += w
		return x < c.W
	})
	return x - start
}

// textIn draws s cut to w columns, with an ellipsis when it does not fit.
func (c *Canvas) textIn(x, y, w int, s string, st Style) int {
	return c.text(x, y, cut(s, w), st)
}

func (c *Canvas) right(x, y int, s string, st Style) int {
	w := width(s)
	c.text(x-w, y, s, st)
	return w
}

func (c *Canvas) middle(r Rect, y int, s string, st Style) {
	s = cut(s, r.W)
	c.text(r.X+(r.W-width(s))/2, y, s, st)
}

func (c *Canvas) hline(x, y, w int, s string, st Style) {
	for i := 0; i < w; i++ {
		c.put(x+i, y, s, 1, st)
	}
}

func (c *Canvas) zone(r Rect, id string, arg int) {
	if r = r.cross(c.clip); r.W > 0 && r.H > 0 {
		c.zones = append(c.zones, Zone{r, id, arg})
	}
}

// hit returns the topmost zone at a point.
func (c *Canvas) hit(x, y int) (Zone, bool) {
	for i := len(c.zones) - 1; i >= 0; i-- {
		if c.zones[i].in(x, y) {
			return c.zones[i], true
		}
	}
	return Zone{}, false
}

// pixels draws a picture two pixels per cell. at returns 0 for transparent.
func (c *Canvas) pixels(x, y, w, h int, at func(px, py int) Color) {
	for cy := 0; cy < (h+1)/2; cy++ {
		for cx := 0; cx < w; cx++ {
			p := c.at(x+cx, y+cy)
			if p == nil {
				continue
			}
			top, bot := at(cx, cy*2), Color(0)
			if cy*2+1 < h {
				bot = at(cx, cy*2+1)
			}
			c.halves(x+cx, y+cy, top, bot)
		}
	}
}

func (c *Canvas) halves(x, y int, top, bot Color) {
	p := c.at(x, y)
	if p == nil {
		return
	}
	if c.mono { // no colours: light parts become ink
		t, b := top != 0 && top.light(), bot != 0 && bot.light()
		s := " "
		switch {
		case t && b:
			s = "█"
		case t:
			s = "▀"
		case b:
			s = "▄"
		case top == 0 && bot == 0:
			return
		}
		c.put(x, y, s, 1, Style{})
		return
	}
	switch {
	case top == 0 && bot == 0:
	case top == bot:
		c.put(x, y, " ", 1, Style{BG: top})
	case top == 0:
		c.put(x, y, "▄", 1, Style{FG: bot})
	case bot == 0:
		c.put(x, y, "▀", 1, Style{FG: top})
	default:
		c.put(x, y, "▀", 1, Style{FG: top, BG: bot})
	}
}

// eachGlyph walks what a terminal would print, one user-visible character
// at a time, leaving out everything that could move the cursor or reorder
// text.
func eachGlyph(s string, f func(g string, w int) bool) {
	plain := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			plain = false
			break
		}
	}
	if plain {
		for i := 0; i < len(s); i++ {
			if !f(s[i:i+1], 1) {
				return
			}
		}
		return
	}
	for it := graphemes.FromString(s); it.Next(); {
		g := it.Value()
		r, _ := utf8.DecodeRuneInString(g)
		if r == '\t' || r == '\n' || r == '\r' {
			g = " "
		} else if !unicode.IsPrint(r) && r != '\u200d' && !newEmoji(r) || r == 0xfffd || unicode.In(r, unicode.Bidi_Control, unicode.Mn, unicode.Me) {
			continue // also a mark without its letter: it would land on the one before
		}
		w := glyphWidth(g)
		if w == 0 {
			continue
		}
		if !f(g, w) {
			return
		}
	}
}

// glyphWidth counts as Windows Terminal does: the parts of a character
// together, at most two. Vowel signs that stand beside their letter count.
func glyphWidth(g string) int {
	if len(g) == 1 {
		return 1
	}
	w := 0
	for _, r := range g {
		switch {
		case r < 0x300:
			w++
		case r == 0xfe0f || newEmoji(r): // shown as an emoji
			w += 2
		case unicode.Is(unicode.Mc, r):
			w++
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		default:
			w += max(narrow.RuneWidth(r), ansi.StringWidth(string(r)))
		}
	}
	return min(2, w)
}

// newEmoji finds emoji that this Go does not know yet and takes for
// unprintable, in the blocks where Unicode adds some every year.
func newEmoji(r rune) bool {
	return !unicode.IsPrint(r) && (r >= 0x1f6d0 && r <= 0x1f6ff || r >= 0x1fa70 && r <= 0x1faff)
}

// narrow pins "ambiguous" characters to one column, whatever the locale.
var narrow = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

func width(s string) int {
	n := 0
	eachGlyph(s, func(_ string, w int) bool { n += w; return true })
	return n
}

// cut shortens s to w columns, ending in "…" when something is missing.
func cut(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if len(s) <= w || width(s) <= w {
		return s
	}
	var b strings.Builder
	n := 0
	eachGlyph(s, func(g string, gw int) bool {
		if n+gw > w-1 {
			return false
		}
		b.WriteString(g)
		n += gw
		return true
	})
	return b.String() + "…"
}

// wrap breaks text into lines of at most w columns, at spaces when it can.
func wrap(s string, w int) []string {
	w = max(1, w)
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		var line strings.Builder
		n, brk, brkW := 0, -1, 0 // position after the last space in line
		eachGlyph(para, func(g string, gw int) bool {
			if n+gw > w {
				full := line.String()
				line.Reset()
				if brk > 0 && g != " " {
					out = append(out, strings.TrimRight(full[:brk], " "))
					line.WriteString(full[brk:])
					n -= brkW
				} else {
					out = append(out, strings.TrimRight(full, " "))
					n = 0
				}
				brk = -1
				if g == " " {
					return true
				}
			}
			line.WriteString(g)
			n += gw
			if g == " " && strings.TrimSpace(line.String()) != "" {
				brk, brkW = line.Len(), n
			}
			return true
		})
		out = append(out, line.String())
	}
	return out
}

// encode turns the frame into terminal output, one string per row.
func (c *Canvas) encode(p termenv.Profile) string {
	var b strings.Builder
	b.Grow(c.W * c.H * 4)
	cuts := slices.Compact(slices.Sorted(slices.Values(c.cuts)))
	for y := 0; y < c.H; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		from := 0
		for _, x := range cuts {
			if x <= from || x >= c.W {
				continue
			}
			if c.cells[y*c.W+x].s == "" || c.across(x, y) {
				continue // a wide character or a picture goes across
			}
			c.part(&b, y, from, x, p)
			from = x
		}
		c.part(&b, y, from, c.W, p)
	}
	return b.String()
}

// across: does a picture that shows, if only in part, go across the left edge
// of this cell? The text of a part beside it would wipe the rest of it away.
func (c *Canvas) across(x, y int) bool {
	for i, p := range c.pics {
		if y >= p.r.Y && y < p.r.Y+p.r.H && p.r.X < x && x < p.r.X+p.r.W {
			for _, q := range c.cells[y*c.W+max(0, p.r.X) : y*c.W+min(c.W, p.r.X+p.r.W)] {
				if q.pic == i+1 {
					return true
				}
			}
		}
	}
	return false
}

// part writes the columns from to to of row y, and the pictures on them.
func (c *Canvas) part(b *strings.Builder, y, from, to int, p termenv.Profile) {
	if len(c.cuts) > 0 {
		b.WriteString(graphics.Seg(from))
	}
	c.run(b, y, from, to, p)
	c.strips(b, y, from, to, p)
}

func (c *Canvas) run(b *strings.Builder, y, from, to int, p termenv.Profile) {
	var cur Style
	first, jump := true, false
	for x := from; x < to; x++ {
		cl := &c.cells[y*c.W+x]
		if cl.s == "" {
			continue
		}
		if jump {
			// Terminals disagree about the width of some emoji. An
			// absolute column keeps the rest of the row in place.
			b.WriteString("\x1b[" + strconv.Itoa(x+1) + "G")
			jump = false
		}
		if first || cl.st != cur {
			writeSGR(b, cl.st, p)
			cur, first = cl.st, false
		}
		if r, _ := utf8.DecodeRuneInString(cl.s); cl.wide || len(cl.s) > 4 || r >= 0x2600 {
			jump = true
			if cl.wide { // where it is drawn narrower, the old text would stay beside it
				b.WriteString("  \x1b[" + strconv.Itoa(x+1) + "G")
			}
		}
		b.WriteString(cl.s)
	}
	b.WriteString("\x1b[0m")
}

func writeSGR(b *strings.Builder, s Style, p termenv.Profile) {
	b.WriteString("\x1b[0")
	for _, a := range []struct {
		on   bool
		code string
	}{{s.Bold, ";1"}, {s.Dim, ";2"}, {s.Italic, ";3"}, {s.Under, ";4"}, {s.Strk, ";9"}, {s.Mark && p == termenv.Ascii, ";7"}} {
		if a.on {
			b.WriteString(a.code)
		}
	}
	if p != termenv.Ascii {
		if s.FG != 0 {
			b.WriteByte(';')
			b.WriteString(seq(s.FG, false, p))
		}
		if s.BG != 0 {
			b.WriteByte(';')
			b.WriteString(seq(s.BG, true, p))
		}
	}
	b.WriteByte('m')
}

type seqKey struct {
	c  Color
	bg bool
	p  termenv.Profile
}

var (
	seqCache = map[seqKey]string{}
	seqMu    sync.Mutex
)

func seq(c Color, bg bool, p termenv.Profile) string {
	seqMu.Lock()
	defer seqMu.Unlock()
	k := seqKey{c, bg, p}
	if s, ok := seqCache[k]; ok {
		return s
	}
	if len(seqCache) > 20000 { // image previews use many colours
		clear(seqCache)
	}
	hex := strconv.FormatUint(uint64(c&0xffffff), 16)
	s := p.Color("#" + strings.Repeat("0", 6-len(hex)) + hex).Sequence(bg)
	seqCache[k] = s
	return s
}
