package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/SaiArnav/ZetaChat/core"
)

// dashboardView is the opening page: three cards (Inbox, Telegram,
// WhatsApp — always all three, configured or not), each with a
// recognizable half-block logo, status, account and per-platform
// chat/unread counts. Geometry is computed from the terminal size so
// cards never overlap, clip or duplicate at any supported size.
func (m Model) dashboardView() string {
	l := m.layout()
	cards := dashCards()
	if m.dashIdx < 0 || m.dashIdx >= len(cards) {
		m.dashIdx = 0
	}

	head := titleStyle.Render(" ZetaChat ") +
		dimStyle.Render("  Telegram + WhatsApp + Local offline")
	statusLine := m.spinner.View() + "  " + baseText.Render(m.bootSummary())
	if q := m.outboxQueued + m.outboxFailed; q > 0 {
		statusLine += dimStyle.Render(fmt.Sprintf("  ·  %d queued", q))
	}
	if m.flashText != "" && time.Now().Before(m.flashUntil) {
		if m.flashIsErr {
			statusLine = errorStyle.Render(truncateRight(m.flashText, max(10, l.W-4)))
		} else {
			statusLine = flashStyle.Render(truncateRight(m.flashText, max(10, l.W-4)))
		}
	}
	hints := dimStyle.Render("←/→ select · enter open · 1-4 jump · r scan local · ? help · q quit")

	// Card width: four cards + three 2-cell gaps inside the frame.
	cardW := (l.W - 4 - 6) / 4
	if cardW > 34 {
		cardW = 34
	}
	// Logo height from terminal height; card = logo + blank + 4 text
	// lines + 2 border rows, page adds head/status/hints + gaps (6).
	logoRows := 14
	switch {
	case l.H < 26:
		logoRows = 7
	case l.H < 32:
		logoRows = 9
	case l.H < 40:
		logoRows = 11
	}
	// Keep the whole page inside the frame even on short terminals.
	for logoRows > 5 && logoRows+7+6 > l.H {
		logoRows--
	}

	var body string
	if cardW >= 22 {
		rendered := make([]string, len(cards))
		for i, p := range cards {
			rendered[i] = m.platformCard(p, cardW, logoRows, i == m.dashIdx)
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, joinWithGap(rendered, "  ")...)
	} else {
		// Very narrow: compact stacked rows, still all three.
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
func (m Model) platformCard(p core.Platform, w, logoRows int, selected bool) string {
	meta := platformRegistry[p]
	dot, label := m.cardStatus(p)
	account, chats, unread := m.cardStats(p)

	logoW := min(w-6, logoRows*2)
	logo := platformLogo(p, logoW, logoRows)
	logoLines := strings.Split(logo, "\n")
	pad := (w - 2 - logoW) / 2
	if pad < 0 {
		pad = 0
	}
	for i := range logoLines {
		logoLines[i] = strings.Repeat(" ", pad) + logoLines[i]
	}

	inner := w - 4
	name := lipgloss.NewStyle().Foreground(lipgloss.Color(meta.accent)).Background(bg).Bold(true).
		Render(meta.name)
	lines := []string{
		strings.Join(logoLines, "\n"),
		"",
		" " + truncateRight(name+"  "+dot+" "+dimStyle.Render(label), inner),
		" " + dimStyle.Render(truncateRight(meta.tagline, inner-1)),
		" " + baseText.Render(truncateRight(account, inner-1)),
		" " + dimStyle.Render(truncateRight(
			fmt.Sprintf("%s · %s", pluralize(chats, "chat"), pluralize(unread, "unread")), inner-1)),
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
	case core.PlatformLocal:
		return "LO"
	default:
		return "Z"
	}
}

// configured reports whether an adapter exists for the platform.
func (m Model) configured(p core.Platform) bool {
	_, ok := m.adapters[p]
	return ok
}

// cardStats returns account label, chat count and unread count for a
// card. Counts are strictly per-platform (cache counts filtered by
// platform); the Inbox card is their sum.
func (m Model) cardStats(p core.Platform) (string, int, int) {
	if p == core.PlatformAll {
		online, chats, unread := 0, 0, 0
		for _, q := range []core.Platform{core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal} {
			if st := m.platState[q]; st != nil {
				if m.configured(q) && st.ready && st.err == nil {
					online++
				}
				chats += st.chatN
				unread += st.unreadN
			}
		}
		return pluralize(online, "platform") + " online", chats, unread
	}
	st := m.platState[p]
	chats, unread := 0, 0
	if st != nil {
		chats, unread = st.chatN, st.unreadN
	}
	if !m.configured(p) {
		if p == core.PlatformTelegram {
			return "add keys to .env", chats, unread
		}
		if p == core.PlatformLocal {
			return "LOCAL_ENABLED=0", chats, unread
		}
		return "disabled in .env", chats, unread
	}
	if st == nil {
		return "not configured", chats, unread
	}
	if p == core.PlatformLocal {
		if pc, ok := m.adapters[p].(interface{ PeerCount() int }); ok {
			n := pc.PeerCount()
			if n == 0 {
				return "no peers nearby yet", chats, unread
			}
			return pluralize(n, "peer") + " nearby", chats, unread
		}
	}
	account := st.selfName
	if account == "" {
		switch {
		case st.pairing:
			account = "waiting for QR scan"
		case st.err != nil:
			account = truncateRight(st.err.Error(), 30)
		default:
			account = "connecting…"
		}
	}
	return account, chats, unread
}

// cardStatus returns the dot + label for one dashboard card.
func (m Model) cardStatus(p core.Platform) (string, string) {
	if p == core.PlatformAll {
		return m.aggregateDot()
	}
	if !m.configured(p) {
		return dimStyle.Render("○"), "not set up"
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
