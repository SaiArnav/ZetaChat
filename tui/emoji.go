package tui

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/emoji"
)

const maxRecent = 34 // two rows

// recentEmoji starts with what was used last; the usual ones fill it up.
func (m *Model) recentEmoji() []string {
	out := slices.Clone(m.set.Emoji.Recent)
	for _, q := range quickReactions {
		if !slices.ContainsFunc(out, func(e string) bool { return emoji.Same(e, q) }) {
			out = append(out, q)
		}
	}
	return out[:min(maxRecent, len(out))]
}

func (m *Model) usedEmoji(e string) {
	r := &m.set.Emoji.Recent
	*r = slices.DeleteFunc(*r, func(o string) bool { return emoji.Same(o, e) })
	*r = append([]string{e}, *r...)
	*r = (*r)[:min(maxRecent, len(*r))]
	m.saveSettings()
}

// picker is a grid of emoji: recent ones, categories, search and skin tones.
type picker struct {
	pop     *popup
	mine    string   // the reaction there is now
	allowed []string // nil: all
	note    string   // why not all
	waiting bool
	take    func(e string) tea.Cmd
}

func (m *Model) openEmoji(title string, pk *picker) {
	tabs := []string{"Recent"}
	for _, c := range emoji.Categories {
		tabs = append(tabs, c.Icon)
	}
	p := &popup{title: title, place: "Search, for example: laugh", grid: true, tabs: tabs}
	cell := func(e emoji.Emoji, char string) choice {
		on := pk.mine != "" && emoji.Same(char, pk.mine)
		name := e.Name
		if len(e.Aliases) > 0 {
			name += "  :" + e.Aliases[0] + ":"
		}
		return choice{label: char, note: name, on: on, run: func() tea.Cmd {
			if !on {
				m.usedEmoji(char)
			}
			return pk.take(char)
		}}
	}
	p.list = func(q string) (out []choice) {
		p.tabs, p.empty, p.sub = tabs, "No emoji has this name", ""
		p.foot = "enter chooses   tab category   ctrl+t skin tone: " + emoji.Tones[m.tone()]
		if pk.waiting {
			p.empty = "Asking which reactions this chat takes…"
			return nil
		}
		if pk.allowed != nil { // a fixed list: no categories, and exactly the service's spelling
			p.tabs, p.sub, p.foot = nil, pk.note, "enter chooses   esc closes"
			if len(pk.allowed) == 0 {
				p.empty = "Nothing to choose here"
			}
			found := emoji.Search(q)
			for _, a := range pk.allowed {
				e, _ := emoji.Find(a)
				if q == "" || slices.ContainsFunc(found, func(f emoji.Emoji) bool { return f.Char == e.Char }) {
					c := cell(e, a)
					c.label = e.Char
					out = append(out, c)
				}
			}
			return out
		}
		if q != "" {
			for _, e := range emoji.Search(q) {
				out = append(out, cell(e, e.In(m.tone())))
			}
			return out
		}
		if p.tab == 0 {
			for _, r := range m.recentEmoji() {
				e, _ := emoji.Find(r)
				out = append(out, cell(e, r))
			}
			return out
		}
		for _, e := range emoji.In(p.tab - 1) {
			out = append(out, cell(e, e.In(m.tone())))
		}
		return out
	}
	p.key = func(s string) bool {
		if s != "ctrl+t" || pk.allowed != nil {
			return false
		}
		m.set.Emoji.Tone = (m.tone() + 1) % len(emoji.Tones)
		m.saveSettings()
		return true
	}
	pk.pop = p
	m.show(p)
}

func (m *Model) tone() int {
	if t := m.set.Emoji.Tone; t > 0 && t < len(emoji.Tones) {
		return t
	}
	return 0
}

type reactionsMsg struct {
	to      *picker
	allowed []string
	note    string
	err     error
}

func (m *Model) askReaction(q core.Message) tea.Cmd {
	a := m.plats[q.Platform].(core.Reactor)
	pk := &picker{}
	for _, r := range q.Reactions {
		if r.Mine {
			pk.mine = r.Emoji
		}
	}
	pk.take = func(e string) tea.Cmd {
		if pk.mine != "" && emoji.Same(e, pk.mine) {
			e = "" // the same one again takes it back
		}
		return m.change("The reaction was not sent", func() error { return a.React(q.ChatID, q.ID, e) },
			core.Event{Kind: core.EventReaction, Platform: q.Platform, ChatID: q.ChatID, MessageIDs: []string{q.ID}, Emoji: e, Mine: true, User: core.User{ID: "me"}})
	}
	l, ok := m.plats[q.Platform].(core.ReactionLimiter)
	pk.waiting = ok
	m.openEmoji("React", pk)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
		defer cancel()
		allowed, note, err := l.Reactions(ctx, q.ChatID)
		return reactionsMsg{pk, allowed, note, err}
	}
}

// insertEmoji is the picker for a message that is being written.
func (m *Model) insertEmoji() tea.Cmd {
	m.openEmoji("Emoji", &picker{take: func(e string) tea.Cmd {
		m.edit.insert(e)
		m.focus = focusComposer
		return m.typed()
	}})
	return nil
}

var codeStart = regexp.MustCompile(`(?:^|[\s(])(:[a-z0-9_+-]{2,})$`)

// codes are the emoji whose short code is being typed: ":smi".
func (m *Model) codes() (typed string, found []emoji.Emoji) {
	if m.focus != focusComposer || m.open == nil || !strings.Contains(m.edit.text, ":") {
		return "", nil
	}
	hit := codeStart.FindStringSubmatch(m.edit.text[:m.edit.cur])
	if hit == nil {
		return "", nil
	}
	found = emoji.Complete(hit[1][1:])
	return hit[1], found[:min(5, len(found))]
}

// putEmoji replaces the short code before the cursor.
func (m *Model) putEmoji(code string, e emoji.Emoji) {
	at := m.edit.cur - len(code)
	m.edit.text = m.edit.text[:at] + m.edit.text[m.edit.cur:]
	m.edit.cur = at
	m.edit.insert(e.In(m.tone()))
}

// closeCode turns ":tada:" into the emoji when its second colon was typed.
func (m *Model) closeCode() {
	before, ok := strings.CutSuffix(m.edit.text[:m.edit.cur], ":")
	if !ok {
		return
	}
	if hit := codeStart.FindStringSubmatch(before); hit != nil {
		if e, ok := emoji.Code(hit[1][1:]); ok {
			m.putEmoji(hit[1]+":", e)
		}
	}
}

func (m *Model) codeHints() (hs []hint) {
	code, found := m.codes()
	for i, e := range found {
		h := hint{what: e.In(m.tone()) + " " + e.Code(code[1:])}
		if i == 0 {
			h.key = "tab"
		}
		hs = append(hs, h)
	}
	return hs
}
