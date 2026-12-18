package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/SaiArnav/ZetaChat/core"
)

// dashboardView is the opening page: one card per destination with its
// platform logo (Telegram paper plane, WhatsApp phone bubble, Inbox
// tray) as terminal block art, account/status and chat+unread counts.
// Cards sit side by side when they fit, stacked on narrow terminals.
func (m Model) dashboardView() string {
	l := m.layout()
	cards := dashCards(m.platOrder)
	if m.dashIdx < 0 || m.dashIdx >= len(cards) {
		m.dashIdx = 0
	}

	head := titleStyle.Render("ZetaChat") +
		dimStyle.Render("  ·  Telegram + WhatsApp in your terminal")
	statusLine := m.spinner.View() + "  " + baseText.Render(m.bootSummary())
	if q := m.outboxQueued + m.outboxFailed; q > 0 {
		statusLine += dimStyle.Render(fmt.Sprintf("  ·  %d queued", q))
	}
	hints := dimStyle.Render("←/→ select · enter open · 1-3 jump · ? help · q quit")

	cardW := 30
	if fit := (l.W - 8) / max(1, len(cards)); fit < cardW {
		cardW = fit
	}
	rendered := make([]string, len(cards))
	for i, p := range cards {
		rendered[i] = m.platformCard(p, cardW, i == m.dashIdx)
	}

	var body string
	if cardW >= 24 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, joinWithGap(rendered, "  ")...)
	} else {
		// Narrow: compact rows with a small logo tile.
		rows := make([]string, len(cards))
		for i, p := range cards {
			rows[i] = m.platformRow(p, min(l.W-4, 56), i == m.dashIdx)
		}
		body = strings.Join(rows, "\n")
	}

	panel := lipgloss.JoinVertical(lipgloss.Center, head, "", body, "", statusLine, hints)
	return m.centerView(panel)
}

func joinWithGap(parts []string, gap string) []string {
	out := make([]string, 0, len(parts)*2)
	for i, p := range parts {
		if i > 0 {
			out = append(out, gap)
		}
		out = append(out, p)
	}
	return out
}

// platformCard renders one opening-page card at exactly w cells wide.
func (m Model) platformCard(p core.Platform, w int, selected bool) string {
	meta := platformRegistry[p]
	dot, label := m.cardStatus(p)
	account, chats, unread := m.cardStats(p)

	logo := platformLogo(p)
	// Center the logo tile inside the card.
	logoLines := strings.Split(logo, "\n")
	logoW := displayWidth(logoLines[0])
	pad := (w - 2 - logoW) / 2
	if pad < 0 {
		pad = 0
	}
	for i := range logoLines {
		logoLines[i] = strings.Repeat(" ", pad) + logoLines[i]
	}

	name := lipgloss.NewStyle().Foreground(lipgloss.Color(meta.accent)).Background(bg).Bold(true).
		Render(meta.name)
	lines := []string{
		strings.Join(logoLines, "\n"),
		"",
		" " + name + "  " + dot + " " + dimStyle.Render(label),
		" " + dimStyle.Render(meta.tagline),
		" " + baseText.Render(account),
		" " + dimStyle.Render(fmt.Sprintf("%s · %s", pluralize(chats, "chat"), pluralize(unread, "unread"))),
	}
	content := strings.Join(lines, "\n")
	title := ""
	if selected {
		title = "▸ " + meta.name
	}
	return panel(title, content, w, lipgloss.Height(content)+2, selected)
}

// platformRow is the narrow-terminal opening row.
func (m Model) platformRow(p core.Platform, w int, selected bool) string {
	meta := platformRegistry[p]
	dot, label := m.cardStatus(p)
	account, chats, unread := m.cardStats(p)
	tile := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color(meta.accent)).Bold(true).
		Render(" " + shortTag(p) + " ")
	line1 := tile + " " + baseText.Bold(true).Render(meta.name) + "  " + dot + " " + dimStyle.Render(label)
	line2 := "     " + dimStyle.Render(fmt.Sprintf("%s · %s · %s", account, pluralize(chats, "chat"), pluralize(unread, "unread")))
	return panel("", line1+"\n"+line2, w, 4, selected)
}

func shortTag(p core.Platform) string {
	switch p {
	case core.PlatformTelegram:
		return "TG"
	case core.PlatformWhatsApp:
		return "WA"
	default:
		return "Z"
	}
}

// cardStats returns account label, chat count and unread count for a card,
// from live state when available and the SQLite cache otherwise.
func (m Model) cardStats(p core.Platform) (string, int, int) {
	if p == core.PlatformAll {
		online, chats, unread := 0, 0, 0
		for _, q := range m.platOrder {
			if st := m.platState[q]; st != nil {
				if st.ready && st.err == nil {
					online++
				}
				chats += st.chatN
				unread += st.unreadN
			}
		}
		return pluralize(online, "platform") + " online", chats, unread
	}
	st := m.platState[p]
	if st == nil {
		return "not configured", 0, 0
	}
	account := st.selfName
	if account == "" {
		if st.pairing {
			account = "waiting for QR scan"
		} else if st.err != nil {
			account = truncateRight(st.err.Error(), 26)
		} else {
			account = "connecting…"
		}
	}
	return account, st.chatN, st.unreadN
}

// cardStatus returns the dot + label for one dashboard card.
func (m Model) cardStatus(p core.Platform) (string, string) {
	if p == core.PlatformAll {
		return m.aggregateDot()
	}
	st := m.platState[p]
	if st == nil {
		return dimStyle.Render("◌"), "linking…"
	}
	return st.statusDot(), st.statusLabel()
}

// bootSummary describes the overall connection state.
func (m Model) bootSummary() string {
	online, total := 0, len(m.platOrder)
	for _, p := range m.platOrder {
		if st := m.platState[p]; st != nil && st.ready && st.err == nil {
			online++
		}
	}
	switch {
	case total == 0:
		return "no platforms configured — check your .env"
	case online == total:
		return "all platforms online — pick a destination"
	case m.allResolved():
		return "ready — pick a destination"
	default:
		return "connecting…"
	}
}

// inboxCardStats is kept for tests / future reuse.
func (m Model) inboxCardStats() (int, int) {
	online, total := 0, 0
	for _, p := range m.platOrder {
		total++
		if st := m.platState[p]; st != nil && st.ready && st.err == nil {
			online++
		}
	}
	return online, total
}

func pluralize(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if noun == "unread" {
		return fmt.Sprintf("%d unread", n)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
