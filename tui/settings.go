package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/settings"
)

func titleCase(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

type look struct{ theme, mode string }

func looks() []look {
	var out []look
	for _, t := range settings.Themes {
		for _, md := range settings.Modes {
			if t == cursed && md == "light" {
				continue // it is always night there
			}
			out = append(out, look{t, md})
		}
	}
	return out
}

var themeNotes = map[string]string{"aurora": "calm planes of colour", "ledger": "quiet lines, dense", "frame": "rounded boxes", cursed: "every edge burns"}

func (l look) String() string {
	if l.theme == cursed {
		return "Sukuna"
	}
	return titleCase(l.theme) + " " + l.mode
}

// openThemes shows every look at once on the real screen behind it. then, if
// given, comes after a choice or esc.
func (m *Model) openThemes(then func()) tea.Cmd {
	was := look{m.set.Theme, m.set.Mode}
	all := looks()
	try := func(l look) {
		m.set.Theme, m.set.Mode = l.theme, l.mode
		m.applySettings()
		m.follow = true
	}
	next := func() {
		if then != nil {
			then()
		}
	}
	p := &popup{title: "Theme", low: true, sel: slices.Index(all, was), hover: func(i int) { try(all[i]) }, leave: func() { try(was); next() }}
	p.list = func(string) []choice {
		var cs []choice
		for _, l := range all {
			cs = append(cs, choice{label: l.String(), note: themeNotes[l.theme], on: l == was, run: func() tea.Cmd {
				m.setTheme(l.theme, l.mode)
				next()
				return nil
			}})
		}
		return cs
	}
	m.show(p)
	return nil
}

// welcome asks once for the look. Esc keeps what is there.
func (m *Model) welcome() {
	m.openThemes(func() {
		m.set.Welcomed = true
		m.saveSettings()
		m.say(false, "Press %s for commands and ? for all keys", m.key("commands"))
	})
	m.pop.title = "Welcome to ZetaChat. Choose a look"
}

func cycle(all []string, now string, d int) string {
	return all[(max(0, slices.Index(all, now))+d+len(all))%len(all)]
}

var quietTimes = []string{"", "22:00-07:00", "23:00-08:00", "00:00-07:00"}

// openSettings: enter changes a line, and it counts at once.
func (m *Model) openSettings() tea.Cmd {
	s := m.set
	back := func() { m.openSettings() }
	line := func(label, note string, do func()) choice {
		return choice{label: label, note: note, stay: true, run: func() tea.Cmd {
			do()
			m.applySettings()
			m.saveSettings()
			return nil
		}}
	}
	toggle := func(label string, v *bool) choice {
		n := "off"
		if *v {
			n = "on"
		}
		return line(label, n, func() { *v = !*v })
	}
	p := &popup{title: "Settings", foot: "enter changes   esc closes"}
	p.list = func(string) []choice {
		quiet := ""
		if s.Notify.QuietFrom != "" && s.Notify.QuietTo != "" {
			quiet = s.Notify.QuietFrom + "-" + s.Notify.QuietTo
		}
		quietNote := quiet
		if quiet == "" {
			quietNote = "never"
		}
		var own []choice
		if o, ok := m.plats[core.PlatformLocal].(core.AvatarOwner); ok {
			note := "none"
			if o.HasAvatar() {
				note = "set"
			}
			own = []choice{{label: "My photo in Local", note: note, run: func() tea.Cmd { return m.openOwnPhoto(o, back) }}}
		}
		return append([]choice{
			{label: "Theme", note: look{s.Theme, s.Mode}.String(), run: func() tea.Cmd { return m.openThemes(back) }},
			line("Accent colour", s.Accent, func() { s.Accent = cycle(settings.Accents, s.Accent, 1) }),
			toggle("Pinch the crab", &s.Pet.On),
			toggle("Pinch speaks", &s.Pet.Bubbles),
			toggle("Reduced motion", &s.ReducedMotion),
			toggle("Photos inside chats", &s.Photos),
			toggle("Notifications", &s.Notify.On),
			toggle("Message text in notifications", &s.Notify.Preview),
			toggle("Notification sound", &s.Notify.Sound),
			line("Quiet hours", quietNote, func() {
				from, to, _ := strings.Cut(cycle(quietTimes, quiet, 1), "-")
				s.Notify.QuietFrom, s.Notify.QuietTo = from, to
			}),
			toggle("Others see that I read messages", &s.Privacy.ReadReceipts),
			toggle("Others see that I am typing", &s.Privacy.Typing),
			{label: "Downloads go to", note: s.Downloads},
		}, own...)
	}
	m.show(p)
	return nil
}

func (m *Model) openHelp() tea.Cmd {
	m.show(&popup{title: "Keys", foot: "esc closes", place: "Find a key", empty: "Nothing fits", list: func(q string) []choice {
		var cs []choice
		for _, a := range actions {
			if matches(a.what+" "+a.where, q) {
				cs = append(cs, choice{label: a.what, note: a.where + "   " + m.key(a.id)})
			}
		}
		for _, x := range [][2]string{{"/theme, /pet, /search, /settings, /help, /about", "In the message box"}, {"pick a message", "Writing   up"}, {"poke Pinch the crab", "click it"}} {
			if matches(x[0], q) {
				cs = append(cs, choice{label: x[0], note: x[1]})
			}
		}
		return cs
	}})
	return nil
}

const legal = "Unofficial client. Not affiliated with or endorsed by Telegram, WhatsApp/Meta or Discord. All trademarks belong to their owners."

func (m *Model) openAbout() tea.Cmd {
	m.show(&popup{title: "About ZetaChat", mark: true, foot: "esc closes", list: func(string) []choice {
		var cs []choice
		if m.opt.Version != "" {
			cs = append(cs, choice{label: "Version " + m.opt.Version})
		}
		for _, l := range wrap(legal, max(20, min(56, m.w-14))) {
			cs = append(cs, choice{label: l})
		}
		return cs
	}})
	return nil
}

// slash runs a command typed in the message box. Anything it does not know
// is a message, because bots have commands of their own.
func (m *Model) slash(text string) (tea.Cmd, bool) {
	f := strings.Fields(strings.ToLower(text))
	if len(f) == 0 || !strings.HasPrefix(f[0], "/") || strings.Contains(text, "\n") {
		return nil, false
	}
	switch f[0] {
	case "/theme":
		if len(f) == 1 {
			return m.openThemes(nil), true
		}
		l := look{m.set.Theme, m.set.Mode}
		for _, w := range f[1:] {
			switch {
			case slices.Contains(settings.Themes, w):
				l.theme = w
			case slices.Contains(settings.Modes, w):
				l.mode = w
			default:
				m.say(true, "There is no theme %q. Choose %s, and dark or light", w, strings.Join(settings.Themes, ", "))
				return nil, true
			}
		}
		m.setTheme(l.theme, l.mode)
	case "/pet":
		switch w := strings.Join(f[1:], " "); {
		case w == "poke":
			m.pet.event(petPoke, "squeak!", m.now())
		case w == "feed":
			m.pet.event(petPoke, "yum!", m.now())
		case w == "on" || w == "off":
			m.set.Pet.On = w == "on"
		default:
			m.say(true, "Try /pet with on, off, poke or feed")
			return nil, true
		}
		m.applySettings()
		m.saveSettings()
	case "/settings":
		return m.openSettings(), true
	case "/about":
		return m.openAbout(), true
	case "/help", "/keys":
		return m.openHelp(), true
	case "/search":
		cmd := m.openSearch()
		q := strings.TrimSpace(text[strings.IndexByte(text+" ", ' '):])
		m.pop.query.set(q)
		if q != "" {
			cmd = m.pop.typed(q)
		}
		return cmd, true
	default:
		return nil, false
	}
	return nil, true
}

// openOwnPhoto chooses the photo that people nearby see.
func (m *Model) openOwnPhoto(o core.AvatarOwner, back func()) tea.Cmd {
	set := func(path, done string) tea.Cmd {
		return func() tea.Msg {
			if err := o.SetAvatar(path); err != nil {
				return errMsg{"This file is not a picture that ZetaChat can read", err}
			}
			return noteMsg{s: done}
		}
	}
	choose := func() tea.Cmd {
		m.browse("Choose my photo", m.lastDir, false, func(f string) tea.Cmd { return set(f, "People nearby see this photo now") })
		return nil
	}
	if !o.HasAvatar() {
		return choose()
	}
	p := &popup{title: "My photo in Local", foot: "enter chooses   esc closes"}
	p.list = func(string) []choice {
		return []choice{
			{label: "Choose another photo", run: choose},
			{label: "Remove my photo", run: func() tea.Cmd { return set("", "Your photo is no longer shown") }},
			{label: "Back", run: func() tea.Cmd { back(); return nil }},
		}
	}
	m.show(p)
	return nil
}
