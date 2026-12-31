package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// The whole name, also where the first word is only a letter.
func TestNamesAreShownInFull(t *testing.T) {
	for _, size := range sizes {
		for _, name := range []string{"K Example", "Kaya Example", "Kåre Ødegård-Example"} {
			if size[0] < 60 && len(name) > 15 {
				continue // wider than the whole card
			}
			a := newApp(t, size[0], size[1], allPlatforms...)
			a.m.names[core.PlatformTelegram], a.m.names[wa] = name, "Someone Else"
			a.m.set.LocalName = ""
			s := a.screen()
			if !strings.Contains(s, "Good evening, "+name) || strings.Count(s, "Example") < 2 {
				t.Errorf("%v: %q is cut\n%s", size, name, s)
			}
		}
	}
}

// What really went wrong stands on the screen, in words and exactly.
func TestExactCauseOfAFailedDownload(t *testing.T) {
	for err, want := range map[error]string{
		fmt.Errorf("get next chunk: %w", errors.New("rpc error code 400: LOCATION_INVALID")): "LOCATION_INVALID",
		coded{"Telegram did not give access", errors.New("rpc error code 400: X_EXPIRED")}:   "X_EXPIRED",
	} {
		if got := exactly(err); !strings.Contains(got, want) || !strings.HasPrefix(got, plain(err)) {
			t.Errorf("%q", got)
		}
	}
	if got := exactly(errors.New("the file is no longer on this computer")); got != "the file is no longer on this computer" {
		t.Errorf("said twice: %q", got)
	}
}

type coded struct {
	s string
	e error
}

func (c coded) Error() string { return c.s }
func (c coded) Unwrap() error { return c.e }

// The night themes have no light side, but the wish for one is kept.
func TestNightThemeKeepsTheLightWish(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	a.m.setTheme("ledger", "light")
	a.m.setTheme(cursed, "dark")
	if a.m.theme.Mode != "dark" || a.m.set.Mode != "light" {
		t.Fatal(a.m.theme.Mode, a.m.set.Mode)
	}
	a.keys(",")
	a.choosing("Look")
	a.choosing("Theme")
	if i := a.m.pop.sel; i < 0 || looks()[i].theme != cursed {
		t.Fatalf("the chosen theme is not marked: %d", i)
	}
	a.keys("esc")
	if a.m.set.Theme != cursed || a.m.set.Mode != "light" {
		t.Fatal(a.m.set.Theme, a.m.set.Mode)
	}
}

func TestAboutGetsItsMarkBack(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	a.run(a.m.openAbout())
	before := a.screen()
	a.send(tea.WindowSizeMsg{Width: 100, Height: 18})
	a.screen()
	a.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	if a.screen() != before {
		t.Fatal("the mark is lost")
	}
}

// What the service refuses can be corrected, not typed again.
func TestRefusedTextIsStillThere(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	o := withSelf(a, wa)
	a.keys(",")
	a.choosing("Profile")
	a.choosing("WhatsApp")
	a.choosing("Name")
	a.keys("ctrl+u")
	a.typeText("Mo Two")
	o.err = errors.New("not today")
	a.keys("enter")
	a.settle()
	a.mustShow("Mo Two", "not today")
	o.err = nil
	a.keys("enter")
	a.settle()
	if len(o.set) != 1 || o.set[0] != "name=Mo Two" {
		t.Fatal(o.set)
	}
}
