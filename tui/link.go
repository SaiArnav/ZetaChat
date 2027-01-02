package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/skip2/go-qrcode"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
)

const (
	codeLife = 65 * time.Second // the longest any WhatsApp code lives, and a bit
	slowLink = 15 * time.Second // then the screen says that nobody answers
	qrQuiet  = 2                // white squares around the code
)

// linkView is the screen that links an account: by scanning a code, or by
// answering questions. Linking runs only while it is open, because codes
// expire.
type linkView struct {
	plat    core.Platform
	since   time.Time // waiting since
	grid    [][]bool
	codeAt  time.Time
	scanned bool
	err     string

	off    bool // this service is turned off
	setup  bool // typing the API ID and hash
	field  int
	keys   [2]editor
	prompt *core.Prompt // the question on screen
	answer editor
	busy   bool // an answer is on its way
}

type (
	codeMsg struct {
		plat core.Platform
		code string
	}
	promptMsg struct {
		plat   core.Platform
		prompt core.Prompt
	}
	redrawMsg struct{}
)

// telegramAPI must be said in the introduction, say Telegram's terms.
const telegramAPI = "ZetaChat is an unofficial app. It uses the Telegram API and is part of the Telegram ecosystem."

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

func (m *Model) listenPrompts(p core.Platform, a core.LiveMessenger) tea.Cmd {
	s, ok := a.(core.PromptStreamer)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return nil
		case q := <-s.Prompts():
			return promptMsg{p, q}
		}
	}
}

// needsLink: is p a service that waits for the user to link it?
func (m *Model) needsLink(p core.Platform) bool {
	_, ok := m.plats[p].(core.Linker)
	return ok && isNotLinked(m.conn[p].err)
}

func (m *Model) showLink(p core.Platform) tea.Cmd {
	m.closeChat()
	m.home, m.plat = false, p
	m.link, m.toastUntil = &linkView{plat: p}, time.Time{} // its keys go where the message was
	if m.plats[p] == nil {
		m.link.setup = m.canSetUp(p)
		if p == core.PlatformLocal && m.link.setup {
			name := m.set.LocalName
			if name == "" {
				name = m.opt.LocalName
			}
			m.link.keys[0].set(name)
		}
		m.link.off = !m.link.setup
		return nil
	}
	if p.Base() == core.PlatformDiscord { // only another token helps
		m.link.setup = true
		if err := m.conn[p].err; isNotLinked(err) && err != core.ErrNeedsLink {
			m.link.err = plain(err)
		}
		return nil
	}
	return m.startLink()
}

// canSetUp: does p need something typed in before it can exist?
func (m *Model) canSetUp(p core.Platform) bool {
	switch p.Base() {
	case core.PlatformTelegram:
		return m.opt.NewTelegram != nil
	case core.PlatformDiscord:
		return m.opt.NewDiscord != nil
	case core.PlatformLocal:
		return m.canTurnLocalOn()
	}
	return false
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
		v.err = "The code could not be drawn: " + plain(err)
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
		switch v.plat.Base() {
		case core.PlatformWhatsApp:
			m.say(false, "WhatsApp is linked. Your chats are on their way from your phone")
		case core.PlatformDiscord:
			m.say(false, "The Discord bot is connected. It sees only its servers and what people write to it")
		default:
			m.say(false, "%s is linked", platformTitle(v.plat))
		}
	case v.plat.Base() == core.PlatformDiscord && isNotLinked(st.err):
		*v = linkView{plat: v.plat, setup: true, err: plain(st.err)}
	case st.err != nil && !isNotLinked(st.err):
		v.err, v.grid, v.scanned, v.prompt, v.busy = plain(st.err), nil, false, nil, false
	}
}

func (v *linkView) hints() []hint {
	esc := hint{"esc", "back"}
	switch {
	case v.off:
		return []hint{esc}
	case v.setup && v.plat == core.PlatformLocal:
		return []hint{{"enter", "switch on"}, esc}
	case v.setup && v.plat.Base() == core.PlatformDiscord:
		return []hint{{"enter", "connect"}, esc}
	case v.setup:
		return []hint{{"enter", "next"}, {"tab", "other field"}, esc}
	case v.prompt != nil && v.prompt.Kind != core.PromptPhone:
		return []hint{{"enter", "send"}, {"esc", "start over"}}
	case v.prompt != nil:
		return []hint{{"enter", "send"}, esc}
	case v.plat.Base() == core.PlatformDiscord:
		return []hint{{"r", "try again"}, {"k", "another token"}, esc}
	case v.plat.Base() == core.PlatformTelegram:
		return []hint{{"r", "try again"}, {"k", "change the API ID"}, esc}
	}
	return []hint{{"r", "try again"}, esc}
}

func (m *Model) linkKey(k tea.KeyMsg, s string) tea.Cmd {
	v := m.link
	switch {
	case v.setup:
		return m.setupKey(k, s)
	case v.prompt != nil:
		return m.answerKey(k, s)
	}
	switch s {
	case "esc", "left", "h":
		m.goHome()
	case "r":
		if !v.off {
			return m.startLink()
		}
	case "k":
		if m.canSetUp(v.plat) {
			m.leaveLink()
			m.link = &linkView{plat: v.plat, setup: true}
			if c := m.opt.Config; c != nil && c.AppID != 0 && v.plat.Base() == core.PlatformTelegram {
				m.link.keys[0].set(strconv.Itoa(c.AppID))
			}
		}
	}
	return nil
}

// typeInto edits a one-line field.
func typeInto(e *editor, k tea.KeyMsg, s string) {
	switch s {
	case "left":
		e.left()
	case "right":
		e.right()
	case "home", "ctrl+a":
		e.home()
	case "end", "ctrl+e":
		e.end()
	case "backspace":
		e.backspace()
	case "delete":
		e.del()
	case "ctrl+u":
		e.set("")
	default:
		if (k.Type == tea.KeyRunes || k.Type == tea.KeySpace) && !k.Alt {
			e.insert(strings.NewReplacer("\n", "", "\r", "").Replace(string(k.Runes)))
		}
	}
}

func (m *Model) setupKey(k tea.KeyMsg, s string) tea.Cmd {
	v := m.link
	disc := v.plat.Base() == core.PlatformDiscord
	switch s {
	case "esc":
		m.goHome()
	case "enter":
		if v.plat == core.PlatformLocal {
			return m.turnLocalOn()
		}
		if disc {
			token, err := config.CheckDiscord(v.keys[0].text)
			if err != nil {
				v.err = plain(err)
				return nil
			}
			return m.useDiscord(token)
		}
		return m.telegramKeys()
	case "up", "down", "tab", "shift+tab":
		if v.plat.Base() == core.PlatformTelegram {
			v.field = 1 - v.field
		}
	default:
		v.err = ""
		typeInto(&v.keys[v.field], k, s)
	}
	return nil
}

func (m *Model) telegramKeys() tea.Cmd {
	v := m.link
	if v.field == 0 && v.keys[1].text == "" {
		v.field = 1
		return nil
	}
	id, hash := strings.TrimSpace(v.keys[0].text), strings.ToLower(strings.TrimSpace(v.keys[1].text))
	if err := config.CheckTelegram(id, hash); err != nil {
		v.err = plain(err)
		return nil
	}
	n, _ := strconv.Atoi(id)
	return m.useTelegram(n, hash)
}

// useTelegram puts a Telegram service with these keys in place and starts to
// sign in.
func (m *Model) useTelegram(id int, hash string) tea.Cmd {
	if c := m.opt.Config; c != nil {
		if err := c.SaveTelegram(id, hash); err != nil {
			m.link.err = "The keys could not be saved: " + plain(err)
			return nil
		}
	}
	return m.use(core.PlatformTelegram, m.opt.NewTelegram(id, hash))
}

func (m *Model) useDiscord(token string) tea.Cmd {
	if c := m.opt.Config; c != nil {
		if err := c.SaveDiscord(token); err != nil {
			m.link.err = "The token could not be saved: " + plain(err)
			return nil
		}
	}
	return m.use(core.PlatformDiscord, m.opt.NewDiscord(token))
}

// use puts a new service in the place of p and connects it.
func (m *Model) use(p core.Platform, a core.LiveMessenger) tea.Cmd {
	cmds := m.put(p, a)
	m.link = &linkView{plat: p}
	return tea.Batch(append(cmds, m.startLink())...)
}

func (m *Model) put(p core.Platform, a core.LiveMessenger) []tea.Cmd {
	if old := m.plats[p]; old != nil {
		m.job(func() { _ = old.Close() }) // it must let go of the session file first
	}
	m.plats[p], m.conn[p] = a, connState{}
	send := map[core.Platform]outbox.Sender{p: m.sender(a)}
	for q, s := range m.worker.Send {
		if q != p {
			send[q] = s
		}
	}
	m.worker = &outbox.Worker{Store: m.store, Send: send} // a new one: the old may be at work
	m.job(func() { a.Connect(m.ctx) })
	return m.listenTo(p, a)
}

func (m *Model) onPrompt(q promptMsg) {
	v := m.link
	if v == nil || v.plat != q.plat || v.setup {
		return
	}
	again := v.prompt == nil && v.busy && q.prompt.Kind == core.PromptPhone && q.prompt.Error != ""
	if !again {
		v.answer.set("") // only a phone number is worth correcting
	}
	v.prompt, v.busy, v.err = &q.prompt, false, ""
}

func (m *Model) answerKey(k tea.KeyMsg, s string) tea.Cmd {
	v := m.link
	switch s {
	case "esc":
		if v.prompt.Kind == core.PromptPhone {
			m.goHome()
			return nil
		}
		return m.startLink()
	case "enter":
		if strings.TrimSpace(v.answer.text) == "" && v.prompt.Kind != core.PromptCode {
			return nil // an empty code asks for another way to get it
		}
		v.prompt.Reply <- v.answer.text
		v.prompt, v.busy, v.since = nil, true, m.now()
		return redrawIn(slowLink)
	}
	typeInto(&v.answer, k, s)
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
	tele, disc := v.plat.Base() == core.PlatformTelegram, v.plat.Base() == core.PlatformDiscord
	switch {
	case v.off:
	case v.err != "":
		status, style = st(v.err, t.Bad)
	case v.scanned:
		status, style = st("Scanned. Finishing up with your phone…", t.Good)
	case expired:
		status, style = st("That code ran out. A new one should come by itself.", t.Warn)
	case v.grid != nil:
		status, style = st("The code renews itself, so take your time.", t.Good)
	case v.setup:
	case v.prompt != nil:
		status, style = st(v.prompt.Error, t.Bad)
	case m.now().Sub(v.since) >= slowLink:
		status, style = st(name+" has not answered yet. Check your internet connection.", t.Warn)
	case v.busy:
		status, style = st("Checking…", t.Muted)
	case tele:
		status, style = st("Connecting to Telegram…", t.Muted)
	case disc:
		status, style = st("Connecting to Discord…", t.Muted)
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

	title, steps := "Link "+name, []string{
		"1  Open " + name + " on your phone",
		"2  Go to Settings, or the ⋮ menu, then Linked devices",
		"3  Tap Link a device and point the phone at the code",
	}
	switch {
	case v.off && (tele || disc):
		title, steps = name+" is not set up", []string{"Start ZetaChat again without --demo to link " + name + "."}
	case v.off:
		k := strings.ToUpper(name) + "_ENABLED"
		title, steps = name+" is turned off", []string{"The setting " + k + "=0 turns it off. It is in the file .env, next to ZetaChat or in the folder .zetachat. Remove it and start ZetaChat again."}
	case v.setup && v.plat == core.PlatformLocal:
		title, steps = "Local is off", []string{
			"Local finds people with ZetaChat on the same Wi-Fi or hotspot, without internet and without an account.",
			"While it is on, everybody on that network can see this name, and that you use ZetaChat. So think twice in a café or a hotel.",
		}
	case v.setup && disc:
		title, steps = "Set up a Discord bot", []string{
			"Discord allows only bots here, not your own account: a bot sees the servers it is added to and what people write to it, never your friends or your own direct messages.",
			"1  Open https://discord.com/developers/applications, press New Application",
			"2  On its page Bot, switch on Message Content, Server Members and Presence",
			"3  Press Reset Token there and paste the token here. It stays on this computer",
		}
	case disc:
		title, steps = "Discord bot", []string{"Checking the token with Discord."}
	case v.setup:
		title, steps = "Set up Telegram", []string{
			"1  Open https://my.telegram.org/apps and sign in",
			"2  Create an app there; any name will do. Copy its two values here",
		}
	case tele:
		steps = []string{"Sign in with your phone number. Telegram sends you a code."}
	}
	in := left.inset(3, 1)
	switch t.Border {
	case BorderNone:
		c.fill(left, t.Surface)
	case BorderLine:
		c.hline(left.X, left.Y, left.W, "─", fg(t.Faint))
	default:
		c.box(left, fg(t.Faint), "", Style{})
	}
	c.within(in, func() {
		x, y := in.X, in.Y
		if in.H >= 20 {
			c.logo(x, y, v.plat, logoLarge, t)
			y += 7
		} else if in.W >= 70 {
			c.logo(x, y, v.plat, logoMid, t)
			x += 11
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
			if v.plat.Base() == core.PlatformTelegram {
				para(telegramAPI, fg(t.Muted))
				if in.H >= 20 {
					y++
				}
			}
		}
		if in.H >= 8 {
			for _, s := range steps {
				para(s, fg(t.Text))
			}
			y++
		}
		field := func(label, hint string, e editor, i int, on, secret bool) {
			c.textIn(x, y, w, label, fg(t.Muted))
			fw := min(w, 46)
			box := Rect{x, y + 1, fw, 1}
			c.fill(box, t.Raised)
			c.zone(Rect{x, y, fw, 2}, "field", i)
			s, cur := e.text, e.cur
			if secret {
				cur = 3 * len([]rune(s[:cur]))
				s = strings.Repeat("•", len([]rune(s)))
			}
			for width(s[:cur]) > fw-2 {
				f := editor{s, 0}
				f.right()
				s, cur = s[f.cur:], cur-f.cur
			}
			c.textIn(x+1, y+1, fw-1, s, Style{FG: t.Text, BG: t.Raised})
			if on {
				f := editor{s, cur}
				under := " "
				if n := f.after(); n > cur {
					under = s[cur:n]
				}
				c.text(x+1+width(s[:cur]), y+1, under, Style{FG: t.OnAccent, BG: t.Accent, Mark: true})
			}
			y += 2
			if hint != "" {
				para(hint, fg(t.Muted))
			}
		}
		if v.setup && v.plat == core.PlatformLocal {
			field("Name that others see", "", v.keys[0], 0, true, false)
		} else if v.setup && disc {
			field("Bot token", "", v.keys[0], 0, true, true)
		} else if v.setup {
			field("API ID", "", v.keys[0], 0, v.field == 0, false)
			field("API hash", "", v.keys[1], 1, v.field == 1, false)
		}
		if q := v.prompt; q != nil {
			label := map[core.PromptKind]string{core.PromptPhone: "Phone number", core.PromptCode: "Code", core.PromptPassword: "Password"}[q.Kind]
			field(label, q.Hint, v.answer, 0, true, q.Kind == core.PromptPassword)
		}
		para(status, style)
	})
}
