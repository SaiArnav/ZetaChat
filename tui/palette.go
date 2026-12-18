package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// paletteItem is one ctrl+k entry: jump to a chat or run an action.
type paletteItem struct {
	label  string
	hint   string
	chatID string
	plat   core.Platform
	action string // "dashboard" | "help" | "quit" | "inbox" | platform switch
}

func (m Model) paletteItems() []paletteItem {
	q := strings.ToLower(strings.TrimSpace(m.paletteInput.Value()))
	var items []paletteItem
	for _, c := range m.allChats {
		if q != "" && !fuzzyMatch(q, strings.ToLower(c.Name)) {
			continue
		}
		items = append(items, paletteItem{
			label:  c.Name,
			hint:   metaName(c.Platform),
			chatID: c.ID,
			plat:   c.Platform,
		})
		if len(items) >= 8 {
			break
		}
	}
	actions := []paletteItem{
		{label: "Open dashboard", action: "dashboard"},
		{label: "Open inbox", action: "inbox"},
		{label: "Help", action: "help"},
		{label: "Quit", action: "quit"},
	}
	for _, p := range m.platOrder {
		actions = append(actions, paletteItem{
			label: "Switch to " + metaName(p), action: "platform", plat: p,
		})
	}
	for _, a := range actions {
		if q == "" || fuzzyMatch(q, strings.ToLower(a.label)) {
			items = append(items, a)
		}
	}
	return items
}

// fuzzyMatch: every query rune appears in order in target.
func fuzzyMatch(q, target string) bool {
	qi := 0
	qr := []rune(q)
	for _, r := range target {
		if qi < len(qr) && r == qr[qi] {
			qi++
		}
	}
	return qi == len(qr)
}

func (m Model) paletteView(w int) string {
	items := m.paletteItems()
	if m.paletteIdx >= len(items) {
		m.paletteIdx = max(0, len(items)-1)
	}
	lines := []string{padRight(m.paletteInput.View(), w-2)}
	if len(items) == 0 {
		lines = append(lines, dimStyle.Render("No matches."))
	}
	for i, it := range items {
		prefix := "  "
		style := baseText
		if i == m.paletteIdx {
			prefix = "▸ "
			style = baseText.Bold(true)
		}
		row := prefix + style.Render(it.label)
		if it.hint != "" {
			row += "  " + dimStyle.Render(it.hint)
		}
		lines = append(lines, padRight(row, w-2))
	}
	lines = append(lines, dimStyle.Render("↑/↓ select · enter open · esc close"))
	return panel("Jump to…", strings.Join(lines, "\n"), w, len(lines)+2, true)
}

// updatePalette handles keys while the palette is open.
func (m Model) updatePalette(msg tea.KeyMsg) (Model, tea.Cmd) {
	items := m.paletteItems()
	switch msg.String() {
	case "esc", "ctrl+k":
		m.paletteOpen = false
		m.paletteInput.Blur()
		return m, nil
	case "up", "ctrl+p":
		if m.paletteIdx > 0 {
			m.paletteIdx--
		}
		return m, nil
	case "down", "ctrl+n":
		if m.paletteIdx < len(items)-1 {
			m.paletteIdx++
		}
		return m, nil
	case "enter":
		if m.paletteIdx < 0 || m.paletteIdx >= len(items) {
			return m, nil
		}
		it := items[m.paletteIdx]
		m.paletteOpen = false
		m.paletteInput.Blur()
		m.paletteInput.SetValue("")
		return m.runPaletteItem(it)
	}
	var cmd tea.Cmd
	m.paletteInput, cmd = m.paletteInput.Update(msg)
	m.paletteIdx = 0
	return m, cmd
}

func (m Model) runPaletteItem(it paletteItem) (Model, tea.Cmd) {
	switch it.action {
	case "dashboard":
		m.stage = stageDashboard
		return m, nil
	case "help":
		m.helpOpen = true
		return m, nil
	case "quit":
		return m, tea.Quit
	case "inbox":
		return m.switchTo(core.PlatformAll)
	case "platform":
		return m.switchTo(it.plat)
	}
	// Chat jump: switch platform first if needed, then select.
	if it.plat != m.activePlat && m.activePlat != core.PlatformAll {
		mm, _ := m.switchTo(it.plat)
		m = mm
	}
	for i, c := range m.chats {
		if c.ID == it.chatID {
			m.chatIdx = i
			m.focus = PaneMessages
			m.narrowChat = true
			return m, openChatCmd(m)
		}
	}
	// Not in current list (e.g. inbox filtered): find in allChats.
	for _, c := range m.allChats {
		if c.ID == it.chatID {
			mm, _ := m.switchTo(c.Platform)
			m = mm
			for i, cc := range m.chats {
				if cc.ID == it.chatID {
					m.chatIdx = i
					m.focus = PaneMessages
					m.narrowChat = true
					return m, openChatCmd(m)
				}
			}
		}
	}
	return m, nil
}
