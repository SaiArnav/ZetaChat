package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
)

type adSpy struct {
	*demo.Adapter
	ad           *core.Ad
	seen, opened []string
	typing       int
}

func (a *adSpy) Ad(_ context.Context, chatID string) (*core.Ad, error) {
	if chatID != "trek" {
		return nil, nil
	}
	return a.ad, nil
}
func (a *adSpy) AdSeen(_, id string) error         { a.seen = append(a.seen, id); return nil }
func (a *adSpy) AdOpened(_, id string) error       { a.opened = append(a.opened, id); return nil }
func (a *adSpy) SendTyping(_ string, _ bool) error { a.typing++; return nil }

func TestSponsoredMessage(t *testing.T) {
	for _, size := range sizes {
		a := newApp(t, size[0], size[1], allPlatforms...)
		s := &adSpy{Adapter: a.demo[wa], ad: &core.Ad{ID: "x1", Title: "Quiet Tents", Text: "Tents that do not flap in the wind.\x1b[2J", Button: "Look at them", URL: "https://tents.example/a?b=1", Sponsor: "Paid by Tent Works"}}
		a.m.plats[wa] = s
		var opened []string
		a.m.opt.Open = func(p string) error { opened = append(opened, p); return nil }
		a.open(wa, "mum")
		if strings.Contains(a.screen(), "Sponsored") {
			t.Fatal("in a chat that has none")
		}
		a.open(wa, "trek")
		a.mustShow("Sponsored", "Quiet Tents", "Tents that do not flap", "Look at them")
		if strings.Contains(a.screen(), "\x1b[2J") {
			t.Fatal("a command for the terminal came through")
		}
		_, cmd := a.m.Update(lookMsg{})
		a.run(cmd)
		_, cmd = a.m.Update(lookMsg{})
		a.run(cmd)
		if strings.Join(s.seen, " ") != "x1" {
			t.Fatalf("%v: seen: %v", size, s.seen)
		}
		a.clickZone("ad", 0)
		a.mustShow("Open tents.example", "Paid by")
		if len(opened) > 0 {
			t.Fatal("opened without asking")
		}
		a.keys("enter")
		if strings.Join(opened, " ") != s.ad.URL || strings.Join(s.opened, " ") != "x1" {
			t.Fatalf("opened %v, told %v", opened, s.opened)
		}
		// It is no message: selecting starts at the newest real one.
		a.send(tea.KeyMsg{Type: tea.KeyUp})
		if p := a.m.open.picked; p >= 0 && p != len(a.m.open.msgs)-1 {
			t.Fatalf("picked %d of %d", p, len(a.m.open.msgs))
		}
	}
}

func TestAdWithAnotherKindOfAddress(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.plats[wa] = &adSpy{Adapter: a.demo[wa], ad: &core.Ad{ID: "x", Text: "Hi", URL: "file:///C:/Windows/System32/calc.exe"}}
	a.m.opt.Open = func(string) error { t.Fatal("opened"); return nil }
	a.open(wa, "trek")
	a.clickZone("ad", 0)
	a.keys("enter")
}

func TestTelegramAlwaysHearsThatIType(t *testing.T) {
	tg := core.PlatformTelegram
	a := newApp(t, 120, 35, allPlatforms...)
	s := &adSpy{Adapter: a.demo[tg]}
	a.m.plats[tg] = s
	a.m.set.Privacy.Typing = false
	id := ""
	for _, c := range a.m.chats {
		if c.Platform == tg {
			id = c.ID
		}
	}
	a.open(tg, id)
	a.send(keyMsg("h"))
	if s.typing == 0 {
		t.Fatal("Telegram's terms forbid to hide it")
	}
}

func TestOnceOnlyMediaStaysOnThePhone(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	_ = a.m.store.SaveMessages([]core.Message{{ID: "one", Platform: wa, ChatID: "mum", Timestamp: a.clock,
		Attachments: []core.Attachment{{Kind: core.KindPhoto, FileName: "photo.jpg", Once: true, Width: 40, Height: 30}}}})
	a.m.reload()
	a.mustShow("opens once, on your phone")
	q := a.lastMsg()
	if a.m.preview(q, 30, 10) != nil {
		t.Error("shown")
	}
	for _, x := range a.m.msgActions(q) {
		if x.id == "open" || x.id == "save" || x.id == "saveas" {
			t.Errorf("offers %q", x.label)
		}
	}
	if a.run(a.m.fetchMedia(q, t.TempDir())); len(a.m.transfers) > 0 {
		t.Error("fetched")
	}
}

func TestDisappearingMessagesGo(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.clock = time.Now()
	a.open(wa, "mum")
	q := core.Message{ID: "zz", Platform: wa, ChatID: "mum", Text: "burn after reading", Timestamp: a.clock, Expires: a.clock.Add(time.Hour),
		Attachments: []core.Attachment{{Kind: core.KindFile, FileName: "plan.txt"}}}
	_ = os.MkdirAll(a.m.store.MediaDir(), 0o700)
	mine := filepath.Join(t.TempDir(), "mine.txt")
	for _, p := range []string{a.m.mediaPath(q), mine} {
		_ = os.WriteFile(p, []byte("x"), 0o600)
	}
	other := q
	other.ID, other.Attachments = "zy", []core.Attachment{{Kind: core.KindFile, FileName: "mine.txt", URL: mine}}
	_ = a.m.store.SaveMessages([]core.Message{other})
	a.run(a.m.onIncoming(incomingMsg{plat: wa, m: q}))
	_ = a.m.store.SaveMessages([]core.Message{q})
	a.m.reload()
	a.mustShow("burn after reading")
	a.clock = a.clock.Add(2 * time.Hour)
	a.dispatch(a.m.dropExpired()())
	if s := a.screen(); strings.Contains(s, "burn after") {
		t.Fatalf("still there:\n%s", s)
	}
	if _, err := os.Stat(a.m.mediaPath(q)); err == nil {
		t.Error("its file stays")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("a file of the user's own is gone")
	}
}

func TestDeleteAllThatIsKeptHere(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	a.run(a.m.openStorage(func() {}))
	a.choosing("Delete all chats")
	a.mustShow("Your accounts stay linked", "waiting to be sent stay")
	a.choosing("Keep them")
	if a.m.quitting {
		t.Fatal("deleted")
	}
	a.run(a.m.openStorage(func() {}))
	a.choosing("Delete all chats")
	a.choosing("Delete them and close")
	if cs, _ := a.m.store.CachedChats(); len(cs) > 0 || !a.m.quitting {
		t.Fatalf("%d chats left, closing: %v", len(cs), a.m.quitting)
	}
}

func TestTheNextAdIsReportedToo(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	s := &adSpy{Adapter: a.demo[wa], ad: &core.Ad{ID: "x1", Text: "One"}}
	a.m.plats[wa] = s
	a.open(wa, "trek")
	look := func() {
		_ = a.screen()
		_, cmd := a.m.Update(lookMsg{})
		a.run(cmd)
	}
	look()
	for _, id := range []string{"x1", "x2"} { // the same again is no news
		a.send(adMsg{a.m.openKey(), &core.Ad{ID: id, Text: "Two"}})
		look()
	}
	if strings.Join(s.seen, " ") != "x1 x2" {
		t.Fatalf("seen: %v", s.seen)
	}
}

func TestListShowsWhatIsLeft(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.clock = time.Now()
	q := core.Message{ID: "zz", Platform: wa, ChatID: "mum", Text: "burn after reading", Timestamp: a.clock, Expires: a.clock.Add(time.Hour)}
	_ = a.m.store.SaveMessages([]core.Message{{ID: "zx", Platform: wa, ChatID: "mum", Text: "this one stays", Timestamp: a.clock.Add(-time.Second)}, q})
	a.run(a.m.onIncoming(incomingMsg{plat: wa, m: q}))
	a.clock = a.clock.Add(2 * time.Hour)
	a.dispatch(a.m.dropExpired()())
	if c := a.m.chat(chatKey{Platform: wa, ChatID: "mum"}); c.LastMessage == nil || c.LastMessage.Text != "this one stays" {
		t.Fatalf("%+v", c.LastMessage)
	}
}
