package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
)

func goldenModel(w, h int) Model {
	now := time.Now()
	m := Model{
		stage:        stageReady,
		width:        w,
		height:       h,
		sidebarWidth: 32,
		activePlat:   core.PlatformAll,
		platOrder:    []core.Platform{core.PlatformTelegram, core.PlatformWhatsApp},
		platState: map[core.Platform]*platformState{
			core.PlatformTelegram: {ready: true, selfName: "Arnav", chatN: 2, unreadN: 3},
			core.PlatformWhatsApp: {ready: true, selfName: "Arnav", chatN: 1, unreadN: 1},
		},
		chats: []core.Chat{
			{ID: "u1", Platform: core.PlatformTelegram, Name: "Priya Sharma", UnreadCount: 3,
				UpdatedAt:   now.Add(-5 * time.Minute),
				LastMessage: &core.Message{Text: "see you at 7?", Timestamp: now.Add(-5 * time.Minute), Sender: core.User{DisplayName: "Priya"}}},
			{ID: "9199@s.whatsapp.net", Platform: core.PlatformWhatsApp, Name: "Mom", UnreadCount: 1,
				UpdatedAt:   now.Add(-time.Hour),
				LastMessage: &core.Message{Text: "call when free", Timestamp: now.Add(-time.Hour)}},
			{ID: "g2", Platform: core.PlatformTelegram, Name: "Go Gophers", IsGroup: true,
				UpdatedAt:   now.Add(-26 * time.Hour),
				LastMessage: &core.Message{Text: "generics deep dive", Timestamp: now.Add(-26 * time.Hour), Sender: core.User{DisplayName: "Ravi"}}},
		},
		allChats: nil,
		chatIdx:  0,
		messages: []core.Message{
			{ID: "1", Platform: core.PlatformTelegram, ChatID: "u1", Text: "hey! are we still on for dinner?",
				Timestamp: now.Add(-10 * time.Minute), Sender: core.User{DisplayName: "Priya Sharma"}},
			{ID: "2", Platform: core.PlatformTelegram, ChatID: "u1", Text: "yes, booked the place near the lake",
				Timestamp: now.Add(-9 * time.Minute), Out: true, Status: core.StatusRead},
			{ID: "3", Platform: core.PlatformTelegram, ChatID: "u1", Text: "see you at 7?",
				Timestamp: now.Add(-5 * time.Minute), Sender: core.User{DisplayName: "Priya Sharma"}},
			{ID: "local-x", ClientID: "x", Platform: core.PlatformTelegram, ChatID: "u1",
				Text: "on my way", Timestamp: now, Out: true, Status: core.StatusQueued},
		},
		composer:     textarea.New(),
		search:       textinput.New(),
		paletteInput: textinput.New(),
		viewport:     newMessagesViewport(),
		outboxQueued: 1,
		spinner:      spinner.New(),
	}
	m.allChats = m.chats
	m.composer.Prompt = "❯ "
	m.composer.Placeholder = "Message…  (shift+enter = newline)"
	m.composer.ShowLineNumbers = false
	return m.syncComposer().refreshMessagesView()
}

// Every rendered line must be exactly terminal-width cells and the frame
// exactly terminal-height lines, at every supported size.
func TestGoldenFrameDimensions(t *testing.T) {
	for _, size := range [][2]int{{60, 20}, {80, 24}, {120, 35}, {160, 45}} {
		w, h := size[0], size[1]
		for _, stage := range []stage{stageReady, stageDashboard} {
			m := goldenModel(w, h)
			m.stage = stage
			out := m.View()
			lines := strings.Split(out, "\n")
			if len(lines) != h {
				t.Errorf("%dx%d stage %v: %d lines, want %d", w, h, stage, len(lines), h)
			}
			for i, ln := range lines {
				if got := displayWidth(ln); got != w {
					t.Errorf("%dx%d stage %v line %d: width %d, want %d\n%q", w, h, stage, i, got, w, ln)
				}
			}
		}
	}
}

func TestPowerLayoutPanels(t *testing.T) {
	out := goldenModel(160, 45).View()
	for _, want := range []string{"[1] Chats", "[2] Priya Sharma", "[3] Info", "Telegram", "WhatsApp", "Inbox", "◷", "queued"} {
		if !strings.Contains(out, want) {
			t.Errorf("160-col view missing %q", want)
		}
	}
	out = goldenModel(120, 35).View()
	if strings.Contains(out, "[3] Info") {
		t.Error("info panel should collapse below 130 cols")
	}
}

func TestOpeningPageLogos(t *testing.T) {
	m := goldenModel(120, 35)
	m.stage = stageDashboard
	out := m.View()
	for _, want := range []string{"Telegram", "WhatsApp", "Inbox", "▀", "chats", "unread"} {
		if !strings.Contains(out, want) {
			t.Errorf("opening page missing %q", want)
		}
	}
}

func TestCapitalMWhileTyping(t *testing.T) {
	m := goldenModel(100, 24)
	m.focus = PaneComposer
	m.composer.Focus()
	m.mouseOn = true
	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
	nm := got.(Model)
	if !nm.mouseOn {
		t.Fatal("capital M while typing toggled mouse")
	}
	if !strings.Contains(nm.composer.Value(), "M") {
		t.Fatalf("composer = %q, want M typed", nm.composer.Value())
	}
}

func TestSearchInputVisible(t *testing.T) {
	m := goldenModel(100, 24)
	m.searchMode = true
	m.search.SetValue("dinner")
	m.search.Focus()
	m.searchResults = localSearch(m.messages, "dinner")
	out := m.View()
	if !strings.Contains(out, "dinner") || !strings.Contains(out, "Search") {
		t.Fatalf("search input/results not visible:\n%s", out)
	}
}

func TestWrapPreservesIndentAndLongWords(t *testing.T) {
	lines := wrapText("    indented  code\nsee https://example.com/"+strings.Repeat("a", 60), 30)
	for _, ln := range lines {
		if displayWidth(ln) > 30 {
			t.Errorf("line too wide: %q (%d)", ln, displayWidth(ln))
		}
	}
	if !strings.HasPrefix(lines[0], "    indented") {
		t.Errorf("indent lost: %q", lines[0])
	}
}

func TestSidebarScrollWindow(t *testing.T) {
	m := goldenModel(80, 24)
	for i := 0; i < 40; i++ {
		m.chats = append(m.chats, core.Chat{ID: string(rune('a' + i%26)), Name: "Chat", Platform: core.PlatformTelegram})
	}
	m.chatIdx = 39
	out := m.View()
	lines := strings.Split(out, "\n")
	if len(lines) != 24 {
		t.Fatalf("frame %d lines, want 24", len(lines))
	}
	for i, ln := range lines {
		if displayWidth(ln) != 80 {
			t.Fatalf("line %d width %d", i, displayWidth(ln))
		}
	}
}

var _ = config.Config{}

// TestWriteOpeningProof renders opening-page ANSI proofs when
// ZETACHAT_PROOF=1 (used to regenerate the shipped proof files).
func TestWriteOpeningProof(t *testing.T) {
	if os.Getenv("ZETACHAT_PROOF") != "1" {
		t.Skip("proof generation only")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	dir := os.Getenv("ZETACHAT_PROOF_DIR")
	if dir == "" {
		dir = "."
	}
	for _, size := range []struct {
		w, h int
		name string
	}{{120, 35, "opening-v2-120cols.ansi.txt"}, {150, 45, "opening-v2-150cols.ansi.txt"}} {
		m := goldenModel(size.w, size.h)
		m.adapters = map[core.Platform]core.LiveMessenger{
			core.PlatformTelegram: newFakeLive(core.PlatformTelegram),
			core.PlatformWhatsApp: newFakeLive(core.PlatformWhatsApp),
		}
		m.stage = stageDashboard
		m.platState[core.PlatformTelegram].chatN = 342
		m.platState[core.PlatformWhatsApp].chatN = 1201
		out := m.View()
		for i, ln := range strings.Split(out, "\n") {
			if got := displayWidth(ln); got != size.w {
				t.Fatalf("%s line %d width %d, want %d", size.name, i, got, size.w)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, size.name), []byte(out+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
