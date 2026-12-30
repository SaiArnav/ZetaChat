package tui

// auroraSkin: planes of colour instead of lines, a rail of logos, filled
// message cards.
type auroraSkin struct{}

func (auroraSkin) rowHeight() int { return 3 }

func (auroraSkin) regions(w, h, comp int, s Shape, open, compact bool) Regions {
	g := Regions{Header: Rect{0, 0, w, 1}, Footer: Rect{0, h - 1, w, 1}}
	r := Rect{0, 1, w, h - 2}
	list := r
	if s == Single {
		if open {
			list = Rect{}
		} else {
			r = Rect{}
		}
	} else {
		railW := 14
		if compact {
			railW = 7
		}
		g.Rail, r = r.splitLeft(railW)
		_, r = r.splitLeft(1) // pane separator
		list, r = r.splitLeft(38)
		_, r = r.splitLeft(1) // pane separator
	}
	if list.W > 0 {
		g.listBox = list
		g.ListHead, g.List = list.splitTop(2)
	}
	if s == Three {
		r, g.infoBox = r.splitRight(36)
		g.Info = Rect{g.infoBox.X + 2, g.infoBox.Y, g.infoBox.W - 4, g.infoBox.H}
	}
	if r.W > 0 {
		g.mainBox = r
		g.Head, r = r.splitTop(2)
		box := comp + 2
		if h < 20 {
			box = comp + 1 // tiny window: no room for the bottom border
		}
		r, g.Composer = r.splitBottom(box)
		g.Border, g.Composer = g.Composer.splitTop(1)
		if h >= 20 {
			g.Composer.H-- // bottom border row of the chat box
		}
		g.Composer = Rect{g.Composer.X + 2, g.Composer.Y, g.Composer.W - 4, g.Composer.H}
		g.Body = r
	}
	return g
}

func (auroraSkin) chrome(c *Canvas, g Regions, v chromeView) {
	t := v.t
	if g.Rail.W > 0 {
		c.fill(g.Rail, t.Bar)
		// Compact/expand button at the top of the sidebar.
		glyph := "«"
		if v.compact {
			glyph = "»"
		}
		c.middle(g.Rail, g.Rail.Y, glyph, fg(t.Muted).bold())
		c.zone(Rect{g.Rail.X, g.Rail.Y, g.Rail.W, 1}, "sidebar", 0)
		c.vline(g.Rail.X+g.Rail.W, g.Rail.Y, g.Rail.H, "│", fg(t.Faint))
		step := min(6, max(5, (g.Rail.H-1)/len(platformsInOrder)))
		for i, p := range platformsInOrder {
			r := Rect{g.Rail.X, g.Rail.Y + 1 + i*step, g.Rail.W, step}
			if r.Y+r.H > g.Rail.Y+g.Rail.H {
				break
			}
			st := fg(t.Muted)
			if baseOrAll(v.plat) == p {
				c.fill(r, t.Surface)
				c.vline(r.X, r.Y, r.H, "▌", fg(t.Accent))
				st = fg(t.Text).bold()
			}
			if v.compact {
				c.logoSized(r.X+(r.W-5)/2, r.Y, p, 5, 3, t)
				if n := v.unread[p]; n > 0 {
					c.middle(r, r.Y+3, countText(n), fg(t.accentText()).bold())
				}
			} else {
				s := logoSmall[p]
				c.logo(r.X+(r.W-len(s[0]))/2, r.Y+(step-5+1)/2, p, true, t)
				label := platformTitle(p)
				if n := v.unread[p]; n > 0 {
					label = countText(n) + " new"
				}
				c.middle(r, r.Y+(step-5+1)/2+4, label, st)
			}
			c.zone(r, "plat", i)
		}
	}
	if g.listBox.W > 0 {
		c.fill(g.listBox, t.Surface)
		c.vline(g.listBox.X+g.listBox.W, g.listBox.Y, g.listBox.H, "│", fg(t.Faint))
		if g.Rail.W > 0 {
			c.text(g.ListHead.X+2, g.ListHead.Y, platformTitle(v.plat), fg(t.Text).bold())
		} else {
			platformTabs(c, g.ListHead.X+2, g.ListHead.Y, v)
		}
		filterTabs(c, g.ListHead.X+g.ListHead.W-2, g.ListHead.Y, v)
	}
	if g.infoBox.W > 0 {
		c.fill(g.infoBox, t.Surface)
	}
	if g.mainBox.W > 0 {
		c.fill(g.Head, t.Raised)
		chatHead(c, Rect{g.Head.X + 2, g.Head.Y, g.Head.W - 4, 2}, v)
		c.fill(Rect{g.mainBox.X, g.Border.Y, g.mainBox.W, g.Composer.H + 2}, t.Raised)
		edge := fg(t.Faint)
		if v.focus == focusComposer {
			edge = fg(t.Accent)
		}
		// Clean border around the chat box; the crab perches on its top edge.
		c.box(Rect{g.mainBox.X, g.Border.Y, g.mainBox.W, g.Composer.H + 2}, edge, "", edge)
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
	tag := platformTitle(v.chatPlat)
	c.right(r.X+r.W, r.Y, tag, fg(t.platformWord(v.chatPlat)))
	c.textIn(r.X, r.Y, r.W-width(tag)-2, v.title, fg(t.Text).bold())
	if r.H > 1 {
		c.textIn(r.X, r.Y+1, r.W, v.sub, st)
	}
	c.zone(r, "head", 0)
}

func platformTabs(c *Canvas, x, y int, v chromeView) int {
	t := v.t
	for i, p := range platformsInOrder {
		st := fg(t.Muted)
		s := platformShort(p)
		if baseOrAll(v.plat) == p {
			st = Style{FG: t.Text, BG: t.Sel, Bold: true, Mark: true}
		}
		n := c.text(x, y, " "+s+" ", st)
		c.zone(Rect{x, y, n, 1}, "plat", i)
		x += n
	}
	return x
}

// filterTabs draws All, Unread, Groups ending at column x.
func filterTabs(c *Canvas, x, y int, v chromeView) {
	t := v.t
	for i := len(filterNames) - 1; i >= 0; i-- {
		st := fg(t.Muted)
		if v.filter == i {
			st = fg(t.accentText()).bold()
		}
		n := c.right(x, y, filterNames[i], st)
		c.zone(Rect{x - n, y, n, 1}, "filter", i)
		x -= n + 2
	}
}

func (auroraSkin) row(c *Canvas, r Rect, v rowView) {
	t := v.t
	if v.sel || v.open {
		c.fill(r, t.Sel)
		c.vline(r.X, r.Y, r.H, "▌", fg(t.Accent))
	}
	c.avatar(r.X+2, r.Y, v.name(), t)
	x, end := r.X+7, r.X+r.W-2
	n := unread(v.chat)
	ts := v.time()
	tc := t.Muted
	if n > 0 && !v.muted() {
		tc = t.accentText()
	}
	end -= c.right(end, r.Y, ts, fg(tc)) + 1
	tag := platformShort(v.chat.Platform)
	fl := v.flags()
	room := end - x - width(tag) - 1
	if fl != "" {
		room -= width(fl) + 1
	}
	x += c.textIn(x, r.Y, room, v.name(), fg(t.Text).bold()) + 1
	x += c.text(x, r.Y, tag, fg(t.platformWord(v.chat.Platform))) + 1
	c.text(x, r.Y, fl, fg(t.Muted))
	end = r.X + r.W - 2
	if n > 0 {
		end -= c.badge(end, r.Y+1, n, v.muted(), t) + 1
	}
	s, col := v.preview()
	c.textIn(r.X+7, r.Y+1, end-r.X-7, s, fg(col))
}

func (auroraSkin) message(c *Canvas, r Rect, v msgView) int {
	t := v.t
	maxW := max(12, min(r.W-9, 66))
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
	x := r.X + 3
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
		c.vline(card.X-1, card.Y, card.H, "▐", fg(t.sender(v.name())))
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

func (auroraSkin) home(c *Canvas, r Rect, v homeView) {
	t := v.t
	x := r.X + 3
	y := r.Y + 1
	if r.H >= 26 {
		c.zeta(x, y, t)
		c.text(x+15, y+1, v.greeting, fg(t.Text).bold())
		c.textIn(x+15, y+2, r.W-20, v.summary, fg(t.Muted))
		y += 6
	} else {
		c.text(x, r.Y, v.greeting, fg(t.Text).bold())
		c.textIn(x+width(v.greeting)+2, r.Y, r.W-width(v.greeting)-8, v.summary, fg(t.Muted))
	}
	wide := r.W >= 100 && r.H >= 26
	n, gap := 2, 2
	ch := 6
	if wide {
		n, ch = 4, 11
	}
	cw := (r.W - 6 - gap*(n-1)) / n
	for i, k := range v.cards {
		b := Rect{x + i%n*(cw+gap), y + i/n*(ch+1), cw, ch}
		bg := t.Surface
		if k.sel {
			bg = t.Sel
		}
		c.fill(b, bg)
		if k.sel {
			c.vline(b.X, b.Y, b.H, "▌", fg(t.Accent))
		}
		c.right(b.X+b.W-2, b.Y+1, k.key, fg(t.Muted).bold())
		if wide {
			c.logo(b.X+2, b.Y+1, k.plat, false, t)
			if k.count != "" {
				c.text(b.X+16, b.Y+3, k.count, fg(t.Text).bold())
				c.text(b.X+16, b.Y+4, "unread", fg(t.Muted))
			}
			c.text(b.X+2, b.Y+8, platformTitle(k.plat), fg(t.Text).bold())
			c.textIn(b.X+2, b.Y+9, b.W-4, k.sub, fg(k.color(t)))
		} else {
			x := b.X + 2
			if b.W >= 34 {
				c.logo(x+(12-len(logoSmall[k.plat][0]))/2, b.Y+1, k.plat, true, t)
				x += 14
			}
			c.text(x, b.Y+1, platformTitle(k.plat), fg(t.Text).bold())
			if k.count != "" {
				c.text(x, b.Y+2, k.count+" unread", fg(t.accentText()))
			}
			for j, l := range wrap(k.sub, b.X+b.W-2-x) {
				if j < 2 {
					c.text(x, b.Y+3+j, l, fg(k.color(t)))
				}
			}
		}
		c.zone(b, "card", i)
	}
	y += (len(v.cards) + n - 1) / n * (ch + 1)
	left := r.Y + r.H - y
	if left >= 5+8 && len(v.recent) > 0 {
		y++
		c.text(x, y, "Pick up where you left off", fg(t.Text).bold())
		y += 2
		k := max(1, (r.W-4)/38)
		for i := 0; i < min(k, len(v.recent)); i++ {
			rv := v.recent[i]
			b := Rect{x + i*((r.W-6+2)/k), y, (r.W-6+2)/k - 2, 2}
			c.within(b, func() {
				c.avatar(b.X, y, rv.name(), t)
				n := c.textIn(b.X+5, y, b.W-10, rv.name(), fg(t.Text).bold())
				c.text(b.X+6+n, y, platformShort(rv.chat.Platform), fg(t.platformWord(rv.chat.Platform)))
				s, col := rv.preview()
				c.textIn(b.X+5, y+1, b.W-5, s, fg(col))
			})
			c.zone(b, "recent", i)
		}
		y += 3
	}
	if h := min(12, r.Y+r.H-y); h >= 7 {
		at := r.X + r.W*3/4
		v.pet(c, Rect{r.X, r.Y + r.H - h, r.W, h}, at)
	}
}

func (k cardView) color(t *Theme) Color {
	if k.warn {
		return t.Warn
	}
	return t.Muted
}
