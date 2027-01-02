package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/settings"
	"github.com/SaiArnav/ZetaChat/storage"
)

// app drives the real model with the sample services. Its clock only moves
// when a test says so.
type app struct {
	heard int            // how many late answers about sending came
	late  []chan tea.Msg // commands that had no result in time
	t     *testing.T
	m     *Model
	clock time.Time
	demo  map[core.Platform]*demo.Adapter
}

func newApp(t *testing.T, w, h int, plats ...core.Platform) *app {
	t.Helper()
	st, err := storage.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a := &app{t: t, clock: time.Date(2026, 10, 14, 19, 45, 0, 0, time.UTC), demo: map[core.Platform]*demo.Adapter{}}
	all := map[core.Platform]core.LiveMessenger{}
	for _, p := range plats {
		d := demo.New(p, func() time.Time { return a.clock })
		d.Delay = 0
		a.demo[p], all[p] = d, d
	}
	a.m = New(Options{Settings: settings.Default(), Store: st, Adapters: all, Profile: termenv.TrueColor, Now: func() time.Time { return a.clock }})
	t.Cleanup(func() { a.m.stop(); a.m.loading.Wait() })
	a.send(tea.WindowSizeMsg{Width: w, Height: h})
	for _, p := range plats {
		a.demo[p].Connect(a.m.ctx)
	}
	a.settle()
	for i := 0; i < 500 && !a.loaded(plats); i++ {
		time.Sleep(10 * time.Millisecond)
		a.settle()
	}
	return a
}

func (a *app) loaded(plats []core.Platform) bool {
	for _, p := range plats {
		if !slices.ContainsFunc(a.m.chats, func(c core.Chat) bool { return c.Platform == p }) {
			return false
		}
	}
	return true
}

var allPlatforms = []core.Platform{core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal}

func (a *app) send(msg tea.Msg) { a.run(a.m.update(msg)) }

// run executes commands until none is left. Commands that wait for the
// network are not started here; settle feeds what the services have sent.
func (a *app) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(150 * time.Millisecond): // a timer or a listener, or a slow computer
		a.late = append(a.late, done)
		return
	}
	a.dispatch(msg)
}

// lateResults hands over what took longer than run waited. Timers stay out.
func (a *app) lateResults() (some bool) {
	late := a.late
	a.late = nil
	for _, c := range late {
		select {
		case msg := <-c:
			switch msg.(type) {
			case chatsMsg, foldersMsg, olderMsg, aroundMsg, foundMsg, historyMsg, sentMsg, fetchMsg, mediaMsg, groupMsg, laterMsg, eventAppliedMsg, noteMsg, errMsg:
				if _, ok := msg.(sentMsg); ok {
					a.heard++
				}
				some = true
				a.dispatch(msg)
			}
		default:
			a.late = append(a.late, c)
		}
	}
	return some
}

func (a *app) dispatch(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			a.run(c)
		}
	default:
		if seq := sequence(msg); seq != nil {
			for _, c := range seq {
				a.run(c)
			}
			return
		}
		switch msg.(type) {
		case incomingMsg, eventMsg, presenceMsg:
			return // settle does these, without leaving a listener behind
		}
		a.run(a.m.update(msg))
	}
}

func (a *app) settle() {
	a.settleOnce()
	if !a.onTheWay() {
		return
	}
	heard := a.heard
	for end := time.Now().Add(5 * time.Second); (a.onTheWay() || a.heard == heard) && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		a.settleOnce()
	}
}

// until waits for something that a slow computer does a little later.
func (a *app) until(ok func() bool) bool {
	for end := time.Now().Add(5 * time.Second); !ok() && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		a.settleOnce()
	}
	return ok()
}

// onTheWay says whether a message is being sent, which a slow computer has
// not finished when run stops waiting.
func (a *app) onTheWay() bool {
	if len(a.late) == 0 {
		return false
	}
	items, _ := a.m.store.ListOutbox()
	due, _ := a.m.store.DueOutbox(a.clock)
	return slices.ContainsFunc(items, func(it storage.OutboxItem) bool { return it.Status == core.StatusSending }) ||
		slices.ContainsFunc(due, func(it storage.OutboxItem) bool { return a.m.conn[it.Platform].on })
}

func (a *app) settleOnce() {
	for busy := true; busy; {
		busy = a.lateResults()
		for p, d := range a.demo {
			select {
			case ev := <-d.Events():
				busy = true
				if ev.Kind != core.EventConn && ev.Kind != core.EventTyping {
					_ = a.m.store.ApplyEvent(ev)
				}
				a.run(a.m.onEvent(p, ev))
			default:
			}
			select {
			case ev := <-d.Presence():
				busy = true
				a.m.onPresence(ev)
			default:
			}
			select {
			case msg := <-d.Updates():
				busy = true
				_ = a.m.store.SaveMessages([]core.Message{msg})
				c, _ := d.Chat(msg.ChatID)
				a.run(a.m.onIncoming(incomingMsg{p, msg, &c}))
			default:
			}
		}
	}
}

func (a *app) keys(ks ...string) {
	for _, k := range ks {
		a.send(keyMsg(k))
	}
	a.settle()
}

func keyMsg(k string) tea.KeyMsg {
	named := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, "tab": tea.KeyTab, "backspace": tea.KeyBackspace, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
		"ctrl+j": tea.KeyCtrlJ, "ctrl+u": tea.KeyCtrlU, "ctrl+g": tea.KeyCtrlG, "ctrl+k": tea.KeyCtrlK, "ctrl+t": tea.KeyCtrlT, "home": tea.KeyHome, "end": tea.KeyEnd}
	if t, ok := named[k]; ok {
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

func (a *app) typeText(s string) {
	for _, r := range s {
		if r == ' ' {
			a.m.update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			continue
		}
		a.m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func (a *app) screen() string { return strings.Join(rows(a.m.draw()), "\n") }

func (a *app) mustShow(want ...string) {
	a.t.Helper()
	for _, w := range want {
		// Under the race detector a file can take longer than run waited.
		for end := time.Now().Add(3 * time.Second); !strings.Contains(a.screen(), w); time.Sleep(10 * time.Millisecond) {
			if a.lateResults(); time.Now().After(end) {
				a.t.Fatalf("%q is not on the screen:\n%s", w, a.screen())
			}
		}
	}
}

func (a *app) clickZone(id string, arg int) {
	a.t.Helper()
	c := a.m.draw()
	for _, z := range c.zones {
		if z.ID == id && z.Arg == arg {
			// The middle, which must not be covered by something else.
			a.send(tea.MouseMsg{X: z.X + z.W/2, Y: z.Y + z.H/2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
			a.settle()
			return
		}
	}
	a.t.Fatalf("nothing to click: %s %d\n%s", id, arg, a.screen())
}

func (a *app) open(k core.Platform, id string) {
	a.t.Helper()
	a.run(a.m.openChat(chatKey{Platform: k, ChatID: id}))
	a.settle()
	if a.m.open == nil {
		a.t.Fatalf("%s did not open", id)
	}
	if d := a.demo[k]; d != nil { // on a slow computer the messages come later than run waited
		ms, _ := d.Messages(id)
		for end := time.Now().Add(5 * time.Second); len(ms) > 0 && len(a.m.open.msgs) == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			a.settle()
		}
	}
}

func sequence(msg tea.Msg) []tea.Cmd { return seqCmds(msg) }

var sizes = [][2]int{{80, 24}, {120, 35}, {150, 45}, {48, 16}, {100, 24}, {99, 60}, {140, 30}}

func eachLook(f func(name, mode string)) {
	for _, n := range settings.Themes {
		for _, mode := range settings.Modes {
			f(n, mode)
		}
	}
}

func TestHomeCardsOpenEveryWay(t *testing.T) {
	for _, size := range sizes[:3] {
		eachLook(func(name, mode string) {
			a := newApp(t, size[0], size[1], allPlatforms...)
			a.m.setTheme(name, mode)
			for i, p := range platformsInOrder {
				a.m.goHome()
				a.clickZone("card", i)
				if a.m.home || a.m.plat != p {
					t.Fatalf("%s %v: click on card %d opened %q", name, size, i, a.m.plat)
				}
				a.m.goHome()
				a.keys(string(rune('1' + i)))
				if a.m.home || a.m.plat != p {
					t.Fatalf("%s %v: key %d opened %q", name, size, i+1, a.m.plat)
				}
				a.m.goHome()
				a.m.card = 0
				for j := 0; j < i; j++ {
					a.keys("right")
				}
				a.keys("enter")
				if a.m.home || a.m.plat != p {
					t.Fatalf("%s %v: arrows and enter opened %q, not %q", name, size, a.m.plat, p)
				}
			}
		})
	}
}

func TestNothingSetUpStillShowsAllCards(t *testing.T) {
	for _, size := range sizes[:3] {
		eachLook(func(name, mode string) {
			a := newApp(t, size[0], size[1])
			a.m.setTheme(name, mode)
			s := a.screen()
			for _, w := range []string{"Inbox", "Telegram", "WhatsApp", "Local", "Not set up", "Turned off"} {
				if !strings.Contains(s, w) {
					t.Fatalf("%s %v: %q missing\n%s", name, size, w, s)
				}
			}
			n := 0
			for _, z := range a.m.canvas.zones {
				if z.ID == "card" {
					n++
				}
			}
			if n != 5 {
				t.Fatalf("%d cards", n)
			}
		})
	}
}

func TestCountsPerPlatform(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	msgs, chats := a.m.unreadTotals()
	if msgs[core.PlatformAll] != 10 || msgs[core.PlatformTelegram] != 2 || msgs[core.PlatformWhatsApp] != 3 || msgs[core.PlatformLocal] != 5 {
		t.Fatalf("messages %v", msgs)
	}
	if chats[core.PlatformAll] != 3 {
		t.Fatalf("chats %v", chats)
	}
}

func TestPastedLinesAreNotSent(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformTelegram, "asha")
	n := len(a.m.open.msgs)
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("one\r\ntwo\nthree"), Paste: true})
	if a.m.edit.text != "one\ntwo\nthree" || len(a.m.open.msgs) != n {
		t.Fatalf("text %q, %d messages", a.m.edit.text, len(a.m.open.msgs))
	}
	a.mustShow("one", "two", "three")
	a.keys("enter")
	a.settle()
	if last := a.m.open.msgs[len(a.m.open.msgs)-1]; last.Text != "one\ntwo\nthree" || last.Status != core.StatusSent {
		t.Fatalf("%+v", last)
	}
	if len(a.m.open.msgs) != n+1 || a.m.edit.text != "" {
		t.Fatalf("%d messages, text %q", len(a.m.open.msgs), a.m.edit.text)
	}
}

func TestDraftSurvivesLeavingAndRestart(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformTelegram, "asha")
	a.typeText("see you at")
	a.open(core.PlatformWhatsApp, "mum")
	if a.m.edit.text != "" {
		t.Fatal("the draft followed into another chat")
	}
	a.mustShow("Draft: see you at")
	a.open(core.PlatformTelegram, "asha")
	if a.m.edit.text != "see you at" || a.m.edit.cur != len("see you at") {
		t.Fatalf("%+v", a.m.edit)
	}
	a.keys("esc")
	if d, _ := a.m.store.Drafts(); d[chatKey{Platform: core.PlatformTelegram, ChatID: "asha"}].Text != "see you at" {
		t.Fatalf("not stored: %v", d)
	}
}

func TestOfflineMessageWaitsThenGoesOutOnce(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.demo[core.PlatformTelegram].SetOnline(false)
	a.settle()
	a.open(core.PlatformTelegram, "asha")
	a.typeText("back soon")
	a.keys("enter")
	a.mustShow("back soon", "waiting", "Offline")
	if a.m.waiting() != 1 {
		t.Fatalf("%d waiting", a.m.waiting())
	}
	a.clock = a.clock.Add(time.Minute)
	a.demo[core.PlatformTelegram].SetOnline(true)
	a.wait("it goes out", func() bool { a.settle(); return a.m.waiting() == 0 })
	msgs, _ := a.demo[core.PlatformTelegram].Messages("asha")
	n := 0
	for _, m := range msgs {
		if m.Text == "back soon" {
			n++
		}
	}
	if n != 1 || a.m.waiting() != 0 {
		t.Fatalf("sent %d times, %d waiting", n, a.m.waiting())
	}
	if a.m.pet.state != petSent {
		t.Fatalf("penguin state %d", a.m.pet.state)
	}
}

func TestReadingMarksAsRead(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformWhatsApp, "trek")
	a.mustShow("3 new messages")
	if c, _ := a.demo[core.PlatformWhatsApp].Chat("trek"); c.UnreadCount != 0 {
		t.Fatalf("still %d unread", c.UnreadCount)
	}
	a.send(tea.BlurMsg{})
	a.demo[core.PlatformWhatsApp].Say("trek", "Mina", "hello?")
	a.settle()
	if c := a.m.chat(a.m.openKey()); c.UnreadCount != 1 {
		t.Fatalf("a message nobody saw counts as read: %d", c.UnreadCount)
	}
	a.send(tea.FocusMsg{})
	if c := a.m.chat(a.m.openKey()); c.UnreadCount != 0 {
		t.Fatal("not read after coming back")
	}
}

func TestReadingOldMessagesStaysPut(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.open(core.PlatformWhatsApp, "trek")
	a.screen()
	a.keys("pgup")
	before := rows(a.m.draw())[3:12]
	a.demo[core.PlatformWhatsApp].Say("trek", "Mina", "something new")
	a.settle()
	after := rows(a.m.draw())[3:12]
	for i := range before {
		if strings.TrimRight(before[i], " │┃") != strings.TrimRight(after[i], " │┃") {
			t.Fatalf("row %d moved:\n%s\n%s", i, before[i], after[i])
		}
	}
}

func TestSwitchKeepsPlace(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformWhatsApp, "trek")
	a.typeText("half a sentence")
	a.m.open.scroll = 3
	a.screen()
	scroll := a.m.open.scroll
	eachLook(func(name, mode string) {
		a.m.setTheme(name, mode)
		a.mustShow("half a sentence", "Weekend trek")
		if a.m.openKey().ChatID != "trek" || a.m.edit.text != "half a sentence" || a.m.focus != focusComposer {
			t.Fatalf("%s lost the place", name)
		}
	})
	a.m.setTheme("aurora", "dark")
	a.screen()
	if a.m.open.scroll != scroll {
		t.Fatalf("scroll %d, was %d", a.m.open.scroll, scroll)
	}
}

func TestSmallWindowSaysSo(t *testing.T) {
	a := newApp(t, 30, 8, allPlatforms...)
	a.mustShow("bigger window")
	a.send(tea.WindowSizeMsg{Width: 1, Height: 1})
	a.m.View()
}

// Every theme, size and screen: the frame fits, titles appear once, panes do
// not overlap, and the same things can be clicked.
func TestEverySkin(t *testing.T) {
	for _, size := range sizes {
		zones := map[string]map[string]bool{}
		eachLook(func(name, mode string) {
			a := newApp(t, size[0], size[1], allPlatforms...)
			a.m.setTheme(name, mode)
			for _, scr := range []string{"home", "list", "chat", "reply", "picked"} {
				switch scr {
				case "list":
					a.keys("1")
				case "chat":
					a.open(core.PlatformWhatsApp, "trek")
				case "reply":
					a.m.replyTo = &a.m.open.msgs[0]
					a.m.attached = "/tmp/tickets.png"
					a.typeText("On it, six seats by the window for all of us, next to each other if they still have them")
				case "picked":
					a.keys("up", "up", "up")
				}
				where := name + " " + mode + " " + scr
				v := a.m.View()
				if n := strings.Count(v, "\n") + 1; n != size[1] {
					t.Fatalf("%s %v: %d rows", where, size, n)
				}
				for y, r := range rows(a.m.canvas) {
					if width(r) != size[0] {
						t.Fatalf("%s %v: row %d is %d wide", where, size, y, width(r))
					}
				}
				s := strings.Join(rows(a.m.canvas), "\n")
				if scr == "home" {
					for _, w := range []string{"Telegram", "WhatsApp", "Local"} {
						if n := strings.Count(s, w); n != 1 { // each once: said twice is noise
							t.Fatalf("%s %v: %q appears %d times\n%s", where, size, w, n, s)
						}
					}
				} else {
					g := a.m.regions()
					rs := []Rect{g.Header, g.Rail, g.ListHead, g.List, g.Head, g.Body, g.Border, g.Composer, g.Info, g.Footer}
					for i := range rs {
						if rs[i] != rs[i].cross(a.m.canvas.all()) && rs[i].W > 0 {
							t.Fatalf("%s %v: region %d leaves the screen: %v", where, size, i, rs[i])
						}
						for j := i + 1; j < len(rs); j++ {
							if x := rs[i].cross(rs[j]); x.W > 0 && x.H > 0 {
								t.Fatalf("%s %v: regions %d and %d overlap", where, size, i, j)
							}
						}
					}
					if (scr == "chat" || scr == "reply") && g.Body.H < 4 {
						t.Fatalf("%s %v: only %d rows for messages", where, size, g.Body.H)
					}
				}
				got := map[string]bool{}
				for _, z := range a.m.canvas.zones {
					if z.ID != "pet" && z.ID != "recent" {
						got[z.ID] = true
					}
				}
				if first := zones[scr]; first == nil {
					zones[scr] = got
				} else {
					for id := range first {
						if !got[id] {
							t.Fatalf("%s %v: %q cannot be clicked here", where, size, id)
						}
					}
				}
			}
		})
	}
}

func TestMessageHeightMatchesDrawing(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformWhatsApp, "trek")
	long := core.Message{ID: "x", Out: true, Text: strings.Repeat("many words ", 40), Status: core.StatusRead, Edited: true, Reactions: []core.Reaction{{Emoji: "👍", Count: 2}}}
	a.m.open.msgs = append(a.m.open.msgs, long, core.Message{ID: "y", Deleted: true, Sender: core.User{DisplayName: "Mina"}},
		core.Message{ID: "z", Text: "a\nb\n\nc", Sender: core.User{DisplayName: "世界人"}, Forwarded: true})
	eachLook(func(name, mode string) {
		th := newTheme(name, mode, "auto")
		for _, w := range []int{40, 69, 90} {
			for _, it := range a.m.open.items(th, a.clock) {
				if it.msg == nil {
					continue
				}
				h := a.m.open.height(w, it)
				c := newCanvas(w, h+4, th.Bg)
				if got := drawMessage(c, Rect{0, 0, w, h}, *it.msg); got != h {
					t.Fatalf("%s: measured %d, drew %d", name, h, got)
				}
				rs := rows(c)
				if strings.TrimSpace(rs[h-1]) == "" || strings.TrimSpace(strings.Join(rs[h:], "")) != "" {
					t.Fatalf("%s w=%d %s: height %d does not fit\n%s", name, w, it.id, h, strings.Join(rs, "\n"))
				}
			}
		}
	})
}

// The computer that runs the tests may ask for few animations.
func init() { settings.CalmSystem = func() bool { return false } }

// Closing the terminal window kills ZetaChat: what was just typed is still there.
func TestDraftSurvivesBeingKilled(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformTelegram, "asha")
	a.typeText("half a thought")
	if a.send(draftMsg{}); len(a.m.drafts) > 0 {
		t.Fatal("stored between two keys")
	}
	a.clock = a.clock.Add(2 * time.Second)
	a.send(draftMsg{})
	if d, _ := a.m.store.Drafts(); d[chatKey{Platform: core.PlatformTelegram, ChatID: "asha"}].Text != "half a thought" {
		t.Fatalf("not stored: %v", d)
	}
}
