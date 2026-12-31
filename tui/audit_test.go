package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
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

// A sticker has no background of its own: the bubble shows through, with and
// without real pictures, also while its message is chosen.
func TestTransparentStickerStandsOnItsBubble(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for y := 156; y < 356; y++ {
		for x := 156; x < 356; x++ {
			im.Set(x, y, color.RGBA{250, 20, 20, 255})
		}
	}
	path := filepath.Join(t.TempDir(), "s.png")
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, l := range looks() {
		for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.None} {
			a := newApp(t, 120, 35, allPlatforms...)
			a.m.useScreen(graphics.New(&bytes.Buffer{}, proto, 10, 20))
			a.m.setTheme(l.theme, l.mode)
			a.open(wa, "mum")
			msg := core.Message{ID: "st", Platform: wa, ChatID: "mum", Timestamp: a.clock, Attachments: []core.Attachment{{Kind: core.KindSticker, FileName: "s.png", URL: path, Width: 512, Height: 512}}}
			if err := a.m.store.SaveMessages([]core.Message{msg}); err != nil {
				t.Fatal(err)
			}
			a.m.reload()
			for _, chosen := range []bool{false, true} {
				if chosen {
					a.pickLast()
				}
				a.screen()
				a.wait("the sticker", func() bool { a.screen(); return a.m.photos.idle() })
				c := a.m.draw()
				p := a.m.preview(a.lastMsg(), a.m.open.picW, a.m.open.picH)
				if p == nil {
					t.Fatal("no preview")
				}
				bubble := Color(0)
				for i, row := range rows(c) {
					if x := strings.Index(row, "Sticker"); x > 0 {
						bubble = c.cells[i*c.W+width(row[:x])].st.BG
					}
				}
				at := -1 // the red middle
				for i, q := range c.cells {
					if q.st.BG == rgb(0xfa1414) {
						at = i
						break
					}
				}
				if at < 0 {
					t.Fatalf("%v %v: no sticker\n%s", l, proto, a.screen())
				}
				inside, outside := c.cells[at-3].st.BG, bubble
				if inside != outside {
					t.Errorf("%v %v chosen %v: %06x behind the sticker, %06x around it", l, proto, chosen, inside, outside)
				}
			}
		}
	}
}
