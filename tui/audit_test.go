package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"net"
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

// Errors are words, not what a program library says.
func TestErrorsArePlain(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{image.ErrFormat, "the file is damaged or of a kind that cannot be shown"},
		{fmt.Errorf("Get \"https://a.example/x?sig=1\": %w", context.DeadlineExceeded), "it took too long"},
		{io.ErrUnexpectedEOF, "the connection broke off"},
		{&net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "a.example"}}, "no connection to the internet"},
		{&os.PathError{Op: "open", Path: "/x", Err: os.ErrPermission}, "this computer does not allow it"},
		{&os.PathError{Op: "open", Path: "/x", Err: os.ErrNotExist}, "the file is no longer there"},
		{errors.New("Telegram: file reference expired (file_reference_expired)"), "Telegram: file reference expired (file_reference_expired)"},
	} {
		if s := plain(c.err); s != c.want {
			t.Errorf("%v: %q, want %q", c.err, s, c.want)
		}
	}
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.say(true, "Not sent: %v", io.ErrUnexpectedEOF)
	a.mustShow("Not sent: the connection broke off")
}

// The owner could not tell why a Telegram photo did not open: the reason has
// to be with the photo after leaving and coming back, and in the log.
func TestTelegramPhotoErrorStaysWithThePhoto(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	a := newApp(t, 120, 35, allPlatforms...)
	tgm := core.PlatformTelegram
	s := &slowService{a.demo[tgm], make(chan error), make(chan struct{}, 9)}
	a.m.plats[tgm] = s
	a.open(tgm, "asha")
	msg := core.Message{ID: "ph", Platform: tgm, ChatID: "asha", Timestamp: a.clock, Attachments: []core.Attachment{{Kind: core.KindPhoto, FileName: "photo.jpg", SizeBytes: 9000}}}
	if err := a.m.store.SaveMessages([]core.Message{msg}); err != nil {
		t.Fatal(err)
	}
	a.pickLast()
	a.keys("o")
	s.step <- errors.New("Telegram: file reference expired (file_reference_expired)")
	a.finish(s)
	a.clock = a.clock.Add(time.Minute)
	a.m.goHome()
	a.screen()
	a.open(tgm, "asha")
	a.mustShow("Not here: Telegram: file reference expired", "o tries again")
	if !strings.Contains(logged.String(), "download: telegram photo: Telegram: file reference expired") {
		t.Errorf("log: %s", logged.String())
	}
}

func TestTimesAreLocal(t *testing.T) {
	india := time.FixedZone("IST", 5*3600+1800)
	now := time.Date(2026, 12, 31, 0, 20, 0, 0, india)
	sent := time.Date(2026, 12, 30, 18, 10, 0, 0, time.UTC) // 23:40 on the 30th there
	if s := dayName(sent, now); s != "Yesterday" {
		t.Error(s)
	}
	if s := shortTime(sent, now); s != "Wed" {
		t.Error(s)
	}
	if s := (msgView{now: now, m: core.Message{Timestamp: sent}}).clock(); s != "23:40" {
		t.Error(s)
	}
	if s := shortTime(now.Add(3*time.Minute), now); s != "00:23" { // the other clock is ahead
		t.Error(s)
	}
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	after := time.Date(2026, 10, 25, 12, 0, 0, 0, berlin) // that night had 25 hours
	if s := dayName(time.Date(2026, 10, 24, 0, 30, 0, 0, berlin), after); s != "Yesterday" {
		t.Error(s)
	}
}

func TestUnreadOnlyCountsWhatWasNotSeen(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	n := func(id string) int { return a.m.chat(chatKey{Platform: wa, ChatID: id}).UnreadCount }
	if n("trek") != 0 {
		t.Fatal("opening does not read")
	}
	a.demo[wa].Say("trek", "Mina", "one")
	a.settle()
	if n("trek") != 0 {
		t.Error("an open chat has unread messages")
	}
	a.send(tea.BlurMsg{})
	a.demo[wa].Say("trek", "Mina", "two")
	a.demo[wa].Say("mum", "Mum", "three")
	a.settle()
	if n("trek") != 1 || n("mum") != 1 {
		t.Errorf("away: %d and %d", n("trek"), n("mum"))
	}
	a.send(tea.FocusMsg{})
	a.settle()
	if n("trek") != 0 || n("mum") != 1 {
		t.Errorf("back: %d and %d", n("trek"), n("mum"))
	}
}

// Long names, links and polls stay inside; the time keeps its place.
func TestLongThingsStayInside(t *testing.T) {
	long := "https://example.org/" + strings.Repeat("path-without-a-space/", 12)
	for _, l := range looks() {
		for _, z := range []image.Point{{48, 16}, {80, 24}, {120, 35}, {150, 45}} {
			g := newGlass(t, graphics.None, z.X, z.Y)
			g.m.setTheme(l.theme, l.mode)
			name := strings.Repeat("Maximiliane-Wolfe ", 6)
			g.m.putChats(core.Chat{ID: "long", Platform: wa, IsGroup: true, Name: name, UpdatedAt: g.clock.Add(time.Hour)})
			q := &core.Quote{ID: "1", Sender: name, Text: long + "\nsecond line"}
			if err := g.m.store.SaveMessages([]core.Message{
				{ID: "1", Platform: wa, ChatID: "long", Timestamp: g.clock, Sender: core.User{ID: "a", DisplayName: name}, Text: long},
				{ID: "2", Platform: wa, ChatID: "long", Timestamp: g.clock, Out: true, ReplyTo: q, Text: "Poll: " + strings.Repeat("Where shall we go? ", 9) + "\n  - Beach\n  - " + strings.Repeat("Hills ", 40)},
				{ID: "3", Platform: wa, ChatID: "long", Timestamp: g.clock, Sender: core.User{ID: "a", DisplayName: name}, Attachments: []core.Attachment{{Kind: core.KindFile, FileName: strings.Repeat("contract", 20) + ".pdf"}}},
			}); err != nil {
				t.Fatal(err)
			}
			g.open(wa, "long")
			g.check(fmt.Sprint(l, z))
			g.places(fmt.Sprint(l, z))
			g.mustShow("Hills")
			if z.Y > 30 {
				g.mustShow("- Beach")
			}
			g.keys("ctrl+k")
			g.check("palette")
			g.keys("esc", "up", "enter")
			g.check("actions")
		}
	}
}
