package tui

// One layout for every theme: where things go and what stands there. A theme
// has only colours, lines and corners of its own, so that switching it moves
// nothing (TestThemesMoveNothing).

const (
	railWide   = 10 // beside the chats: signs with names
	railNarrow = 8  // without them: only signs
	listWidth  = 36
	infoWidth  = 34
	leastMain  = 56 // columns the messages keep before the details may open
)

// panes says which side panels are shut.
type panes struct{ list, info bool }

// layout says where everything on the chat screen goes. Each pane has a free
// column at both sides and a free row at the bottom: some themes draw a line there.
func layout(w, h, comp int, open bool, shut panes) Regions {
	g := Regions{Header: Rect{0, 0, w, 1}, Footer: Rect{0, h - 1, w, 1}}
	r := Rect{0, 1, w, h - 2}
	var list Rect
	switch {
	case shapeFor(w) == Single && open:
	case shapeFor(w) == Single:
		list, r = r, Rect{}
	case shut.list:
		g.Rail, r = r.splitLeft(railNarrow)
	default:
		g.Rail, r = r.splitLeft(railWide)
		list, r = r.splitLeft(listWidth)
	}
	if list.W > 0 {
		g.listBox = list
		in := Rect{list.X + 1, list.Y, list.W - 2, list.H - 1}
		g.ListHead, g.List = in.splitTop(2)
	}
	if open && !shut.info && g.Rail.W > 0 && r.W-infoWidth >= leastMain {
		r, g.infoBox = r.splitRight(infoWidth)
		g.Info = Rect{g.infoBox.X + 2, g.infoBox.Y, g.infoBox.W - 4, g.infoBox.H - 1}
	}
	if r.W > 0 {
		g.mainBox = r
		g.Head, r = r.splitTop(2)
		r, _ = r.splitBottom(1)
		r, g.Composer = r.splitBottom(comp + 1)
		g.Border, g.Composer = g.Composer.splitTop(1)
		g.Composer = Rect{g.Composer.X + 2, g.Composer.Y, g.Composer.W - 4, g.Composer.H}
		g.Body = Rect{r.X + 1, r.Y, r.W - 2, r.H}
	}
	return g
}

func drawChrome(c *Canvas, g Regions, v chromeView) {
	t := v.t
	c.fill(g.Rail, t.Bar)
	drawRail(c, g, v)
	edge := func(on bool) Style {
		if on {
			return fg(t.Accent)
		}
		return fg(t.Faint)
	}
	c.fill(g.listBox, t.Surface)
	c.fill(g.infoBox, t.Surface)
	main := g.mainBox
	switch t.Border {
	case BorderNone:
		c.fill(g.Head, t.Raised)
		if v.hasChat && main.W > 0 {
			c.fill(Rect{main.X, g.Composer.Y, main.W, g.Composer.H}, t.Raised)
			c.hline(main.X, g.Border.Y, main.W, "▄", Style{FG: t.Raised, BG: t.Bg})
			c.hline(main.X, main.Y+main.H-1, main.W, "▀", Style{FG: t.Raised, BG: t.Bg})
		}
	case BorderLine:
		line := edge(false)
		if v.hasChat && main.W > 0 {
			c.edgeH(main.X, g.Border.Y, main.W, line)
		}
		if g.listBox.W > 0 && main.W > 0 {
			c.edgeV(main.X-1, main.Y, main.H, line)
			if v.hasChat {
				c.text(main.X-1, g.Border.Y, "├", line)
			}
		}
		if g.infoBox.W > 0 {
			c.edgeV(g.infoBox.X, main.Y, main.H, line)
			c.text(g.infoBox.X, g.Border.Y, "┤", line)
		}
	default:
		c.box(g.listBox, edge(v.focus == focusList), "", Style{})
		c.box(main, edge(v.focus != focusList), "", Style{})
		c.box(g.infoBox, edge(false), "", Style{})
		if v.hasChat && main.W > 0 {
			c.edgeH(main.X+1, g.Border.Y, main.W-2, edge(v.focus == focusComposer))
		}
	}
	if g.listBox.W > 0 {
		h := g.ListHead
		end := h.X + 1
		if g.Rail.W > 0 {
			end += c.text(h.X, h.Y, " "+platformTitle(v.plat)+" ", fg(t.Text).bold()) - 1
		} else {
			end = platformTabs(c, h.X+1, h.Y, v)
		}
		filterTabs(c, end+1, h.X+h.W-1, h.Y, v)
	}
	if main.W > 0 {
		chatHead(c, Rect{g.Head.X + 2, g.Head.Y, g.Head.W - 4, 2}, v)
	}
}

func drawRail(c *Canvas, g Regions, v chromeView) {
	t := v.t
	if g.Rail.W == 0 {
		return
	}
	step := min(6, g.Rail.H/len(platformsInOrder))
	for i, p := range platformsInOrder {
		r := Rect{g.Rail.X, g.Rail.Y + i*step, g.Rail.W, step}
		st := fg(t.Muted)
		if baseOrAll(v.plat) == p {
			c.fill(r, t.Surface)
			c.bar(r, t)
			st = fg(t.Text).bold()
		}
		y, n := r.Y, v.unread[p]
		if step >= 4 {
			c.logo(r.X+(r.W-logoSmall.W)/2, y, p, logoSmall, t)
			y += logoSmall.H
		}
		label, count := platformTitle(p), ""
		if n > 0 {
			count = countText(n)
		}
		switch {
		case r.W < railWide && step >= 4:
			c.middle(r, y, count, st)
		case r.W < railWide:
			c.sign(r.X+2, y, p, t)
			c.text(r.X+5, y, count, st)
		case step >= 5:
			c.middle(r, y, label, st)
			if n > 0 {
				c.middle(r, y+1, count+" new", st)
			}
		case n > 0: // one line for both
			c.middle(r, y, cut(label, r.W-3-width(count))+" "+count, st)
		default:
			c.middle(r, y, label, st)
		}
		c.zone(r, "plat", i)
	}
	if y := g.Rail.Y + g.Rail.H - 1; y >= g.Rail.Y+step*len(platformsInOrder) && v.hasChat {
		s := "« hide"
		if g.listBox.W == 0 {
			s = "show »"
		}
		r := Rect{g.Rail.X, y, g.Rail.W, 1}
		c.middle(r, y, s, fg(t.Muted))
		c.zone(r, "chats", 0)
	}
}

// chatHead: name and what is going on, platform at the right.
func chatHead(c *Canvas, r Rect, v chromeView) {
	if !v.hasChat {
		return
	}
	t := v.t
	st := fg(t.Muted)
	if v.subGood {
		st = fg(t.Good)
	}
	end := r.X + r.W
	if v.canInfo {
		s := "« details"
		if v.info {
			s = "hide »"
		}
		n := c.right(end, r.Y+1, s, fg(t.Muted))
		c.zone(Rect{end - n, r.Y + 1, n, 1}, "details", 0)
	}
	n := c.right(end, r.Y, " "+platformTitle(v.chatPlat), fg(t.platformWord(v.chatPlat)))
	c.text(end-n-3, r.Y, " ", Style{})
	c.sign(end-n-2, r.Y, v.chatPlat, t)
	c.text(end, r.Y, " ", Style{})
	end -= n + 3
	c.zone(Rect{r.X, r.Y, end - r.X, r.H}, "head", 0)
	pic := Rect{r.X, r.Y, 4, 2}
	v.face.draw(c, pic, t)
	c.zone(pic, "headface", 0)
	x := r.X + 5
	c.text(x-1, r.Y, " ", Style{})
	c.text(x+c.textIn(x, r.Y, end-x-1, v.title, fg(t.Text).bold()), r.Y, " ", Style{})
	c.textIn(x, r.Y+1, end-x-1, v.sub, st)
}

// platformTabs are the signs of the services in a row, where the rail has no room.
func platformTabs(c *Canvas, x, y int, v chromeView) int {
	for i, p := range platformsInOrder {
		r := Rect{x, y, 4, 1}
		if baseOrAll(v.plat) == p {
			c.fill(r, v.t.Sel)
		} else {
			c.fill(r, v.t.Surface)
		}
		c.sign(x+1, y, p, v.t)
		c.zone(r, "plat", i)
		x += r.W
	}
	return x
}

// filterTabs draws the ways to look at the list, ending at column x. Those
// that do not fit after from are left out, the chosen one and More last.
func filterTabs(c *Canvas, from, x, y int, v chromeView) {
	t := v.t
	need, out := -2, [4]bool{}
	for _, s := range v.tabs {
		need += width(s) + 2
	}
	for _, i := range []int{2, 1, 0, 3} {
		if need > x-from && i != v.tab && i < len(v.tabs) {
			need, out[i] = need-width(v.tabs[i])-2, true
		}
	}
	for i := len(v.tabs) - 1; i >= 0; i-- {
		if out[i] {
			continue
		}
		st := fg(t.Muted)
		if v.tab == i {
			st = fg(t.accentText()).bold()
		}
		n := c.right(x+1, y, " "+v.tabs[i]+" ", st) - 2 // the spaces cut a line behind it
		c.zone(Rect{x - n, y, n, 1}, "filter", i)
		x -= n + 2
	}
}

// Rows of the list: photo, name and time, the last message.
const rowHeight = 3

func faceIn(r Rect) Rect { return Rect{r.X + 1, r.Y, 6, 3} }

func drawRow(c *Canvas, r Rect, v rowView) {
	t := v.t
	if v.sel || v.open {
		c.fill(r, t.Sel)
		c.bar(r, t)
	}
	on := c.at(r.X+1, r.Y)
	f := faceIn(r)
	v.face.draw(c, f, t)
	if v.sign && on != nil { // at the corner of the photo, as phones do it
		at := Rect{f.X + 4, f.Y + 2, 2, 1}
		bg := t.Surface
		if v.sel || v.open {
			bg = t.Sel
		}
		c.fill(at, bg)
		c.sign(at.X, at.Y, v.chat.Platform, t)
	}
	x, end := r.X+8, r.X+r.W-1
	n := unread(v.chat)
	tc := t.Muted
	if n > 0 && !v.muted() {
		tc = t.accentText()
	}
	end -= c.right(end, r.Y, v.time(), fg(tc)) + 1
	fl := v.flags()
	room := end - x
	if fl != "" {
		room -= width(fl) + 1
	}
	x += c.textIn(x, r.Y, room, v.name(), fg(t.Text).bold()) + 1
	c.text(x, r.Y, fl, fg(t.Muted))
	end = r.X + r.W - 1
	if n > 0 {
		end -= c.badge(end, r.Y+1, n, v.muted(), t) + 1
	}
	s, col := v.preview()
	c.textIn(r.X+8, r.Y+1, end-r.X-8, s, fg(col))
}

// drawMessage draws v at the top of r and returns the rows it needs. With a nil
// canvas it only measures.
func drawMessage(c *Canvas, r Rect, v msgView) int {
	t := v.t
	maxW := max(12, min(r.W-9-v.faceRoom(5), 66))
	ls := v.body(maxW)
	st, stCol := v.state()
	meta := v.clock()
	if v.m.Edited && !v.m.Deleted {
		meta = "edited " + meta
	}
	metaW := width(meta)
	if st != "" {
		metaW += 1 + width(st)
	}
	head := v.first && !v.m.Out
	inner := bodyWidth(ls)
	if head {
		inner = max(inner, width(cut(v.name(), maxW)))
	}
	last := ls[len(ls)-1]
	lastW := width(last.s)
	if last.kind != lineText && last.kind != lineNote {
		lastW += 2
	}
	own := lastW+2+metaW > maxW // the time gets its own line
	if own {
		inner = max(inner, metaW)
	} else {
		inner = max(inner, lastW+2+metaW)
	}
	react := v.reactions(maxW)
	h := len(ls)
	if head {
		h++
	}
	if own {
		h++
	}
	if react != "" {
		h++
	}
	y := r.Y
	if v.gap {
		h++
		y++
	}
	if c == nil {
		return h
	}
	bg := t.Theirs
	x := r.X + 3 + v.faceRoom(5)
	if v.m.Out {
		bg, x = t.Mine, r.X+r.W-inner-3
	}
	card := Rect{x - 1, y, inner + 2, r.Y + h - y}
	if react != "" {
		card.H--
	}
	c.fill(card, bg)
	if v.sel {
		c.fill(card, t.Sel)
		c.vline(card.X+card.W, card.Y, card.H, "▐", fg(t.Accent))
	}
	if !v.m.Out {
		if v.face != nil && v.first {
			v.face.draw(c, Rect{r.X, y, 4, 2}, t)
		}
		c.vline(card.X-1, card.Y, card.H, t.stripe(), fg(t.sender(v.name())))
	}
	if head {
		c.textIn(x, y, maxW, v.name(), fg(t.sender(v.name())).bold())
		y++
	}
	for _, l := range ls {
		v.drawLine(c, x, y, l)
		y++
	}
	if !own {
		y--
	}
	end := x + inner
	if st != "" {
		end -= c.right(end, y, st, fg(stCol)) + 1
	}
	c.right(end, y, meta, fg(t.Muted))
	if react != "" {
		if v.m.Out {
			c.right(card.X+card.W, y+1, react, fg(t.accentText()))
		} else {
			c.text(x, y+1, react, fg(t.accentText()))
		}
	}
	return h
}

// homeCards is how the cards stand: how many beside each other, and their height.
func homeCards(w, h int) (cols, high int) {
	if w >= 100 && h >= 26 {
		return len(platformsInOrder), 12
	}
	return 2, max(3, min(6, (h-2)/3-1))
}

func drawHome(c *Canvas, r Rect, v homeView) {
	t := v.t
	x, y := r.X+3, r.Y+1
	n, ch := homeCards(r.W, r.H)
	wide := n > 2
	if r.H >= 26 {
		c.mark(Rect{x, y, 10, 5}, t)
		c.text(x+13, y+1, v.greeting, fg(t.Text).bold())
		c.textIn(x+13, y+2, r.W-18, v.summary, fg(t.Muted))
		y += 6
	} else {
		c.text(x, r.Y, v.greeting, fg(t.Text).bold())
		c.textIn(x+width(v.greeting)+2, r.Y, r.W-width(v.greeting)-8, v.summary, fg(t.Muted))
	}
	const gap = 2
	cw := (r.W - 6 - gap*(n-1)) / n
	for i, k := range v.cards {
		b := Rect{x + i%n*(cw+gap), y + i/n*(ch+1), cw, ch}
		c.card(b, k.sel, t)
		if wide || b.W > 24 {
			c.right(b.X+b.W-2, b.Y+1, k.key, fg(t.Muted))
		}
		if wide {
			c.logo(b.X+2, b.Y+1, k.plat, logoLarge, t)
			switch {
			case k.count == "":
			case b.W >= 24:
				c.text(b.X+16, b.Y+3, k.count, fg(t.Text).bold())
				c.text(b.X+16, b.Y+4, "unread", fg(t.Muted))
			default:
				c.right(b.X+b.W-2, b.Y+8, k.count, fg(t.accentText()).bold())
			}
			c.text(b.X+2, b.Y+8, platformTitle(k.plat), fg(t.Text).bold())
			for j, l := range k.lines(b.W-4, 2) {
				c.text(b.X+2, b.Y+9+j, l, fg(k.color(t)))
			}
		} else {
			x := b.X + 2
			if b.W >= 34 && ch >= 5 {
				c.logo(x, b.Y+(ch-logoMid.H)/2, k.plat, logoMid, t)
				x += 10
			} else {
				c.sign(x, b.Y+1, k.plat, t)
				x += 3
			}
			c.text(x, b.Y+1, platformTitle(k.plat), fg(t.Text).bold())
			if k.count != "" {
				end, n := b.X+b.W-1, k.count
				if b.W > 24 { // beside the key
					end -= 4
				}
				if end-width(n+" unread") > x+width(platformTitle(k.plat)) {
					n += " unread"
				}
				c.right(end, b.Y+1, n, fg(t.accentText()))
			}
			for j, l := range k.lines(b.X+b.W-2-x, 2) {
				if 2+j < ch-1 || ch < 5 && 2+j < ch {
					c.text(x, b.Y+2+j, l, fg(k.color(t)))
				}
			}
		}
		c.zone(b, "card", i)
	}
	y += (len(v.cards) + n - 1) / n * (ch + 1)
	if bottom := r.Y + r.H - 1; bottom-y >= 6 && len(v.recent) > 0 {
		c.text(x, y+1, "Pick up where you left off", fg(t.Text).bold())
		y += 3
		k := max(1, (r.W-4)/38)
		each := (r.W - 6 + 2) / k
		for i, rv := range v.recent {
			b := Rect{x + i%k*each, y + i/k*3, each - 2, 2}
			if b.Y+b.H > bottom {
				break
			}
			c.within(b, func() {
				rv.face.draw(c, Rect{b.X, b.Y, 4, 2}, t)
				c.sign(b.X+5, b.Y, rv.chat.Platform, t)
				end := b.X + b.W
				end -= c.right(end, b.Y, rv.time(), fg(t.Muted)) + 1
				c.textIn(b.X+8, b.Y, end-b.X-8, rv.name(), fg(t.Text).bold())
				s, col := rv.preview()
				c.textIn(b.X+5, b.Y+1, b.W-5, s, fg(col))
			})
			c.zone(b, "recent", i)
		}
	}
}

// card is one place to choose from.
func (c *Canvas) card(b Rect, sel bool, t *Theme) {
	line := fg(t.Faint)
	if sel {
		line = fg(t.Accent)
	}
	switch t.Border {
	case BorderNone:
		bg := t.Surface
		if sel {
			bg = t.Sel
		}
		c.fill(b, bg)
		if sel {
			c.vline(b.X, b.Y, b.H, "▌", line)
		}
	case BorderLine:
		if sel {
			c.fill(b, t.Sel)
		}
		c.edgeH(b.X, b.Y, b.W, line)
	default:
		if sel {
			c.fill(b.inset(1, 1), t.Raised)
		}
		c.box(b, line, "", Style{})
	}
}

// panel is a box that lies on top of the screen.
func (c *Canvas) panel(b Rect, title string, t *Theme) {
	c.fill(b, t.Raised)
	switch t.Border {
	case BorderNone:
		c.fill(Rect{b.X, b.Y, b.W, 1}, t.Accent)
		c.textIn(b.X+3, b.Y, b.W-6, title, Style{FG: t.OnAccent, BG: t.Accent, Bold: true})
	default:
		c.box(b, Style{FG: t.Accent, BG: t.Raised}, title, Style{FG: t.accentText(), BG: t.Raised, Bold: true})
	}
}

// stripe is the mark in a person's colour beside their messages.
func (t *Theme) stripe() string {
	if t.Border == BorderLine {
		return "│"
	}
	return "▐"
}

// bar marks what is chosen, at its left side.
func (c *Canvas) bar(r Rect, t *Theme) {
	if c.fire == nil {
		c.vline(r.X, r.Y, r.H, "▌", fg(t.Accent))
		return
	}
	still := *c.fire // photos stand beside it
	still.phase = 7
	old := c.fire
	c.fire = &still
	c.flameV(r.X, r.Y, r.H, false, true)
	c.fire = old
}

func (c *Canvas) edgeH(x, y, w int, st Style) {
	if c.fire != nil {
		c.flameH(x, y, w, st.FG != c.fire.calm)
		return
	}
	c.hline(x, y, w, "─", st)
}

func (c *Canvas) edgeV(x, y, h int, st Style) { c.vline(x, y, h, "│", st) }

func (k cardView) color(t *Theme) Color {
	if k.warn {
		return t.Warn
	}
	return t.Muted
}
