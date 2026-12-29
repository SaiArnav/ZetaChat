package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/core"
)

// What can be done with one message. A platform that lacks something does not
// offer it.

const unsent = "local-" // prefix of messages that still wait

type msgAction struct {
	id, label string
	run       func() tea.Cmd
}

func (m *Model) msgActions(q core.Message) []msgAction {
	if q.Deleted {
		return []msgAction{{"delete", "Delete for me", func() tea.Cmd { return m.deleteMsg(q, false) }}}
	}
	a := m.plats[q.Platform]
	var out []msgAction
	add := func(id, label string, run func() tea.Cmd) { out = append(out, msgAction{id, label, run}) }
	if id, waits := strings.CutPrefix(q.ID, unsent); waits {
		if q.Status == core.StatusFailed {
			add("retry", "Send again", func() tea.Cmd {
				_ = m.store.RetryOutbox(id)
				return m.deliver()
			})
		}
		add("copy", "Copy the text", func() tea.Cmd { return m.copyText(q.Text) })
		add("delete", "Do not send it", func() tea.Cmd {
			return func() tea.Msg {
				if err := m.store.DeleteOutbox(id); err != nil {
					return errMsg{"It could not be taken back", err}
				}
				items, err := m.store.ListOutbox()
				return sentMsg{nil, items, err}
			}
		})
		return out
	}
	add("reply", "Reply", func() tea.Cmd {
		m.dropEdit()
		m.replyTo, m.focus = &q, focusComposer
		return nil
	})
	if _, ok := a.(core.Reactor); ok {
		add("react", "React", func() tea.Cmd { return m.askReaction(q) })
	}
	if len(q.Attachments) > 0 {
		if t := m.transfers[mediaKey(q)]; t != nil && t.failed == "" {
			add("stop", "Stop the download", func() tea.Cmd { return m.stopTransfer(q) })
		}
		add("open", "Open "+strings.ToLower(mediaTitle(q.Attachments[0])), func() tea.Cmd { return m.fetchMedia(q, "") })
		add("save", "Save to Downloads", func() tea.Cmd { return m.fetchMedia(q, m.set.Downloads) })
		add("saveas", "Save in another folder", func() tea.Cmd {
			return m.askFolder(func(dir string) tea.Cmd { return m.fetchMedia(q, dir) })
		})
	}
	if q.Text != "" {
		add("copy", "Copy the text", func() tea.Cmd { return m.copyText(q.Text) })
	}
	if _, ok := a.(core.Forwarder); ok {
		add("forward", "Forward", func() tea.Cmd { return m.askForward(q) })
	}
	if _, ok := a.(core.Editor); ok && q.Out && len(q.Attachments) == 0 {
		add("edit", "Edit", func() tea.Cmd {
			m.saveDraft()
			m.replyTo, m.attached, m.editing, m.focus = nil, "", &q, focusComposer
			m.edit.set(q.Text)
			return nil
		})
	}
	add("delete", "Delete", func() tea.Cmd { return m.askDelete(q) })
	return out
}

func (m *Model) openActions() tea.Cmd {
	cv := m.open
	if cv == nil || cv.picked < 0 || cv.picked >= len(cv.msgs) {
		return nil
	}
	var cs []choice
	for _, a := range m.msgActions(cv.msgs[cv.picked]) {
		cs = append(cs, choice{label: a.label, note: m.key(a.id), run: func() tea.Cmd { m.unpick(); return a.run() }})
	}
	m.show(&popup{title: "Message", list: func(string) []choice { return cs }})
	return nil
}

func (m *Model) unpick() {
	if m.open != nil {
		m.open.picked, m.focus = -1, focusComposer
	}
}

// actionKey runs the action of one key on the picked message.
func (m *Model) actionKey(s string) (tea.Cmd, bool) {
	q := m.open.msgs[m.open.picked]
	for _, a := range actions {
		if a.where != "On a message" || !m.is(s, a.id) {
			continue
		}
		have := m.msgActions(q)
		i := slices.IndexFunc(have, func(x msgAction) bool { return x.id == a.id })
		if i < 0 {
			m.say(true, "This message cannot do that: %s", a.what)
			return nil, true
		}
		m.unpick()
		return have[i].run(), true
	}
	return nil, false
}

func (m *Model) copyText(s string) tea.Cmd {
	m.say(false, "Copied")
	if m.opt.Copy != nil {
		m.opt.Copy(s)
		return nil
	}
	return func() tea.Msg { termenv.Copy(s); return nil }
}

var quickReactions = []string{"👍", "❤️", "😂", "😮", "😢", "🙏", "🔥", "🎉"}

func (m *Model) askReaction(q core.Message) tea.Cmd {
	a := m.plats[q.Platform].(core.Reactor)
	mine := ""
	for _, r := range q.Reactions {
		if r.Mine {
			mine = r.Emoji
		}
	}
	set := func(e string) func() tea.Cmd {
		return func() tea.Cmd {
			return m.change("The reaction was not sent", func() error { return a.React(q.ChatID, q.ID, e) },
				core.Event{Kind: core.EventReaction, Platform: q.Platform, ChatID: q.ChatID, MessageIDs: []string{q.ID}, Emoji: e, Mine: true, User: core.User{ID: "me"}})
		}
	}
	var cs []choice
	for _, e := range quickReactions {
		c := choice{label: e, on: e == mine, run: set(e)}
		if c.on {
			c.note, c.run = "take it back", set("")
		}
		cs = append(cs, c)
	}
	m.show(&popup{title: "React", list: func(string) []choice { return cs }})
	return nil
}

// change does something to a message on the platform, then here.
func (m *Model) change(failed string, do func() error, ev core.Event) tea.Cmd {
	return func() tea.Msg {
		if err := do(); err != nil {
			return errMsg{failed, err}
		}
		_ = m.store.ApplyEvent(ev)
		return eventAppliedMsg{ev}
	}
}

type eventAppliedMsg struct{ ev core.Event }

func (m *Model) askDelete(q core.Message) tea.Cmd {
	if _, ok := m.plats[q.Platform].(core.Deleter); !ok {
		return m.deleteMsg(q, false)
	}
	cs := []choice{{label: "Delete only for me", run: func() tea.Cmd { return m.deleteMsg(q, false) }}}
	if q.Out {
		cs = append([]choice{{label: "Delete for everyone", run: func() tea.Cmd { return m.deleteMsg(q, true) }}}, cs...)
	}
	m.ask("Delete this message?", append(cs, choice{label: "Keep it", run: func() tea.Cmd { return nil }})...)
	return nil
}

func (m *Model) deleteMsg(q core.Message, everyone bool) tea.Cmd {
	d, ok := m.plats[q.Platform].(core.Deleter)
	return func() tea.Msg {
		if ok {
			if err := d.DeleteMessage(q.ChatID, q.ID, everyone); err != nil {
				return errMsg{"Not deleted", err}
			}
		}
		ev := core.Event{Kind: core.EventDeleted, Platform: q.Platform, ChatID: q.ChatID, MessageIDs: []string{q.ID}}
		if everyone {
			_ = m.store.ApplyEvent(ev)
			return eventAppliedMsg{ev}
		}
		if err := m.store.HideMessage(q.Platform, q.ChatID, q.ID); err != nil {
			return errMsg{"Not deleted", err}
		}
		return historyMsg{key: chatKey{Platform: q.Platform, ChatID: q.ChatID}}
	}
}

func (m *Model) askForward(q core.Message) tea.Cmd {
	f := m.plats[q.Platform].(core.Forwarder)
	m.show(&popup{title: "Forward to", place: "Name of the chat", empty: "No chat has this name", list: func(s string) []choice {
		return m.chatChoices(s, "", func(c core.Chat) bool { return c.Platform == q.Platform && !c.Left && !c.ReadOnly }, func(to chatKey) tea.Cmd {
			name := ""
			if c := m.chat(to); c != nil {
				name = rowView{chat: *c}.name()
			}
			return func() tea.Msg {
				sent, err := f.ForwardMessage(q.ChatID, q.ID, to.ChatID)
				if err != nil {
					return errMsg{"Not forwarded", err}
				}
				if sent.ID != "" {
					_ = m.store.SaveMessages([]core.Message{sent})
				}
				return noteMsg{"Forwarded to " + name, to}
			}
		})
	}})
	return nil
}

// noteMsg says that something worked, and which chat it changed.
type noteMsg struct {
	s   string
	key chatKey
}

// dropEdit leaves editing without a change and brings the draft back.
func (m *Model) dropEdit() {
	if m.editing == nil {
		return
	}
	m.editing = nil
	d := m.drafts[m.openKey()]
	m.edit.set(d.Text)
	m.attached = d.Attachment
}

func (m *Model) sendEdit(text string) tea.Cmd {
	q := *m.editing
	if text == "" || text == q.Text {
		m.dropEdit()
		return nil
	}
	a := m.plats[q.Platform].(core.Editor)
	m.dropEdit()
	return m.change("Not edited", func() error { return a.EditMessage(q.ChatID, q.ID, text) },
		core.Event{Kind: core.EventEdited, Platform: q.Platform, ChatID: q.ChatID, MessageIDs: []string{q.ID}, Text: text})
}

// banner is the line above the text being written.
func (m *Model) banner() (title, text string, ok bool) {
	switch {
	case m.editing != nil:
		return "Editing", m.editing.Preview(), true
	case m.replyTo != nil:
		return "Reply to " + msgView{m: *m.replyTo}.name(), m.replyTo.Preview(), true
	}
	return "", "", false
}
