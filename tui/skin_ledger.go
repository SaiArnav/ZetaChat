package tui

// ledgerSkin: everything on rows, thin lines, times in a column of their own.
type ledgerSkin struct{}

func (ledgerSkin) rowHeight() int { return 2 }

func (ledgerSkin) faceIn(r Rect) Rect { return Rect{r.X + 4, r.Y, 4, 2} }

func (ledgerSkin) regions(w, h, comp int, s Shape, open bool) Regions {
	g := Regions{Header: Rect{0, 0, w, 1}, Footer: Rect{0, h - 1, w, 1}}
	r := Rect{0, 2, w, h - 4}
	list := r
	if s == Single {
		if open {
			list = Rect{}
		} else {
			r = Rect{}
		}
	} else {
		list, r = r.splitLeft(42)
		_, r = r.splitLeft(1)
	}
	if list.W > 0 {
		g.listBox = list
		g.ListHead, g.List = list.splitTop(2)
	}
	if s == Three {
		r, g.infoBox = r.splitRight(36)
		g.Info = Rect{g.infoBox.X + 2, g.infoBox.Y, g.infoBox.W - 3, g.infoBox.H}
	}
	if r.W > 0 {
		g.mainBox = r
		g.Head, r = r.splitTop(2)
		r, g.Composer = r.splitBottom(comp + 1)
		g.Border, g.Composer = g.Composer.splitTop(1)
		g.Composer = Rect{g.Composer.X + 1, g.Composer.Y, g.Composer.W - 2, g.Composer.H}
		g.Body = r
	}
	return g
}

func (ledgerSkin) chrome(c *Canvas, g Regions, v chromeView) {
	t := v.t
	line := fg(t.Faint)
	c.hline(0, 1, c.W, "─", line)
	c.hline(0, c.H-2, c.W, "─", line)
	if g.listBox.W > 0 {
		end := platformTabs(c, g.ListHead.X, g.ListHead.Y, v)
		filterTabs(c, end+1, g.ListHead.X+g.ListHead.W-1, g.ListHead.Y, v)
		c.hline(g.ListHead.X, g.ListHead.Y+1, g.ListHead.W, "─", line)
	}
	if g.mainBox.W > 0 {
		h := Rect{g.Head.X + 1, g.Head.Y, g.Head.W - 2, 1}
		if v.hasChat {
			tag := platformTitle(v.chatPlat)
			c.right(h.X+h.W, h.Y, tag, fg(t.platformWord(v.chatPlat)))
			pic := Rect{h.X, h.Y, 2, 1}
			v.face.draw(c, pic, t)
			h.X, h.W = h.X+3, h.W-3
			n := c.textIn(h.X, h.Y, h.W-width(tag)-2, v.title, fg(t.Text).bold())
			st := fg(t.Muted)
			if v.subGood {
				st = fg(t.Good)
			}
			c.textIn(h.X+n+2, h.Y, h.W-n-width(tag)-4, v.sub, st)
			c.zone(h, "head", 0)
			c.zone(pic, "headface", 0)
		}
		c.hline(g.Head.X, g.Head.Y+1, g.Head.W, "─", line)
		c.hline(g.Border.X, g.Border.Y, g.Border.W, "─", line)
		if g.listBox.W > 0 {
			x := g.mainBox.X - 1
			c.vline(x, g.mainBox.Y, g.mainBox.H, "│", line)
			c.text(x, 1, "┬", line)
			c.text(x, c.H-2, "┴", line)
			c.text(x, g.Head.Y+1, "┼", line)
			c.text(x, g.Border.Y, "├", line)
		}
	}
	if g.infoBox.W > 0 {
		x := g.infoBox.X
		c.vline(x, g.infoBox.Y, g.infoBox.H, "│", line)
		c.text(x, 1, "┬", line)
		c.text(x, c.H-2, "┴", line)
		c.text(x, g.Head.Y+1, "┤", line)
		c.text(x, g.Border.Y, "┤", line)
	}
}

func (ledgerSkin) row(c *Canvas, r Rect, v rowView) {
	t := v.t
	if v.sel || v.open {
		c.fill(r, t.Sel)
	}
	n := unread(v.chat)
	if n > 0 {
		st := fg(t.accentText()).bold()
		if v.muted() {
			st = fg(t.Muted)
		}
		s := countText(n)
		if n > 99 {
			s = "99+"
		}
		c.right(r.X+3, r.Y, s, st)
	}
	v.face.draw(c, ledgerSkin{}.faceIn(r), t)
	x, end := r.X+9, r.X+r.W-1
	c.right(end, r.Y, v.time(), fg(t.Muted))
	end -= 7
	c.right(end, r.Y, platformShort(v.chat.Platform), fg(t.platformWord(v.chat.Platform)))
	end -= 4
	fl := v.flags()
	room := end - x
	if fl != "" {
		room -= width(fl) + 1
	}
	st := fg(t.Text)
	if n > 0 || v.sel || v.open {
		st = st.bold()
	}
	x += c.textIn(x, r.Y, room, v.name(), st) + 1
	c.text(x, r.Y, fl, fg(t.Muted))
	s, col := v.preview()
	c.textIn(r.X+9, r.Y+1, r.W-10, s, fg(col))
}

// Columns: time 5, name 9, line, text.
const ledgerGutter = 18

func (ledgerSkin) message(c *Canvas, r Rect, v msgView) int {
	t := v.t
	gut, nameW := ledgerGutter, 9
	if r.W < 70 {
		gut, nameW = 16, 6
	}
	gut += v.faceRoom(3)
	st, stCol := v.state()
	stW := 0
	if st != "" {
		stW = width(st) + 1
	}
	maxW := max(10, r.W-gut-1-max(stW, 3))
	ls := v.body(maxW)
	react := v.reactions(maxW)
	inline := false
	if last := ls[len(ls)-1]; react != "" && last.kind == lineText && width(last.s)+2+width(react) <= maxW {
		inline = true
	}
	h := len(ls)
	if react != "" && !inline {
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
	if v.sel {
		c.fill(Rect{r.X, y, r.W, r.Y + h - y}, t.Sel)
	}
	c.text(r.X+1, y, v.clock(), fg(t.Muted))
	if v.first {
		col := t.accentText()
		if !v.m.Out {
			col = t.sender(v.name())
		}
		c.right(r.X+gut-3-v.faceRoom(3), y, cut(v.name(), nameW), fg(col).bold())
		if v.face != nil {
			v.face.draw(c, Rect{r.X + gut - 5, y, 2, 1}, t)
		}
	}
	c.vline(r.X+gut-2, y, r.Y+h-y, "│", fg(t.Faint))
	x := r.X + gut
	for i, l := range ls {
		v.drawLine(c, x, y+i, l)
	}
	y += len(ls) - 1
	if react != "" {
		if inline {
			c.text(x+width(ls[len(ls)-1].s)+2, y, react, fg(t.accentText()))
		} else {
			c.text(x, y+1, react, fg(t.accentText()))
		}
	}
	if st != "" {
		c.right(r.X+r.W-1, y, st, fg(stCol))
	}
	return h
}

func (ledgerSkin) home(c *Canvas, r Rect, v homeView) {
	t := v.t
	line := fg(t.Faint)
	c.hline(r.X, r.Y, r.W, "─", line)
	r = Rect{r.X, r.Y + 1, r.W, r.H - 2}
	c.hline(r.X, r.Y+r.H, r.W, "─", line)
	step := 5
	if r.H < 28 {
		step = min(4, r.H/len(v.cards))
	}
	y := r.Y
	if r.H >= 21 {
		n := c.text(2, y, v.greeting, fg(t.Text).bold())
		c.textIn(2+n+2, y, r.W-n-6, v.summary, fg(t.Muted))
		c.hline(r.X, y+1, r.W, "─", line)
		y += 2
	}
	// Too low for the strip below the list: the penguin stands beside it.
	var side Rect
	if r.Y+r.H-y-step*len(v.cards) < 7 && r.W >= 76 && r.H >= 16 && v.petOn {
		side = Rect{r.X + r.W - 30, r.Y + r.H - 8, 28, 8}
	}
	for i, k := range v.cards {
		b := Rect{r.X, y, r.W, min(4, step)}
		if step < 4 {
			b.Y-- // no room for logos: two lines each
		}
		if k.sel {
			c.fill(Rect{b.X, y, b.W, b.H}, t.Sel)
		}
		c.text(b.X+2, b.Y+1, k.key, fg(t.accentText()).bold())
		if step >= 4 {
			c.logo(b.X+5+(12-len(logoSmall[k.plat][0]))/2, b.Y, k.plat, true, t)
		}
		c.text(b.X+20, b.Y+1, platformTitle(k.plat), fg(t.Text).bold())
		subW := 25
		if r.W < 100 {
			subW = r.W - 23
		}
		if side.W > 0 && b.Y+3 > side.Y {
			subW = min(subW, side.X-22)
		}
		c.textIn(b.X+20, b.Y+2, subW, k.sub, fg(k.color(t)))
		if k.count != "" {
			c.text(b.X+32, b.Y+1, k.count+" unread", fg(t.accentText()).bold())
		}
		if r.W >= 100 {
			right := b.X + b.W
			if side.W > 0 && b.Y+3 > side.Y {
				right = side.X
			}
			for j, rv := range k.recent {
				if j > 1 {
					break
				}
				c.textIn(b.X+48, b.Y+1+j, 18, rv.name(), fg(t.Text))
				s, col := rv.preview()
				c.textIn(b.X+68, b.Y+1+j, right-b.X-68-10, s, fg(col))
				c.right(right-2, b.Y+1+j, rv.time(), fg(t.Muted))
			}
		}
		c.zone(Rect{b.X, y, b.W, b.H}, "card", i)
		if step == 5 {
			c.hline(r.X, y+4, r.W, "─", line)
		}
		y += step
	}
	left := r.Y + r.H - y
	if left < 7 {
		if side.W > 0 {
			v.pet(c, side, -1)
		}
		return
	}
	petW := 0
	if r.W >= 60 && v.pet(c, Rect{r.X + r.W - 40, r.Y + r.H - min(left, 11), 38, min(left, 11)}, -1) {
		petW = 42
	}
	c.text(2, y, "Pick up where you left off", fg(t.Text).bold())
	for i, rv := range v.recent {
		if y+2+i >= r.Y+r.H {
			break
		}
		b := Rect{r.X, y + 2 + i, r.W - petW, 1}
		c.within(b, func() {
			c.textIn(b.X+2, b.Y, 16, rv.name(), fg(t.Text).bold())
			c.text(b.X+19, b.Y, platformShort(rv.chat.Platform), fg(t.platformWord(rv.chat.Platform)))
			s, col := rv.preview()
			c.textIn(b.X+24, b.Y, b.W-24-8, s, fg(col))
			c.right(b.X+b.W-2, b.Y, rv.time(), fg(t.Muted))
		})
		c.zone(b, "recent", i)
	}
}
