package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/settings"
)

func withFile(t *testing.T, a *app) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.json")
	s, err := settings.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	a.m.set = s
	a.m.applySettings()
	return p
}

func onDisk(t *testing.T, p string) *settings.Settings {
	t.Helper()
	s, err := settings.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestThemePickerPreviewsAndKeeps(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	p := withFile(t, a)
	a.open(wa, "trek")
	a.typeText("/theme")
	a.keys("enter", "down", "down")
	if a.m.theme.Name != "ledger" || onDisk(t, p).Theme != "aurora" {
		t.Fatalf("preview %s, saved %s", a.m.theme.Name, onDisk(t, p).Theme)
	}
	a.keys("esc")
	if a.m.theme.Name != "aurora" {
		t.Fatal("esc keeps the preview")
	}
	a.typeText("/theme")
	a.keys("enter", "down", "down", "down", "enter")
	if s := onDisk(t, p); s.Theme != "ledger" || s.Mode != "light" || a.m.open == nil || a.m.open.chat.ID != "trek" || a.m.edit.text != "" {
		t.Fatalf("%s %s", s.Theme, s.Mode)
	}
}

func TestSlashCommands(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	p := withFile(t, a)
	a.open(wa, "trek")
	n := len(a.m.open.msgs)
	say := func(s string) { a.typeText(s); a.keys("enter") }
	say("/theme frame light")
	if s := onDisk(t, p); s.Theme != "frame" || s.Mode != "light" {
		t.Fatalf("%+v", s)
	}
	say("/theme purple")
	a.mustShow("no theme", "aurora, ledger, frame")
	say("/pet feed")
	say("/pet off")
	if onDisk(t, p).Pet.On || a.m.pet.on {
		t.Fatal("still there")
	}
	say("/settings")
	a.mustShow("Settings", "Storage")
	a.keys("esc")
	if len(a.m.open.msgs) != n {
		t.Fatal("a command was sent to the chat")
	}
	say("/start") // a bot's command
	if a.lastMsg().Text != "/start" {
		t.Fatal("a bot's command does not reach the bot")
	}
}

func TestSettingsScreen(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	p := withFile(t, a)
	a.keys(",")
	a.choosing("Notifications")
	a.choosing("Notifications")
	a.choosing("Quiet hours")
	a.keys("esc")
	a.choosing("Privacy")
	a.choosing("Others see that I read")
	a.keys("esc")
	a.choosing("Look")
	a.choosing("Animation")
	a.choosing("Animation")
	a.keys("esc")
	s := onDisk(t, p)
	if s.Notify.On || s.Notify.QuietFrom != "22:00" || s.Notify.QuietTo != "07:00" || s.Privacy.ReadReceipts || s.Animation != "off" || !a.m.pet.still {
		t.Fatalf("%+v", s)
	}
	a.choosing("Notifications")
	for range len(quietTimes) - 1 {
		a.choosing("Quiet hours")
	}
	if onDisk(t, p).Notify.QuietFrom != "" {
		t.Fatal("quiet hours cannot be turned off")
	}
	a.keys("esc")
	a.choosing("Look")
	a.choosing("Theme")
	a.keys("down", "enter")
	a.mustShow("Accent colour") // back where we came from
	if onDisk(t, p).Mode != "light" {
		t.Fatal("theme not saved")
	}
	a.keys("esc")
	a.mustShow("Storage")
	a.keys("esc")
	if a.m.pop != nil || !a.m.home {
		t.Fatal("esc")
	}
}

func TestFirstRunAsksOnce(t *testing.T) {
	a := newApp(t, 80, 24)
	p := withFile(t, a)
	a.m.Init()
	a.mustShow("Choose a look", "Aurora dark")
	a.keys("down", "down", "enter")
	s := onDisk(t, p)
	if a.m.pop != nil || !s.Welcomed || s.Theme != "ledger" || !s.Pet.On {
		t.Fatalf("%+v", s)
	}
	a.m.set = s
	a.m.Init()
	if a.m.pop != nil {
		t.Fatal("asks again")
	}

	b := newApp(t, 80, 24) // esc, esc keeps the defaults and never asks again
	p = withFile(t, b)
	b.m.Init()
	b.keys("esc", "esc")
	if s := onDisk(t, p); b.m.pop != nil || !s.Welcomed || s.Theme != "aurora" || !s.Pet.On {
		t.Fatalf("%+v", s)
	}
}

func TestPaletteAndHelp(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	a.keys("ctrl+k")
	a.typeText("theme frame dark")
	a.keys("enter")
	if a.m.theme.Name != "frame" {
		t.Fatal(a.m.theme.Name)
	}
	a.keys("?")
	a.mustShow("Keys", "ctrl+k")
	a.typeText("voice")
	a.mustShow("record a voice message")
	a.keys("esc")
	a.open(wa, "trek") // while writing, ? and , are only letters
	a.typeText("why?, ")
	if a.m.pop != nil || a.m.edit.text != "why?, " {
		t.Fatalf("%q", a.m.edit.text)
	}
	// every key in the list belongs to one thing only, in its place
	seen := map[string]string{}
	for _, x := range actions {
		for _, w := range []string{x.where, "Everywhere"} {
			if o := seen[w+x.key]; o != "" && o != x.id {
				t.Errorf("%s is both %s and %s", x.key, o, x.id)
			}
		}
		seen[x.where+x.key] = x.id
	}
}

// The crab is at home in every look and size, and in a chat with room for it.
func TestCrabIsThere(t *testing.T) {
	eachLook(func(name, mode string) { crabThere(t, name, mode) })
}

func crabThere(t *testing.T, name, mode string) {
	for _, size := range sizes[:3] {
		a := newApp(t, size[0], size[1], allPlatforms...)
		a.m.setTheme(name, mode)
		there := func() bool {
			_ = a.screen()
			return slices.ContainsFunc(a.m.canvas.zones, func(z Zone) bool { return z.ID == "pet" })
		}
		if !there() {
			t.Errorf("%s %v: no crab at home", name, size)
		}
		a.open(wa, "trek")
		if size[1] > 24 && !there() {
			t.Errorf("%s %v: no crab in the chat", name, size)
		}
	}
}

func TestPickersFit(t *testing.T) {
	for _, size := range sizes {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			a := newApp(t, size[0], size[1], allPlatforms...)
			for _, home := range []bool{true, false} {
				if !home {
					a.open(wa, "trek")
				}
				for _, open := range []func() tea.Cmd{func() tea.Cmd { return a.m.openThemes(nil) }, a.m.openSettings, a.m.openHelp} {
					open()
					for range 8 {
						if n := len(rows(a.m.draw())); n != size[1] {
							t.Fatalf("%d rows", n)
						}
						if !strings.Contains(a.screen(), "›") {
							t.Fatal("the chosen line is out of view\n" + a.screen())
						}
						a.keys("down")
					}
					a.keys("esc")
				}
			}
		})
	}
}

func TestHomeLeavesTheSettings(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.run(a.m.openNotify(func() { a.m.openSettings() }))
	a.keys("ctrl+g")
	if a.m.pop != nil || !a.m.home {
		t.Fatal("something still lies over the home screen:", a.m.pop)
	}
}

func TestFirstRunAsksAboutNotifications(t *testing.T) {
	for _, keys := range [][]string{{"enter"}, {"esc"}, {"up", "enter"}} {
		a := newApp(t, 80, 24)
		p := withFile(t, a)
		a.m.opt.Notify = func(string, string, bool) error { return nil }
		a.m.Init()
		a.keys("enter") // the look
		a.mustShow("What may notifications show?")
		a.keys(keys...)
		if s, want := onDisk(t, p), keys[0] == "up"; a.m.pop != nil || s.Notify.Preview != want || !s.Notify.On {
			t.Fatalf("%v: %+v", keys, s.Notify)
		}
	}
}
