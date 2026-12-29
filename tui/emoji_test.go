package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/emoji"
)

func (a *app) reaction(id string) string {
	got, _ := a.m.store.Message(wa, "trek", id)
	if len(got.Reactions) == 0 {
		return ""
	}
	return got.Reactions[0].Emoji
}

func TestAnyEmojiAsReaction(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.open(wa, "trek")
	q := a.pickMsg("train leaves")
	a.keys("+")
	a.typeText("sloth")
	a.mustShow("🦥", ":sloth:")
	a.keys("enter")
	if got := a.reaction(q.ID); got != "🦥" {
		t.Fatal(got)
	}
	// It is the first of the recent ones now, and the same again takes it back.
	a.pickMsg("train leaves")
	a.keys("+")
	if c := a.m.pop.choices()[0]; c.label != "🦥" || !c.on {
		t.Fatalf("%+v", c)
	}
	a.mustShow("takes it back")
	a.keys("enter")
	if got := a.reaction(q.ID); got != "" {
		t.Fatal(got)
	}
}

func TestEmojiGridKeysAndMouse(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.open(wa, "trek")
	q := a.pickMsg("train leaves")
	a.keys("+", "tab", "tab")
	p := a.m.pop
	first := p.choices()[0].label
	a.keys("ctrl+t", "ctrl+t", "ctrl+t")
	if got := p.choices()[0].label; got == first || !strings.Contains(got, "🏽") {
		t.Fatalf("no skin tone: %q %q", first, got)
	}
	a.screen()
	a.keys("right", "right", "down")
	if p.sel != 2+p.cols {
		t.Fatal(p.sel, p.cols)
	}
	for range 60 {
		a.keys("pgdown")
	}
	if p.sel != len(p.choices())-1 {
		t.Fatal("the end cannot be reached", p.sel)
	}
	a.mustShow(p.choices()[p.sel].label)
	a.keys("pgup")
	a.clickZone("tab", 3)
	if p.tab != 3 || p.sel != 0 {
		t.Fatal(p.tab, p.sel)
	}
	want := p.choices()[4].label
	a.clickZone("choice", 4)
	if got := a.reaction(q.ID); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

type fussy struct {
	core.LiveMessenger
	allowed []string
	err     error
	sent    []string
}

func (f *fussy) Reactions(context.Context, string) ([]string, string, error) {
	return f.allowed, "Telegram takes only these reactions", f.err
}
func (f *fussy) React(_, _, e string) error { f.sent = append(f.sent, e); return nil }

func TestOnlyAllowedReactionsAreOffered(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	f := &fussy{LiveMessenger: a.m.plats[wa], allowed: []string{"👍", "❤", "❤‍🔥"}}
	a.m.plats[wa] = f
	a.open(wa, "trek")
	a.pickMsg("train leaves")
	a.keys("+")
	a.mustShow("Telegram takes only these reactions")
	if n := len(a.m.pop.choices()); n != 3 {
		t.Fatal(n)
	}
	a.typeText("fire")
	if cs := a.m.pop.choices(); len(cs) != 1 {
		t.Fatal(cs)
	}
	a.keys("enter")
	if !slices.Equal(f.sent, []string{"❤‍🔥"}) { // spelled as the service does
		t.Fatalf("%q", f.sent)
	}
	f.allowed = []string{}
	a.pickMsg("train leaves")
	a.keys("+")
	a.mustShow("Nothing to choose here")
	a.keys("esc")
	f.err = errors.New("timeout")
	a.pickMsg("train leaves")
	a.keys("+")
	a.mustShow("did not arrive")
	if a.m.pop != nil {
		t.Fatal("the picker waits for ever")
	}
}

func TestEmojiWhileWriting(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	a.open(wa, "trek")
	a.typeText("see you :tada:")
	if got := a.m.edit.text; got != "see you 🎉" {
		t.Fatalf("%q", got)
	}
	a.typeText(" :smi")
	a.mustShow("tab", "smile")
	a.keys("tab")
	if got := a.m.edit.text; got != "see you 🎉 😄" || a.m.focus != focusComposer {
		t.Fatalf("%q", got)
	}
	a.keys("ctrl+t")
	a.typeText("sloth")
	a.keys("enter")
	if got := a.m.edit.text; got != "see you 🎉 😄🦥" {
		t.Fatalf("%q", got)
	}
	a.keys("ctrl+u")
	a.typeText("at 10:30: http://x.org:80 a:b")
	if got := a.m.edit.text; got != "at 10:30: http://x.org:80 a:b" {
		t.Fatalf("%q", got)
	}
	a.keys("tab") // nothing to complete: to the chats
	if a.m.focus != focusList {
		t.Fatal("tab is lost")
	}
}

func TestEmojiPickerFitsEverywhere(t *testing.T) {
	for _, sz := range sizes {
		a := newApp(t, sz[0], sz[1], allPlatforms...)
		a.open(wa, "trek")
		a.keys("ctrl+t", "tab")
		for _, r := range rows(a.m.draw()) {
			if width(r) > sz[0] {
				t.Fatalf("%v: too wide", sz)
			}
		}
		if !strings.Contains(a.screen(), "esc closes") && !strings.Contains(a.screen(), "enter chooses") {
			t.Fatalf("%v\n%s", sz, a.screen())
		}
		a.send(tea.WindowSizeMsg{Width: 48, Height: 16})
		a.screen()
	}
}

// Builds with an older Go must not swallow emoji that are newer than it.
func TestEveryEmojiIsDrawn(t *testing.T) {
	for _, e := range emoji.All() {
		if w := width(e.Char); w != 2 && w != 1 {
			t.Errorf("%s (%s) is %d wide", e.Char, e.Name, w)
		}
	}
	if width("\U0001faff") != 2 { // not assigned yet
		t.Error("an emoji of the future is lost")
	}
}
