package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// safety returns what can check who the other side of a chat is, nil where the
// service vouches for that.
func (m *Model) safety(c core.Chat) core.SafetyChecker {
	if c.IsGroup {
		return nil
	}
	s, _ := m.plats[c.Platform].(core.SafetyChecker)
	return s
}

// openSafety shows the number that two people compare.
func (m *Model) openSafety(c core.Chat) tea.Cmd {
	s := m.safety(c)
	if s == nil {
		return nil
	}
	code, err := s.SafetyCode(c.ID)
	if err != nil {
		m.say(false, "%s", plain(err))
		return nil
	}
	var cs []choice
	var rows strings.Builder
	for i := 0; i+5 <= len(code); i += 5 {
		rows.WriteString(code[i:i+5] + map[bool]string{true: "\n", false: "  "}[i%30 == 25]) // six in a row
	}
	mark := func(on bool, done string) func() tea.Cmd {
		return func() tea.Cmd {
			if err := s.SetChecked(c.ID, on); err != nil {
				m.say(true, "Not saved: %v", err)
				return nil
			}
			m.say(false, "%s", done)
			return nil
		}
	}
	name := cut((rowView{chat: c}).name(), 24)
	if s.Checked(c.ID) {
		cs = append(cs, choice{label: "Mark as not checked", run: mark(false, name+" counts as not checked")})
	} else {
		cs = append(cs, choice{label: "It is the same: mark as checked", run: mark(true, name+" is checked")})
	}
	m.ask("Safety code with "+name, append(cs, choice{label: "Close", run: func() tea.Cmd { return nil }})...)
	m.pop.sub = rows.String() + "If " + name + " sees the same number, it is really them. Compare it face to face or by phone, not in this chat."
	return nil
}
