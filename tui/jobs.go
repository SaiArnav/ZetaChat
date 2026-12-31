package tui

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
	"github.com/SaiArnav/ZetaChat/storage"
)

// Jobs do everything that can take time, away from drawing. Each one ends in
// one of these messages.
type (
	incomingMsg struct {
		plat core.Platform
		m    core.Message
		chat *core.Chat
	}
	eventMsg struct {
		plat core.Platform
		ev   core.Event
	}
	presenceMsg struct {
		plat core.Platform
		ev   core.PresenceEvent
	}
	chatsMsg struct {
		plat  core.Platform
		chats []core.Chat
		err   error
	}
	historyMsg struct {
		key chatKey
		err error
	}
	groupMsg struct {
		key  chatKey
		info core.GroupInfo
	}
	connMsg struct {
		plat core.Platform
		name string
		st   connState
	}
	expiredMsg struct{}
	sentMsg    struct {
		results []outbox.Result
		items   []storage.OutboxItem
		err     error
	}
	tickMsg      struct{ gen int }
	lookMsg      struct{} // something on the screen has run out
	heartbeatMsg struct{}
	errMsg       struct {
		what string
		err  error
	}
)

func isNotLinked(err error) bool { return errors.Is(err, core.ErrNeedsLink) }

// chatGetter returns one chat as the platform knows it, unread count included.
type chatGetter interface {
	Chat(id string) (core.Chat, bool)
}

func (m *Model) listenAll() []tea.Cmd {
	var out []tea.Cmd
	for p, a := range m.plats {
		out = append(out, m.listenTo(p, a)...)
	}
	return out
}

func (m *Model) listenTo(p core.Platform, a core.LiveMessenger) []tea.Cmd {
	return []tea.Cmd{m.listen(p, a), m.listenEvents(p, a), m.listenPresence(p, a), m.listenCodes(p, a), m.listenPrompts(p, a)}
}

// listen waits for one message, stores it and hands it over.
func (m *Model) listen(p core.Platform, a core.LiveMessenger) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return nil
		case msg, ok := <-a.Updates():
			if !ok {
				return nil
			}
			if msg.Platform == "" {
				msg.Platform = p
			}
			_ = m.store.SaveMessages([]core.Message{msg})
			out := incomingMsg{plat: p, m: msg}
			if g, ok := a.(chatGetter); ok {
				if c, ok := g.Chat(msg.ChatID); ok {
					_ = m.store.SaveChats([]core.Chat{c})
					out.chat = &c
				}
			}
			return out
		}
	}
}

func (m *Model) listenEvents(p core.Platform, a core.LiveMessenger) tea.Cmd {
	s, ok := a.(core.EventStreamer)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return nil
		case ev, ok := <-s.Events():
			if !ok {
				return nil
			}
			if ev.Platform == "" {
				ev.Platform = p
			}
			switch ev.Kind {
			case core.EventEdited, core.EventDeleted, core.EventReaction, core.EventReceipt:
				_ = m.store.ApplyEvent(ev)
			case core.EventChat:
				if ev.Chat != nil {
					_ = m.store.SaveChats([]core.Chat{*ev.Chat})
				}
			}
			return eventMsg{p, ev}
		}
	}
}

func (m *Model) listenPresence(p core.Platform, a core.LiveMessenger) tea.Cmd {
	s, ok := a.(core.PresenceStreamer)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return nil
		case ev, ok := <-s.Presence():
			if !ok {
				return nil
			}
			return presenceMsg{p, ev}
		}
	}
}

func (m *Model) loadChats(p core.Platform) tea.Cmd {
	a := m.plats[p]
	if a == nil {
		return nil
	}
	return tea.Sequence(func() tea.Msg {
		cs, err := a.Chats()
		if err == nil {
			err = m.store.SaveChats(cs)
		}
		return chatsMsg{p, cs, err}
	}, func() tea.Msg { return m.loadFolders(p) }) // folders fit the chats that were read
}

func (m *Model) fetchHistory(k chatKey) tea.Cmd {
	a := m.plats[k.Platform]
	if a == nil || !m.conn[k.Platform].on {
		return nil
	}
	return tea.Batch(m.fetchAd(k), func() tea.Msg {
		msgs, err := a.Messages(k.ChatID)
		if err == nil {
			if _, ok := a.(core.ServerHistory); ok {
				err = m.store.SavePage(storage.Page{Platform: k.Platform, ChatID: k.ChatID, Messages: msgs, Newest: true})
			} else {
				err = m.store.SaveMessages(msgs)
			}
		}
		return historyMsg{k, err}
	})
}

// watch asks for the extra facts the header shows.
func (m *Model) watch(c core.Chat) tea.Cmd {
	a := m.plats[c.Platform]
	if a == nil || !m.conn[c.Platform].on {
		return nil
	}
	if g, ok := a.(core.GroupManager); ok && c.IsGroup {
		return func() tea.Msg {
			info, err := g.Group(c.ID)
			if err != nil {
				return nil // the header simply says "Group"
			}
			return groupMsg{chatKey{Platform: c.Platform, ChatID: c.ID}, info}
		}
	}
	if w, ok := a.(core.PresenceWatcher); ok && !c.IsGroup {
		return func() tea.Msg { w.WatchPresence(c.ID); return nil }
	}
	return nil
}

func (m *Model) markRead() tea.Cmd {
	cv := m.open
	if cv == nil || !m.focused {
		return nil
	}
	c := m.chat(m.keyOf(cv.chat))
	if c == nil || c.UnreadCount == 0 && !c.MarkedUnread {
		return nil
	}
	c.UnreadCount, c.MarkedUnread = 0, false
	cv.chat = *c
	saved := *c
	last := ""
	for i := len(cv.msgs) - 1; i >= 0 && last == ""; i-- {
		if !cv.msgs[i].Out {
			last = cv.msgs[i].ID
		}
	}
	a, _ := m.plats[c.Platform].(core.ChatReadMarker)
	return func() tea.Msg {
		_ = m.store.SaveChats([]core.Chat{saved})
		if a != nil {
			_ = a.MarkChatRead(saved.ID, last)
		}
		return nil
	}
}

// dropExpired removes disappearing messages whose time is up, with their files.
func (m *Model) dropExpired() tea.Cmd {
	return func() tea.Msg {
		gone, err := m.store.DropExpired(m.now())
		if err != nil {
			log.Printf("disappearing messages: %v", err)
		}
		if len(gone) == 0 {
			return nil
		}
		dir := m.store.MediaDir() + string(filepath.Separator)
		for _, q := range gone {
			for _, at := range q.Attachments {
				for _, p := range []string{at.URL, m.mediaPath(core.Message{Platform: q.Platform, ChatID: q.ChatID, ID: q.ID, Attachments: []core.Attachment{at}})} {
					if strings.HasPrefix(p, dir) { // never a file of the user's own
						_ = os.Remove(p)
						_ = os.Remove(filepath.Join(dir, "previews", filepath.Base(p)+".jpg"))
					}
				}
			}
		}
		return expiredMsg{}
	}
}

// deliver sends what is due.
func (m *Model) deliver() tea.Cmd {
	w := m.worker
	work := func() tea.Msg {
		rs := w.Process(m.ctx)
		items, err := m.store.ListOutbox()
		return sentMsg{rs, items, err}
	}
	if items, _ := m.store.ListOutbox(); !slices.ContainsFunc(items, func(it storage.OutboxItem) bool { return it.Attachment != "" }) {
		return work
	}
	m.delivering = true
	return tea.Batch(work, m.watchTransfers())
}

func (m *Model) sendTyping(on bool) tea.Cmd {
	if m.open == nil || !m.set.Privacy.Typing && m.open.chat.Platform.Base() != core.PlatformTelegram || !m.conn[m.open.chat.Platform].on {
		return nil
	}
	a, ok := m.plats[m.open.chat.Platform].(core.TypingSender)
	if !ok || on && m.now().Sub(m.lastTyping) < 4*time.Second {
		return nil
	}
	m.lastTyping = time.Time{}
	if on {
		m.lastTyping = m.now()
	}
	id := m.open.chat.ID
	return func() tea.Msg { _ = a.SendTyping(id, on); return nil }
}

// later sends a message after a while. Tests make it quicker.
var later = after

func after(d time.Duration, m tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return m })
}

func heartbeat() tea.Cmd {
	return tea.Tick(15*time.Second, func(time.Time) tea.Msg { return heartbeatMsg{} })
}

// animate keeps exactly one timer running, and none when nothing moves.
func (m *Model) animate() tea.Cmd {
	now := m.now()
	d := time.Duration(0)
	if m.petVisible() {
		m.pet.home = m.home
		d = m.pet.next(now)
	}
	for _, n := range []time.Duration{m.nextStage(), m.nextReel()} {
		if n > 0 && (d == 0 || n < d) {
			d = n
		}
	}
	if d == 0 || m.tickAt.After(now) && !m.tickAt.After(now.Add(d+10*time.Millisecond)) {
		return nil
	}
	m.tickAt = now.Add(d)
	m.tickGen++
	gen := m.tickGen
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{gen} })
}
