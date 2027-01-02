package tui

import (
	"fmt"
	"math"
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
	least, most := max(1, min(3, m.h/12+1)), max(1, min(8, m.h/4))
	if m.h < 20 {
		least = 1
	}
	n := max(least, min(most, len(m.edit.lines(w))))
	if _, _, ok := m.banner(); ok {
		n++
	}
	if m.attached != "" {
		n++
	}
	return n
}

func (m *Model) regions() Regions {
	if m.home {
		return Regions{}
	}
	w := layout(m.w, m.h, 1, m.open != nil, m.shut()).Composer.W
	return layout(m.w, m.h, m.composerRows(max(10, w-1)), m.open != nil, m.shut())
}

// petVisible: is there a crab on screen that can move?
func (m *Model) petVisible() bool {
	if m.view != nil || m.link != nil || !m.pet.on || !m.focused || m.w < minW || m.h < minH {
		return false
	}
	if m.home {
		return true
	}
	return m.open != nil && (shapeFor(m.w) != Single || m.h >= 30 || m.theme.Domain != nil)
}

// draw paints the screen, and on top of it whatever is open over it.
func (m *Model) draw() *Canvas {
	c := m.drawScreen()
	if m.w < minW || m.h < minH {
		return c
	}
	if m.view != nil {
		c.pane = "viewer"
		m.drawViewer(c)
		m.drawFooter(c)
	}
	if m.pop != nil {
		c.pane = "popup"
		m.drawPopup(c)
	}
	return c
}

func (m *Model) drawScreen() *Canvas {
	t := m.theme
	c := newCanvas(m.w, m.h, t.Bg)
	c.mono, c.made, c.square = m.opt.Profile == termenv.Ascii, m.pics, t.Border == BorderLine
	c.fire = m.fire()
	m.reels.turn()
	m.canvas = c
	if m.w < minW || m.h < minH {
		r := c.all()
		y := r.H/2 - 1
		c.middle(r, y, "ZetaChat needs a bigger window", fg(t.Text).bold())
		c.middle(r, y+1, fmt.Sprintf("now %d x %d, at least %d x %d", m.w, m.h, minW, minH), fg(t.Muted))
		return c
	}
	if m.home {
		c.pane = "home"
		r := Rect{0, 1, m.w, m.h - 2}
		drawHome(c, r, m.homeView())
		if m.petVisible() {
			body, ground := r.splitBottom(1)
			m.drawPet(c, body, ground)
		}
		c.blaze(Rect{0, m.h - 4, m.w, 3}, t)
		m.drawHeader(c)
		m.drawFooter(c)
		m.drawDomain(c, m.sceneRoom(), 0, 0)
		return c
	}
	if m.link != nil {
		c.pane = "link"
		m.drawLink(c)
		m.drawHeader(c)
		m.drawFooter(c)
		m.drawDomain(c, m.sceneRoom(), 0, 0)
		return c
	}
	g := m.regions()
	msgs, _ := m.unreadTotals()
	m.fixView()
	v := chromeView{t: t, plat: m.plat, unread: msgs, focus: m.focus}
	v.tabs, v.tab = m.tabs()
	if m.open != nil {
		ch := m.open.chat
		v.hasChat, v.chatPlat, v.title, v.face = true, ch.Platform, rowView{chat: ch}.name(), m.faceOf(ch)
		v.sub, v.subGood = m.chatStatus(ch)
		v.info, v.canInfo = g.infoBox.W > 0, m.roomForInfo()
	}
	for _, b := range []Rect{g.listBox, g.mainBox, g.infoBox} {
		if b.W > 0 && m.inParts {
			c.cuts = append(c.cuts, b.X)
		}
	}
	c.pane = "chrome"
	drawChrome(c, g, v)
	m.drawHeader(c)
	if g.List.W > 0 {
		if m.finding || m.listQuery != "" {
			r := Rect{g.ListHead.X + 1, g.ListHead.Y, g.ListHead.W - 2, 1}
			c.fill(r, t.Raised)
			q := m.listQuery
			for width(q) > r.W-9 { // the end is what is being typed
				q = string([]rune(q)[1:])
			}
			n := c.text(r.X+1, r.Y, "Find: "+q, fg(t.Text))
			if m.finding {
				c.text(r.X+1+n, r.Y, " ", Style{BG: t.Accent, Mark: true})
			}
		}
		c.pane = "list"
		m.drawList(c, g.List)
	}
	if g.mainBox.W > 0 {
		c.pane = "messages"
		m.drawMain(c, g)
	}
	if g.Info.W > 0 {
		c.pane = "info"
		m.drawInfo(c, g.Info)
	}
	if m.open != nil && m.petVisible() {
		c.pane = "pet"
		m.drawPet(c, g.Body, g.Border)
	}
	m.drawFooter(c)
	if g.mainBox.W > 0 {
		x, y := heart(g)
		m.drawDomain(c, m.sceneRoom(), x, y)
	}
	return c
}

// drawPet: the crab, or the figure of the theme.
func (m *Model) drawPet(c *Canvas, body, ground Rect) {
	if m.theme.Domain != nil {
		m.drawFigure(c, body, ground)
		return
	}
	m.pet.drawPerched(c, body, ground, m.theme, m.now())
}

func (m *Model) drawMain(c *Canvas, g Regions) {
	t := m.theme
	if m.open == nil {
		y := g.Body.Y + g.Body.H/2 - 1
		c.middle(g.Body, y, "Choose a chat", fg(t.Text).bold())
		c.middle(g.Body, y+1, "arrows move, enter opens", fg(t.Muted))
		c.blaze(Rect{g.Body.X, g.mainBox.Y + g.mainBox.H - 6, g.Body.W, 5}, t)
		return
	}
	cv := m.open
	if len(cv.msgs)+len(cv.offers) == 0 {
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
		if title, text, ok := m.banner(); ok {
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
	if pic := (Rect{r.X, y, 14, 7}); r.H >= 24 {
		m.faceOf(ch).draw(c, pic, t)
		c.zone(pic, "headface", 0)
		y += 8
		c.textIn(r.X, y, r.W, rowView{chat: ch}.name(), fg(t.Text).bold())
		c.sign(r.X, y+1, ch.Platform, t)
		c.text(r.X+3, y+1, platformTitle(ch.Platform), fg(t.platformWord(ch.Platform)))
	} else {
		m.faceOf(ch).draw(c, Rect{r.X, y, 4, 2}, t)
		c.textIn(r.X+5, y, r.W-5, rowView{chat: ch}.name(), fg(t.Text).bold())
		c.text(r.X+5, y+1, platformTitle(ch.Platform), fg(t.platformWord(ch.Platform)))
	}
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
	if s := m.safety(ch); s != nil {
		v := "not checked"
		if s.Checked(ch.ID) {
			v = "checked"
		}
		c.zone(Rect{r.X, y, r.W, 1}, "safety", 0)
		line("Identity", v)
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
		face{m: m, plat: ch.Platform, id: p.ID, name: p.DisplayName}.draw(c, Rect{r.X, y, 2, 1}, t)
		c.textIn(r.X+3, y, r.W-width(role)-4, n, fg(t.Text))
		y++
	}
}

// drawHeader: name, unread, and the services that have no connection. Where
// all is well there is nothing to say; the home screen has the rest.
func (m *Model) drawHeader(c *Canvas) {
	c.pane = "header"
	t := m.theme
	r := Rect{0, 0, c.W, 1}
	c.fill(r, t.Bar)
	if c.fire != nil { // the glow of a fire that dies away
		for x := range c.W {
			c.fill(Rect{x, 0, 1, 1}, mix(t.Bar, t.Bg, math.Abs(2*float64(x)/float64(c.W)-1)))
		}
	}
	x := 2
	if m.link != nil || !m.home && shapeFor(m.w) == Single {
		n := c.text(1, 0, "‹ Back", fg(t.Muted))
		c.zone(Rect{0, 0, n + 2, 1}, "back", 0)
		x = n + 4
	}
	n := c.text(x, 0, "ZetaChat", fg(t.accentText()).bold())
	c.zone(Rect{x, 0, n, 1}, "home", 0)
	x += n + 2
	if m.opt.Demo {
		x += c.text(x, 0, " demo ", Style{FG: t.Bg, BG: t.Warn, Mark: true}) + 2
	}
	msgs, _ := m.unreadTotals()
	if u := msgs[core.PlatformAll]; u > 0 {
		s := countText(u) + " unread"
		if x+width(s) > c.W-2 {
			s = countText(u)
		}
		x += c.textIn(x, 0, c.W-2-x, s, fg(t.Text)) + 2
	}
	end := c.W - 2
	for i := len(platformsInOrder) - 1; i > 0; i-- {
		p := platformsInOrder[i]
		st := m.conn[p]
		if st.on || m.plats[p] == nil || m.needsLink(p) {
			continue
		}
		s := "offline"
		if !st.known {
			s = "connecting"
		}
		if long := platformTitle(p) + " " + s; c.W >= 100 && end-width(long)-3 >= x {
			s = long
		}
		if end-width(s)-3 < x {
			break // no room; the home screen names them all
		}
		end -= c.right(end, 0, s, fg(t.Warn)) + 1
		c.sign(end-2, 0, p, t)
		end -= 4
	}
	c.cuts = append(c.cuts, end) // the words are drawn with every change, see graphics.Screen
}

func (m *Model) drawFooter(c *Canvas) {
	t := m.theme
	y := c.H - 1
	c.fill(Rect{0, y, c.W, 1}, t.Bar)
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
		hs = []hint{{"esc", "close"}, {"+ -", "zoom"}, {"arrows", "move"}, {"0", "fit"}, {"n p", "next, previous"}, {"s S", "save"}, {"o", "open in another program"}}
	case m.link != nil:
		hs = m.link.hints()
	case m.home:
		hs = []hint{{"1-5", "open"}, {"arrows", "move"}, {"enter", "open"}, {m.key("commands"), "commands"}, {m.key("settings"), "settings"}, {m.key("help"), "keys"}, {"q", "quit"}}
	case m.finding:
		hs = []hint{{"enter", "open"}, {"esc", "clear"}}
	case m.focus == focusMessages:
		hs = []hint{{"up/down", "choose"}, {"enter", "actions"}, {m.key("reply"), "reply"}, {m.key("react"), "react"}, {m.key("open"), "open"}, {"esc", "back"}}
	case m.focus == focusComposer && m.codeHints() != nil:
		hs = m.codeHints()
	case m.focus == focusComposer:
		hs = []hint{{"enter", "send"}, {m.key("newline"), "new line"}, {"up", "messages"}, {m.key("attach"), "file"}, {m.key("commands"), "commands"}, {m.key("switch"), "chats"}, {"esc", "back"}}
	default:
		hs = []hint{{"enter", "open"}, {"1-5", "service"}, {m.key("filter"), strings.ToLower(cut(m.nextView().name, 12))}, {m.key("find"), "find"}, {m.key("rescan"), m.rescanHint()}, {"esc", "back"}}
	}
	c.hints(Rect{2, y, c.W - 4, 1}, t, hs)
}
