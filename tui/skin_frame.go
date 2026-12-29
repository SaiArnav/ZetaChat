package tui

// frameSkin: rounded boxes around everything, messages in bubbles.
type frameSkin struct{}

func (frameSkin) rowHeight() int { return 3 }

func (frameSkin) faceIn(r Rect) Rect { return auroraSkin{}.faceIn(r) }

func (frameSkin) regions(w, h, comp int, s Shape, open bool) Regions {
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
		list, r = r.splitLeft(40)
	}
	if list.W > 0 {
		g.listBox = list
		g.ListHead, g.List = list.inset(1, 1).splitTop(3)
	}
	if s == Three {
		r, g.infoBox = r.splitRight(36)
		g.Info = g.infoBox.inset(2, 1)
	}
	if r.W > 0 {
		r, g.Composer = r.splitBottom(comp + 2)
		g.Border, _ = g.Composer.splitTop(1)
		g.Composer = g.Composer.inset(2, 1)
		g.mainBox = r
		g.Head = Rect{r.X, r.Y, r.W, 1}
		g.Body = Rect{r.X + 1, r.Y + 1, r.W - 2, r.H - 1} // the composer's top edge closes it
	}
	return g
}

func (frameSkin) chrome(c *Canvas, g Regions, v chromeView) {
	t := v.t
	edge := func(f bool) Style {
		if f {
			return fg(t.Accent)
		}
		return fg(t.Faint)
	}
	if g.listBox.W > 0 {
		c.box(g.listBox, edge(v.focus == focusList), platformTitle(v.plat), fg(t.Text).bold())
		platformTabs(c, g.ListHead.X, g.ListHead.Y, v)
		filterTabs(c, g.ListHead.X+1, g.ListHead.X+g.ListHead.W-1, g.ListHead.Y+1, v)
	}
	if g.mainBox.W > 0 {
		b := g.mainBox
		title := ""
		if v.hasChat {
			title = "   " + v.title
		}
		b.H++
		c.box(b, edge(v.focus == focusMessages), title, fg(t.Text).bold())
		if v.hasChat {
			tag := " " + platformTitle(v.chatPlat) + " "
			end := b.X + b.W - 2
			end -= c.right(end, b.Y, tag, fg(t.platformWord(v.chatPlat)))
			st := fg(t.Muted)
			if v.subGood {
				st = fg(t.Good)
			}
			room := end - (b.X + 2 + width(cut(v.title, b.W-6)) + 2) - 5
			if room > 8 && v.sub != "" {
				c.right(end-1, b.Y, " "+cut(v.sub, room)+" ", st)
			}
			c.zone(g.Head, "head", 0)
			pic := Rect{b.X + 3, b.Y, 2, 1}
			v.face.draw(c, pic, t)
			c.zone(pic, "headface", 0)
		}
		title = v.reply
		c.box(Rect{g.Border.X, g.Border.Y, g.Border.W, g.Composer.H + 2}, edge(v.focus == focusComposer), title, fg(t.Text).bold())
		c.text(g.Border.X, g.Border.Y, "├", edge(v.focus != focusList))
		c.text(g.Border.X+g.Border.W-1, g.Border.Y, "┤", edge(v.focus != focusList))
	}
	if g.infoBox.W > 0 {
		c.box(g.infoBox, edge(false), "Details", fg(t.Text).bold())
	}
}

func (frameSkin) row(c *Canvas, r Rect, v rowView) {
	auroraSkin{}.row(c, r, v)
}

func (frameSkin) message(c *Canvas, r Rect, v msgView) int {
	t := v.t
	maxW := max(10, min(r.W-12-v.faceRoom(5), 60))
	ls := v.body(maxW)
	st, stCol := v.state()
	meta := v.clock()
	if v.m.Edited && !v.m.Deleted {
		meta = "edited " + meta
	}
	react := v.reactions(maxW - 2)
	inner := bodyWidth(ls)
	need := width(meta) + 2
	if st != "" {
		need += width(st) + 1
	}
	if react != "" {
		need += width(react) + 3
	}
	title := ""
	if v.first && !v.m.Out {
		title = cut(v.name(), maxW-4)
		inner = max(inner, width(title)+2)
	}
	inner = max(inner, need)
	h := len(ls) + 2
	if c == nil {
		return h
	}
	b := Rect{r.X + 1 + v.faceRoom(5), r.Y, inner + 4, h}
	if v.face != nil && v.first {
		v.face.draw(c, Rect{r.X + 1, r.Y, 4, 2}, t)
	}
	edge := fg(t.Faint)
	if v.m.Out {
		b.X = r.X + r.W - b.W - 1
		edge = fg(mix(t.Accent, t.Bg, .35))
	}
	if v.sel {
		edge = fg(t.Accent).bold()
		c.fill(b.inset(1, 1), t.Sel)
	}
	c.box(b, edge, title, fg(t.sender(v.name())).bold())
	for i, l := range ls {
		v.drawLine(c, b.X+2, b.Y+1+i, l)
	}
	y, end := b.Y+b.H-1, b.X+b.W-1
	c.text(end-1, y, " ", Style{})
	end--
	if st != "" {
		end -= c.right(end, y, st, fg(stCol))
		c.text(end-1, y, " ", Style{})
		end--
	}
	end -= c.right(end, y, meta, fg(t.Muted))
	c.text(end-1, y, " ", Style{})
	if react != "" {
		c.text(b.X+1, y, " "+react+" ", fg(t.accentText()))
	}
	return h
}

func (frameSkin) home(c *Canvas, r Rect, v homeView) {
	t := v.t
	y := r.Y
	if r.H >= 28 {
		c.zeta(r.X+(r.W-12)/2, y, t)
		c.middle(r, y+6, v.greeting, fg(t.Text).bold())
		c.middle(r, y+7, v.summary, fg(t.Muted))
		y += 9
	} else {
		c.middle(r, y, v.greeting, fg(t.Text).bold())
		y++
	}
	wide := r.W >= 100 && r.H >= 28
	n, ch := 2, 6
	if wide {
		n, ch = len(v.cards), 13
	}
	cw := (r.W - 4 - (n - 1)) / n
	x0 := r.X + (r.W-(cw*n+n-1))/2
	for i, k := range v.cards {
		b := Rect{x0 + i%n*(cw+1), y + i/n*ch, cw, ch}
		edge := fg(t.Faint)
		if k.sel {
			edge = fg(t.Accent)
			c.fill(b.inset(1, 1), t.Raised)
		}
		c.box(b, edge, k.key+" "+platformTitle(k.plat), fg(t.Text).bold())
		if wide {
			c.logo(b.X+(b.W-12)/2, b.Y+2, k.plat, false, t)
			if k.count != "" {
				c.middle(b.inset(2, 1), b.Y+9, k.count+" unread", fg(t.accentText()).bold())
			}
			for j, l := range wrap(k.sub, b.W-4) {
				if j < 2 {
					c.middle(b.inset(2, 1), b.Y+10+j, l, fg(k.color(t)))
				}
			}
		} else {
			x := b.X + 2
			if b.W >= 34 {
				c.logo(x+(12-len(logoSmall[k.plat][0]))/2, b.Y+1, k.plat, true, t)
				x += 14
			}
			if k.count != "" {
				c.text(x, b.Y+1, k.count+" unread", fg(t.accentText()).bold())
			}
			for j, l := range wrap(k.sub, b.X+b.W-2-x) {
				if j < 3 {
					c.text(x, b.Y+2+j, l, fg(k.color(t)))
				}
			}
		}
		c.zone(b, "card", i)
	}
	free := Rect{x0 + len(v.cards)%n*(cw+1), y + len(v.cards)/n*ch, cw, 0}
	free.H = r.Y + r.H - free.Y
	y += (len(v.cards) + n - 1) / n * ch
	left := r.Y + r.H - y
	box := Rect{x0, y, r.W - 2*(x0-r.X), left}
	if left < 5 { // no room below: the empty place beside the last card
		if len(v.cards)%n == 0 {
			return
		}
		if free.H >= 7 && free.W >= 18 && v.pet(c, free, -1) {
			return
		}
		box, left = free, free.H
	}
	recent := box
	if left >= 9 && box.W >= 76 && v.petOn {
		var pb Rect
		recent, pb = box.splitRight(max(30, box.W/3))
		c.box(pb, fg(t.Faint), v.petName, fg(t.Text).bold())
		v.pet(c, pb.inset(1, 1), -1)
	} else if left >= 7 && box.W >= 72 && v.petOn { // no room for a frame around it
		var pb Rect
		recent, pb = box.splitRight(24)
		v.pet(c, pb, -1)
	}
	c.box(recent, fg(t.Faint), "Recent", fg(t.Text).bold())
	if len(v.recent) == 0 {
		c.middle(recent.inset(2, 1), recent.Y+recent.H/2, "Your latest chats show up here", fg(t.Muted))
	}
	for i, rv := range v.recent {
		b := Rect{recent.X + 1, recent.Y + 1 + i, recent.W - 2, 1}
		if b.Y >= recent.Y+recent.H-1 {
			break
		}
		c.within(b, func() {
			c.textIn(b.X+1, b.Y, 16, rv.name(), fg(t.Text).bold())
			c.text(b.X+18, b.Y, platformShort(rv.chat.Platform), fg(t.platformWord(rv.chat.Platform)))
			end := b.X + b.W - 1
			if n := unread(rv.chat); n > 0 {
				end -= c.badge(end, b.Y, n, rv.muted(), t) + 1
			}
			end -= c.right(end, b.Y, rv.time(), fg(t.Muted)) + 1
			s, col := rv.preview()
			c.textIn(b.X+23, b.Y, end-b.X-23, s, fg(col))
		})
		c.zone(b, "recent", i)
	}
}
