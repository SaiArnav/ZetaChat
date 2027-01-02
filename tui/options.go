package tui

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/vault"
	"github.com/SaiArnav/ZetaChat/settings"
)

// laterMsg is work for the interface that had to wait for something slow.
type laterMsg func() tea.Cmd

var quietTimes = []string{"", "22:00-07:00", "23:00-08:00", "00:00-07:00"}

// page is one page of the settings: enter changes a line, esc goes one back.
func (m *Model) page(title string, back func(), list func() []choice) *popup {
	p := &popup{title: title, foot: "enter changes   esc goes back", leave: back, list: func(string) []choice { return list() }}
	if back == nil {
		p.foot = "enter opens   esc closes"
	}
	m.show(p)
	return p
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// line is a setting that changes where it stands, and counts at once.
func (m *Model) line(label, note string, do func()) choice {
	return choice{label: label, note: note, stay: true, run: func() tea.Cmd {
		do()
		m.applySettings()
		m.saveSettings()
		return nil
	}}
}

func (m *Model) toggle(label string, v *bool) choice {
	return m.line(label, onOff(*v), func() { *v = !*v })
}

func (m *Model) openSettings() tea.Cmd { return m.settingsAt(0) }

// settingsAt is the first page, with the line chosen that led away from it.
func (m *Model) settingsAt(at int) tea.Cmd {
	s := m.set
	m.page("Settings", nil, func() []choice {
		quiet := onOff(s.Notify.On)
		if s.Notify.On && s.Notify.QuietFrom != "" {
			quiet += ", quiet " + s.Notify.QuietFrom + "-" + s.Notify.QuietTo
		}
		about := "version, updates"
		if v := m.newer.found; v != "" {
			about = v + " is ready"
		}
		cs := []choice{
			{label: "Profile", note: "name, photo, about"},
			{label: "Privacy", note: "who sees what"},
			{label: "Notifications", note: quiet},
			{label: "Chats", note: "photos, panels"},
			{label: "Look", note: m.looks().String()},
			{label: "Storage", note: "downloads, space"},
			{label: "About", note: about},
		}
		for i, open := range []func(func()) tea.Cmd{m.openProfile, m.openPrivacy, m.openNotify, m.openChatSettings, m.openLook, m.openStorage, m.aboutAt} {
			cs[i].run = func() tea.Cmd { return open(func() { m.settingsAt(i) }) }
		}
		return cs
	})
	m.pop.sel = at
	return nil
}

func (m *Model) openLook(back func()) tea.Cmd {
	s := m.set
	m.page("Look", back, func() []choice {
		return []choice{
			{label: "Theme", note: m.looks().String(), run: func() tea.Cmd { return m.openThemes(func() { m.openLook(back) }) }},
			m.line("Accent colour", s.Accent, func() { s.Accent = cycle(settings.Accents, s.Accent, 1) }),
			m.line("Animation", s.Animation, func() { s.Animation = cycle(settings.Moves, s.Animation, 1) }),
			m.toggle("Mascot", &s.Pet.On),
			m.toggle("Mascot speaks", &s.Pet.Bubbles),
		}
	})
	return nil
}

func (m *Model) openNotify(back func()) tea.Cmd {
	s := m.set
	m.page("Notifications", back, func() []choice {
		quiet, note := "", "never"
		if s.Notify.QuietFrom != "" && s.Notify.QuietTo != "" {
			quiet = s.Notify.QuietFrom + "-" + s.Notify.QuietTo
			note = quiet
		}
		return []choice{
			m.toggle("Notifications", &s.Notify.On),
			m.toggle("Message text in them", &s.Notify.Preview),
			m.toggle("Sound", &s.Notify.Sound),
			m.line("Quiet hours", note, func() {
				s.Notify.QuietFrom, s.Notify.QuietTo, _ = strings.Cut(cycle(quietTimes, quiet, 1), "-")
			}),
		}
	})
	return nil
}

func (m *Model) openChatSettings(back func()) tea.Cmd {
	s := m.set
	open := func(label string, shut *bool) choice {
		n := "open"
		if *shut {
			n = "closed"
		}
		return m.line(label, n, func() { *shut = !*shut })
	}
	m.page("Chats", back, func() []choice {
		return []choice{
			m.toggle("Photos inside chats", &s.Photos),
			m.toggle("Previews of videos", &s.Videos),
			open("List of chats beside a chat", &s.Panes.ListShut),
			open("Details beside a chat", &s.Panes.InfoShut),
		}
	})
	return nil
}

func (m *Model) openStorage(back func()) tea.Cmd {
	sizes := map[string]string{}
	dirs := [][2]string{{"Files of the chats", m.store.MediaDir()}, {"Profile photos", filepath.Dir(m.store.FaceDir(wideOpen))}}
	m.page("Storage", back, func() []choice {
		cs := []choice{{label: "Downloads go to", note: m.set.Downloads, run: func() tea.Cmd {
			again := func() { m.openStorage(back) }
			m.browse("Where downloads go", m.set.Downloads, true, func(dir string) tea.Cmd {
				m.set.Downloads = dir
				m.saveSettings()
				again()
				return nil
			})
			m.pop.leave = again
			return nil
		}}}
		for _, d := range dirs {
			n := sizes[d[0]]
			if n == "" {
				n = "counting…"
			}
			cs = append(cs, choice{label: d[0] + " on this computer", note: n})
		}
		_, how := vault.State()
		cs = append(cs, choice{label: "Sign-ins (WhatsApp: only file rights)", note: how})
		if m.opt.Config != nil {
			cs = append(cs, choice{label: "Save a log for support…", note: "shown first", run: func() tea.Cmd { return m.openReport(func() { m.openStorage(back) }) }})
		}
		return append(cs, choice{label: "Delete all chats and files kept here…", run: func() tea.Cmd { m.askClear(); return nil }})
	})
	return func() tea.Msg {
		got := map[string]string{}
		for _, d := range dirs {
			var n int64
			_ = filepath.WalkDir(d[1], func(_ string, e fs.DirEntry, err error) error {
				if err == nil && e.Type().IsRegular() {
					if i, err := e.Info(); err == nil {
						n += i.Size()
					}
				}
				return nil // what cannot be read is not counted
			})
			got[d[0]] = sizeText(n)
		}
		return laterMsg(func() tea.Cmd { sizes = got; return nil })
	}
}

// askClear deletes what is kept here. The services still hold it in memory, so
// ZetaChat closes.
func (m *Model) askClear() {
	m.ask("Delete all chats, photos and files from this computer?",
		choice{label: "Keep them", run: func() tea.Cmd { return nil }},
		choice{label: "Delete them and close ZetaChat", run: func() tea.Cmd {
			m.closeChat()
			if err := m.store.ClearCache(); err != nil {
				m.say(true, "Not everything could be deleted: %v", err)
				return nil
			}
			m.quitting = true
			return nil
		}})
	m.pop.sub = "Your accounts stay linked, and nothing is deleted at the services or on the phone. Drafts and messages waiting to be sent stay. Telegram and Discord load again. Old WhatsApp chats come back only after you link it again."
}

const wideOpen core.Platform = "all"

func (m *Model) openProfile(back func()) tea.Cmd { return m.services("Profile", false, back) }
func (m *Model) openPrivacy(back func()) tea.Cmd { return m.services("Privacy", true, back) }

// services lists where the user has a profile of their own.
func (m *Model) services(title string, privacy bool, back func()) tea.Cmd {
	s := m.set
	m.page(title, back, func() []choice {
		var cs []choice
		if privacy {
			cs = append(cs, m.toggle("Others see that I read messages", &s.Privacy.ReadReceipts), m.toggle("Others see that I am typing (Telegram: always)", &s.Privacy.Typing))
		}
		for _, p := range platformsInOrder {
			_, ok := m.plats[p].(core.SelfEditor)
			if !ok || privacy && p.Base() != core.PlatformWhatsApp && p.Base() != core.PlatformTelegram { // the others have none
				continue
			}
			c := choice{label: platformTitle(p), note: m.names[p], run: func() tea.Cmd { return m.openSelf(p, privacy) }}
			switch {
			case m.needsLink(p):
				c.note, c.run = "not linked", nil
			case privacy:
				c.note = "same as on the phone"
			case p.Base() == core.PlatformDiscord:
				c.note = "the bot, " + c.note
			}
			cs = append(cs, c)
		}
		return cs
	})
	return nil
}

// openSelf shows what a service lets the user change about themselves.
func (m *Model) openSelf(p core.Platform, privacy bool) tea.Cmd {
	o := m.plats[p].(core.SelfEditor)
	title, back := "Profile", m.openProfile
	if privacy {
		title, back = "Privacy", m.openPrivacy
	}
	var fields []core.SelfField
	var pg *popup
	pg = m.page(platformTitle(p)+"   "+title, func() {
		back(func() { m.settingsAt(map[bool]int{true: 1}[privacy]) })
	}, func() []choice {
		var cs []choice
		for i := range fields {
			f := &fields[i]
			if f.Privacy != privacy {
				continue
			}
			note := f.Shown()
			if note == "" {
				note = "none"
			}
			cs = append(cs, choice{label: f.Label, note: note, run: func() tea.Cmd { return m.editSelf(p, o, f, pg) }})
		}
		return cs
	})
	pg.empty = "One moment…"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		defer cancel()
		fs, err := o.Profile(ctx)
		return laterMsg(func() tea.Cmd {
			pg.empty = "Nothing can be changed from here"
			if fields = fs; err != nil {
				fields, pg.empty = nil, platformTitle(p)+": "+plain(err)
			}
			return nil
		})
	}
}

// editSelf changes one field and comes back to its page.
func (m *Model) editSelf(p core.Platform, o core.SelfEditor, f *core.SelfField, pg *popup) tea.Cmd {
	back := func() { m.show(pg) }
	var refused func(v string, err error)
	save := func(v string) tea.Cmd {
		back()
		m.say(false, "Changing %s…", strings.ToLower(f.Label))
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(m.ctx, 90*time.Second)
			defer cancel()
			err := o.SetProfile(ctx, f.ID, v)
			return laterMsg(func() tea.Cmd {
				if err != nil && refused != nil && m.pop == pg { // still there: let them correct it
					refused(v, err)
				}
				return m.selfChanged(p, f, v, err)
			})
		}
	}
	switch f.Kind {
	case core.SelfChoice:
		m.page(f.Label, back, func() []choice {
			var cs []choice
			for _, c := range f.Choices {
				cs = append(cs, choice{label: c.Label, on: c.Value == f.Value, run: func() tea.Cmd { return save(c.Value) }})
			}
			return cs
		})
		m.pop.sub, m.pop.foot = f.Note, "enter chooses   esc goes back"
	case core.SelfPhoto:
		choose := func() tea.Cmd {
			m.browse("Choose a photo", m.lastDir, false, func(file string) tea.Cmd {
				m.lastDir = filepath.Dir(file)
				return save(file)
			})
			m.pop.leave = back
			return nil
		}
		if f.Value == "" {
			return choose()
		}
		m.page(f.Label, back, func() []choice {
			return []choice{{label: "Choose another photo", run: choose}, {label: "Remove the photo", run: func() tea.Cmd { return save("") }}}
		})
		m.pop.sub = f.Note
	default:
		q := &popup{title: f.Label, place: "Nothing", sub: f.Note, foot: "enter saves   esc goes back", leave: back}
		q.query.set(f.Value)
		count := func(v string) tea.Cmd {
			q.empty = fmt.Sprintf("%d of %d characters", len([]rune(v)), f.Most)
			return nil
		}
		_ = count(f.Value)
		q.typed = count
		refused = func(v string, err error) {
			q.query.set(v)
			q.empty = "Not saved: " + plain(err)
			m.show(q)
		}
		q.enter = func(v string) tea.Cmd {
			if err := f.Check(v); err != nil {
				q.empty = "Not saved: " + err.Error()
				m.show(q)
				return nil
			}
			if v == f.Value {
				back()
				return nil
			}
			return save(v)
		}
		m.show(q)
	}
	return nil
}

func (m *Model) selfChanged(p core.Platform, f *core.SelfField, v string, err error) tea.Cmd {
	if err != nil {
		m.say(true, "%s not changed: %v", f.Label, err)
		return nil
	}
	if f.Kind != core.SelfPhoto || v == "" {
		f.Value = v
	} else {
		f.Value = "new"
	}
	m.say(false, "%s changed on %s", f.Label, platformTitle(p))
	if n := m.plats[p].SelfName(); n != "" {
		m.names[p] = n
		if p == core.PlatformLocal && f.ID == "name" { // it is not kept anywhere else
			m.set.LocalName = n
			m.saveSettings()
		}
	}
	return nil
}
