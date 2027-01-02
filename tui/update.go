package tui

import (
	"errors"
	"log"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

func (m *Model) Init() tea.Cmd {
	if !m.set.Welcomed {
		m.welcome()
	}
	cmds := m.listenAll()
	for _, a := range m.plats {
		a := a
		cmds = append(cmds, func() tea.Msg { a.Connect(m.ctx); return nil })
	}
	return tea.Batch(append(cmds, heartbeat(), m.dropExpired(), m.listenPics(), m.animate(), m.lookForNewer())...)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	until := m.toastUntil
	told := m.tellAd()
	cmd := m.update(msg)
	if told != nil {
		cmd = tea.Batch(told, cmd)
	}
	if m.quitting {
		return m, tea.Quit
	}
	if d := m.toastUntil.Sub(m.now()); d > 0 && m.toastUntil != until {
		cmd = tea.Batch(cmd, later(d+50*time.Millisecond, lookMsg{}))
	}
	return m, tea.Batch(cmd, m.animate(), m.title())
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h, m.follow = msg.Width, msg.Height, true
		m.opt.Screen.Resized()
		m.opt.Screen.Redraw() // the terminal has cut or moved what it showed
	case picMsg:
		return m.listenPics()
	case tea.FocusMsg:
		m.opt.Screen.Redraw() // another program may have written here meanwhile
		m.focused, m.pet.focused = true, true
		return tea.Batch(m.markRead(), m.here(true))
	case tea.BlurMsg:
		m.focused, m.pet.focused = false, false
		return m.here(false)
	case tickMsg:
		if msg.gen == m.tickGen {
			m.tickAt = time.Time{}
			m.tick()
		}
	case heartbeatMsg:
		m.freshLast()
		if now := m.now(); now.Sub(m.facesTried) > 5*time.Minute {
			m.facesTried = now
			m.faces.retry()
			m.faceNews.retry()
		}
		if m.waiting() > 0 {
			return tea.Batch(heartbeat(), m.dropExpired(), m.lookForNewer(), m.deliver())
		}
		return tea.Batch(heartbeat(), m.dropExpired(), m.lookForNewer())
	case expiredMsg:
		m.freshLast()
		m.reload()
	case adMsg:
		if m.open != nil && msg.key == m.openKey() {
			if cv := m.open; cv.ad == nil || msg.ad == nil || cv.ad.ID != msg.ad.ID {
				cv.adShown, cv.adTold = false, false
			}
			m.open.ad = msg.ad
		}
	case tea.KeyMsg:
		m.touch()
		return m.onKey(msg)
	case tea.MouseMsg:
		if msg.Button != tea.MouseButtonNone {
			m.touch()
		}
		return m.onMouse(msg)

	case incomingMsg:
		if m.plats[msg.plat] == nil { // turned off meanwhile
			return nil
		}
		again := m.listen(msg.plat, m.plats[msg.plat])
		return tea.Batch(again, m.onIncoming(msg))
	case eventMsg:
		if m.plats[msg.plat] == nil {
			return nil
		}
		again := m.listenEvents(msg.plat, m.plats[msg.plat])
		return tea.Batch(again, m.onEvent(msg.plat, msg.ev))
	case presenceMsg:
		if m.plats[msg.plat] == nil {
			return nil
		}
		again := m.listenPresence(msg.plat, m.plats[msg.plat])
		m.onPresence(msg.ev)
		if msg.ev.Online { // someone we have messages for is back
			return tea.Batch(again, m.wake(msg.plat, msg.ev.Chat.ID))
		}
		return again
	case chatsMsg:
		if msg.err != nil {
			m.say(true, "%s: the chats could not be loaded", platformTitle(msg.plat))
			return nil
		}
		m.putChats(msg.chats...)
		m.reload()
	case historyMsg:
		if msg.key == m.openKey() {
			m.reload()
			if m.open.newShort > 0 {
				m.open.findNew()
			}
			if len(m.open.msgs) < shortChat {
				return tea.Batch(m.markRead(), m.readOlder())
			}
			return m.markRead()
		}
	case foldersMsg:
		m.folders[msg.plat] = msg.folders
	case olderMsg:
		return m.onOlder(msg)
	case aroundMsg:
		return m.onAround(msg)
	case codeMsg:
		return tea.Batch(m.listenCodes(msg.plat, m.plats[msg.plat]), m.onCode(msg))
	case promptMsg:
		m.onPrompt(msg)
		return m.listenPrompts(msg.plat, m.plats[msg.plat])
	case foundMsg:
		m.onFound(msg)
	case draftMsg:
		return m.onDraft()
	case unlinkedMsg:
		m.onUnlinked(msg)
	case transferMsg:
		return m.onTransfers()
	case fetchMsg:
		return m.onFetched(msg)
	case mediaMsg:
		return m.onMedia(msg)
	case recEndMsg:
		return m.onRecorded(msg)
	case redrawMsg:
		if m.rec != nil {
			return redrawIn(time.Second)
		}
	case reactionsMsg:
		if msg.err != nil {
			if m.pop == msg.to.pop {
				m.pop = nil
			}
			return func() tea.Msg { return errMsg{"The list of reactions did not arrive. Try again", msg.err} }
		}
		msg.to.waiting, msg.to.allowed, msg.to.note = false, msg.allowed, msg.note
	case gettingMsg:
		return msg()
	case laterMsg:
		return msg()
	case noteMsg:
		m.say(false, "%s", msg.s)
		if msg.key == m.openKey() {
			m.reload()
		}
	case eventAppliedMsg:
		if c := m.chat(chatKey{Platform: msg.ev.Platform, ChatID: msg.ev.ChatID}); c != nil && c.LastMessage != nil {
			msg.ev.Apply(c.LastMessage)
		}
		m.reload()
	case groupMsg:
		m.groups[msg.key] = msg.info
	case connMsg:
		return m.onConn(msg)
	case sentMsg:
		m.onSent(msg)
	case errMsg:
		log.Printf("shown to the user: %s", logText(msg.err))
		m.say(true, "%s: %v", msg.what, msg.err)
	}
	return nil
}

// putChats adds or replaces chats by platform and ID.
// freshLast puts the message before it in place of a last one whose time is up.
func (m *Model) freshLast() {
	for i := range m.chats {
		c := &m.chats[i]
		if c.LastMessage == nil || !c.LastMessage.Gone(m.now()) {
			continue
		}
		c.LastMessage = nil
		if ms, err := m.store.RecentMessages(c.Platform, c.ID, 1); err == nil && len(ms) == 1 && !ms[0].Gone(m.now()) {
			c.LastMessage = &ms[0]
		}
	}
}

func (m *Model) putChats(cs ...core.Chat) {
	for _, c := range cs {
		if old := m.chat(m.keyOf(c)); old != nil {
			if c.LastMessage == nil || old.LastMessage != nil && old.LastMessage.Timestamp.After(c.LastMessage.Timestamp) {
				c.LastMessage = old.LastMessage
			}
			if c.Name == "" {
				c.Name = old.Name
			}
			*old = c
		} else {
			m.chats = append(m.chats, c)
		}
	}
	m.follow = true
}

func (m *Model) onIncoming(in incomingMsg) tea.Cmd {
	msg := in.m
	k := chatKey{Platform: msg.Platform, ChatID: msg.ChatID}
	if in.chat != nil {
		m.putChats(*in.chat)
	} else if c := m.chat(k); c != nil {
		c.LastMessage, c.UpdatedAt = &msg, msg.Timestamp
		if !msg.Out {
			c.UnreadCount++
		}
	} else {
		return m.loadChats(in.plat)
	}
	if t := m.typing[k]; t != nil {
		delete(t, msg.Sender.DisplayName)
	}
	c := m.chat(k)
	if c == nil {
		return m.loadChats(in.plat)
	}
	note := m.notify(msg, c)
	if !msg.Out && !c.Muted(m.now()) && !c.Archived {
		n := 1
		if m.openKey() != k || !m.focused {
			n = max(1, c.UnreadCount)
		}
		m.pet.event(petMessage, countText(n)+" new", m.now())
	}
	if m.openKey() == k {
		if m.open.scroll > 0 {
			m.open.limit++ // or the oldest one goes, which may be the one being read
		}
		m.reload()
		return tea.Batch(note, m.markRead())
	}
	return note
}

func (m *Model) onPresence(ev core.PresenceEvent) {
	m.peers = ev.PeerCount
	k := m.keyOf(ev.Chat)
	if k.Platform == "" {
		k.Platform = ev.Platform
	}
	was := m.online[k].On
	m.online[k] = core.Event{Kind: core.EventPresence, On: ev.Online, At: m.now()}
	if ev.Chat.ID == "" {
		return
	}
	ev.Chat.Platform = k.Platform
	m.putChats(ev.Chat)
	if !ev.Online {
		m.dropPassers()
	}
	if ev.Online && !was {
		m.pet.event(petPeer, cut(ev.Chat.Name, 12)+" is nearby", m.now())
	}
}

// dropPassers takes people out of the list who left and with whom nothing was
// written.
func (m *Model) dropPassers() {
	n := len(m.chats)
	m.chats = slices.DeleteFunc(m.chats, func(c core.Chat) bool {
		k := m.keyOf(c)
		_, draft := m.drafts[k]
		return c.Passing() && !m.online[k].On && !draft && m.openKey() != k &&
			!slices.ContainsFunc(m.queue, func(it storage.OutboxItem) bool { return it.Platform == c.Platform && it.ChatID == c.ID }) &&
			!slices.ContainsFunc(m.allOffers(), func(o core.Offer) bool { return o.ChatID == c.ID })
	})
	m.follow = m.follow || n != len(m.chats)
}

func (m *Model) onEvent(p core.Platform, ev core.Event) tea.Cmd {
	k := chatKey{Platform: ev.Platform, ChatID: ev.ChatID}
	switch ev.Kind {
	case core.EventConn:
		st := connState{known: true, on: ev.On, err: ev.Err}
		a := m.plats[p]
		return func() tea.Msg {
			c := connMsg{plat: p, st: st}
			if st.on {
				c.name = a.SelfName()
			}
			return c
		}
	case core.EventAvatar:
		m.newFace(p, ev.ChatID)
	case core.EventTyping:
		if m.typing[k] == nil {
			m.typing[k] = map[string]time.Time{}
		}
		if ev.On {
			m.typing[k][ev.User.DisplayName] = m.now().Add(8 * time.Second)
			return later(8*time.Second+50*time.Millisecond, lookMsg{})
		}
		delete(m.typing[k], ev.User.DisplayName)
	case core.EventPresence:
		m.online[k] = ev
	case core.EventChat:
		if ev.Chat != nil {
			m.putChats(*ev.Chat)
			m.reload()
		}
	case core.EventOffer:
		if ev.Chat != nil && ev.Offer != nil {
			ev.Chat.Platform = ev.Platform
			m.putChats(*ev.Chat)
			m.reload()
			if k == m.openKey() {
				m.say(false, "%s. Click it, or %s, to answer", offerText(*ev.Offer), m.key("commands"))
			} else {
				m.say(false, "%s. Open the chat to answer", offerText(*ev.Offer))
			}
		}
	case core.EventReload:
		return m.loadChats(p)
	default:
		if ev.ChatID == "" || k == m.openKey() {
			m.reload()
		}
		if c := m.chat(k); c != nil && c.LastMessage != nil {
			ev.Apply(c.LastMessage)
		}
	}
	return nil
}

func (m *Model) onConn(c connMsg) tea.Cmd {
	was := m.conn[c.plat]
	m.conn[c.plat] = c.st
	if c.st.on {
		m.photos.retry()
		m.faces.retry()
	}
	if c.name != "" {
		m.names[c.plat] = c.name
	}
	m.petOffline()
	switch {
	case m.link != nil && m.link.plat == c.plat:
		m.linkConn(c.st)
	case m.needsLink(c.plat):
		if !m.home && m.open == nil && !m.finding && m.plat == c.plat && (!was.known || len(m.visibleChats()) == 0) {
			return m.showLink(c.plat) // chosen before it was known
		}
		if was.on {
			m.say(true, "%s is no longer linked. Open it from home to link it again", platformTitle(c.plat))
		}
	case c.st.err != nil && !isNotLinked(c.st.err) && (was.err == nil || was.err.Error() != c.st.err.Error()):
		m.say(true, "%s: %v", platformTitle(c.plat), c.st.err)
	}
	if !c.st.on || was.on {
		return nil
	}
	cmds := []tea.Cmd{m.loadChats(c.plat), m.wake(c.plat, ""), m.here(m.focused)}
	if m.open != nil && m.open.chat.Platform == c.plat {
		cmds = append(cmds, m.fetchHistory(m.openKey()), m.watch(m.open.chat))
	}
	return tea.Batch(cmds...)
}

// wake makes waiting messages due now.
func (m *Model) wake(p core.Platform, chatID string) tea.Cmd {
	if !slices.ContainsFunc(m.queue, func(it itemT) bool { return it.Platform == p && (chatID == "" || it.ChatID == chatID) }) {
		return nil
	}
	return tea.Sequence(func() tea.Msg { _ = m.store.WakeOutbox(p, chatID); return nil }, m.deliver())
}

func (m *Model) onSent(s sentMsg) {
	m.delivering = false
	m.sending.clear()
	waited := m.waited
	m.setQueue(s.items, s.err)
	for _, r := range s.results {
		k := chatKey{Platform: r.Item.Platform, ChatID: r.Item.ChatID}
		c := m.chat(k)
		name := "the chat"
		if c != nil {
			name = c.Name
		}
		switch {
		case r.Err == nil:
			if c != nil && c.LastMessage != nil && c.LastMessage.ClientID == r.Item.ID {
				c.LastMessage.Status = core.StatusSent
			}
			if waited[r.Item.ID] {
				m.pet.event(petSent, "sent to "+cut(name, 12)+"!", m.now())
			}
		case r.Permanent:
			m.say(true, "Not sent to %s: %v", name, r.Err)
			if c != nil && c.LastMessage != nil && c.LastMessage.ClientID == r.Item.ID {
				c.LastMessage.Status = core.StatusFailed
			}
		case errors.Is(r.Err, core.ErrOtherVersion):
			m.say(true, "%s has another version of ZetaChat. Your message waits until both have the newest one", name)
		}
	}
	m.reload()
}

func (m *Model) send() tea.Cmd {
	cv := m.open
	text := trimMessage(m.edit.text)
	if cv == nil || text == "" && m.attached == "" {
		return nil
	}
	if m.editing != nil {
		return m.sendEdit(text)
	}
	if m.attached == "" {
		if cmd, ok := m.slash(text); ok {
			m.edit.set("")
			m.saveDraft()
			return cmd
		}
	}
	reply := ""
	if m.replyTo != nil {
		reply = m.replyTo.ID
	}
	it, err := m.store.EnqueueOutbox(cv.chat.Platform, cv.chat.ID, text, m.attached, reply)
	if err != nil {
		m.say(true, "Not sent, your text is still here: %v", err)
		return nil
	}
	m.edit.set("")
	m.attached, m.replyTo = "", nil
	m.saveDraft()
	m.queue = append(m.queue, it)
	if c := m.chat(m.openKey()); c != nil {
		msg := it.Message()
		c.LastMessage, c.UpdatedAt = &msg, it.CreatedAt
	}
	m.reload()
	cv.scroll, cv.newCount = 0, 0
	m.follow = true
	m.release()
	return tea.Batch(m.sendTyping(false), m.deliver())
}

// here tells the services whether someone is at the terminal: while a linked
// device says so, the phone keeps quiet.
func (m *Model) here(on bool) tea.Cmd {
	var cmds []tea.Cmd
	for _, a := range m.plats {
		if s, ok := a.(interface{ SetActive(bool) }); ok {
			cmds = append(cmds, func() tea.Msg { m.job(func() { s.SetActive(on) }); return nil })
		}
	}
	return tea.Batch(cmds...)
}

// notify tells the desktop about a message that nobody is looking at.
func (m *Model) notify(msg core.Message, c *core.Chat) tea.Cmd {
	n, now := m.set.Notify, m.now()
	k := m.keyOf(*c)
	if m.opt.Notify == nil || !n.On || n.Quiet(now) || msg.Out || msg.Deleted || c.Archived || c.Muted(now) && !msg.MentionsMe ||
		m.focused && m.openKey() == k ||
		now.Sub(msg.Timestamp) > 5*time.Minute || // old ones, sent while we were away
		now.Sub(m.noted[k]) < 3*time.Second {
		return nil
	}
	m.noted[k] = now
	title, body := rowView{chat: *c}.name(), "New message"
	if n.Preview {
		body = msg.Preview()
		if c.IsGroup {
			body = msgView{m: msg}.name() + ": " + body
		}
	} else {
		title = "ZetaChat"
	}
	send, sound := m.opt.Notify, n.Sound
	return func() tea.Msg { _ = send(title, body, sound); return nil }
}

// title keeps the unread count in the window's title.
func (m *Model) title() tea.Cmd {
	s := "ZetaChat"
	if n, _ := m.unreadTotals(); n[core.PlatformAll] > 0 {
		s = "(" + countText(n[core.PlatformAll]) + ") ZetaChat"
	}
	if s == m.titled {
		return nil
	}
	m.titled = s
	return tea.SetWindowTitle(s)
}
