package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// words is the screen without lines, corners and half blocks: what a theme may
// not move.
func words(c *Canvas) []string {
	var out []string
	for y := range c.H {
		var b strings.Builder
		for x := range c.W {
			q := c.at(x, y)
			if r := []rune(q.s + " ")[0]; q.pic != 0 || r >= 0x2500 && r < 0x25a0 {
				b.WriteByte(' ')
			} else {
				b.WriteString(q.s)
			}
		}
		out = append(out, b.String())
	}
	return out
}

func zonesOf(c *Canvas) []string {
	var out []string
	for _, z := range c.zones {
		if z.ID != "pet" {
			out = append(out, fmt.Sprint(z))
		}
	}
	return out
}

// The owner's report: "whenever switching theme or opening settings they are
// getting shifted somewhere else", in every theme but the first.
func TestThemesMoveNothing(t *testing.T) {
	for _, size := range [][2]int{{48, 16}, {80, 24}, {100, 30}, {120, 35}, {150, 45}, {220, 60}} {
		a := newApp(t, size[0], size[1], allPlatforms...)
		a.m.pet.on = false
		a.m.set.Pet.On = false
		screens := []struct {
			name string
			do   func()
		}{
			{"home", func() {}},
			{"list", func() { a.keys("1") }},
			{"chat", func() { a.open(wa, "trek"); a.m.edit.set("one\ntwo") }},
			{"reply", func() { a.m.replyTo = &a.m.open.msgs[2] }},
			{"list shut", func() { a.m.set.Panes.ListShut = true }},
			{"details shut", func() { a.m.set.Panes.InfoShut = true }},
			{"settings", func() { a.run(a.m.openSettings()) }},
			{"look", func() { a.run(a.m.openLook(func() {})) }},
			{"profile", func() { a.run(a.m.openSelf(wa, false)) }},
			{"privacy", func() { a.run(a.m.openSelf(wa, true)) }},
			{"commands", func() { a.m.pop = nil; a.run(a.m.openCommands()) }},
			{"link", func() { a.keys("esc"); a.m.goHome(); a.run(a.m.showLink(core.PlatformDiscord)) }},
		}
		for _, s := range screens {
			s.do()
			var first *Canvas
			var regs Regions
			for i, l := range looks() {
				a.m.setTheme(l.theme, l.mode)
				a.m.pet.on = false
				a.m.toast = ""
				c := a.m.draw()
				if i == 0 {
					first, regs = c, a.m.regions()
					continue
				}
				what := fmt.Sprintf("%v %s, %s %s", size, s.name, l.theme, l.mode)
				if g := a.m.regions(); g != regs {
					t.Fatalf("%s: parts moved:\n%+v\n%+v", what, g, regs)
				}
				if x, y := zonesOf(c), zonesOf(first); !slices.Equal(x, y) {
					t.Fatalf("%s: other places can be clicked:\n%v\n%v", what, x, y)
				}
				x, y := words(c), words(first)
				for j := range x {
					// the settings name the theme
					if x[j] != y[j] && !strings.Contains(x[j], " Look ") && !strings.Contains(x[j], " Theme ") {
						t.Fatalf("%s: row %d moved:\n%q\n%q", what, j, x[j], y[j])
					}
				}
			}
		}
	}
}

// The owner: "the side should be openable and closeable, the full space goes
// to the chat".
func TestPanesCloseAndTheChatGetsTheRoom(t *testing.T) {
	a := newApp(t, 150, 45, allPlatforms...)
	a.open(wa, "trek")
	wide := func() int { return a.m.regions().mainBox.W }
	all := wide()
	if g := a.m.regions(); g.listBox.W == 0 || g.infoBox.W == 0 || g.Composer.H < 3 {
		t.Fatalf("%+v", g)
	}
	a.keys("ctrl+b")
	if g := a.m.regions(); g.listBox.W != 0 || wide() < all+listWidth {
		t.Fatalf("closing the chats gives %d columns, was %d", wide(), all)
	}
	a.keys("ctrl+p")
	if g := a.m.regions(); g.infoBox.W != 0 || wide() != 150-railNarrow {
		t.Fatalf("both closed: the chat has %d of 150", wide())
	}
	// choosing another chat: the list is there as long as it is needed
	a.keys("tab")
	if a.m.regions().listBox.W == 0 {
		t.Fatal("no list to choose from")
	}
	a.keys("esc")
	if a.m.regions().listBox.W != 0 {
		t.Fatal("the list stays")
	}
	if !a.m.set.Panes.ListShut || !a.m.set.Panes.InfoShut {
		t.Fatal("not remembered")
	}
	a.keys("ctrl+b", "ctrl+p")
	if wide() != all {
		t.Fatalf("open again: %d, was %d", wide(), all)
	}
	for _, id := range []string{"chats", "details"} { // the same by mouse
		a.clickZone(id, 0)
		if wide() <= all {
			t.Fatalf("%s by mouse: %d", id, wide())
		}
		a.clickZone(id, 0)
		if wide() != all {
			t.Fatalf("%s twice by mouse: %d", id, wide())
		}
	}
	a.open(wa, "trek")
	a.send(tea.WindowSizeMsg{Width: 120, Height: 35})
	a.keys("ctrl+p")
	a.mustShow("No room for the details", "ctrl+b")
	a.keys("ctrl+b")
	if g := a.m.regions(); g.infoBox.W == 0 || g.mainBox.W < leastMain {
		t.Fatalf("120 columns without the list: %+v", g)
	}
}

func TestTheMessageBoxGrows(t *testing.T) {
	a := newApp(t, 150, 45, allPlatforms...)
	a.open(wa, "trek")
	if h := a.m.regions().Composer.H; h != 3 {
		t.Fatalf("empty: %d rows", h)
	}
	a.m.edit.set(strings.Repeat("a\n", 5))
	if h := a.m.regions().Composer.H; h != 6 {
		t.Fatalf("six lines: %d rows", h)
	}
	a.m.edit.set(strings.Repeat("a\n", 30))
	if h := a.m.regions().Composer.H; h != 8 {
		t.Fatalf("many lines: %d rows", h)
	}
}

// "wa", "tg", "lan" and "dc" made way for signs.
func TestNoLetterTags(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {150, 45}} {
		a := newApp(t, size[0], size[1], allPlatforms...)
		look := func(what string) {
			for _, row := range words(a.m.draw()) {
				for _, f := range strings.Fields(row) {
					if slices.Contains([]string{"wa", "tg", "lan", "dc"}, f) {
						t.Errorf("%v %s: %q", size, what, row)
					}
				}
			}
		}
		look("home")
		a.keys("1")
		look("list")
		a.open(wa, "trek")
		look("chat")
	}
}
