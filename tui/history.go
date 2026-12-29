package tui

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

// shortChat is a chat that may not fill the screen, so that nobody would think
// of scrolling up. Older messages come by themselves then.
const shortChat = 20

type olderMsg struct {
	key   chatKey
	n     int
	start bool
	err   error
}

// readOlder asks the service for what is missing: first where there is a hole
// between the loaded messages, then before the oldest one on this computer.
func (m *Model) readOlder() tea.Cmd {
	cv := m.open
	if cv == nil || cv.reading || len(cv.msgs) == 0 {
		return nil
	}
	k := m.keyOf(cv.chat)
	src, ok := m.plats[k.Platform].(core.HistorySource)
	if !ok || !m.conn[k.Platform].on {
		return nil
	}
	at := -1
	for i := range cv.msgs {
		if cv.holes[cv.msgs[i].ID] {
			at = i // the newest hole is reached first
		}
	}
	if at < 0 {
		near := cv.scroll+3*m.pageRows() >= cv.rows || cv.picked >= 0 && cv.picked < 5
		if cv.start || len(cv.msgs) >= cv.limit || !near {
			return nil
		}
		at = 0
	}
	before := cv.msgs[at]
	if before.ID == "" || before.Status == core.StatusQueued {
		return nil
	}
	cv.reading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, time.Minute)
		defer cancel()
		ms, start, err := src.Older(ctx, k.ChatID, before)
		if err == nil {
			err = m.store.SavePage(storage.Page{Platform: k.Platform, ChatID: k.ChatID, Messages: ms, Start: start, Before: before.ID})
		}
		return olderMsg{k, len(ms), start, err}
	}
}

func (m *Model) onOlder(o olderMsg) tea.Cmd {
	cv := m.open
	if cv == nil || o.key != m.openKey() {
		return nil
	}
	cv.reading = false
	if o.err != nil {
		return func() tea.Msg { return errMsg{"Older messages did not arrive. Scroll up to try again", o.err} }
	}
	cv.start = cv.start || o.start && len(cv.holes) == 0
	cv.limit += o.n
	m.reload()
	cv.keep = false // the place is counted from the bottom, so it stays
	return nil
}

type aroundMsg struct {
	key chatKey
	id  string
	err error
}

// fetchAround gets a message that is not on this computer, with its
// neighbours.
func (m *Model) fetchAround(a core.ServerHistory, k chatKey, id string) tea.Cmd {
	if !m.conn[k.Platform].on {
		return func() tea.Msg {
			return noteMsg{s: "This message is not on this computer. It opens once you are connected"}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		defer cancel()
		ms, err := a.Around(ctx, k.ChatID, id)
		if err == nil {
			err = m.store.SavePage(storage.Page{Platform: k.Platform, ChatID: k.ChatID, Messages: ms})
		}
		return aroundMsg{k, id, err}
	}
}

func (m *Model) onAround(r aroundMsg) tea.Cmd {
	switch {
	case errors.Is(r.err, core.ErrGone):
		m.say(true, "This message is no longer here")
	case r.err != nil:
		return func() tea.Msg { return errMsg{"The message did not arrive. Try again", r.err} }
	case r.key == m.openKey() && !m.showMessage(r.id):
		m.say(true, "This message is no longer here")
	}
	return nil
}

// showMessage picks a stored message of the open chat, however old it is.
func (m *Model) showMessage(id string) bool {
	cv := m.open
	if n, err := m.store.CountFrom(cv.chat.Platform, cv.chat.ID, id); err == nil && n+30 > cv.limit {
		cv.limit = n + 30
		m.reload()
	}
	i := slices.IndexFunc(cv.msgs, func(o core.Message) bool { return o.ID == id })
	if i < 0 {
		return false
	}
	m.pick(i)
	cv.keep = false
	return true
}

// searchWait lets someone finish a word before the services are asked.
var searchWait = 400 * time.Millisecond

// searchServers looks through what is not on this computer.
func (m *Model) searchServers(q string) tea.Cmd {
	var cmds []tea.Cmd
	for p, a := range m.plats {
		if _, ok := a.(core.ServerHistory); !ok || !m.conn[p].on {
			continue
		}
		cmds = append(cmds, func() tea.Msg {
			select {
			case <-time.After(searchWait):
			case <-m.ctx.Done():
				return nil
			}
			if now, _ := m.searching.Load().(string); now != q {
				return nil // more was typed
			}
			ms, err := a.Search(q)
			return foundMsg{q: q, msgs: ms, err: err, server: platformTitle(p)}
		})
	}
	m.searching.Store(q)
	return tea.Batch(cmds...)
}

// foundOnServer adds what is not in the list yet.
func (m *Model) foundOnServer(f foundMsg) {
	if f.err != nil {
		m.pop.foot = f.server + " could not be searched; only this computer was   esc closes"
		return
	}
	if m.found.q != f.q {
		m.found = foundMsg{q: f.q}
	}
	m.found.msgs = append(m.found.msgs, m.found.more(f)...)
	slices.SortStableFunc(m.found.msgs, func(a, b core.Message) int { return b.Timestamp.Compare(a.Timestamp) })
}

// more is what other has and f has not. Results for other words do not count.
func (f foundMsg) more(other foundMsg) (out []core.Message) {
	if f.q != other.q {
		return nil
	}
	for _, o := range other.msgs {
		if !slices.ContainsFunc(f.msgs, func(h core.Message) bool {
			return h.ID == o.ID && h.ChatID == o.ChatID && h.Platform == o.Platform
		}) {
			out = append(out, o)
		}
	}
	return out
}
