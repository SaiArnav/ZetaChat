package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
)

type fakeLocal struct {
	*fakeLive
	presence  chan core.PresenceEvent
	refreshes int
	peers     int
}

func (f *fakeLocal) Presence() <-chan core.PresenceEvent { return f.presence }
func (f *fakeLocal) Refresh()                            { f.refreshes++ }
func (f *fakeLocal) PeerCount() int                      { return f.peers }

func newLocalModel() (Model, *fakeLocal) {
	fl := &fakeLocal{fakeLive: newFakeLive(core.PlatformLocal),
		presence: make(chan core.PresenceEvent, 4), peers: 1}
	m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
		core.PlatformLocal: fl,
	}, nil)
	m.width, m.height = 120, 35
	return m, fl
}

// A peer discovered live appears in the open Local list + counts
// without navigation or manual refresh.
func TestPresenceJoinUpdatesOpenList(t *testing.T) {
	m, _ := newLocalModel()
	m.stage = stageReady
	m.activePlat = core.PlatformLocal
	m.chats = []core.Chat{{ID: "local-room", Platform: core.PlatformLocal, Name: "Local room"}}
	ev := core.PresenceEvent{Platform: core.PlatformLocal, Online: true, PeerCount: 1,
		Chat: core.Chat{ID: "local-peer1", Platform: core.PlatformLocal, Name: "Friend"}}
	next, _ := m.Update(presenceMsg{ev: ev})
	nm := next.(Model)
	found := false
	for _, c := range nm.chats {
		if c.ID == "local-peer1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("peer not inserted into open list: %+v", nm.chats)
	}
	if nm.platState[core.PlatformLocal].chatN != 1 {
		t.Fatalf("chat count not updated: %+v", nm.platState[core.PlatformLocal])
	}
	if !strings.Contains(nm.flashText, "Friend is nearby") {
		t.Fatalf("no nearby flash: %q", nm.flashText)
	}
	// Leave keeps the history row.
	ev.Online = false
	next, _ = nm.Update(presenceMsg{ev: ev})
	nm = next.(Model)
	if len(nm.chats) != 2 {
		t.Fatalf("leave removed history row: %+v", nm.chats)
	}
}

// r on the dashboard and in the Local sidebar rescans immediately.
func TestRefreshKeyRescansLocal(t *testing.T) {
	m, fl := newLocalModel()
	m.stage = stageDashboard
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	nm := next.(Model)
	if fl.refreshes != 1 {
		t.Fatalf("dashboard r: refreshes=%d", fl.refreshes)
	}
	if !strings.Contains(nm.flashText, "scanning") {
		t.Fatalf("dashboard r: no scanning flash %q", nm.flashText)
	}
	nm.stage = stageReady
	nm.activePlat = core.PlatformLocal
	nm.focus = PaneSidebar
	next, cmd := nm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	_ = next.(Model)
	if fl.refreshes != 2 {
		t.Fatalf("sidebar r: refreshes=%d", fl.refreshes)
	}
	if cmd == nil {
		t.Fatal("sidebar r: expected chat reload cmd")
	}
}
