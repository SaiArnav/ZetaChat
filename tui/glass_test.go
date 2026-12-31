package tui

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/vt"
)

// glass is the app in front of a terminal that behaves like Windows Terminal:
// it shows what is really on the screen, not what the app thinks is there.
type glass struct {
	*app
	term *vt.Term
	tea  *vt.Renderer
	out  io.Writer
	s    *graphics.Screen
}

func (g *glass) Write(b []byte) (int, error) { return g.out.Write(b) }

func newGlass(t *testing.T, p graphics.Protocol, w, h int) *glass {
	g := &glass{app: newApp(t, w, h, allPlatforms...), term: vt.New(w, h)}
	g.out = g.term
	g.s = graphics.New(g, p, 10, 20)
	g.s.Height = func() int { return g.out.(*vt.Term).H }
	g.m.useScreen(g.s)
	g.tea = &vt.Renderer{Out: g.s}
	g.tea.Resize(w, h)
	g.show()
	return g
}

func (g *glass) show() { g.tea.Frame(g.m.OnGlass().View()) }

// check compares the glass with the same frame drawn on an empty terminal, and
// looks that every picture stays inside the part of the screen that owns it.
func (g *glass) check(what string) {
	g.t.Helper()
	g.show()
	want := vt.New(g.term.W, g.term.H)
	want.Sum = g.term.Sum
	for id := range g.term.Kitty {
		want.Kitty[id] = true
	}
	g.out = want
	g.s.Redraw()
	_, _ = g.s.Write([]byte("\x1b_Y0\x1b\\"))
	g.out = g.term
	if n := g.term.Scrolls + g.term.Wraps; n > 0 {
		g.t.Fatalf("%s: the screen scrolled %d and wrapped %d times", what, g.term.Scrolls, g.term.Wraps)
	}
	if d := g.term.Diff(want); d != "" {
		g.t.Fatalf("%s: the screen is not what it should be: %s\n%s", what, d, strings.Join(g.term.Text(), "\n"))
	}
	if g.term.Missing > 0 {
		g.t.Fatalf("%s: %d places for pictures the terminal does not hold", what, g.term.Missing)
	}
	r := g.m.regions()
	inner := Rect{0, 1, g.m.w, g.m.h - 2} // not the header, not the footer
	for _, p := range g.s.Placed() {
		own := inner
		switch p.Pane {
		case "messages", "pet":
			own = r.Body
		case "list":
			own = r.List
		case "info":
			own = r.Info
		case "header":
			own = Rect{0, 0, g.m.w, 1}
		}
		if at := (Rect{p.X, p.Y + p.From, p.W, p.Rows}); at.cross(own) != at {
			g.t.Fatalf("%s: picture %v leaves its part of the screen %v", what, p, own)
		}
	}
}

// places looks that everything that can be clicked is on the screen, and that
// the writer sees where they write.
func (g *glass) places(what string) {
	g.t.Helper()
	c, r := g.m.draw(), g.m.regions()
	for _, z := range c.zones {
		own := c.all()
		if z.ID == "msg" && !g.m.home {
			own = r.Body
		}
		if z.Rect.cross(own) != z.Rect {
			g.t.Fatalf("%s: %s can be clicked at %v, outside %v", what, z.ID, z.Rect, own)
		}
	}
	if g.m.w < minW || g.m.h < minH || g.m.open == nil || g.m.home || g.m.link != nil || g.m.pop != nil || g.m.view != nil || g.m.focus != focusComposer || r.Composer.H < 1 {
		return
	}
	for y := r.Composer.Y; y < r.Composer.Y+r.Composer.H; y++ {
		for x := r.Composer.X; x < r.Composer.X+r.Composer.W; x++ {
			if q := c.at(x, y); q != nil && q.st.Mark && q.st.BG == g.m.theme.Accent {
				return
			}
		}
	}
	g.t.Fatalf("%s: no cursor\n%s", what, g.screen())
}

// The owner's report of 2026-12-31: while writing on WhatsApp, a message was
// drawn over the header and stayed there. Bubble Tea counts a keycap as one
// column and a new emoji as two, Windows Terminal counts two for each: the row
// got wider than the window, wrapped, and scrolled the page.
func TestNoMessagePushesTheScreenUp(t *testing.T) {
	for _, sum := range []bool{false, true} {
		g := newGlass(t, graphics.Sixel, 120, 35)
		g.term.Sum = sum
		g.open(wa, "trek")
		g.check("the chat")
		for _, s := range []string{"1️⃣ \U0001FAE9", "1️⃣ ☰", "\U0001FAC6\U0001FABE\U0001FADF", "👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦", "नमस्ते क्षत्रिय हिन्दी"} {
			g.demo[wa].Say("trek", "Tomas", s)
			g.settle()
			g.check("received " + s)
			g.m.edit.set(s)
			g.keys("enter")
			g.check("sent " + s)
			if top := g.term.Text()[0]; !strings.Contains(top, "ZetaChat") {
				t.Fatalf("the header is gone: %q", top)
			}
		}
	}
}

// Anything a person or a service can do, in any order: nothing old stays, no
// picture leaves its part of the screen, and nothing scrolls.
func TestNothingStaysOnTheGlass(t *testing.T) {
	texts := []string{
		"hello", "so tired \U0001FAE9 \U0001FAC6", "👨‍👩‍👧‍👦 👍🏽 ❤️ 🇮🇳", "नमस्ते क्षत्रिय हिन्दी", "שלום עולם مرحبا",
		"e\u0301a\u0300 \u0301 \t\x1b[2J\x1b[Hx\x1b_Y1\x1b\\", "1️⃣ ☺️ ⚠️ ☰ ䷀",
		"a very long line that goes on until it has to be broken into several lines " + strings.Repeat("😀", 23),
	}
	sizes := [][2]int{{150, 45}, {80, 24}, {120, 35}, {100, 30}, {40, 10}}
	play := func(t *testing.T, proto graphics.Protocol, sum bool, seed int64) {
		r := rand.New(rand.NewSource(seed))
		g := newGlass(t, proto, 120, 35)
		g.term.Sum = sum
		g.m.plats[wa] = &faces{Adapter: g.demo[wa], ver: map[string]string{"mum": "1", "trek": "2", "priya": "3"}, calls: map[string]int{}}
		g.open(wa, "trek")
		pics := []string{photo(t, 400, 300), photo(t, 200, 700), photo(t, 512, 512)}
		reel := twoColours(t)
		acts := []struct {
			name string
			do   func(i int)
		}{
			{"receive", func(int) { g.demo[wa].Say("trek", "Tomas", texts[r.Intn(len(texts))]); g.settle() }},
			{"receive", func(int) { g.demo[wa].Say("trek", "Nila", texts[r.Intn(len(texts))]); g.settle() }},
			{"type", func(int) { g.m.edit.insert(texts[r.Intn(len(texts))]) }},
			{"enter", func(int) { g.keys("enter") }},
			{"picture", func(i int) {
				kind := []core.AttachmentKind{core.KindPhoto, core.KindSticker}[r.Intn(2)]
				msg := core.Message{ID: fmt.Sprint("p", i), Platform: wa, ChatID: "trek", Timestamp: g.clock, Attachments: []core.Attachment{{Kind: kind, FileName: "a.png", URL: pics[r.Intn(len(pics))]}}}
				if err := g.m.store.SaveMessages([]core.Message{msg}); err != nil {
					t.Fatal(err)
				}
				if g.m.open != nil {
					g.m.reload()
				}
			}},
			{"page up", func(int) { g.keys("pgup", "pgup") }},
			{"page down", func(int) { g.keys("pgdown") }},
			{"up", func(int) { g.keys("up") }},
			{"open the picture", func(int) { g.keys("up", "o") }},
			{"react", func(int) { g.keys("up", "r") }},
			{"escape", func(int) { g.keys("esc") }},
			{"palette", func(int) { g.keys("ctrl+k") }},
			{"settings", func(int) { g.run(g.m.openSettings()) }},
			{"about", func(int) { g.run(g.m.openAbout()) }},
			{"emoji", func(int) { g.keys("ctrl+t") }},
			{"search", func(int) { g.keys("ctrl+f"); g.typeText("a") }},
			{"home", func(int) { g.m.goHome() }},
			{"burst", func(int) {
				for i := range 20 {
					g.demo[wa].Say("trek", "Mina", texts[i%len(texts)])
				}
				g.settle()
			}},
			{"trek", func(int) { g.open(wa, "trek") }},
			{"priya", func(int) { g.open(wa, "priya") }},
			{"a telegram chat", func(int) { g.open(core.PlatformTelegram, "asha") }},
			{"resize", func(int) {
				for range 1 + r.Intn(3) {
					s := sizes[r.Intn(len(sizes))]
					g.term.Resize(s[0], s[1])
					if r.Intn(2) == 0 { // a frame for the old size is still on its way
						g.m.edit.insert("x")
						g.show()
					}
					g.tea.Resize(s[0], s[1])
					g.send(tea.WindowSizeMsg{Width: s[0], Height: s[1]})
				}
			}},
			{"theme", func(int) { ls := looks(); l := ls[r.Intn(len(ls))]; g.m.setTheme(l.theme, l.mode) }},
			{"the chats aside", func(int) { g.keys("ctrl+b") }},
			{"the details aside", func(int) { g.keys("ctrl+p") }},
			{"a while later", func(int) { g.clock = g.clock.Add(time.Duration(r.Intn(2000)) * time.Millisecond) }},
			{"the scene goes on", func(int) { g.pass(time.Duration(1+r.Intn(4)) * sceneStep) }},
			{"a moving sticker", func(i int) {
				_ = g.m.store.SaveMessages([]core.Message{{ID: fmt.Sprint("s", i), Platform: wa, ChatID: "trek", Timestamp: g.clock, Attachments: []core.Attachment{{Kind: core.KindSticker, FileName: "a.gif", URL: reel}}}})
				if g.m.open != nil {
					g.m.reload()
				}
			}},
			{"type fast", func(int) { g.typeText("abcdefgh") }},
			{"another window", func(int) { g.send(tea.BlurMsg{}) }},
			{"back", func(int) { g.send(tea.FocusMsg{}) }},
			{"offline", func(int) { g.send(eventMsg{wa, core.Event{Platform: wa, Kind: core.EventConn}}) }},
			{"online", func(int) { g.send(eventMsg{wa, core.Event{Platform: wa, Kind: core.EventConn, On: true}}) }},
			{"wait for pictures", func(int) { time.Sleep(15 * time.Millisecond) }},
		}
		var done []string
		for i := range 50 {
			a := acts[r.Intn(len(acts))]
			a.do(i)
			if g.m.quitting {
				return // it chose Quit in the palette
			}
			done = append(done, a.name)
			if r.Intn(3) == 0 {
				continue // Bubble Tea leaves out frames too
			}
			last := strings.Join(done[max(0, len(done)-6):], ", ")
			g.check(last)
			g.places(last)
		}
	}
	seeds := int64(4)
	if n, err := strconv.Atoi(os.Getenv("ZETA_SEEDS")); err == nil {
		seeds = int64(n)
	}
	for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.Kitty, graphics.ITerm2, graphics.None} {
		for _, sum := range []bool{false, true} {
			for seed := range seeds {
				t.Run(fmt.Sprintf("%v/%v/%d", proto, sum, seed), func(t *testing.T) {
					t.Parallel()
					play(t, proto, sum, seed)
				})
			}
		}
	}
}

// The burning edge of a popup must not cut a photo in two: what shows beside
// the popup changed between the photo and its blocks.
func TestPhotoBesideAPopupStaysWhole(t *testing.T) {
	c := newCanvas(20, 3, rgb(0))
	s := graphics.New(nil, graphics.Kitty, 10, 20)
	if err := s.Prepare("p", image.NewRGBA(image.Rect(0, 0, 60, 40)), 6, 2); err != nil {
		t.Fatal(err)
	}
	c.place(s, "p", Rect{4, 0, 6, 2}, image.NewRGBA(image.Rect(0, 0, 12, 4)))
	c.text(0, 0, "popup!!", Style{})
	c.cuts = []int{6, 7, 12}
	rows := strings.Split(c.encode(termenv.TrueColor), "\n")
	if n := strings.Count(rows[0], "\x1b_X"); n != 2 {
		t.Fatalf("%d parts: %q", n, rows[0])
	}
	if n := strings.Count(rows[2], "\x1b_X"); n != 4 {
		t.Fatalf("%d parts: %q", n, rows[2])
	}
}

// The clipboard goes through the one writer of the terminal. Beside it, its
// bytes could land in the middle of a picture.
func TestCopyGoesThroughTheScreen(t *testing.T) {
	var b bytes.Buffer
	a := newApp(t, 80, 24, allPlatforms...)
	a.m.useScreen(graphics.New(&b, graphics.None, 10, 20))
	a.run(a.m.copyText("hello"))
	if !strings.Contains(b.String(), "\x1b]52;c;aGVsbG8=") {
		t.Fatalf("%q", b.String())
	}
}

func TestCopyWithoutATerminal(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.m.useScreen(graphics.New(nil, graphics.None, 10, 20))
	a.run(a.m.copyText("hello"))
}
