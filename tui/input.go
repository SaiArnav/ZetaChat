package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
	"github.com/SaiArnav/ZetaChat/storage"
)

type itemT = storage.OutboxItem

func trimMessage(s string) string { return strings.TrimSpace(s) }

func (m *Model) quit() {
	m.saveDraft()
	m.dropRecording()
	m.quitting = true
	m.stop()
}

func (m *Model) onKey(k tea.KeyMsg) tea.Cmd {
	s := k.String()
	if m.is(s, "quit") {
		m.quit()
		return nil
	}
	if m.view != nil && m.pop == nil {
		return m.viewKey(s)
	}
	if m.rec != nil {
		return m.recKey(s)
	}
	if m.is(s, "home") {
		m.closePopup()
		m.pop = nil // a page of the settings leaves to the one before
		m.goHome()
		return nil
	}
	if m.pop != nil {
		return m.popKey(k, s)
	}
	if m.link == nil && !m.finding && (m.focus != focusComposer || m.home || len(s) > 1) {
		switch {
		case m.is(s, "commands"):
			return m.openCommands()
		case m.is(s, "search"):
			return m.openSearch()
		case m.is(s, "settings"):
			return m.openSettings()
		case m.is(s, "help"):
			return m.openHelp()
		case m.is(s, "update"):
			return m.openNewer()
		case m.is(s, "chats"):
			m.shutList()
			return nil
		case m.is(s, "details"):
			m.shutInfo()
			return nil
		}
	}
	if m.link != nil {
		return m.linkKey(k, s)
	}
	if m.home {
		return m.homeKey(s)
	}
	switch m.focus {
	case focusComposer:
		return m.composerKey(k, s)
	case focusMessages:
		return m.messageKey(s)
	}
	return m.listKey(k, s)
}

func (m *Model) goHome() {
	m.leaveLink()
	m.closeChat()
	m.home, m.finding, m.listQuery = true, false, ""
}

// shut: the chats come back while one is being chosen.
func (m *Model) shut() panes {
	return panes{list: m.set.Panes.ListShut && m.open != nil && m.focus != focusList, info: m.set.Panes.InfoShut}
}

func (m *Model) shutList() {
	if m.open == nil || shapeFor(m.w) == Single {
		m.say(false, "This hides the list beside an open chat, in a window of 100 columns or more")
		return
	}
	m.set.Panes.ListShut = !m.shut().list
	if m.set.Panes.ListShut && m.focus == focusList {
		m.focus = focusComposer
	}
	m.saveSettings()
}

func (m *Model) shutInfo() {
	switch g := m.regions(); {
	case m.open == nil:
		m.say(false, "Open a chat first: the details belong to it")
		return
	case g.infoBox.W > 0:
		m.set.Panes.InfoShut = true
	case !m.roomForInfo():
		m.say(false, "No room for the details. Hide the chats with %s or make the window wider", m.key("chats"))
		return
	default:
		m.set.Panes.InfoShut = false
	}
	m.saveSettings()
}

func (m *Model) roomForInfo() bool {
	s := m.shut()
	s.info = false
	return layout(m.w, m.h, 1, m.open != nil, s).infoBox.W > 0
}

func (m *Model) homeKey(s string) tea.Cmd {
	n := len(platformsInOrder)
	cols, _ := homeCards(m.w, m.h-2)
	switch s {
	case "left", "h", "shift+tab":
		m.card = (m.card + n - 1) % n
	case "right", "l", "tab":
		m.card = (m.card + 1) % n
	case "up", "k":
		m.card = (m.card + n - cols%n) % n
	case "down", "j":
		m.card = (m.card + cols) % n
	case "enter", " ":
		return m.openPlatform(m.card)
	case "1", "2", "3", "4", "5":
		return m.openPlatform(int(s[0] - '1'))
	case "q":
		m.quit()
	default:
		if m.is(s, "rescan") {
			return m.rescan()
		}
	}
	return nil
}

func (m *Model) openPlatform(i int) tea.Cmd {
	if i < 0 || i >= len(platformsInOrder) {
		return nil
	}
	m.leaveLink()
	m.card, m.plat = i, platformsInOrder[i]
	if m.needsLink(m.plat) || m.plat != core.PlatformAll && m.plats[m.plat] == nil {
		return m.showLink(m.plat)
	}
	m.home, m.focus, m.listTop, m.follow = false, focusList, 0, true
	if l := m.visibleChats(); len(l) > 0 {
		m.sel = m.keyOf(l[0])
	}
	return nil
}

func (m *Model) moveSel(d int) {
	l := m.visibleChats()
	if len(l) == 0 {
		return
	}
	m.sel = m.keyOf(l[max(0, min(len(l)-1, m.selIndex(l)+d))])
	m.follow = true
}

func (m *Model) openSel() tea.Cmd {
	if l := m.visibleChats(); len(l) > 0 {
		return m.openChat(m.keyOf(l[m.selIndex(l)]))
	}
	return nil
}

func (m *Model) listKey(k tea.KeyMsg, s string) tea.Cmd {
	if m.finding {
		switch s {
		case "esc":
			m.finding, m.listQuery = false, ""
		case "enter":
			m.finding = false
			return m.openSel()
		case "backspace":
			e := editor{m.listQuery, len(m.listQuery)}
			e.backspace()
			m.listQuery = e.text
		case "up":
			m.moveSel(-1)
		case "down":
			m.moveSel(1)
		default:
			if k.Type == tea.KeyRunes || k.Type == tea.KeySpace {
				m.listQuery += string(k.Runes)
			}
		}
		return nil
	}
	switch s {
	case "up", "k":
		m.moveSel(-1)
	case "down", "j":
		m.moveSel(1)
	case "pgup":
		m.moveSel(-8)
	case "pgdown":
		m.moveSel(8)
	case "home", "g":
		m.moveSel(-1 << 20)
	case "end", "G":
		m.moveSel(1 << 20)
	case "enter", "right", "l":
		return m.openSel()
	case "1", "2", "3", "4", "5":
		return m.openPlatform(int(s[0] - '1'))
	case "esc", "left", "h":
		switch {
		case m.listQuery != "":
			m.listQuery = ""
		case m.open != nil:
			m.focus = focusComposer
		default:
			m.goHome()
		}
	case "q":
		m.quit()
	default:
		switch {
		case m.is(s, "switch"):
			if m.open != nil {
				m.focus = focusComposer
			}
		case m.is(s, "filter"):
			m.setView(m.nextView())
		case m.is(s, "find"):
			m.finding = true
		case m.is(s, "rescan"):
			return m.rescan()
		case m.is(s, "face"):
			if l := m.visibleChats(); len(l) > 0 {
				return m.showFace(m.faceOf(l[max(0, m.selIndex(l))]))
			}
		}
	}
	return nil
}

func (m *Model) rescan() tea.Cmd {
	if p := m.plat; !m.home && m.plats[p] != nil && m.conn[p].known && !m.conn[p].on {
		if _, ok := m.plats[p].(core.Reconnector); ok {
			return m.reconnect(p)
		}
	}
	r, ok := m.plats[core.PlatformLocal].(core.Refresher)
	if !ok {
		return nil
	}
	m.say(false, "Looking for people nearby…")
	return tea.Sequence(func() tea.Msg { r.Refresh(); return nil }, m.loadChats(core.PlatformLocal))
}

func (m *Model) composerKey(k tea.KeyMsg, s string) tea.Cmd {
	cv, e := m.open, &m.edit
	if cv == nil {
		m.focus = focusList
		return nil
	}
	if k.Paste {
		if f := media.CleanPath(string(k.Runes)); f != "" { // a file dropped on the window
			m.attach(f)
			return nil
		}
		e.insert(string(k.Runes))
		return m.typed()
	}
	if code, found := m.codes(); len(found) > 0 && s == "tab" {
		m.putEmoji(code, found[0])
		return m.typed()
	}
	switch s {
	case "enter":
		return m.send()
	case "esc":
		switch {
		case m.editing != nil:
			m.dropEdit()
		case m.replyTo != nil:
			m.replyTo = nil
		case m.attached != "":
			m.attached = ""
		default:
			m.closeChat()
		}
	case "up":
		if !e.vertical(-1, m.composerWidth()) {
			m.pick(len(cv.msgs) - 1)
		}
	case "down":
		e.vertical(1, m.composerWidth())
	case "left":
		e.left()
	case "right":
		e.right()
	case "ctrl+left", "alt+left", "alt+b":
		e.wordLeft()
	case "ctrl+right", "alt+right", "alt+f":
		e.wordRight()
	case "home", "ctrl+a":
		e.home()
	case "end", "ctrl+e":
		e.end()
	case "backspace":
		e.backspace()
		return m.typed()
	case "delete", "ctrl+d":
		e.del()
		return m.typed()
	case "ctrl+w", "alt+backspace", "ctrl+h":
		e.backWord()
		return m.typed()
	case "ctrl+u":
		e.killLine()
		return m.typed()
	default:
		switch {
		case m.is(s, "attach"):
			return m.openFiles()
		case m.is(s, "record"):
			return m.startRecording()
		case m.is(s, "emoji"):
			return m.insertEmoji()
		case m.is(s, "newline"):
			e.insert("\n")
			return m.typed()
		case m.is(s, "switch"):
			m.focus = focusList
		case m.is(s, "older"):
			return m.scroll(m.pageRows())
		case m.is(s, "newer"):
			return m.scroll(-m.pageRows())
		case (k.Type == tea.KeyRunes || k.Type == tea.KeySpace) && !k.Alt:
			e.insert(string(k.Runes))
			m.closeCode()
			return m.typed()
		}
	}
	return nil
}

func (m *Model) typed() tea.Cmd {
	m.pet.event(petTyping, "", m.now())
	m.charge()
	m.typedAt = m.now()
	tell := m.sendTyping(m.edit.text != "")
	if m.draftDue {
		return tell
	}
	m.draftDue = true
	return tea.Batch(tell, draftIn(draftPause))
}

// What is typed is stored at the first pause, for a window that gets closed.
const draftPause = time.Second

type draftMsg struct{}

func draftIn(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return draftMsg{} })
}

func (m *Model) onDraft() tea.Cmd {
	if left := draftPause - m.now().Sub(m.typedAt); left > 0 {
		return draftIn(left)
	}
	m.draftDue = false
	m.saveDraft()
	return nil
}

func (m *Model) pageRows() int { return max(3, m.h/2) }

// scroll moves the transcript; past the top it loads older messages.
func (m *Model) scroll(d int) tea.Cmd {
	cv := m.open
	if cv == nil {
		return nil
	}
	if d > 0 && cv.atTop && len(cv.msgs) >= cv.limit {
		cv.limit += 100
		m.reload()
	}
	cv.scroll = max(0, cv.scroll+d)
	if d > 0 {
		return m.readOlder()
	}
	return nil
}

func (m *Model) pick(i int) {
	cv := m.open
	if cv == nil || len(cv.msgs) == 0 {
		return
	}
	if i < 0 && len(cv.msgs) >= cv.limit {
		cv.limit += 100
		n := len(cv.msgs)
		m.reload()
		i += len(cv.msgs) - n
	}
	cv.picked, cv.reveal = max(0, i), true
	m.focus = focusMessages
	if i >= len(cv.msgs) {
		cv.picked, cv.scroll, m.focus = -1, 0, focusComposer
	}
}

func (m *Model) messageKey(s string) tea.Cmd {
	cv := m.open
	if cv == nil || cv.picked < 0 || cv.picked >= len(cv.msgs) {
		m.focus = focusComposer
		return nil
	}
	switch s {
	case "up", "k":
		m.pick(cv.picked - 1)
		return m.readOlder()
	case m.key("older"):
		return m.scroll(m.pageRows())
	case m.key("newer"):
		return m.scroll(-m.pageRows())
	case "down", "j":
		m.pick(cv.picked + 1)
	case "esc", "i":
		cv.picked, m.focus = -1, focusComposer
	case "enter", " ":
		return m.openActions()
	default:
		if m.is(s, "switch") {
			m.unpick()
			return nil
		}
		cmd, _ := m.actionKey(s)
		return cmd
	}
	return nil
}

func (m *Model) onMouse(e tea.MouseMsg) tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	wheel := 0
	switch e.Button {
	case tea.MouseButtonWheelUp:
		wheel = 1
	case tea.MouseButtonWheelDown:
		wheel = -1
	case tea.MouseButtonLeft:
		if e.Action != tea.MouseActionPress {
			return nil
		}
	default:
		return nil
	}
	if wheel != 0 && m.pop != nil {
		if !m.pop.grid {
			m.pop.move(-wheel)
		} else if wheel > 0 {
			m.pop.gridKey("up")
		} else {
			m.pop.gridKey("down")
		}
		return nil
	}
	if wheel != 0 {
		g := m.regions()
		switch {
		case m.home, m.link != nil, m.view != nil:
		case g.listBox.in(e.X, e.Y):
			m.listTop = max(0, m.listTop-wheel)
		default:
			return m.scroll(3 * wheel)
		}
		return nil
	}
	z, ok := m.canvas.hit(e.X, e.Y)
	if !ok {
		return nil
	}
	return m.click(z)
}

func (m *Model) click(z Zone) tea.Cmd {
	switch z.ID {
	case "shut":
		m.view = nil
		m.closePopup()
	case "choice":
		return m.choose(z.Arg)
	case "tab":
		if m.pop != nil {
			m.pop.toTab(z.Arg)
		}
	case "pet":
		m.pet.event(petPoke, m.petCry(), m.now())
	case "card":
		return m.openPlatform(z.Arg)
	case "recent":
		if v := m.homeView(); z.Arg < len(v.recent) {
			m.plat = core.PlatformAll
			return m.openChat(m.keyOf(v.recent[z.Arg].chat))
		}
	case "plat":
		if m.open != nil && shapeFor(m.w) == Single {
			m.closeChat()
		}
		open := m.open
		cmd := m.openPlatform(z.Arg)
		if open != nil {
			m.focus = focusComposer
		}
		return cmd
	case "filter":
		if z.Arg > 2 {
			return m.openViews()
		}
		m.setView(m.views()[z.Arg])
	case "chat":
		if l := m.visibleChats(); z.Arg < len(l) {
			return m.openChat(m.keyOf(l[z.Arg]))
		}
	case "face":
		if l := m.visibleChats(); z.Arg < len(l) {
			return m.showFace(m.faceOf(l[z.Arg]))
		}
	case "headface":
		if m.open != nil {
			return m.showFace(m.faceOf(m.open.chat))
		}
	case "msg":
		if m.open != nil && m.open.picked == z.Arg {
			return m.openActions()
		}
		if m.open != nil {
			m.pick(z.Arg)
			m.open.reveal = false
		}
	case "ad":
		return m.openAd()
	case "safety":
		if m.open != nil {
			return m.openSafety(m.open.chat)
		}
	case "offer":
		if m.open != nil && z.Arg < len(m.open.offers) {
			return m.openOffer(m.open.offers[z.Arg])
		}
	case "compose":
		if m.open != nil {
			m.open.picked, m.focus = -1, focusComposer
		}
	case "back":
		if m.open != nil {
			m.closeChat()
		} else {
			m.goHome()
		}
	case "home":
		m.goHome()
	case "chats":
		m.shutList()
	case "details":
		m.shutInfo()
	case "field":
		if m.link != nil {
			m.link.field = z.Arg
		}
	}
	return nil
}

func (m *Model) rescanHint() string {
	if st := m.conn[m.plat]; m.plats[m.plat] != nil && st.known && !st.on {
		return "connect again"
	}
	return "rescan nearby"
}
