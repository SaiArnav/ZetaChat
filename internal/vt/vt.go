// Package vt is a small terminal for tests. It wraps, scrolls and erases
// pictures the way Windows Terminal does (its SixelParser, ImageSlice and
// CodepointWidthDetector were the model), so tests can compare what is really
// on the glass with what the interface believes is there.
package vt

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Cell is what one place on the glass shows.
type Cell struct {
	Text  string // "" continues the wide character to the left
	Style string
	Pic   string // which picture, and which column of it
}

type Term struct {
	W, H         int
	CellW, CellH int
	// Sum counts joined emoji one by one, as older terminals do.
	Sum bool

	Cells    [][]Cell
	Scrolls  int // lines lost at the top
	Wraps    int
	Pictures int             // drawn so far
	Bytes    int             // read so far
	Kitty    map[string]bool // pictures the terminal holds
	Missing  int             // placeholders for a picture it does not hold

	x, y     int
	wrapNext bool
	noWrap   bool
	style    string
	sx, sy   int
	swrap    bool
	sstyle   string
}

func New(w, h int) *Term {
	t := &Term{CellW: 10, CellH: 20, Kitty: map[string]bool{}}
	t.Resize(w, h)
	return t
}

func blank(w int) []Cell {
	r := make([]Cell, w)
	for i := range r {
		r[i].Text = " "
	}
	return r
}

// Resize keeps what fits, as a terminal does on its second screen.
func (t *Term) Resize(w, h int) {
	old := t.Cells
	t.Cells = make([][]Cell, h)
	for y := range t.Cells {
		t.Cells[y] = blank(w)
		if y < len(old) {
			copy(t.Cells[y], old[y])
		}
	}
	t.W, t.H = w, h
	t.x, t.y, t.wrapNext = min(t.x, w-1), min(t.y, h-1), false
}

func (t *Term) scroll() {
	t.Scrolls++
	t.Cells = append(t.Cells[1:], blank(t.W))
}

func (t *Term) down() {
	if t.y == t.H-1 {
		t.scroll()
		return
	}
	t.y++
}

func (t *Term) glyphWidth(g string) int {
	n := 0
	for _, r := range g {
		switch {
		case r == 0xfe0f:
			n += 2
		case unicode.Is(unicode.Mc, r):
			n++
		default:
			n += ansi.StringWidth(string(r))
		}
	}
	if t.Sum {
		return n
	}
	return min(2, n)
}

func (t *Term) set(x int, c Cell) {
	row := t.Cells[t.y]
	if row[x].Text == "" && x > 0 {
		row[x-1].Text = " "
	}
	if x+1 < t.W && row[x+1].Text == "" {
		row[x+1].Text = " "
	}
	row[x] = c
}

func (t *Term) print(g string) {
	w := t.glyphWidth(g)
	if w == 0 {
		return
	}
	if t.wrapNext || t.x+w > t.W {
		if t.noWrap {
			t.x = max(0, t.W-w)
		} else {
			t.Wraps++
			t.x = 0
			t.down()
		}
		t.wrapNext = false
	}
	for i := 0; i < w && t.x+i < t.W; i++ {
		c := Cell{Style: t.style}
		if i == 0 {
			c.Text = g
		}
		t.set(t.x+i, c)
	}
	t.x += w
	if t.x >= t.W {
		t.x, t.wrapNext = t.W-1, true
	}
}

var (
	rasterRe = regexp.MustCompile(`"1;1;(\d+);(\d+)`)
	widthRe  = regexp.MustCompile(`width=(\d+)`)
	heightRe = regexp.MustCompile(`height=(\d+)`)
	fgRe     = regexp.MustCompile(`38;2;(\d+);(\d+);(\d+)`)
)

func short(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b))[:10] }

func (t *Term) picture(id string, cols, rows int) {
	t.Pictures++
	for y := 0; y < rows && t.y+y < t.H; y++ {
		for x := 0; x < cols && t.x+x < t.W; x++ {
			t.Cells[t.y+y][t.x+x].Pic = fmt.Sprintf("%s/%d/%d", id, x, y)
		}
	}
}

func (t *Term) sixel(b []byte) {
	m := rasterRe.FindSubmatch(b)
	if m == nil {
		return
	}
	w, _ := strconv.Atoi(string(m[1]))
	h, _ := strconv.Atoi(string(m[2]))
	// A band that does not fit any more scrolls the screen.
	for bands := (h + 5) / 6 * 6; bands > (t.H-t.y)*t.CellH; {
		t.scroll()
		t.y--
	}
	t.picture(short(b), (w+t.CellW-1)/t.CellW, (h+t.CellH-1)/t.CellH)
}

func num(s string, or int) int {
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return or
}

func (t *Term) csi(par string, end byte) {
	p := strings.Split(par, ";")
	switch end {
	case 'm':
		t.style = strings.TrimPrefix(par, "0;")
		if par == "" || par == "0" {
			t.style = ""
		}
	case 'G':
		t.x, t.wrapNext = min(t.W, num(p[0], 1))-1, false
	case 'H':
		col := 1
		if len(p) > 1 {
			col = num(p[1], 1)
		}
		t.y, t.x, t.wrapNext = min(t.H, num(p[0], 1))-1, min(t.W, col)-1, false
	case 'A':
		t.y, t.wrapNext = max(0, t.y-num(p[0], 1)), false
	case 'K':
		from, to := t.x, t.W
		if par == "2" {
			from = 0
		}
		copy(t.Cells[t.y][from:to], blank(to-from))
	case 'X':
		to := min(t.W, t.x+num(p[0], 1))
		copy(t.Cells[t.y][t.x:to], blank(to-t.x))
	case 'J':
		from := 0
		if par != "2" {
			copy(t.Cells[t.y][t.x:], blank(t.W-t.x))
			from = t.y + 1
		}
		for y := from; y < t.H; y++ {
			t.Cells[y] = blank(t.W)
		}
	case 'l':
		t.noWrap = t.noWrap || par == "?7"
	case 'h':
		t.noWrap = t.noWrap && par != "?7"
	}
}

func (t *Term) apc(b []byte) {
	if len(b) == 0 || b[0] != 'G' {
		return
	}
	head, _, _ := strings.Cut(string(b[1:]), ";")
	id := ""
	del := false
	for _, kv := range strings.Split(head, ",") {
		if v, ok := strings.CutPrefix(kv, "i="); ok {
			id = v
		}
		del = del || kv == "a=d"
	}
	switch {
	case id != "" && del:
		delete(t.Kitty, id)
	case id != "":
		t.Kitty[id] = true
	}
}

func (t *Term) Write(b []byte) (int, error) {
	t.Bytes += len(b)
	n := len(b)
	for len(b) > 0 {
		switch c := b[0]; {
		case c == 0x1b && len(b) > 1:
			switch b[1] {
			case '[':
				i := 2
				for i < len(b) && (b[i] < 0x40 || b[i] > 0x7e) {
					i++
				}
				if i == len(b) {
					return n, nil
				}
				t.csi(string(b[2:i]), b[i])
				b = b[i+1:]
			case 'P', '_', ']':
				i := bytes.Index(b, []byte("\x1b\\"))
				skip := 2
				if b[1] == ']' {
					if j := bytes.IndexByte(b, 7); j >= 0 && (i < 0 || j < i) {
						i, skip = j, 1
					}
				}
				if i < 0 {
					return n, fmt.Errorf("a sequence without an end: %.30q", b)
				}
				body := b[2:i]
				switch b[1] {
				case 'P':
					t.sixel(body)
				case '_':
					t.apc(body)
				case ']':
					if w, h := widthRe.FindSubmatch(body), heightRe.FindSubmatch(body); w != nil && h != nil && bytes.HasPrefix(body, []byte("1337;File=")) {
						t.picture(short(body), num(string(w[1]), 1), num(string(h[1]), 1))
					}
				}
				b = b[i+skip:]
			case '7':
				t.sx, t.sy, t.swrap, t.sstyle = t.x, t.y, t.wrapNext, t.style
				b = b[2:]
			case '8':
				t.x, t.y, t.wrapNext, t.style = t.sx, t.sy, t.swrap, t.sstyle
				b = b[2:]
			default:
				b = b[2:]
			}
		case c == '\r':
			t.x, t.wrapNext = 0, false
			b = b[1:]
		case c == '\n':
			t.wrapNext = false
			t.down()
			b = b[1:]
		case c < 0x20 || c == 0x7f:
			b = b[1:]
		default:
			it := graphemes.FromBytes(b)
			it.Next()
			g := it.Value()
			if strings.HasPrefix(string(g), "\U0010EEEE") { // Kitty: a picture as text
				m := fgRe.FindStringSubmatch(t.style)
				id := ""
				if m != nil {
					r, _ := strconv.Atoi(m[1])
					gr, _ := strconv.Atoi(m[2])
					bl, _ := strconv.Atoi(m[3])
					id = strconv.Itoa(r<<16 | gr<<8 | bl)
				}
				if !t.Kitty[id] {
					t.Missing++
				}
				x := t.x
				last := x == t.W-1
				t.set(x, Cell{Text: " ", Pic: id + "/" + string(g)})
				t.x = min(t.W-1, x+1)
				t.wrapNext = last
			} else {
				t.print(string(g))
			}
			b = b[len(g):]
		}
	}
	return n, nil
}

// Text is the glass without colours, one string per row.
func (t *Term) Text() []string {
	out := make([]string, t.H)
	for y, r := range t.Cells {
		var b strings.Builder
		for _, c := range r {
			b.WriteString(c.Text)
		}
		out[y] = b.String()
	}
	return out
}

// Diff says where two terminals differ, "" if nowhere.
func (t *Term) Diff(o *Term) string {
	if t.W != o.W || t.H != o.H {
		return "size"
	}
	for y := range t.Cells {
		for x := range t.Cells[y] {
			if a, b := t.Cells[y][x], o.Cells[y][x]; a != b {
				return fmt.Sprintf("row %d column %d: %+v, should be %+v\n%s\n%s", y, x, a, b, t.Text()[y], o.Text()[y])
			}
		}
	}
	return ""
}

// Renderer sends frames as Bubble Tea 1.3.10 does (standard_renderer.go,
// flush): lines that did not change are skipped.
type Renderer struct {
	Out  io.Writer
	W, H int
	last []string
	all  string
}

func (r *Renderer) Resize(w, h int) { r.W, r.H, r.last, r.all = w, h, nil, "" }

func (r *Renderer) Frame(s string) {
	if s == r.all {
		return
	}
	var buf bytes.Buffer
	buf.WriteString("\x1b[H")
	lines := strings.Split(s, "\n")
	if r.H > 0 && len(lines) > r.H {
		lines = lines[len(lines)-r.H:]
	}
	for i, l := range lines {
		if i < len(r.last) && r.last[i] == l {
			if i < len(lines)-1 {
				buf.WriteByte('\n')
			}
			continue
		}
		if i == 0 && r.all == "" {
			buf.WriteByte('\r')
		}
		if r.W > 0 {
			l = ansi.Truncate(l, r.W, "")
		}
		if ansi.StringWidth(l) < r.W {
			l += "\x1b[K"
		}
		buf.WriteString(l)
		if i < len(lines)-1 {
			buf.WriteString("\r\n")
		}
	}
	if len(r.last) > len(lines) {
		buf.WriteString("\x1b[J")
	}
	fmt.Fprintf(&buf, "\x1b[%d;H", len(lines))
	_, _ = r.Out.Write(buf.Bytes())
	r.last, r.all = lines, s
}
