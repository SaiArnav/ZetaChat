package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

func (m *Model) openCommands() tea.Cmd {
	all := m.commands()
	m.show(&popup{title: "Commands", place: "What do you want to do? Or type a chat's name", empty: "Nothing fits", list: func(q string) []choice {
		out := filterChoices(all, q)
		if q != "" {
			out = append(out, m.chatChoices(q, "open chat", func(core.Chat) bool { return true }, m.openChat)...)
		}
		return out
	}})
	return nil
}

func (m *Model) chatChoices(q, note string, ok func(core.Chat) bool, run func(chatKey) tea.Cmd) []choice {
	cs := append([]core.Chat(nil), m.chats...)
	sortChats(cs)
	var out []choice
	for _, c := range cs {
		n := rowView{chat: c}.name()
		if ok(c) && matches(n+" "+c.Phone, q) {
			k, f := m.keyOf(c), m.faceOf(c)
			out = append(out, choice{face: &f, label: n, note: strings.TrimSpace(note + " " + platformTitle(c.Platform)), run: func() tea.Cmd { return run(k) }})
		}
	}
	return out
}

// commands are what can be done right here, right now.
func (m *Model) commands() []choice {
	var out []choice
	add := func(label, note string, run func() tea.Cmd) {
		out = append(out, choice{label: label, note: note, run: run})
	}
	add("Search messages", m.key("search"), m.openSearch)
	for _, o := range m.allOffers() {
		add("Answer: "+offerText(o), "file", func() tea.Cmd { return m.openOffer(o) })
	}
	if m.open != nil {
		f := m.faceOf(m.open.chat)
		add("Show the profile photo", "", func() tea.Cmd { return m.showFace(f) })
		add("Attach a file", m.key("attach"), m.openFiles)
		add("Insert an emoji", m.key("emoji"), m.insertEmoji)
		add("Record a voice message", m.key("record"), m.startRecording)
		if m.open.ad != nil {
			add("Open the sponsored message", "", m.openAd)
		}
		if c := m.chat(m.openKey()); c != nil {
			out = append(out, m.chatCommands(*c)...)
			if m.safety(*c) != nil {
				add("Compare the safety code", "is it really them?", func() tea.Cmd { return m.openSafety(*c) })
			}
		}
	}
	for _, v := range m.viewChoices("Show chats: ")[1:] {
		out = append(out, v)
	}
	for i, p := range platformsInOrder {
		add("Go to "+platformTitle(p), "", func() tea.Cmd { return m.openPlatform(i) })
	}
	for _, p := range platformsInOrder[1:] {
		if m.plats[p] == nil || !m.conn[p].known {
			continue
		}
		if _, ok := m.plats[p].(core.Reconnector); ok && !m.conn[p].on && !isNotLinked(m.conn[p].err) {
			add("Connect to "+platformTitle(p)+" again", "", func() tea.Cmd { return m.reconnect(p) })
		}
		if _, ok := m.plats[p].(core.Linker); ok && m.conn[p].on {
			add("Unlink "+platformTitle(p), "", func() tea.Cmd { return m.askUnlink(p) })
		}
		if p == core.PlatformLocal && m.opt.NewLocal != nil {
			add("Turn Local off", "nobody can find you", m.turnLocalOff)
		}
		if g, ok := m.plats[p].(core.Guided); ok {
			add("What the "+platformTitle(p)+" bot can see, and its invitation", "", func() tea.Cmd { return m.askGuide(g) })
		}
	}
	add("Hide or show the chats", m.key("chats"), func() tea.Cmd { m.shutList(); return nil })
	if m.open != nil {
		add("Hide or show the details", m.key("details"), func() tea.Cmd { m.shutInfo(); return nil })
	}
	add("Settings", m.key("settings"), m.openSettings)
	for _, l := range looks() {
		out = append(out, choice{label: "Theme: " + l.String(), on: l == m.looks(), run: func() tea.Cmd { m.setTheme(l.theme, l.mode); return nil }})
	}
	if m.set.Pet.On {
		add("Hide the mascot", "", func() tea.Cmd { cmd, _ := m.slash("/pet off"); return cmd })
	} else {
		add("Show the mascot", "", func() tea.Cmd { cmd, _ := m.slash("/pet on"); return cmd })
	}
	add("All keys", m.key("help"), m.openHelp)
	add("About ZetaChat", "", m.openAbout)
	if m.opt.Updater != nil {
		if v := m.newer.found; v != "" {
			add("See ZetaChat "+v, m.key("update"), m.openNewer)
		} else {
			add("Look for a new version", m.key("update"), m.openNewer)
		}
	}
	add("Home screen", m.key("home"), func() tea.Cmd { m.goHome(); return nil })
	add("Quit", m.key("quit"), func() tea.Cmd { m.quit(); return nil })
	return out
}

// chatCommands change the open chat, on the platform where it can.
func (m *Model) chatCommands(c core.Chat) []choice {
	mgr, _ := m.plats[c.Platform].(core.ChatManager)
	do := func(label, undo string, on bool, set func(c *core.Chat, on bool), tell func(on bool) error) choice {
		if on {
			label = undo
		}
		return choice{label: label, run: func() tea.Cmd {
			ch := m.chat(m.keyOf(c))
			if ch == nil {
				return nil
			}
			set(ch, !on)
			saved := *ch
			return func() tea.Msg {
				_ = m.store.SaveChats([]core.Chat{saved})
				if mgr != nil {
					if err := tell(!on); err != nil {
						return errMsg{"Changed only here", err}
					}
				}
				return nil
			}
		}}
	}
	until := func(on bool) time.Time {
		if on {
			return core.MuteForever
		}
		return time.Time{}
	}
	return []choice{
		do("Mute this chat", "Unmute this chat", c.Muted(m.now()), func(c *core.Chat, on bool) { c.MutedUntil = until(on) }, func(on bool) error { return mgr.SetMuted(c.ID, until(on)) }),
		do("Pin this chat", "Unpin this chat", c.Pinned, func(c *core.Chat, on bool) { c.Pinned = on }, func(on bool) error { return mgr.SetPinned(c.ID, on) }),
		do("Archive this chat", "Take this chat out of the archive", c.Archived, func(c *core.Chat, on bool) { c.Archived = on }, func(on bool) error { return mgr.SetArchived(c.ID, on) }),
	}
}

func (m *Model) reconnect(p core.Platform) tea.Cmd {
	r, ok := m.plats[p].(core.Reconnector)
	if !ok {
		return nil
	}
	m.conn[p] = connState{}
	m.say(false, "Connecting to %s again…", platformTitle(p))
	m.job(func() { r.Reconnect(m.ctx) })
	return nil
}

// askGuide shows what a service with limits can see.
func (m *Model) askGuide(g core.Guided) tea.Cmd {
	note, link := g.Guide()
	var cs []choice
	if link != "" {
		cs = append(cs, choice{label: "Copy the link that adds the bot to a server", run: func() tea.Cmd { return m.copyText(link) }})
	}
	m.ask("What the bot can see", append(cs, choice{label: "Close", run: func() tea.Cmd { return nil }})...)
	m.pop.sub = note
	return nil
}

type unlinkedMsg struct {
	plat core.Platform
	wipe bool
	err  error
}

func (m *Model) askUnlink(p core.Platform) tea.Cmd {
	out := func(wipe bool) func() tea.Cmd {
		return func() tea.Cmd {
			m.say(false, "Unlinking %s…", platformTitle(p))
			a := m.plats[p]
			return func() tea.Msg {
				err := a.Logout()
				if err == nil && wipe {
					err = m.store.DropPlatform(p)
				}
				return unlinkedMsg{p, wipe, err}
			}
		}
	}
	m.ask("Unlink "+platformTitle(p)+"?",
		choice{label: "Unlink, keep the chats on this computer", run: out(false)},
		choice{label: "Unlink and delete its chats from this computer", run: out(true)},
		choice{label: "Stay linked", run: func() tea.Cmd { return nil }})
	return nil
}

func (m *Model) onUnlinked(u unlinkedMsg) {
	if u.err != nil {
		m.say(true, "%s could not be unlinked: %v", platformTitle(u.plat), u.err)
		return
	}
	m.conn[u.plat] = connState{known: true, err: core.ErrNeedsLink}
	delete(m.names, u.plat)
	if u.wipe {
		var kept []core.Chat
		for _, c := range m.chats {
			if c.Platform != u.plat {
				kept = append(kept, c)
			}
		}
		m.chats = kept
		for k := range m.drafts {
			if k.Platform == u.plat {
				delete(m.drafts, k)
			}
		}
		if m.open != nil && m.open.chat.Platform == u.plat {
			m.open = nil
			m.edit.set("")
		}
		m.setQueue(m.store.ListOutbox())
	}
	m.goHome()
	m.say(false, "%s is unlinked", platformTitle(u.plat))
}

type foundMsg struct {
	q      string
	msgs   []core.Message
	err    error
	server string // the service that found them; "" is this computer
}

// openSearch looks through every message on this computer, and in services that
// can search all their own.
func (m *Model) openSearch() tea.Cmd {
	m.found = foundMsg{}
	p := &popup{title: "Search messages", place: "Words to look for", empty: "Type at least two letters"}
	p.typed = func(q string) tea.Cmd {
		p.foot = ""
		m.searching.Store("")
		if len([]rune(q)) < 2 {
			m.found, p.empty = foundMsg{}, "Type at least two letters"
			return nil
		}
		return tea.Batch(func() tea.Msg {
			ms, err := m.store.SearchMessages("", q, 200)
			return foundMsg{q: q, msgs: ms, err: err}
		}, m.searchServers(q))
	}
	p.list = func(q string) []choice {
		var out []choice
		for _, msg := range m.found.msgs {
			k := chatKey{Platform: msg.Platform, ChatID: msg.ChatID}
			c := m.chat(k)
			if c == nil {
				continue
			}
			id, f := msg.ID, m.faceOf(*c)
			out = append(out, choice{
				face:  &f,
				label: around(msg.Preview(), m.found.q),
				note:  rowView{chat: *c}.name() + ", " + shortTime(msg.Timestamp, m.now()),
				run:   func() tea.Cmd { return m.jump(k, id) },
			})
		}
		return out
	}
	m.show(p)
	return nil
}

func (m *Model) onFound(f foundMsg) {
	if m.pop == nil || strings.TrimSpace(m.pop.query.text) != f.q {
		return // the text has changed since
	}
	if f.server != "" {
		m.foundOnServer(f)
		return
	}
	f.msgs = append(f.msgs, f.more(m.found)...)
	m.found = f
	m.pop.empty = "No message has these words"
	if f.err != nil {
		m.pop.empty = "The search failed: " + f.err.Error()
	}
}

// around cuts a long text so that the hit is in view.
func around(s, q string) string {
	i := strings.Index(strings.ToLower(s), strings.ToLower(q))
	if i < 24 || i > len(s) {
		return s
	}
	j := strings.LastIndexByte(s[:i-10], ' ') + 1
	return "…" + strings.ToValidUTF8(s[j:], "")
}

// jump opens a chat at one message, however old it is.
func (m *Model) jump(k chatKey, id string) tea.Cmd {
	cmd := m.openChat(k)
	if m.open == nil || m.showMessage(id) {
		return cmd
	}
	if a, ok := m.plats[k.Platform].(core.ServerHistory); ok {
		return tea.Batch(cmd, m.fetchAround(a, k, id))
	}
	m.say(true, "This message is no longer here")
	return cmd
}
