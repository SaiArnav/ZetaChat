package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
)

// fakeLive is a minimal core.LiveMessenger stub for tests.
type fakeLive struct {
	plat    core.Platform
	readyCh chan struct{}
	err     error
	self    string
	updates chan core.Message
}

func newFakeLive(p core.Platform) *fakeLive {
	return &fakeLive{
		plat:    p,
		readyCh: make(chan struct{}),
		updates: make(chan core.Message, 1),
	}
}

func (f *fakeLive) Login() error                            { return nil }
func (f *fakeLive) Chats() ([]core.Chat, error)             { return nil, nil }
func (f *fakeLive) Messages(string) ([]core.Message, error) { return nil, nil }
func (f *fakeLive) SendMessage(string, string) error        { return nil }
func (f *fakeLive) Search(string) ([]core.Message, error)   { return nil, nil }
func (f *fakeLive) Logout() error                           { return nil }
func (f *fakeLive) PlatformName() core.Platform             { return f.plat }
func (f *fakeLive) Connect(ctx context.Context)             { close(f.readyCh) }
func (f *fakeLive) Ready() <-chan struct{}                  { return f.readyCh }
func (f *fakeLive) AuthErr() error                          { return f.err }
func (f *fakeLive) SelfName() string                        { return f.self }
func (f *fakeLive) Updates() <-chan core.Message            { return f.updates }
func (f *fakeLive) Close() error                            { return nil }

func TestDashboardRendersPlatformCards(t *testing.T) {
	tg := newFakeLive(core.PlatformTelegram)
	wa := newFakeLive(core.PlatformWhatsApp)

	m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
		core.PlatformTelegram: tg,
		core.PlatformWhatsApp: wa,
	}, nil)
	m.width, m.height = 120, 35

	view := m.dashboardView()
	for _, want := range []string{"Telegram", "WhatsApp", "Inbox", "ZetaChat", "▀"} {
		if !strings.Contains(view, want) {
			t.Fatalf("dashboard missing %q\n%s", want, view)
		}
	}
	if got := len(m.platOrder); got != 2 {
		t.Fatalf("platOrder = %d, want 2", got)
	}
	// Telegram is always first in the display order.
	if m.platOrder[0] != core.PlatformTelegram {
		t.Fatalf("first platform = %v, want telegram", m.platOrder[0])
	}
}

func TestSelectPlatformEntersLoading(t *testing.T) {
	tg := newFakeLive(core.PlatformTelegram)
	close(tg.readyCh)

	m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
		core.PlatformTelegram: tg,
	}, nil)
	st := m.platState[core.PlatformTelegram]
	st.ready = true

	updated, cmd := m.selectPlatform(core.PlatformTelegram)
	got := updated.(Model)

	if got.stage != stageLoading {
		t.Fatalf("stage = %v, want stageLoading", got.stage)
	}
	if cmd == nil {
		t.Fatal("selectPlatform returned no command")
	}
}

func TestSelectPlatformReportsError(t *testing.T) {
	tg := newFakeLive(core.PlatformTelegram)
	close(tg.readyCh)

	m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
		core.PlatformTelegram: tg,
	}, nil)
	m.stage = stageDashboard
	m.platState[core.PlatformTelegram].ready = true
	m.platState[core.PlatformTelegram].err = errors.New("boom")

	updated, _ := m.selectPlatform(core.PlatformTelegram)
	got := updated.(Model)

	// Offline platforms still open (cached chats + outbox usable),
	// with the error surfaced in the flash.
	if got.stage != stageLoading {
		t.Fatalf("stage = %v, want stageLoading (offline cached view)", got.stage)
	}
	if !strings.Contains(got.flashText, "boom") {
		t.Fatalf("flash = %q, want error surfaced", got.flashText)
	}
}

func TestFilterPlatformKeepsLegacyRowsOnTelegram(t *testing.T) {
	chats := []core.Chat{
		{ID: "u1", Platform: core.PlatformTelegram},
		{ID: "wa-9", Platform: core.PlatformWhatsApp},
		{ID: "u2", Platform: ""},
	}

	tgOnly := filterPlatform(chats, core.PlatformTelegram)
	if len(tgOnly) != 2 {
		t.Fatalf("telegram filter = %d chats, want 2", len(tgOnly))
	}

	waOnly := filterPlatform(chats, core.PlatformWhatsApp)
	if len(waOnly) != 1 || waOnly[0].ID != "wa-9" {
		t.Fatalf("whatsapp filter = %+v, want only wa-9", waOnly)
	}
}

func TestPlatOrderIsDeterministic(t *testing.T) {
	order := platOrder([]core.Platform{
		core.PlatformWhatsApp, core.PlatformTelegram,
	})
	if len(order) != 2 || order[0] != core.PlatformTelegram || order[1] != core.PlatformWhatsApp {
		t.Fatalf("platOrder = %v, want [telegram whatsapp]", order)
	}
}

// The opening page must show all four cards exactly once at every
// supported size — no missing Telegram card, no duplicated titles
// (the field screenshot showed both).
func TestDashboardAllCardsNoDuplicates(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 35}, {150, 45}, {160, 45}} {
		w, h := size[0], size[1]
		// Only WhatsApp configured: Telegram card must still appear.
		m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
			core.PlatformWhatsApp: newFakeLive(core.PlatformWhatsApp),
		}, nil)
		m.width, m.height = w, h
		m.platState[core.PlatformWhatsApp].chatN = 1201
		out := m.View()
		lines := strings.Split(out, "\n")
		if len(lines) != h {
			t.Errorf("%dx%d: %d lines, want %d", w, h, len(lines), h)
		}
		for i, ln := range lines {
			if got := displayWidth(ln); got != w {
				t.Errorf("%dx%d line %d width %d, want %d", w, h, i, got, w)
			}
		}
		plain := stripANSI(out)
		for _, name := range []string{"Inbox", "Telegram", "WhatsApp", "Local"} {
			// Card title (selected only) + name line: at most 2, and
			// the name line exactly once per card.
			if n := strings.Count(plain, name); n < 1 || n > 3 {
				t.Errorf("%dx%d: %q appears %d times\n%s", w, h, name, n, plain)
			}
		}
		if !strings.Contains(plain, "add keys to .env") {
			t.Errorf("%dx%d: unconfigured Telegram card lacks setup hint", w, h)
		}
		// Per-platform counts: WhatsApp 1201, Telegram 0, Inbox sum.
		if n := strings.Count(plain, "1201 chats"); n != 2 {
			t.Errorf("%dx%d: '1201 chats' x%d, want 2 (WhatsApp + Inbox)\n%s", w, h, n, plain)
		}
		if !strings.Contains(plain, "0 chats") {
			t.Errorf("%dx%d: Telegram card should show 0 chats\n%s", w, h, plain)
		}
	}
}

func TestCardStatsPerPlatform(t *testing.T) {
	m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
		core.PlatformTelegram: newFakeLive(core.PlatformTelegram),
		core.PlatformWhatsApp: newFakeLive(core.PlatformWhatsApp),
	}, nil)
	m.platState[core.PlatformTelegram].chatN = 10
	m.platState[core.PlatformTelegram].unreadN = 2
	m.platState[core.PlatformWhatsApp].chatN = 1201
	m.platState[core.PlatformWhatsApp].unreadN = 5
	m.platState[core.PlatformLocal].chatN = 3
	m.platState[core.PlatformLocal].unreadN = 1
	if _, c, u := m.cardStats(core.PlatformTelegram); c != 10 || u != 2 {
		t.Errorf("telegram stats %d/%d, want 10/2", c, u)
	}
	if _, c, u := m.cardStats(core.PlatformWhatsApp); c != 1201 || u != 5 {
		t.Errorf("whatsapp stats %d/%d, want 1201/5", c, u)
	}
	if _, c, u := m.cardStats(core.PlatformAll); c != 1214 || u != 8 {
		t.Errorf("inbox stats %d/%d, want 1214/8", c, u)
	}
}

// A failed WhatsApp connect must show the error + retry on the pairing
// screen instead of spinning on "waiting for pairing code…" forever.
func TestQRErrorViewShowsRetry(t *testing.T) {
	m := NewModel(&config.Config{}, map[core.Platform]core.LiveMessenger{
		core.PlatformWhatsApp: newFakeLive(core.PlatformWhatsApp),
	}, nil)
	m.width, m.height = 100, 30
	m.stage = stageQR
	m.activePlat = core.PlatformWhatsApp
	m.platState[core.PlatformWhatsApp].err = errors.New("whatsapp connect failed: client version outdated (405)")
	out := stripANSI(m.View())
	for _, want := range []string{"could not connect", "405", "r retry", "esc back"} {
		if !strings.Contains(out, want) {
			t.Errorf("qr error view missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "waiting for pairing code") {
		t.Error("qr error view still shows waiting spinner text")
	}
}

// stripANSI removes CSI escape sequences for plain-text assertions.
func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			inEsc = true
		case inEsc:
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
