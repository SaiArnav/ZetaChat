package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
)

// unlinked is a service whose account is not linked yet. The test plays the
// server's part.
type unlinked struct {
	*demo.Adapter
	events         chan core.Event
	starts, stops  int
	closed, linked bool
}

func (u *unlinked) Events() <-chan core.Event { return u.events }
func (u *unlinked) Connect(context.Context)   { u.fail(core.ErrNeedsLink) }
func (u *unlinked) StartLink(context.Context) { u.starts++ }
func (u *unlinked) StopLink()                 { u.stops++ }
func (u *unlinked) Close() error              { u.closed = true; return nil }
func (u *unlinked) fail(err error)            { u.events <- core.Event{Kind: core.EventConn, Err: err} }
func (u *unlinked) done()                     { u.events <- core.Event{Kind: core.EventConn, On: true} }

type fakeWA struct {
	*unlinked
	codes chan string
}

func (f *fakeWA) QRCodes() <-chan string { return f.codes }

type fakeTG struct {
	*unlinked
	prompts chan core.Prompt
	id      int
	hash    string
}

func (f *fakeTG) Prompts() <-chan core.Prompt { return f.prompts }

func (f *fakeTG) ask(k core.PromptKind, hint, problem string) chan string {
	reply := make(chan string, 1)
	f.prompts <- core.Prompt{Kind: k, Hint: hint, Error: problem, Reply: reply}
	return reply
}

func newUnlinked(p core.Platform, now func() time.Time) *unlinked {
	return &unlinked{Adapter: demo.New(p, now), events: make(chan core.Event, 16)}
}

// a code as long as WhatsApp's own
var sampleCode = "https://wa.me/settings/linked_devices#2@" + strings.Repeat("Ab3/xY9+", 12) + "," + strings.Repeat("k7Qz", 11) + "," + strings.Repeat("Lm0p", 11) + "," + strings.Repeat("Rt5v", 11) + ",1"

type linkApp struct {
	*app
	wa     *fakeWA
	tg     *fakeTG
	opened []string
}

// linkable starts ZetaChat with WhatsApp not linked and Telegram not set up.
func linkable(t *testing.T, w, h int) *linkApp {
	a := &linkApp{app: newApp(t, w, h, core.PlatformLocal)}
	now := func() time.Time { return a.clock }
	a.wa = &fakeWA{newUnlinked(core.PlatformWhatsApp, now), make(chan string, 8)}
	a.m.plats[core.PlatformWhatsApp] = a.wa
	a.m.opt.Config = &config.Config{DataDir: t.TempDir(), WhatsAppEnabled: true, LocalEnabled: true}
	a.m.opt.Open = func(s string) error { a.opened = append(a.opened, s); return nil }
	a.m.opt.NewTelegram = func(id int, hash string) core.LiveMessenger {
		a.tg = &fakeTG{newUnlinked(core.PlatformTelegram, now), make(chan core.Prompt, 4), id, hash}
		return a.tg
	}
	a.wa.Connect(a.m.ctx)
	a.pump()
	return a
}

// pump hands over what the fake services have sent.
func (a *linkApp) pump() {
	flushed := make(chan struct{})
	a.m.jobs <- func() { close(flushed) }
	<-flushed
	for busy := true; busy; {
		busy = false
		take := func(u *unlinked) {
			select {
			case ev := <-u.events:
				busy = true
				a.run(a.m.onEvent(u.PlatformName(), ev))
			default:
			}
		}
		take(a.wa.unlinked)
		select {
		case code := <-a.wa.codes:
			busy = true
			a.send(codeMsg{core.PlatformWhatsApp, code})
		default:
		}
		if a.tg != nil {
			take(a.tg.unlinked)
			select {
			case p := <-a.tg.prompts:
				busy = true
				a.send(promptMsg{core.PlatformTelegram, p})
			default:
			}
		}
	}
	a.settle()
}

func (a *linkApp) press(ks ...string) { a.keys(ks...); a.pump() }

func (a *linkApp) mustNotShow(s string) {
	a.t.Helper()
	if x := a.screen(); strings.Contains(x, s) {
		a.t.Fatalf("%q is on the screen:\n%s", s, x)
	}
}

const goodHash = "0123456789abcdef0123456789abcdef"

// toPhone goes through the setup form up to the question for the number.
func (a *linkApp) toPhone() {
	a.press("2")
	a.typeText("12345")
	a.press("enter")
	a.typeText(goodHash)
	a.press("enter")
}

func TestWhatsAppLinksFromTheHomeScreen(t *testing.T) {
	a := linkable(t, 120, 35)
	if a.wa.starts != 0 {
		t.Fatal("a pairing code was asked for before WhatsApp was chosen")
	}
	a.press("3")
	if a.wa.starts != 1 {
		t.Fatalf("%d starts", a.wa.starts)
	}
	a.mustShow("Link WhatsApp", "Linked devices", "Asking WhatsApp for a code")
	a.wa.codes <- sampleCode
	a.pump()
	a.mustShow("renews itself", "█")
	a.mustNotShow("Asking WhatsApp")
	a.wa.codes <- ""
	a.pump()
	a.mustShow("Scanned")
	a.wa.done()
	a.pump()
	if a.m.link != nil || a.m.home || a.m.plat != core.PlatformWhatsApp {
		t.Fatalf("still on the link screen")
	}
	a.mustShow("WhatsApp is linked", "Weekend trek")
}

// The bug from the first test round: choosing WhatsApp before it had
// reported back ended on a dead screen.
func TestWhatsAppChosenBeforeItAnswered(t *testing.T) {
	a := linkable(t, 120, 35)
	a.m.conn[core.PlatformWhatsApp] = connState{}
	a.press("3")
	if a.m.link != nil {
		t.Fatal("linking started without knowing that it is needed")
	}
	a.wa.fail(core.ErrNeedsLink)
	a.pump()
	if a.m.link == nil || a.wa.starts != 1 {
		t.Fatal("the link screen did not open")
	}
}

func TestExpiredCodeShowsRetry(t *testing.T) {
	a := linkable(t, 120, 35)
	a.press("3")
	a.wa.codes <- sampleCode
	a.pump()
	a.clock = a.clock.Add(70 * time.Second)
	a.mustShow("ran out", "try again")
	a.mustNotShow("█")
	a.press("r")
	if a.wa.starts != 2 {
		t.Fatalf("%d starts", a.wa.starts)
	}
	a.mustShow("Asking WhatsApp")
	a.wa.codes <- sampleCode
	a.pump()
	a.mustShow("█")
}

// A failure is shown in words with a way on, never a spinner.
func TestLinkErrorShowsReasonAndRetry(t *testing.T) {
	a := linkable(t, 80, 24)
	a.press("3")
	a.wa.fail(errors.New("client version outdated (405)"))
	a.wa.fail(core.ErrNeedsLink) // follows every failure
	a.pump()
	a.mustShow("405", "try again", "esc")
	a.mustNotShow("Asking WhatsApp")
	a.press("r")
	a.mustNotShow("405")
	if a.wa.starts != 2 {
		t.Fatal("r did not try again")
	}
}

func TestSilentServiceSaysSo(t *testing.T) {
	a := linkable(t, 80, 24)
	a.press("3")
	a.clock = a.clock.Add(20 * time.Second)
	a.mustShow("not answered", "internet")
}

func TestSmallWindowOpensCodeInBrowser(t *testing.T) {
	a := linkable(t, 80, 24)
	a.press("3")
	a.wa.codes <- sampleCode
	a.pump()
	a.mustNotShow("▀▄")
	a.mustShow("too small", "browser")
	a.press("o")
	if len(a.opened) != 1 {
		t.Fatalf("opened %v", a.opened)
	}
	st, err := os.Stat(a.opened[0])
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st, err)
	}
	first, _ := os.ReadFile(a.opened[0])
	if !strings.Contains(string(first), "data:image/png;base64,") || !strings.Contains(string(first), "refresh") {
		t.Fatalf("%s", first)
	}
	a.wa.codes <- sampleCode + "2"
	a.pump()
	if second, _ := os.ReadFile(a.opened[0]); string(second) == string(first) {
		t.Fatal("the page keeps an old code")
	}
	a.press("esc")
	if last, _ := os.ReadFile(a.opened[0]); strings.Contains(string(last), "base64") {
		t.Fatal("the code is still on disk")
	}
	a.press("3")
	a.wa.codes <- sampleCode
	a.pump()
	a.m.opt.Open = func(string) error { return errors.New("no browser") }
	a.press("o")
	a.mustShow("could not be opened")
}

func TestLeavingStopsLinking(t *testing.T) {
	for _, key := range []string{"esc", "ctrl+g"} {
		a := linkable(t, 120, 35)
		a.press("3")
		a.press(key)
		if !a.m.home || a.m.link != nil || a.wa.stops != 1 {
			t.Fatalf("%s: home %v, %d stops", key, a.m.home, a.wa.stops)
		}
		a.press("3")
		if a.wa.starts != 2 {
			t.Fatalf("%s: a second visit asks for no code", key)
		}
	}
}

func TestLeaveByMouse(t *testing.T) {
	for _, w := range []int{80, 120} {
		a := linkable(t, w, 35)
		a.press("3")
		a.clickZone("back", 0)
		if !a.m.home {
			t.Fatal("back does not leave")
		}
	}
}

func TestTelegramSetupAndSignIn(t *testing.T) {
	a := linkable(t, 80, 24)
	a.press("2")
	a.mustShow("Set up Telegram", "my.telegram.org/apps", "API ID", "API hash")
	a.typeText("abc")
	a.press("enter", "enter")
	a.mustShow("only digits")
	a.press("up", "backspace", "backspace", "backspace")
	a.typeText("12345")
	a.press("enter")
	a.typeText("tooshort")
	a.press("enter")
	a.mustShow("32")
	for range "tooshort" {
		a.press("backspace")
	}
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(goodHash + "\n"), Paste: true})
	a.press("enter")
	if a.tg == nil || a.tg.id != 12345 || a.tg.hash != goodHash || a.tg.starts != 1 {
		t.Fatalf("%+v", a.tg)
	}
	b, _ := os.ReadFile(filepath.Join(a.m.opt.Config.DataDir, ".env"))
	if !strings.Contains(string(b), "TELEGRAM_API_ID=12345") {
		t.Fatalf("not saved: %s", b)
	}
	a.mustShow("Connecting to Telegram")

	answer := a.tg.ask(core.PromptPhone, "International format", "")
	a.pump()
	a.mustShow("Phone number", "International format")
	a.typeText("+15550100")
	a.press("enter")
	if s := <-answer; s != "+15550100" {
		t.Fatalf("%q", s)
	}
	a.mustShow("Checking")
	a.press("enter") // must not answer twice

	answer = a.tg.ask(core.PromptCode, "Sent by SMS", "")
	a.pump()
	a.typeText("00000")
	a.press("enter")
	<-answer
	answer = a.tg.ask(core.PromptCode, "Sent by SMS", "That code is not right")
	a.pump()
	a.mustShow("That code is not right")
	a.mustNotShow("00000")
	a.typeText("24680")
	a.press("enter")
	if s := <-answer; s != "24680" {
		t.Fatalf("%q", s)
	}
	answer = a.tg.ask(core.PromptPassword, "Your two-step verification password", "")
	a.pump()
	a.typeText("hunter two")
	a.mustNotShow("hunter")
	a.press("enter")
	if s := <-answer; s != "hunter two" {
		t.Fatalf("%q", s)
	}
	a.tg.done()
	a.pump()
	a.mustShow("Telegram is linked", "Asha Raman")
	if a.m.worker.Send[core.PlatformTelegram] == nil {
		t.Fatal("messages to Telegram would never leave")
	}
}

// esc goes one step back, and the first step goes home.
func TestTelegramEscStartsOverThenLeaves(t *testing.T) {
	a := linkable(t, 80, 24)
	a.toPhone()
	a.tg.ask(core.PromptCode, "", "")
	a.pump()
	a.press("esc")
	if a.m.link == nil || a.tg.starts != 2 {
		t.Fatal("esc on the code should ask for the number again")
	}
	a.tg.ask(core.PromptPhone, "", "")
	a.pump()
	a.press("esc")
	if !a.m.home || a.tg.stops != 1 {
		t.Fatal("esc on the number should leave")
	}
}

func TestTelegramKeysCanBeChangedAfterRefusal(t *testing.T) {
	a := linkable(t, 80, 24)
	a.toPhone()
	old := a.tg
	old.fail(errors.New("Telegram rejected the API ID and hash"))
	a.pump()
	a.mustShow("rejected", "change the API ID")
	a.press("k")
	a.mustShow("API hash", "12345")
	a.press("enter")
	a.typeText(goodHash)
	a.press("enter")
	if a.tg == old || !old.closed || a.tg.starts != 1 || a.m.plats[core.PlatformTelegram] != core.LiveMessenger(a.tg) {
		t.Fatal("the new keys are not in use")
	}
}

func TestLettersAreTextWhileAnswering(t *testing.T) {
	a := linkable(t, 80, 24)
	a.toPhone()
	a.tg.ask(core.PromptPassword, "", "")
	a.pump()
	a.typeText("rkqo?")
	if a.m.link == nil || a.m.link.edit.text != "rkqo?" || a.tg.starts != 1 {
		t.Fatalf("%+v", a.m.link)
	}
}

func TestTurnedOffServiceExplains(t *testing.T) {
	a := newApp(t, 80, 24)
	a.m.opt.Config = &config.Config{}
	a.keys("3")
	a.mustShow("WhatsApp is turned off", "WHATSAPP_ENABLED")
	a.keys("esc")
	if !a.m.home {
		t.Fatal("no way back")
	}
}

func TestUnlinkedFromPhoneWhileReading(t *testing.T) {
	a := linkable(t, 120, 35)
	a.press("3")
	a.wa.done()
	a.pump()
	a.open(core.PlatformWhatsApp, "trek")
	a.wa.fail(core.ErrNeedsLink)
	a.pump()
	if a.m.open == nil {
		t.Fatal("the open chat was taken away")
	}
	a.mustShow("no longer linked")
}

func TestQRGridHasQuietZone(t *testing.T) {
	g, err := qrGrid(sampleCode)
	if err != nil {
		t.Fatal(err)
	}
	n := len(g)
	for i := 0; i < qrQuiet; i++ {
		for x := 0; x < n; x++ {
			if g[i][x] || g[n-1-i][x] || g[x][i] || g[x][n-1-i] {
				t.Fatal("dark squares in the quiet zone")
			}
		}
	}
	if !g[qrQuiet][qrQuiet] || len(g[0]) != n {
		t.Fatal("not a code")
	}
}

// What a phone would see: every square of the code, black on white, in all
// looks, at every size where it is shown.
func TestQRIsDrawnExactly(t *testing.T) {
	g, _ := qrGrid(sampleCode)
	for _, size := range [][2]int{{120, 35}, {150, 45}, {80, 40}, {100, 36}} {
		eachLook(func(name, mode string) {
			a := linkable(t, size[0], size[1])
			a.m.setTheme(name, mode)
			a.press("3")
			a.wa.codes <- sampleCode
			a.pump()
			c := a.m.draw()
			var z *Zone
			for i := range c.zones {
				if c.zones[i].ID == "qr" {
					z = &c.zones[i]
				}
			}
			if z == nil || z.W != len(g) || z.H != (len(g)+1)/2 {
				t.Fatalf("%s %v: no code\n%s", name, size, a.screen())
			}
			for y := range g {
				for x := range g {
					cl := c.cells[(z.Y+y/2)*c.W+z.X+x]
					got := cl.st.BG
					if cl.s == "▀" && y%2 == 0 || cl.s == "▄" && y%2 == 1 {
						got = cl.st.FG
					}
					want := rgb(0xffffff)
					if g[y][x] {
						want = rgb(0)
					}
					if got != want {
						t.Fatalf("%s %s %v: square %d,%d is %x (%q)", name, mode, size, x, y, got, cl.s)
					}
				}
			}
		})
	}
}

// Every state of the link screen fits every size in every look, shows its
// field if it has one, and esc always works.
func TestLinkScreensFit(t *testing.T) {
	states := map[string]func(a *linkApp){
		"keys":     func(a *linkApp) { a.press("2") },
		"waiting":  func(a *linkApp) { a.press("3") },
		"code":     func(a *linkApp) { a.press("3"); a.wa.codes <- sampleCode; a.pump() },
		"error":    func(a *linkApp) { a.press("3"); a.wa.fail(errors.New(strings.Repeat("something long went wrong ", 8))); a.pump() },
		"phone":    func(a *linkApp) { a.toPhone(); a.tg.ask(core.PromptPhone, "International format, for example +15550100", ""); a.pump() },
		"password": func(a *linkApp) { a.toPhone(); a.tg.ask(core.PromptPassword, strings.Repeat("hint ", 40), "That password is not right"); a.pump() },
	}
	for name, enter := range states {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, size := range [][2]int{{48, 16}, {60, 20}, {80, 24}, {120, 35}, {150, 45}} {
				eachLook(func(theme, mode string) {
					a := linkable(t, size[0], size[1])
					a.m.setTheme(theme, mode)
					enter(a)
					if a.m.link == nil {
						t.Fatal("no link screen")
					}
					v := a.m.View()
					if n := strings.Count(v, "\n") + 1; n != size[1] {
						t.Fatalf("%s %v: %d rows", theme, size, n)
					}
					fields := 0
					for _, z := range a.m.canvas.zones {
						if z.ID == "field" {
							fields++
						}
					}
					if want := map[string]int{"keys": 2, "phone": 1, "password": 1}[name]; fields != want {
						t.Fatalf("%s %v: %d fields, want %d\n%s", theme, size, fields, want, a.screen())
					}
					a.mustShow("esc")
					for i := 0; i < 3 && !a.m.home; i++ {
						a.press("esc")
					}
					if !a.m.home {
						t.Fatal("esc does not lead out")
					}
				})
			}
		})
	}
}
