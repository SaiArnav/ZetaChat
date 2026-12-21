package tui

import "strings"

// helpView overlays the key reference, centered, at any terminal size.
func (m Model) helpView() string {
	rows := [][2]string{
		{"1 / 2 / 3", "focus chats / messages / info panel"},
		{"tab / shift+tab", "cycle panels"},
		{"[ / ]", "switch platform tab"},
		{"j/k or ↑/↓", "move in list / scroll messages"},
		{"enter", "open chat · send message"},
		{"i", "reply (focus composer)"},
		{"shift+enter", "newline in composer"},
		{"esc", "back / leave composer / close"},
		{"/", "search messages in this chat"},
		{"ctrl+k", "jump to chat / action palette"},
		{"e", "edit latest queued message"},
		{"r", "retry failed message · rescan Local peers (home/Local list)"},
		{"d", "delete latest queued/failed message"},
		{"M", "toggle mouse (for text selection)"},
		{"g / G", "top / bottom of messages"},
		{"ctrl+u / ctrl+d", "page up / down"},
		{"?", "this help"},
		{"q", "quit (outside composer)"},
		{"ctrl+c", "quit anywhere"},
	}
	var lines []string
	lines = append(lines, titleStyle.Render("ZetaChat keys"), "")
	for _, r := range rows {
		lines = append(lines, "  "+baseText.Bold(true).Render(padRight(r[0], 18))+dimStyle.Render(r[1]))
	}
	lines = append(lines, "", dimStyle.Render("Queued messages (◷) send automatically when you reconnect."))
	lines = append(lines, dimStyle.Render("Press ? or esc to close."))
	w := 58
	if m.width > 0 && m.width-4 < w {
		w = m.width - 4
	}
	if w < 30 {
		w = 30
	}
	block := panel("Help", strings.Join(lines, "\n"), w, len(lines)+2, true)
	return m.centerView(block)
}
