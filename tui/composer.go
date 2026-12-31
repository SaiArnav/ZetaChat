package tui

import (
	"strings"
	"unicode"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// editor is the text being written. cur is a byte offset between two
// user-visible characters.
type editor struct {
	text string
	cur  int
}

func (e *editor) set(s string) { e.text, e.cur = s, len(s) }

func (e *editor) insert(s string) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
	e.text = e.text[:e.cur] + s + e.text[e.cur:]
	e.cur += len(s)
}

func (e *editor) before() int { // start of the character left of the cursor
	last := e.cur
	for g := graphemes.FromString(e.text[:e.cur]); g.Next(); {
		last = g.Start()
	}
	return last
}

func (e *editor) after() int {
	if e.cur >= len(e.text) {
		return len(e.text)
	}
	g := graphemes.FromString(e.text[e.cur:])
	g.Next()
	return e.cur + g.End()
}

func (e *editor) left()  { e.cur = e.before() }
func (e *editor) right() { e.cur = e.after() }

func (e *editor) backspace() {
	b := e.before()
	e.text, e.cur = e.text[:b]+e.text[e.cur:], b
}

func (e *editor) del() { e.text = e.text[:e.cur] + e.text[e.after():] }

func (e *editor) wordLeft() {
	s := strings.TrimRightFunc(e.text[:e.cur], unicode.IsSpace)
	e.cur = strings.LastIndexFunc(s, unicode.IsSpace) + 1
}

func (e *editor) wordRight() {
	s := e.text[e.cur:]
	n := len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
	if i := strings.IndexFunc(s[n:], unicode.IsSpace); i >= 0 {
		e.cur += n + i
	} else {
		e.cur = len(e.text)
	}
}

func (e *editor) backWord() {
	end := e.cur
	e.wordLeft()
	e.text = e.text[:e.cur] + e.text[end:]
}

func (e *editor) home() { e.cur = strings.LastIndexByte(e.text[:e.cur], '\n') + 1 }

func (e *editor) end() {
	if i := strings.IndexByte(e.text[e.cur:], '\n'); i >= 0 {
		e.cur += i
	} else {
		e.cur = len(e.text)
	}
}

// killLine deletes back to the start of the line.
func (e *editor) killLine() {
	end := e.cur
	e.home()
	e.text = e.text[:e.cur] + e.text[end:]
}

// span is one line on screen: text[from:to].
type span struct{ from, to int }

// lines breaks the text for a width, keeping every byte so that the cursor
// can be placed.
func (e *editor) lines(w int) []span {
	w = max(2, w)
	var out []span
	start := 0
	for _, para := range strings.SplitAfter(e.text, "\n") {
		body := strings.TrimSuffix(para, "\n")
		from, n, brk := 0, 0, -1
		g := graphemes.FromString(body)
		for g.Next() {
			a, b := g.Start(), g.End()
			gw := width(body[a:b])
			if n+gw > w {
				to := a
				if brk > from {
					to = brk
				}
				out = append(out, span{start + from, start + to})
				from, n, brk = to, width(body[to:a]), -1
			}
			n += gw
			if body[a:b] == " " {
				brk = b
			}
		}
		out = append(out, span{start + from, start + len(body)})
		start += len(para)
	}
	return out
}

// place finds the cursor in lines.
func (e *editor) place(ls []span) (row, col int) {
	for i, l := range ls {
		if e.cur >= l.from && e.cur <= l.to && (i+1 == len(ls) || ls[i+1].from > e.cur) {
			return i, width(e.text[l.from:e.cur])
		}
	}
	return len(ls) - 1, 0
}

// vertical moves the cursor by d screen lines. It reports false at the edge.
func (e *editor) vertical(d, w int) bool {
	ls := e.lines(w)
	row, col := e.place(ls)
	if row += d; row < 0 || row >= len(ls) {
		return false
	}
	l := ls[row]
	e.cur = l.from
	for e.cur < l.to {
		n := e.after()
		if width(e.text[l.from:n]) > col {
			break
		}
		e.cur = n
	}
	return true
}
