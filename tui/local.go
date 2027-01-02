package tui

import (
	"maps"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
)

// Local tells everybody on the network that it is there, so it runs only
// after the user has switched it on.

func (m *Model) canTurnLocalOn() bool {
	return m.opt.NewLocal != nil && m.plats[core.PlatformLocal] == nil
}

// askLocal is part of the first start.
func (m *Model) askLocal() {
	no := func() tea.Cmd {
		m.set.Local = "off"
		m.saveSettings()
		return nil
	}
	m.ask("Find people on your own network?",
		choice{label: "Choose a name and switch it on", run: func() tea.Cmd { return m.openPlatform(3) }},
		choice{label: "Not now", run: no}) // the last one is chosen at first
	m.pop.sub = "Local needs no internet and no account. While it is on, everybody on the same network can see a name that you choose, and that you use ZetaChat. You can do this later: press 4."
	m.pop.leave = func() { no() }
}

func (m *Model) turnLocalOn() tea.Cmd {
	name := strings.TrimSpace(m.link.keys[0].text)
	if name == "" {
		m.link.err = "Others need something to see. Any name will do"
		return nil
	}
	m.set.Local, m.set.LocalName = "on", name
	m.saveSettings()
	a := m.opt.NewLocal(name)
	cmds := m.put(core.PlatformLocal, a)
	m.link, m.focus, m.follow = nil, focusList, true
	m.say(false, "Local is on. To turn it off, press %s", m.key("commands"))
	return tea.Batch(append(cmds, m.openPlatform(3))...)
}

func (m *Model) turnLocalOff() tea.Cmd {
	p := core.PlatformLocal
	a := m.plats[p]
	if a == nil {
		return nil
	}
	if m.open != nil && m.open.chat.Platform == p {
		m.goHome()
	}
	m.set.Local = "off"
	m.saveSettings()
	m.job(func() { _ = a.Close() })
	delete(m.plats, p)
	delete(m.conn, p)
	maps.DeleteFunc(m.online, func(k chatKey, _ core.Event) bool { return k.Platform == p })
	m.peers = 0
	send := maps.Clone(m.worker.Send)
	delete(send, p)
	m.worker = &outbox.Worker{Store: m.store, Send: send}
	m.say(false, "Local is off. Nobody on the network can find you")
	return nil
}
