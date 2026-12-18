package tui

import (
	"fmt"
	"time"
)

// statusBar is the one-line footer: connection/outbox state on the left,
// contextual key hints on the right. Flash/error replaces the left side
// briefly.
func (m Model) footerBar(l Layout) string {
	var left string
	switch {
	case m.flashText != "" && time.Now().Before(m.flashUntil):
		if m.flashIsErr {
			left = errorStyle.Render(" " + truncateRight(m.flashText, l.W/2))
		} else {
			left = flashStyle.Render(" " + truncateRight(m.flashText, l.W/2))
		}
	default:
		left = " " + m.connectionSummary()
		if m.outboxQueued > 0 {
			left += dimStyle.Render(fmt.Sprintf(" · ◷ %d queued", m.outboxQueued))
		}
		if m.outboxFailed > 0 {
			left += errorStyle.Render(fmt.Sprintf(" · ! %d failed (r retry)", m.outboxFailed))
		}
		if m.cached {
			left += dimStyle.Render(" · cached")
		}
	}
	right := dimStyle.Render(m.keyHints()) + " "
	return barLine(left, right, l.W)
}

// connectionSummary: "● online" when any platform is ready, else offline.
func (m Model) connectionSummary() string {
	online := 0
	for _, p := range m.platOrder {
		if st := m.platState[p]; st != nil && st.ready && st.err == nil {
			online++
		}
	}
	if online > 0 {
		return flashStyle.Render("●") + baseText.Render(" online")
	}
	return mutedSty.Render("○ offline")
}

// keyHints are contextual to the focused pane / mode.
func (m Model) keyHints() string {
	switch {
	case m.confirming:
		return "enter send · esc cancel"
	case m.searchMode:
		return "↑/↓ results · enter jump · esc close"
	case m.focus == PaneComposer:
		return "enter send · shift+enter newline · esc panes"
	case m.focus == PaneSidebar:
		return "j/k move · enter open · / search · ctrl+k jump · ? help"
	case m.focus == PaneMessages:
		return "j/k scroll · i reply · e edit queued · r retry · d delete · ? help"
	case m.focus == PaneInfo:
		return "1/2/3 panes · ? help · q quit"
	default:
		return "? help · q quit"
	}
}
