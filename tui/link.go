package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/skip2/go-qrcode"

	"github.com/SaiArnav/ZetaChat/core"
)

const (
	codeLife = 65 * time.Second // the longest any WhatsApp code lives, and a bit
	slowLink = 15 * time.Second // then the screen says that nobody answers
	qrQuiet  = 2                // white squares around the code
)

// linkView is the screen that links an account by scanning a code. Pairing
// runs only while it is open, because codes expire.
type linkView struct {
	plat    core.Platform
	since   time.Time // waiting since
	grid    [][]bool
	codeAt  time.Time
	scanned bool
	err     string
}

type (
	codeMsg struct {
		plat core.Platform
		code string
	}
	redrawMsg struct{}
)

func redrawIn(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return redrawMsg{} })
}

func (m *Model) listenCodes(p core.Platform, a core.LiveMessenger) tea.Cmd {
	s, ok := a.(core.QRStreamer)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return nil
		case code := <-s.QRCodes():
			return codeMsg{p, code}
		}
	}
}

// needsScan: is p a service that waits for its code to be scanned?
func (m *Model) needsScan(p core.Platform) bool {
	_, qr := m.plats[p].(core.QRStreamer)
	return qr && isNotLinked(m.conn[p].err)
}

func (m *Model) showLink(p core.Platform) tea.Cmd {
	m.closeChat()
	m.home, m.plat = false, p
	m.link = &linkView{plat: p}
	return m.startLink()
}

func (m *Model) startLink() tea.Cmd {
	*m.link = linkView{plat: m.link.plat, since: m.now()}
	if l, ok := m.plats[m.link.plat].(core.Linker); ok {
		m.job(func() { l.StartLink(m.ctx) })
	}
	return redrawIn(slowLink)
}

func (m *Model) leaveLink() {
	if m.link == nil {
		return
	}
	if l, ok := m.plats[m.link.plat].(core.Linker); ok {
		m.job(l.StopLink)
	}
	m.link = nil
}

// job runs f in the background, strictly after the jobs before it: a stop
// must never overtake the start that follows it.
func (m *Model) job(f func()) {
	select {
	case m.jobs <- f:
	case <-m.ctx.Done():
	}
}

func (m *Model) runJobs() {
	for {
		select {
		case <-m.ctx.Done():
			return
		case f := <-m.jobs:
			f()
		}
	}
}

func (m *Model) onCode(msg codeMsg) tea.Cmd {
	v := m.link
	if v == nil || v.plat != msg.plat {
		return nil
	}
	if msg.code == "" {
		v.scanned, v.grid, v.err = true, nil, ""
		return nil
	}
	g, err := qrGrid(msg.code)
	if err != nil {
		v.err = "The code could not be drawn: " + err.Error()
		return nil
	}
	v.grid, v.codeAt, v.scanned, v.err = g, m.now(), false, ""
	return redrawIn(codeLife)
}

// linkConn is told when the service being linked connects or fails.
func (m *Model) linkConn(st connState) {
	v := m.link
	switch {
	case st.on:
		m.link, m.focus, m.follow = nil, focusList, true
		m.say(false, "%s is linked. Your chats are on their way from your phone", platformTitle(v.plat))
	case st.err != nil && !isNotLinked(st.err):
		v.err, v.grid, v.scanned = st.err.Error(), nil, false
	}
}

func (m *Model) linkKey(s string) tea.Cmd {
	switch s {
	case "esc", "left", "h":
		m.goHome()
	case "r":
		return m.startLink()
	}
	return nil
}

func qrGrid(s string) ([][]bool, error) {
	q, err := qrcode.New(s, qrcode.Low)
	if err != nil {
		return nil, err
	}
	q.DisableBorder = true
	src := q.Bitmap()
	n := len(src) + 2*qrQuiet
	g := make([][]bool, n)
	for y := range g {
		g[y] = make([]bool, n)
		if i := y - qrQuiet; i >= 0 && i < len(src) {
			copy(g[y][qrQuiet:], src[i])
		}
	}
	return g, nil
}

func (m *Model) drawLink(c *Canvas) {
	t, v := m.theme, m.link
	name := platformTitle(v.plat)
	r := Rect{0, 1, c.W, c.H - 2}
	st := func(s string, col Color) (string, Style) { return s, fg(col) }
	expired := v.grid != nil && m.now().Sub(v.codeAt) >= codeLife
	var status string
	var style Style
	switch {
	case v.err != "":
		status, style = st(v.err, t.Bad)
	case v.scanned:
		status, style = st("Scanned. Finishing up with your phone…", t.Good)
	case expired:
		status, style = st("That code ran out. A new one should come by itself.", t.Warn)
	case v.grid != nil:
		status, style = st("The code renews itself, so take your time.", t.Good)
	case m.now().Sub(v.since) >= slowLink:
		status, style = st(name+" has not answered yet. Check your internet connection.", t.Warn)
	default:
		status, style = st("Asking "+name+" for a code…", t.Muted)
	}

	left := r
	if n := len(v.grid); n > 0 && !expired {
		qh := (n + 1) / 2
		at := Rect{}
		switch {
		case r.W >= n+42 && r.H >= qh: // beside the steps
			var side Rect
			left, side = r.splitRight(n + 2)
			at = side.center(n, qh)
		case r.W >= n && r.H >= qh+5: // under them
			left, at = r.splitBottom(qh)
			at = at.center(n, qh)
		default:
			cols, rows := n+42, qh+2
			if c.W < cols {
				cols, rows = max(n, c.W), qh+7
			}
			status, style = st("This window is too small for the code. Make the text smaller (ctrl and minus, on a Mac cmd and minus) or the window at least "+
				fmt.Sprintf("%d columns by %d rows.", cols, rows), t.Warn)
		}
		if at.W > 0 {
			// Phones need dark on light, whatever the theme is.
			c.pixels(at.X, at.Y, n, 2*qh, func(x, y int) Color {
				if y < n && v.grid[y][x] {
					return rgb(0)
				}
				return rgb(0xffffff)
			})
			c.zone(at, "qr", 0)
		}
	}

	title := "Link " + name
	in := left.inset(3, 1)
	switch t.Border {
	case BorderNone:
		c.fill(left, t.Surface)
	case BorderLine:
		c.hline(left.X, left.Y, left.W, "─", fg(t.Faint))
	case BorderRound:
		c.box(left, fg(t.Faint), "", Style{})
	}
	c.within(in, func() {
		x, y := in.X, in.Y
		if in.H >= 20 {
			c.logo(x, y, v.plat, false, t)
			y += 7
		} else if in.W >= 70 {
			c.logo(x, y, v.plat, true, t)
			x += 16
		}
		w := in.X + in.W - x
		para := func(s string, st Style) {
			for _, l := range wrap(s, w) {
				c.text(x, y, l, st)
				y++
			}
		}
		para(title, fg(t.Text).bold())
		if in.H >= 14 {
			y++
		}
		if in.H >= 8 {
			for _, s := range []string{
				"1  Open " + name + " on your phone",
				"2  Go to Settings, or the ⋮ menu, then Linked devices",
				"3  Tap Link a device and point the phone at the code",
			} {
				para(s, fg(t.Text))
			}
			y++
		}
		para(status, style)
	})
}
