package tui

// auroraSkin: planes of colour instead of lines, a rail of logos, filled
// message cards.
type auroraSkin struct{}

func (auroraSkin) rowHeight() int { return 3 }

func (auroraSkin) faceIn(r Rect) Rect { return Rect{r.X + 2, r.Y, 6, 3} }

func (auroraSkin) regions(w, h, comp int, s Shape, open bool) Regions {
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
		g.Rail, r = r.splitLeft(14)
		list, r = r.splitLeft(38)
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
		r, g.Composer = r.splitBottom(comp + 1)
		g.Border, g.Composer = g.Composer.splitTop(1)
		g.Composer = Rect{g.Composer.X + 2, g.Composer.Y, g.Composer.W - 4, g.Composer.H}
		g.Body = r
	}
	return g
}

func (auroraSkin) chrome(c *Canvas, g Regions, v chromeView) {
	t := v.t
	if g.Rail.W > 0 {
		c.fill(g.Rail, t.Bar)
		step := min(6, g.Rail.H/len(platformsInOrder))
		for i, p := range platformsInOrder {
			r := Rect{g.Rail.X, g.Rail.Y + i*step, g.Rail.W, step}
			if r.Y+r.H > g.Rail.Y+g.Rail.H {
				break
			}
			st := fg(t.Muted)
			if baseOrAll(v.plat) == p {
				c.fill(r, t.Surface)
				c.vline(r.X, r.Y, r.H, "▌", fg(t.Accent))
				st = fg(t.Text).bold()
			}
			label, y := platformTitle(p), r.Y
			n := v.unread[p]
			if step >= 4 {
				c.logo(r.X+(r.W-logoSmall.W)/2, y, p, logoSmall, t)
				y += logoSmall.H
			}
			if n > 0 && r.Y+step-y < 2 { // one line for both
				label = cut(label, r.W-4-width(countText(n))) + " " + countText(n)
			}
			c.middle(r, y, label, st)
			if n > 0 && r.Y+step-y >= 2 {
				c.middle(r, y+1, countText(n)+" new", st)
			}
			c.zone(r, "plat", i)
		}
	}
	if g.listBox.W > 0 {
		c.fill(g.listBox, t.Surface)
		end := 0
		if g.Rail.W > 0 {
			end = g.ListHead.X + 2 + c.text(g.ListHead.X+2, g.ListHead.Y, platformTitle(v.plat), fg(t.Text).bold())
		} else {
			end = platformTabs(c, g.ListHead.X+2, g.ListHead.Y, v)
		}
		filterTabs(c, end+1, g.ListHead.X+g.ListHead.W-2, g.ListHead.Y, v)
	}
	if g.infoBox.W > 0 {
		c.fill(g.infoBox, t.Surface)
	}
	if g.mainBox.W > 0 {
		c.fill(g.Head, t.Raised)
		chatHead(c, Rect{g.Head.X + 2, g.Head.Y, g.Head.W - 4, 2}, v)
		c.fill(Rect{g.mainBox.X, g.Composer.Y, g.mainBox.W, g.Composer.H}, t.Raised)
		c.hline(g.Border.X, g.Border.Y, g.Border.W, "▄", Style{FG: t.Raised, BG: t.Bg})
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
	room := 0 // for the badge
	if r.H > 1 && r.W >= 50 {
		room = logoMini.W + 1
		c.logo(r.X+r.W-logoMini.W, r.Y, v.chatPlat, logoMini, t)
	}
	c.right(r.X+r.W-room, r.Y, tag, fg(t.platformWord(v.chatPlat)))
	c.zone(r, "head", 0)
	pic := Rect{r.X, r.Y, 4, 2}
	v.face.draw(c, pic, t)
	c.zone(pic, "headface", 0)
	c.textIn(r.X+5, r.Y, r.W-width(tag)-7-room, v.title, fg(t.Text).bold())
	if r.H > 1 {
		c.textIn(r.X+5, r.Y+1, r.W-5-room, v.sub, st)
	}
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
		n := c.right(x, y, v.tabs[i], st)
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
	v.face.draw(c, auroraSkin{}.faceIn(r), t)
	x, end := r.X+9, r.X+r.W-2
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
	c.textIn(r.X+9, r.Y+1, end-r.X-9, s, fg(col))
}

func (auroraSkin) message(c *Canvas, r Rect, v msgView) int {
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
	ch := 5
	if wide {
		n, ch = len(v.cards), 11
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
			c.logo(b.X+2, b.Y+1, k.plat, logoLarge, t)
			switch {
			case k.count == "":
			case b.W >= 24:
				c.text(b.X+16, b.Y+3, k.count, fg(t.Text).bold())
				c.text(b.X+16, b.Y+4, "unread", fg(t.Muted))
			default:
				c.right(b.X+b.W-1, b.Y+8, k.count, fg(t.accentText()).bold())
			}
			c.text(b.X+2, b.Y+8, platformTitle(k.plat), fg(t.Text).bold())
			for j, l := range k.lines(b.W-3, 2) {
				c.text(b.X+2, b.Y+9+j, l, fg(k.color(t)))
			}
		} else {
			x := b.X + 2
			if b.W >= 34 {
				c.logo(x, b.Y, k.plat, logoMid, t)
				x += 10
			}
			c.text(x, b.Y+1, platformTitle(k.plat), fg(t.Text).bold())
			if k.count != "" {
				c.text(x, b.Y+2, k.count+" unread", fg(t.accentText()))
			}
			for j, l := range k.lines(b.X+b.W-2-x, 2) {
				c.text(x, b.Y+3+j, l, fg(k.color(t)))
			}
		}
		c.zone(b, "card", i)
	}
	free := Rect{x + len(v.cards)%n*(cw+gap), y + len(v.cards)/n*(ch+1), cw, 0}
	free.H = r.Y + r.H - free.Y
	y += (len(v.cards) + n - 1) / n * (ch + 1)
	left := r.Y + r.H - y
	if left < 7 && len(v.cards)%n != 0 { // no room below: the penguin takes the empty place
		v.pet(c, free, -1)
	}
	if left >= 5+8 && len(v.recent) > 0 {
		y++
		c.text(x, y, "Pick up where you left off", fg(t.Text).bold())
		y += 2
		k := max(1, (r.W-4)/38)
		for i := 0; i < min(k, len(v.recent)); i++ {
			rv := v.recent[i]
			b := Rect{x + i*((r.W-6+2)/k), y, (r.W-6+2)/k - 2, 2}
			c.within(b, func() {
				rv.face.draw(c, Rect{b.X, y, 4, 2}, t)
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
