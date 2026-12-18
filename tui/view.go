package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SaiArnav/ZetaChat/core"
)

// View renders the whole frame. The final normalizeFrame call guarantees
// exactly width x height cells — borders cannot drift or overflow.
func (m Model) View() string {
	w, h := m.width, m.height
	if w < 1 {
		w = 80
	}
	if h < 1 {
		h = 24
	}

	var out string
	switch {
	case m.helpOpen:
		out = m.helpView()
	case m.stage == stageAuth:
		out = m.authView()
	case m.stage == stageQR:
		out = m.qrView()
	case m.stage == stageError:
		out = m.centerView(panel("Something went wrong",
			errorStyle.Render(m.fatal)+"\n\n"+dimStyle.Render("enter: dashboard · q: quit"),
			min(64, max(30, w-4)), 6, true))
	case m.stage == stageDashboard || m.stage == stageBooting:
		out = m.dashboardView()
	default: // loading + ready share the power layout
		out = m.chatView()
	}
	if m.paletteOpen && m.stage == stageReady {
		out = m.overlayPalette(out, w, h)
	}
	return normalizeFrame(out, w, h)
}

// chatView is the power layout: header tabs, numbered panels, footer.
func (m Model) chatView() string {
	l := m.layout()
	header := m.headerBar(l)
	footer := m.footerBar(l)

	var body string
	if l.SinglePane {
		if l.ShowChats {
			body = m.sidebarView(l)
		} else {
			body = lipgloss.JoinVertical(lipgloss.Left,
				m.messagesPane(l), m.composerBox(l))
		}
	} else {
		cols := []string{
			m.sidebarView(l),
			lipgloss.JoinVertical(lipgloss.Left, m.messagesPane(l), m.composerBox(l)),
		}
		if l.InfoW > 0 {
			cols = append(cols, m.infoPane(l))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, cols...)
	}
	return strings.Join([]string{header, body, footer}, "\n")
}

// headerBar: ZetaChat + platform tabs + account.
func (m Model) headerBar(l Layout) string {
	tabs := make([]string, 0, len(m.platOrder)+1)
	for _, p := range append([]core.Platform{core.PlatformAll}, m.platOrder...) {
		tabs = append(tabs, m.platformTab(p))
	}
	left := titleStyle.Render(" ZetaChat") + "  " + strings.Join(tabs, " ")
	account := ""
	if st := m.platState[m.activePlat]; st != nil && st.selfName != "" {
		account = st.selfName
	} else {
		for _, p := range m.platOrder {
			if st := m.platState[p]; st != nil && st.selfName != "" {
				account = st.selfName
				break
			}
		}
	}
	right := dimStyle.Render(account) + " "
	return barLine(left, right, l.W)
}

func (m Model) platformTab(p core.Platform) string {
	meta := platformRegistry[p]
	unread := 0
	if p == core.PlatformAll {
		for _, q := range m.platOrder {
			if st := m.platState[q]; st != nil {
				unread += st.unreadN
			}
		}
	} else if st := m.platState[p]; st != nil {
		unread = st.unreadN
	}
	label := meta.name
	if unread > 0 {
		label += fmt.Sprintf(" (%d)", unread)
	}
	if p == m.activePlat {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(colOnAccent)).
			Background(lipgloss.Color(meta.accent)).
			Bold(true).Render(" " + label + " ")
	}
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(meta.accent)).
		Background(barBg).Render(" " + label + " ")
}

// barLine joins left and right segments into a full-width bar.
func barLine(left, right string, w int) string {
	gap := w - displayWidth(left) - displayWidth(right)
	if gap < 1 {
		return padRight(truncateRight(left, w), w)
	}
	fill := lipgloss.NewStyle().Background(barBg).Render(strings.Repeat(" ", gap))
	return left + fill + right
}

// searchResultsView lists search hits (the input itself renders above).
func (m Model) searchResultsView() string {
	if m.search.Value() == "" {
		return dimStyle.Render("Type to search messages in this chat.")
	}
	if len(m.searchResults) == 0 {
		return dimStyle.Render("No matches.")
	}
	lines := make([]string, 0, len(m.searchResults))
	for i, r := range m.searchResults {
		prefix := "  "
		if i == m.searchIdx {
			prefix = lipgloss.NewStyle().Foreground(accent).Background(bg).Bold(true).Render("▸ ")
		}
		sender := r.Sender.DisplayName
		if r.Out {
			sender = "You"
		}
		lines = append(lines, prefix+mutedSty.Render(r.Timestamp.Format("2 Jan 15:04"))+
			" "+baseText.Bold(true).Render(sender)+"  "+
			baseText.Render(strings.ReplaceAll(r.Text, "\n", " ")))
	}
	return strings.Join(lines, "\n")
}

// scrollPane clips content to a w x h window (top-anchored).
func scrollPane(content string, w, h int) string {
	if h < 1 {
		h = 1
	}
	lines := strings.Split(content, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, ln := range lines {
		lines[i] = padRight(ln, w)
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines, "\n")
}

// centerView centers a block in the terminal over the painted background.
func (m Model) centerView(block string) string {
	w, h := m.width, m.height
	if w < 1 {
		w = 80
	}
	if h < 1 {
		h = 24
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, block,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceForeground(bg),
		lipgloss.WithWhitespaceBackground(bg))
}

// overlayPalette draws the ctrl+k palette centered over the frame.
func (m Model) overlayPalette(frame string, w, h int) string {
	palette := m.paletteView(min(64, w-4))
	lines := strings.Split(frame, "\n")
	pal := strings.Split(palette, "\n")
	y := (h - len(pal)) / 3
	if y < 0 {
		y = 0
	}
	palW := 0
	for _, ln := range pal {
		if n := displayWidth(ln); n > palW {
			palW = n
		}
	}
	x := (w - palW) / 2
	if x < 0 {
		x = 0
	}
	for i, ln := range pal {
		row := y + i
		if row >= len(lines) {
			break
		}
		lines[row] = spliceLine(lines[row], ln, x, w)
	}
	return strings.Join(lines, "\n")
}

// spliceLine replaces the cells of line starting at x with segment.
func spliceLine(line, segment string, x, w int) string {
	segW := displayWidth(segment)
	left := padRight(line, x)
	// Right part: cells after x+segW. Cutting ANSI text by cells needs
	// the ansi package; approximate by re-rendering plain suffix width.
	right := ""
	if total := displayWidth(line); total > x+segW {
		right = cutCells(line, x+segW, total)
	}
	return padRight(left+segment+right, w)
}

var _ = tea.KeyCtrlK
