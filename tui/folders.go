package tui

import (
	"context"
	"encoding/json"
	"log"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// listView is one way to look at the chat list.
type listView struct {
	name   string
	filter int
	plat   core.Platform // of a folder
}

// views are the ways that make sense for the chosen service: three always,
// then the archive if something is in it, then the service's own folders.
func (m *Model) views() []listView {
	out := []listView{{name: "All"}, {name: "Unread", filter: filterUnread}, {name: "Groups", filter: filterGroups}}
	if slices.ContainsFunc(m.chats, func(c core.Chat) bool { return c.Archived && m.onPlat(c.Platform) }) {
		out = append(out, listView{name: "Archived", filter: filterArchived})
	}
	for _, p := range platformsInOrder {
		if m.onPlat(p) {
			for _, f := range m.folders[p] {
				out = append(out, listView{f.Name, filterFolder, p})
			}
		}
	}
	return out
}

func (m *Model) onPlat(p core.Platform) bool {
	return m.plat == core.PlatformAll || p.Base() == m.plat.Base()
}

// nextView goes on to the next way, and from the last to all chats.
func (m *Model) nextView() listView {
	vs := m.views()
	return vs[(slices.Index(vs, m.look)+1)%len(vs)]
}

func (m *Model) setView(v listView) { m.look, m.listTop, m.follow = v, 0, true }

// fixView leaves an archive or a folder that is no longer there.
func (m *Model) fixView() {
	if !slices.Contains(m.views(), m.look) {
		m.setView(m.views()[0])
	}
}

func (m *Model) folder(v listView) *core.Folder {
	for i, f := range m.folders[v.plat] {
		if f.Name == v.name {
			return &m.folders[v.plat][i]
		}
	}
	return nil
}

// inView says whether the chosen view shows a chat.
func (m *Model) inView(c core.Chat) bool {
	switch m.look.filter {
	case filterUnread:
		return !c.Archived && (unread(c) > 0 || m.keyOf(c) == m.openKey())
	case filterGroups:
		return !c.Archived && c.IsGroup
	case filterArchived:
		return c.Archived
	case filterFolder:
		f := m.folder(m.look)
		return f != nil && c.Platform.Base() == m.look.plat && f.Has(c, m.now())
	}
	return !c.Archived
}

// tabs are the names over the list: three that are always there, and the
// chosen other one, or a way to the others.
func (m *Model) tabs() (names []string, on int) {
	vs := m.views()
	for i, v := range vs[:3] {
		names = append(names, v.name)
		if v == m.look {
			on = i
		}
	}
	switch {
	case m.look.filter >= filterArchived:
		return append(names, cut(m.look.name, 12)), 3
	case len(vs) > 3:
		names = append(names, "More")
	}
	return names, on
}

// openViews lists every way to look at the chats.
func (m *Model) openViews() tea.Cmd {
	m.show(&popup{title: "Which chats to show", place: "Type to narrow it down", empty: "No folder has this name", list: func(q string) []choice {
		return filterChoices(m.viewChoices(""), q)
	}})
	return nil
}

func (m *Model) viewChoices(verb string) (out []choice) {
	for _, v := range m.views() {
		note := ""
		if v.filter == filterFolder {
			note = platformTitle(v.plat) + " folder"
		}
		out = append(out, choice{label: verb + v.name, note: note, on: v == m.look, run: func() tea.Cmd {
			m.home, m.focus = false, focusList
			m.setView(v)
			return nil
		}})
	}
	return out
}

type foldersMsg struct {
	plat    core.Platform
	folders []core.Folder
}

func foldersKey(p core.Platform) string { return "folders:" + string(p.Base()) }

// loadFolders gets the folders of a service. The last known ones stay when
// that fails.
func (m *Model) loadFolders(p core.Platform) tea.Msg {
	src, ok := m.plats[p].(core.FolderSource)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	defer cancel()
	fs, err := src.Folders(ctx)
	if err != nil {
		log.Printf("folders: %s: %s", p.Base(), logText(err))
		return nil
	}
	b, _ := json.Marshal(fs)
	_ = m.store.SetState(foldersKey(p), string(b))
	return foldersMsg{p.Base(), fs}
}

// knownFolders reads the folders of the last time.
func (m *Model) knownFolders() {
	m.folders = map[core.Platform][]core.Folder{}
	for p := range m.plats {
		var fs []core.Folder
		if json.Unmarshal([]byte(m.store.State(foldersKey(p))), &fs) == nil {
			m.folders[p.Base()] = fs
		}
	}
}
