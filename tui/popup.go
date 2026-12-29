package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// choice is one line of a popup.
type choice struct {
	label string
	note  string // muted, at the right
	on    bool   // the one in use now
	stay  bool   // running it keeps the popup open
	face  *face
	run   func() tea.Cmd
}

// popup is a small window over everything else: a list to choose from, with
// or without a line to type into. All of ZetaChat's menus are one of these.
type popup struct {
	title string
	place string // shown while nothing is typed; "" = no typing
	empty string // shown when the list is empty
	query editor
	list  func(q string) []choice
	typed func(q string) tea.Cmd // the text changed
	enter func(q string) tea.Cmd // enter with an empty list
	hover func(i int)            // the selection moved
	leave func()                 // closed without a choice
	low   bool                   // at the bottom, to keep the screen in view
	high  bool                   // with low: at the top instead
	foot  string
	sub   string              // a note above the choices
	key   func(s string) bool // sees keys first
	grid  bool                // choices are single emoji, in columns
	tabs  []string            // groups of the choices, with tab
	tab   int
	cols  int

	sel, top, rows int
}

func (m *Model) show(p *popup) { m.pop = p }

func (m *Model) closePopup() {
	if p := m.pop; p != nil {
		m.pop = nil
		if p.leave != nil {
			p.leave()
		}
	}
}

func (p *popup) choices() []choice {
	if p.list == nil {
		return nil
	}
	return p.list(strings.TrimSpace(p.query.text))
}

func (p *popup) move(d int) {
	n := len(p.choices())
	if n == 0 {
		return
	}
	was := p.sel
	p.sel = max(0, min(n-1, p.sel+d))
	if d == 1 && was == n-1 {
		p.sel = 0
	} else if d == -1 && was == 0 {
		p.sel = n - 1
	}
	if p.hover != nil && p.sel != was {
		p.hover(p.sel)
	}
}

func (m *Model) choose(i int) tea.Cmd {
	p := m.pop
	cs := p.choices()
	if i < 0 || i >= len(cs) {
		if p.enter == nil {
			return nil
		}
		m.pop = nil
		return p.enter(strings.TrimSpace(p.query.text))
	}
	p.sel = i
	if cs[i].run == nil {
		return nil
	}
	if !cs[i].stay {
		m.pop = nil
	}
	return cs[i].run()
}

func (m *Model) popKey(k tea.KeyMsg, s string) tea.Cmd {
	p := m.pop
	typing := p.place != ""
	was := p.query.text
	if p.key != nil && p.key(s) {
		return nil
	}
	if p.grid && p.gridKey(s) {
		return nil
	}
	switch s {
	case "esc":
		m.closePopup()
		return nil
	case "enter":
		return m.choose(p.sel)
	case "up", "ctrl+p":
		p.move(-1)
	case "down", "ctrl+n", "tab":
		p.move(1)
	case "pgup":
		p.move(-max(2, p.rows-1))
	case "pgdown":
		p.move(max(2, p.rows-1))
	case "backspace":
		p.query.backspace()
	case "ctrl+u":
		p.query.set("")
	case "left":
		p.query.left()
	case "right":
		p.query.right()
	default:
		switch {
		case typing && k.Type == tea.KeyRunes && !k.Alt, typing && k.Type == tea.KeySpace:
			p.query.insert(strings.ReplaceAll(string(k.Runes), "\n", " "))
		case s == "k":
			p.move(-1)
		case s == "j":
			p.move(1)
		case s == "q":
			m.closePopup()
		case len(s) == 1 && s[0] >= '1' && s[0] <= '9':
			return m.choose(int(s[0] - '1'))
		}
	}
	if p.query.text != was {
		p.sel, p.top = 0, 0
		if p.typed != nil {
			return p.typed(strings.TrimSpace(p.query.text))
		}
	}
	return nil
}

func (m *Model) drawPopup(c *Canvas) {
	p, t := m.pop, m.theme
	cs := p.choices()
	p.sel = max(0, min(p.sel, len(cs)-1))
	w := min(c.W-4, 72)
	head := 2
	if p.place != "" {
		head = 4
	}
	var note []string
	if p.sub != "" && !p.grid {
		note = append(wrap(p.sub, w-4), "")
		head += len(note)
	}
	room := c.H - 4 - head - 2
	if p.low {
		room = min(room, 6)
	}
	p.rows = max(1, min(room, max(1, len(cs))))
	if p.grid { // one size, so that it stays put while typing
		p.rows = max(5, min(room, 14))
	}
	box := c.all().center(w, p.rows+head+2)
	if p.low {
		box.Y = c.H - 1 - box.H
		if p.high {
			box.Y = 1
		}
	} else if box.Y > 3 {
		box.Y = 3
	}
	if p.low {
		c.zone(c.all(), "shut", 0)
	} else {
		c.dim(c.all(), t.Bg, .55)
		c.zone(c.all(), "shut", 0)
	}
	c.fill(box, t.Raised)
	c.box(box, Style{FG: t.Accent, BG: t.Raised}, p.title, Style{FG: t.accentText(), BG: t.Raised, Bold: true})
	c.zone(box, "popup", 0)
	in := box.inset(2, 1)
	y := in.Y
	st := func(col Color) Style { return Style{FG: col, BG: t.Raised} }
	if p.place != "" {
		s, cur := p.query.text, p.query.cur
		for width(s[:cur]) > in.W-2 { // keep the cursor in view
			e := editor{s, 0}
			e.right()
			s, cur = s[e.cur:], cur-e.cur
		}
		if s == "" {
			c.textIn(in.X+1, y, in.W-1, p.place, st(t.Muted))
		} else {
			c.textIn(in.X, y, in.W, s, st(t.Text))
		}
		e := editor{s, cur}
		under := " "
		if n := e.after(); n > cur {
			under = s[cur:n]
		}
		c.text(in.X+width(s[:cur]), y, under, Style{FG: t.OnAccent, BG: t.Accent, Mark: true})
		c.hline(in.X, y+1, in.W, "─", st(t.Faint))
		y += 2
	}
	if p.grid {
		p.drawGrid(c, Rect{in.X, y, in.W, box.Y + box.H - 1 - y}, cs, t)
		return
	}
	for _, l := range note {
		c.textIn(in.X, y, in.W, l, st(t.Text))
		y++
	}
	if len(cs) == 0 {
		c.textIn(in.X, y, in.W, p.empty, st(t.Muted))
	}
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+p.rows {
		p.top = p.sel - p.rows + 1
	}
	p.top = max(0, min(p.top, len(cs)-p.rows))
	for i := p.top; i < len(cs) && i < p.top+p.rows; i++ {
		row := Rect{in.X - 1, y + i - p.top, in.W + 2, 1}
		bg, mark := t.Raised, " "
		if i == p.sel {
			bg, mark = t.Sel, "›"
			c.fill(row, bg)
		}
		label := cs[i].label
		if cs[i].on {
			label += " ✓"
		}
		c.text(row.X, row.Y, mark, Style{FG: t.accentText(), BG: bg, Bold: true, Mark: i == p.sel})
		note := cut(cs[i].note, in.W/2)
		x := in.X + 1
		if f := cs[i].face; f != nil {
			f.draw(c, Rect{x, row.Y, 2, 1}, t)
			x += 3
		}
		c.textIn(x, row.Y, in.X+in.W-1-x-width(note)-1, label, Style{FG: t.Text, BG: bg, Bold: i == p.sel})
		c.right(in.X+in.W, row.Y, note, Style{FG: t.Muted, BG: bg})
		c.zone(row, "choice", i)
	}
	foot := "enter chooses   esc closes"
	if p.foot != "" {
		foot = p.foot
	}
	if len(cs) > p.rows {
		foot = plural(len(cs), "entry", "entries") + "   " + foot
	}
	c.textIn(in.X, box.Y+box.H-2, in.W, foot, st(t.Muted))
}

// ask is a popup for a question with a few answers; the safe one goes last.
func (m *Model) ask(title string, cs ...choice) {
	m.show(&popup{title: title, list: func(string) []choice { return cs }, sel: len(cs) - 1})
}

// matches: does every word of q occur in s?
func matches(s, q string) bool {
	s = strings.ToLower(s)
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

func filterChoices(cs []choice, q string) []choice {
	var out []choice
	for _, c := range cs {
		if matches(c.label, q) {
			out = append(out, c)
		}
	}
	return out
}

const emojiW = 4 // columns for one emoji

// gridKey moves in two directions and between the groups.
func (p *popup) gridKey(s string) bool {
	step := map[string]int{"left": -1, "right": 1, "up": -max(1, p.cols), "down": max(1, p.cols),
		"pgup": -max(1, p.cols) * 5, "pgdown": max(1, p.cols) * 5}[s]
	if step != 0 {
		if n := len(p.choices()); n > 0 && (p.sel+step >= 0 && p.sel+step < n || step > 1 || step < -1) {
			p.sel = max(0, min(n-1, p.sel+step))
		}
		return true
	}
	if n := len(p.tabs); n > 0 && (s == "tab" || s == "shift+tab") {
		d := 1
		if s == "shift+tab" {
			d = n - 1
		}
		p.toTab((p.tab + d) % n)
		return true
	}
	return false
}

func (p *popup) toTab(i int) {
	p.query.set("")
	p.tab, p.sel, p.top = i, 0, 0
}

func (p *popup) drawGrid(c *Canvas, r Rect, cs []choice, t *Theme) {
	st := func(col Color) Style { return Style{FG: col, BG: t.Raised} }
	switch {
	case p.sub != "":
		c.textIn(r.X, r.Y, r.W, p.sub, st(t.Muted))
	case len(p.tabs) > 0:
		x := r.X
		for i, name := range p.tabs {
			w := width(name) + 2
			s := st(t.Muted)
			if i == p.tab && p.query.text == "" {
				s = Style{FG: t.accentText(), BG: t.Sel, Bold: true}
				c.fill(Rect{x, r.Y, w, 1}, t.Sel)
			}
			c.text(x+1, r.Y, name, s)
			c.zone(Rect{x, r.Y, w, 1}, "tab", i)
			x += w
		}
	}
	p.cols = max(1, r.W/emojiW)
	rows := max(1, r.H-4) // the line above, a gap, the name and the keys
	line := p.sel / p.cols
	p.top = max(0, min(p.top, line))
	if line >= p.top+rows {
		p.top = line - rows + 1
	}
	if len(cs) == 0 {
		c.textIn(r.X, r.Y+1, r.W, p.empty, st(t.Muted))
	}
	for i := p.top * p.cols; i < len(cs) && i < (p.top+rows)*p.cols; i++ {
		cell := Rect{r.X + i%p.cols*emojiW, r.Y + 1 + i/p.cols - p.top, emojiW, 1}
		s := st(t.Text)
		if i == p.sel || cs[i].on {
			s.BG = t.Sel
			c.fill(cell, t.Sel)
		}
		if i == p.sel {
			c.text(cell.X, cell.Y, "›", Style{FG: t.accentText(), BG: t.Sel, Bold: true, Mark: true})
		}
		c.text(cell.X+1, cell.Y, cs[i].label, s)
		c.zone(cell, "choice", i)
	}
	if p.sel < len(cs) {
		name := cs[p.sel].note
		if cs[p.sel].on {
			name += "   enter takes it back"
		}
		c.textIn(r.X, r.Y+r.H-2, r.W, name, st(t.Text))
	}
	c.textIn(r.X, r.Y+r.H-1, r.W, p.foot, st(t.Muted))
}
