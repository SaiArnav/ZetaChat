package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/core"
)

const minW, minH = 48, 16

func (m *Model) View() string {
	if m.w == 0 || m.quitting {
		return ""
	}
	return m.draw().encode(m.opt.Profile)
}

func (m *Model) composerWidth() int { return max(10, m.regions().Composer.W-1) }

// composerRows: reply line, text, attachment line.
func (m *Model) composerRows(w int) int {
	// A roomier chat box: at least 3 text rows on tall windows, 2 on
	// medium ones, growing with the draft as before.
	base := 1
	if m.h >= 30 {
		base = 3
	} else if m.h >= 22 {
		base = 2
	}
	n := min(max(base, min(7, m.h/3)), max(base, len(m.edit.lines(w))))
	if _, _, ok := m.banner(); ok && m.theme.Border != BorderRound {
		n++
	}
	if m.attached != "" {
		n++
	}
	return n
}

func (m *Model) regions() Regions {
	s := shapeFor(m.w)
	if m.home {
		return Regions{}
	}
	sk := m.theme.skin
	w := sk.regions(m.w, m.h, 1, s, m.open != nil, m.set.SidebarCompact).Composer.W
	return sk.regions(m.w, m.h, m.composerRows(max(10, w-1)), s, m.open != nil, m.set.SidebarCompact)
}

// petVisible: is there a penguin on screen that can move?
func (m *Model) petVisible() bool {
	if m.pop != nil && !m.pop.low || m.view != nil || m.link != nil || !m.pet.on || !m.focused || m.w < minW || m.h < minH {
		return false
	}
	if m.home {
		return m.h >= 26 || m.theme.Border == BorderNone // only Aurora has room for it below that
	}
	return m.open != nil && (shapeFor(m.w) != Single || m.h >= 30)
}

// draw paints the screen, and on top of it whatever is open over it.
func (m *Model) draw() *Canvas {
	c := m.drawScreen()
	if m.w < minW || m.h < minH {
		return c
	}
	if m.view != nil {
		m.drawViewer(c)
		m.drawFooter(c)
	} else if m.pop != nil {
		m.drawPopup(c)
	}
	return c
}

func (m *Model) drawScreen() *Canvas {
	t := m.theme
	c := newCanvas(m.w, m.h, t.Bg)
	c.mono = m.opt.Profile == termenv.Ascii
	c.graphicsOK = !c.mono
	c.logoProto = m.pet.graphicsProto()
	m.canvas = c
	if m.w < minW || m.h < minH {
		r := c.all()
		y := r.H/2 - 1
		c.middle(r, y, "ZetaChat needs a bigger window", fg(t.Text).bold())
		c.middle(r, y+1, fmt.Sprintf("now %d x %d, at least %d x %d", m.w, m.h, minW, minH), fg(t.Muted))
		return c
	}
	if m.home {
		t.skin.home(c, Rect{0, 1, m.w, m.h - 2}, m.homeView())
		m.drawHeader(c)
		m.drawFooter(c)
		return c
	}
	if m.link != nil {
		m.drawLink(c)
		m.drawHeader(c)
		m.drawFooter(c)
		return c
	}
	g := m.regions()
	msgs, _ := m.unreadTotals()
	v := chromeView{t: t, plat: m.plat, unread: msgs, filter: m.filter, focus: m.focus, compact: m.set.SidebarCompact}
	if m.open != nil {
		ch := m.open.chat
		v.hasChat, v.chatPlat, v.title = true, ch.Platform, rowView{chat: ch}.name()
		v.sub, v.subGood = m.chatStatus(ch)
		v.reply, _, _ = m.banner()
	}
	t.skin.chrome(c, g, v)
	m.drawHeader(c)
	if g.List.W > 0 {
		if m.finding || m.listQuery != "" {
			r := Rect{g.ListHead.X + 1, g.ListHead.Y, g.ListHead.W - 2, 1}
			c.fill(r, t.Raised)
			n := c.text(r.X+1, r.Y, "Find: "+m.listQuery, fg(t.Text))
			if m.finding {
				c.text(r.X+1+n, r.Y, " ", Style{BG: t.Accent, Mark: true})
			}
		}
		m.drawList(c, g.List)
	}
	if g.mainBox.W > 0 {
		m.drawMain(c, g)
	}
	if g.Info.W > 0 {
		m.drawInfo(c, g.Info)
	}
	if m.open != nil && m.petVisible() {
		large := m.set.Pet.Size == "large" && m.h >= 45
		m.pet.drawPerched(c, g.Body, g.Border, large, t, m.now())
	}
	m.drawFooter(c)
	return c
}

func (m *Model) drawMain(c *Canvas, g Regions) {
	t := m.theme
	if m.open == nil {
		y := g.Body.Y + g.Body.H/2 - 1
		c.middle(g.Body, y, "Choose a chat", fg(t.Text).bold())
		c.middle(g.Body, y+1, "arrows move, enter opens", fg(t.Muted))
		return
	}
	cv := m.open
	if len(cv.msgs) == 0 {
		y := g.Body.Y + g.Body.H/2 - 1
		c.middle(g.Body, y, "No messages here yet", fg(t.Text).bold())
		c.middle(g.Body, y+1, "Say hello below", fg(t.Muted))
	} else {
		cv.draw(c, g.Body, t, m.now())
	}
	r := g.Composer
	c.zone(Rect{r.X, g.Border.Y, r.W, r.H + 1}, "compose", 0)
	if cv.chat.Left || cv.chat.ReadOnly {
		s := "Only admins can write here"
		if cv.chat.Left {
			s = "You are no longer in this group"
		}
		c.text(r.X, r.Y, s, fg(t.Muted))
		return
	}
	c.within(r, func() {
		y := r.Y
		if title, text, ok := m.banner(); ok && t.Border != BorderRound {
			n := c.textIn(r.X, y, r.W/2, title, fg(t.accentText()).bold())
			c.textIn(r.X+n+2, y, r.W-n-2, text, fg(t.Muted))
			y++
		}
		room := r.Y + r.H - y
		if m.attached != "" {
			room--
			c.textIn(r.X, r.Y+r.H-1, r.W, "▣ "+filepath.Base(m.attached)+" goes with this message", fg(t.Good))
		}
		w := max(10, r.W-1)
		ls := m.edit.lines(w)
		row, col := m.edit.place(ls)
		top := max(0, row-room+1)
		for i := top; i < len(ls) && i-top < room; i++ {
			c.text(r.X, y+i-top, m.edit.text[ls[i].from:ls[i].to], fg(t.Text))
		}
		if m.edit.text == "" {
			c.textIn(r.X+1, y, r.W-1, " Write a message", fg(t.Muted))
		}
		if m.focus == focusComposer {
			cur := Style{FG: t.OnAccent, BG: t.Accent, Mark: true}
			under := " "
			if n := m.edit.after(); n > m.edit.cur && m.edit.text[m.edit.cur] != '\n' {
				under = m.edit.text[m.edit.cur:n]
			}
			c.text(r.X+col, y+row-top, under, cur)
		}
	})
}

func (m *Model) drawInfo(c *Canvas, r Rect) {
	t := m.theme
	if m.open == nil {
		return
	}
	ch := m.open.chat
	k := m.keyOf(ch)
	y := r.Y + 1
	c.avatar(r.X, y, rowView{chat: ch}.name(), t)
	c.textIn(r.X+5, y, r.W-5, rowView{chat: ch}.name(), fg(t.Text).bold())
	c.text(r.X+5, y+1, platformTitle(ch.Platform), fg(t.platformWord(ch.Platform)))
	y += 3
	line := func(a, b string) {
		if b == "" || y >= r.Y+r.H {
			return
		}
		c.text(r.X, y, a, fg(t.Muted))
		c.textIn(r.X+10, y, r.W-10, b, fg(t.Text))
		y++
	}
	if ch.Phone != (rowView{chat: ch}).name() {
		line("Phone", ch.Phone)
	}
	if ch.Muted(m.now()) {
		line("Muted", "yes")
	}
	if ch.Pinned {
		line("Pinned", "yes")
	}
	g, ok := m.groups[k]
	if !ok {
		return
	}
	if g.Description != "" {
		y++
		for i, l := range wrap(g.Description, r.W) {
			if i < 4 {
				c.text(r.X, y, l, fg(t.Muted))
				y++
			}
		}
	}
	y++
	c.text(r.X, y, plural(g.Total, "member", "members"), fg(t.Text).bold())
	y++
	for i, p := range g.Members {
		if y >= r.Y+r.H-1 && i < len(g.Members)-1 {
			c.text(r.X, y, fmt.Sprintf("and %d more", len(g.Members)-i), fg(t.Muted))
			return
		}
		role := ""
		if p.Owner {
			role = "owner"
		} else if p.Admin {
			role = "admin"
		}
		n := p.DisplayName
		if p.Self {
			n = "You"
		}
		c.right(r.X+r.W, y, role, fg(t.Muted))
		c.textIn(r.X, y, r.W-width(role)-1, n, fg(t.Text))
		y++
	}
}

// drawHeader: name, unread, and how each service is doing.
func (m *Model) drawHeader(c *Canvas) {
	t := m.theme
	r := Rect{0, 0, c.W, 1}
	if t.Border == BorderNone {
		c.fill(r, t.Bar)
	}
	x := 2
	if m.link != nil || !m.home && shapeFor(m.w) == Single {
		n := c.text(1, 0, "‹ Back", fg(t.Muted))
		c.zone(Rect{0, 0, n + 2, 1}, "back", 0)
		x = n + 4
	}
	if !m.home && m.link == nil && m.theme.Border != BorderNone { // Aurora has the button on its rail
		glyph := "«"
		if m.set.SidebarCompact {
			glyph = "»"
		}
		c.text(x, 0, glyph, fg(t.Muted).bold())
		c.zone(Rect{x, 0, 2, 1}, "sidebar", 0)
		x += 3
	}
	n := c.text(x, 0, "ZetaChat", fg(t.accentText()).bold())
	c.zone(Rect{x, 0, n, 1}, "home", 0)
	x += n + 2
	if m.opt.Demo {
		x += c.text(x, 0, " demo ", Style{FG: t.Bg, BG: t.Warn, Mark: true}) + 2
	}
	end := c.W - 2
	for i := len(platformsInOrder) - 1; i > 0; i-- {
		p := platformsInOrder[i]
		name := platformTitle(p)
		if c.W < 100 {
			name = platformShort(p)
		}
		st, dot := m.conn[p], "○"
		col := t.Muted
		switch {
		case st.on:
			dot, col = "●", t.platformWord(p)
		case m.plats[p] != nil && !st.known:
			dot = "◌"
		}
		end -= c.right(end, 0, name, fg(t.Muted)) + 1
		end -= c.right(end, 0, dot, fg(col)) + 3
	}
	msgs, _ := m.unreadTotals()
	if u := msgs[core.PlatformAll]; u > 0 {
		s := countText(u) + " unread"
		if x+width(s) > end {
			s = countText(u)
		}
		if x+width(s) <= end {
			c.text(x, 0, s, fg(t.Text))
		}
	}
}

func (m *Model) drawFooter(c *Canvas) {
	t := m.theme
	y := c.H - 1
	if t.Border == BorderNone {
		c.fill(Rect{0, y, c.W, 1}, t.Bar)
	}
	if m.rec != nil {
		d := int(m.now().Sub(m.rec.since).Seconds())
		n := c.text(2, y, fmt.Sprintf("● Recording %d:%02d", d/60, d%60), fg(t.Bad).bold())
		c.hints(Rect{n + 5, y, c.W - n - 7, 1}, t, []hint{{"enter", "send"}, {"esc", "throw away"}})
		return
	}
	if m.toast != "" && m.now().Before(m.toastUntil) {
		st := fg(t.Good)
		if m.toastBad {
			st = fg(t.Bad)
		}
		c.textIn(2, y, c.W-4, m.toast, st.bold())
		return
	}
	var hs []hint
	switch {
	case m.view != nil:
		hs = []hint{{"o", "open in another program"}, {"s", "save"}, {"esc", "close"}}
	case m.link != nil:
		hs = m.link.hints()
	case m.home:
		hs = []hint{{"1-4", "open"}, {"arrows", "move"}, {"enter", "open"}, {m.key("commands"), "commands"}, {m.key("settings"), "settings"}, {m.key("help"), "keys"}, {"q", "quit"}}
	case m.finding:
		hs = []hint{{"enter", "open"}, {"esc", "clear"}}
	case m.focus == focusMessages:
		hs = []hint{{"up/down", "choose"}, {"enter", "actions"}, {m.key("reply"), "reply"}, {m.key("react"), "react"}, {m.key("open"), "open"}, {"esc", "back"}}
	case m.focus == focusComposer:
		hs = []hint{{"enter", "send"}, {m.key("newline"), "new line"}, {"up", "messages"}, {m.key("attach"), "file"}, {m.key("commands"), "commands"}, {m.key("switch"), "chats"}, {"esc", "back"}}
	default:
		hs = []hint{{"enter", "open"}, {"1-4", "service"}, {m.key("filter"), strings.ToLower(filterNames[(m.filter+1)%3])}, {m.key("find"), "find"}, {m.key("rescan"), m.rescanHint()}, {"esc", "back"}}
	}
	c.hints(Rect{2, y, c.W - 4, 1}, t, hs)
	proto, reason := GraphicsMode(m.set.Pet.Render)
	mode := "cells fallback"
	if proto != "" {
		mode = "graphics:" + proto
		for _, tag := range []string{"windows-default", "ancestor", "launcher", "env", "forced"} {
			if strings.Contains(reason, tag) {
				mode += "·" + tag
				break
			}
		}
	} else if strings.Contains(reason, "conhost") {
		mode += "·conhost"
	} else if strings.Contains(reason, "opt-out") {
		mode += "·opt-out"
	}
	mode += " · " + BuildStamp
	if n := width(mode); c.W-n-2 > 42 {
		c.text(c.W-n-2, y, mode, fg(t.Muted))
	}
}
