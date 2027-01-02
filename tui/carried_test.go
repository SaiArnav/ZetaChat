package tui

// Behaviour the first interface had tests for, checked on this one.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestPhoneNumberIsShownOnce(t *testing.T) {
	a := newApp(t, 160, 45, allPlatforms...)
	named := core.Chat{ID: "n1", Platform: wa, Name: "Priya Sharma", Phone: "+15550100", UpdatedAt: a.clock}
	bare := core.Chat{ID: "n2", Platform: wa, Name: "+15550177", Phone: "+15550177", UpdatedAt: a.clock}
	a.m.putChats(named, bare)
	a.open(wa, "n1")
	a.mustShow("Priya Sharma", "+15550100")
	a.open(wa, "n2")
	head := rows(a.m.draw())[:4]
	if n := strings.Count(strings.Join(head, "\n"), "+15550177"); n > 3 { // list, title and details
		t.Fatalf("the number stands there %d times:\n%s", n, strings.Join(head, "\n"))
	}
	a.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	for i, r := range rows(a.m.draw()) {
		if width(r) != 80 {
			t.Fatalf("row %d is %d wide", i, width(r))
		}
	}
}

func TestLongListKeepsChosenChatInView(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 20}, {160, 45}} {
		a := newApp(t, size[0], size[1], allPlatforms...)
		var cs []core.Chat
		for i := range 40 {
			cs = append(cs, core.Chat{ID: fmt.Sprint("x", i), Platform: wa, Name: fmt.Sprintf("Chat %02d", i), UpdatedAt: a.clock.Add(-time.Duration(i+500) * time.Hour)})
		}
		a.m.putChats(cs...)
		a.keys("3")
		if a.m.open != nil && size[0] < 100 {
			a.keys("esc")
		}
		for range 60 {
			a.keys("down")
		}
		a.mustShow("Chat 39")
		if got := rows(a.m.draw()); len(got) != size[1] || width(got[0]) != size[0] {
			t.Fatalf("%dx%d", width(got[0]), len(got))
		}
	}
}

func TestNewestChatFirst(t *testing.T) {
	now := time.Now()
	cs := []core.Chat{
		{Name: "old", UpdatedAt: now.Add(-2 * time.Hour)}, {Name: "new", UpdatedAt: now},
		{Name: "mid", UpdatedAt: now.Add(-time.Minute)}, {Name: "never"},
		{Name: "pinned", Pinned: true, UpdatedAt: now.Add(-99 * time.Hour)},
	}
	sortChats(cs)
	for i, want := range []string{"pinned", "new", "mid", "old", "never"} {
		if cs[i].Name != want {
			t.Fatalf("%d is %s, not %s", i, cs[i].Name, want)
		}
	}
}

func TestOneServiceWithBigCounts(t *testing.T) {
	for _, size := range append([][2]int{{60, 20}, {160, 45}}, sizes...) {
		a := newApp(t, size[0], size[1], wa)
		a.m.putChats(core.Chat{ID: "big", Platform: wa, Name: "Busy", UnreadCount: 123456, UpdatedAt: a.clock})
		a.mustShow("Inbox", "Telegram", "WhatsApp", "Local")
		for i, r := range rows(a.m.draw()) {
			if width(r) != size[0] {
				t.Fatalf("%v: row %d is %d wide", size, i, width(r))
			}
		}
	}
}

func TestWrapKeepsIndent(t *testing.T) {
	ls := wrap("    indented  code\nsee https://example.com/"+strings.Repeat("a", 60), 30)
	for _, l := range ls {
		if width(l) > 30 {
			t.Errorf("%q is %d wide", l, width(l))
		}
	}
	if !strings.HasPrefix(ls[0], "    indented") {
		t.Errorf("%q", ls[0])
	}
}

func TestComposerGrowsButNotForever(t *testing.T) {
	a := newApp(t, 100, 40, allPlatforms...)
	a.open(wa, "trek")
	if n := a.m.composerRows(60); n != 3 { // room to write in
		t.Fatalf("empty: %d rows", n)
	}
	a.typeText("M") // a capital letter is text, not a command
	if a.m.edit.text != "M" {
		t.Fatalf("%q", a.m.edit.text)
	}
	a.m.edit.set(strings.Repeat("word ", 800))
	if n := a.m.composerRows(60); n < 4 || n > 8 {
		t.Fatalf("full: %d rows", n)
	}
	a.mustShow("Weekend trek")
}

// The message is on screen before any service has answered.
func TestOwnMessageShowsAtOnce(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	n := len(a.m.open.msgs)
	a.typeText("hello world")
	a.m.update(keyMsg("enter")) // its command is not run
	if len(a.m.open.msgs) != n+1 || a.m.edit.text != "" || !a.lastMsg().Out {
		t.Fatalf("%d messages, %q left", len(a.m.open.msgs), a.m.edit.text)
	}
	a.mustShow("hello world")
}

func TestEditedTextReplacesOldOnScreen(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	a.mustShow("12 km, mostly shade")
	var id string
	for _, x := range a.m.open.msgs {
		if x.Text == "12 km, mostly shade" {
			id = x.ID
		}
	}
	ev := core.Event{Kind: core.EventEdited, Platform: wa, ChatID: "trek", MessageIDs: []string{id}, Text: "14 km, no shade"}
	if err := a.m.store.ApplyEvent(ev); err != nil {
		t.Fatal(err)
	}
	a.run(a.m.onEvent(wa, ev))
	a.mustShow("14 km, no shade")
	if strings.Contains(a.screen(), "12 km") {
		t.Fatal("the old text is still there")
	}
}

func TestPeopleNearbyComeAndGo(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	lan := core.PlatformLocal
	ev := core.PresenceEvent{Platform: lan, Online: true, PeerCount: 3, Chat: core.Chat{ID: "friend", Platform: lan, Name: "Friend"}}
	a.clock = a.clock.Add(time.Minute) // the penguin does not chatter
	a.m.onPresence(ev)
	a.mustShow("3 people nearby", "Friend is nearby")
	a.keys("4")
	a.mustShow("Friend")
	ev.Online, ev.PeerCount = false, 2
	a.m.onPresence(ev)
	for _, s := range a.m.chats {
		if s.ID == "friend" {
			t.Fatal("somebody who only walked past stays in the list")
		}
	}
	// With whom something was written, that stays.
	ev.Chat.LastMessage = &core.Message{ID: "1", Platform: lan, ChatID: "friend", Text: "see you", Timestamp: a.clock}
	ev.Chat.UpdatedAt, ev.Online = a.clock, true
	a.m.onPresence(ev)
	ev.Online = false
	a.m.onPresence(ev)
	a.mustShow("Friend")
	if a.m.online[chatKey{Platform: lan, ChatID: "friend"}].On {
		t.Fatal("still online")
	}
	a.m.goHome()
	a.mustShow("2 people nearby")
}

type rescans struct {
	core.LiveMessenger
	n int
}

func (r *rescans) Refresh() { r.n++ }

func TestLookAgainForPeople(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	r := &rescans{LiveMessenger: a.m.plats[core.PlatformLocal]}
	a.m.plats[core.PlatformLocal] = r
	a.keys("r")
	if r.n != 1 {
		t.Fatalf("home: %d", r.n)
	}
	a.keys("4", "esc", "r")
	if r.n != 2 {
		t.Fatalf("list: %d", r.n)
	}
}

// Chats kept by the first version have no service in the database.
func TestOldChatsBelongToTelegram(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	if err := a.m.store.SaveChats([]core.Chat{{ID: "u2", Name: "From before", UpdatedAt: a.clock}}); err != nil {
		t.Fatal(err)
	}
	b := New(Options{Settings: a.m.set, Store: a.m.store, Adapters: a.m.opt.Adapters, Now: a.m.opt.Now})
	defer b.stop()
	b.w, b.h = 120, 35
	b.openPlatform(1)
	if s := strings.Join(rows(b.draw()), "\n"); !strings.Contains(s, "From before") {
		t.Fatal(s)
	}
	b.openPlatform(2)
	if strings.Contains(strings.Join(rows(b.draw()), "\n"), "From before") {
		t.Fatal("shown under WhatsApp too")
	}
}
