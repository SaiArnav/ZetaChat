package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/settings"
)

func titleCase(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

type look struct{ theme, mode string }

// night: these themes have no light side.
func night(theme string) bool { return theme == cursed || theme == limitless }

// looks is what is on the screen now.
func (m *Model) looks() look { return look{m.theme.Name, m.theme.Mode} }

func looks() []look {
	var out []look
	for _, t := range settings.Themes {
		for _, md := range settings.Modes {
			if night(t) && md == "light" {
				continue // it is always night there
			}
			out = append(out, look{t, md})
		}
	}
	return out
}

var themeNotes = map[string]string{"aurora": "calm planes of colour", "ledger": "quiet lines, dense", "frame": "rounded boxes", cursed: "the burning shrine", limitless: "the endless void"}

func (l look) String() string {
	if night(l.theme) {
		return titleCase(l.theme)
	}
	return titleCase(l.theme) + " " + l.mode
}

// openThemes shows every look at once on the real screen behind it. then, if
// given, comes after a choice or esc.
func (m *Model) openThemes(then func()) tea.Cmd {
	was, mode := m.looks(), m.set.Mode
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
	p := &popup{title: "Theme", low: true, sel: slices.Index(all, was), hover: func(i int) { try(all[i]) }, leave: func() { try(was); m.set.Mode = mode; next() }}
	p.list = func(string) []choice {
		var cs []choice
		for _, l := range all {
			cs = append(cs, choice{label: l.String(), note: themeNotes[l.theme], on: l == was, run: func() tea.Cmd {
				m.set.Mode = mode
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
		m.askPreview(func() {
			if m.set.Local == "" && m.canTurnLocalOn() {
				m.askLocal()
			}
		})
	})
	m.pop.title = "Welcome to ZetaChat. Choose a look"
}

// askPreview is part of the first start: a notification can show on a locked
// screen, or to whoever stands by.
func (m *Model) askPreview(then func()) {
	if m.opt.Notify == nil || !m.set.Notify.On {
		then()
		return
	}
	pick := func(on bool) func() tea.Cmd {
		return func() tea.Cmd {
			m.set.Notify.Preview = on
			m.saveSettings()
			then()
			return nil
		}
	}
	m.ask("What may notifications show?",
		choice{label: "Who wrote, and the text", run: pick(true)},
		choice{label: "Only that there is a message", run: pick(false)})
	m.pop.sub = "Others may see them on your screen, perhaps even while it is locked. You can change this in the settings."
	m.pop.leave = func() { pick(false)() }
}

func cycle(all []string, now string, d int) string {
	return all[(max(0, slices.Index(all, now))+d+len(all))%len(all)]
}

func (m *Model) openHelp() tea.Cmd {
	m.show(&popup{title: "Keys", foot: "esc closes", place: "Find a key", empty: "Nothing fits", list: func(q string) []choice {
		var cs []choice
		for _, a := range actions {
			if matches(a.what+" "+a.where, q) {
				cs = append(cs, choice{label: a.what, note: a.where + "   " + m.key(a.id)})
			}
		}
		for _, x := range [][2]string{{"/theme, /pet, /search, /settings, /help, /about", "In the message box"}, {"pick a message", "Writing   up"}, {"poke the mascot", "click it"}} {
			if matches(x[0], q) {
				cs = append(cs, choice{label: x[0], note: x[1]})
			}
		}
		return cs
	}})
	return nil
}

const legal = "Unofficial client. Not affiliated with or endorsed by Telegram, WhatsApp/Meta or Discord. ZetaChat uses the Telegram API and is part of the Telegram ecosystem. All trademarks belong to their owners."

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
		l := m.looks()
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
			m.pet.event(petPoke, m.petCry(), m.now())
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
