package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// timers runs what a command waits for, up to d, and returns what comes back.
func timers(cmd tea.Cmd, d time.Duration) []tea.Msg {
	if cmd == nil {
		return nil
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	select {
	case msg := <-got:
		if b, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			res := make(chan []tea.Msg, len(b))
			for _, c := range b {
				go func() { res <- timers(c, d) }()
			}
			for range b {
				out = append(out, <-res...)
			}
			return out
		}
		return []tea.Msg{msg}
	case <-time.After(d):
		return nil
	}
}

// Bubble Tea draws nothing after an empty message, so what runs out needs a
// real one.
func TestTypingAndNoticesEndByThemselves(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	a.m.set.Pet.On = false
	a.m.applySettings()
	quick := func(d time.Duration, m tea.Msg) tea.Cmd { return tea.Tick(d/100, func(time.Time) tea.Msg { return m }) }
	later = quick
	t.Cleanup(func() { later = after })

	_, cmd := a.m.Update(eventMsg{plat: wa, ev: core.Event{Kind: core.EventTyping, Platform: wa, ChatID: "trek", On: true, User: core.User{DisplayName: "Mina"}}})
	a.mustShow("Mina is typing")
	a.clock = a.clock.Add(9 * time.Second)
	if !hasLook(timers(cmd, 500*time.Millisecond)) {
		t.Error("nothing draws the screen when typing ends")
	}
	if strings.Contains(a.screen(), "Mina is typing") {
		t.Error("still typing")
	}

	_, cmd = a.m.Update(errMsg{"That did not work", core.ErrOffline})
	a.mustShow("That did not work")
	a.clock = a.clock.Add(6 * time.Second)
	if !hasLook(timers(cmd, 500*time.Millisecond)) {
		t.Error("nothing draws the screen when a notice ends")
	}
	if strings.Contains(a.screen(), "That did not work") {
		t.Error("the notice stays")
	}
}

func hasLook(ms []tea.Msg) bool {
	for _, m := range ms {
		if _, ok := m.(lookMsg); ok {
			return true
		}
	}
	return false
}

func TestNamesStayOnOneLine(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.putChats(core.Chat{ID: "x", Platform: wa, Name: "Two\nlines\tand\x1b[31m red\u202e", UpdatedAt: a.clock})
	a.mustShow("Two lines and[31m red")
}
