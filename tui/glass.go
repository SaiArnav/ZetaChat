package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// onGlass gives the frames to the Screen, which alone draws. Bubble Tea only
// carries a mark that says when.
type onGlass struct{ *Model }

// OnGlass is the program to run in a real terminal.
func (m *Model) OnGlass() tea.Model {
	m.inParts = true
	return onGlass{m}
}

func (g onGlass) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := g.Model.Update(msg)
	return g, cmd
}

func (g onGlass) View() string {
	v := g.Model.View()
	if v == "" {
		return ""
	}
	scene, where := g.scene()
	return g.opt.Screen.Show(graphics.Frame{W: g.w, H: g.h, Scene: scene, Where: where, Rows: strings.Split(v, "\n")})
}

// scene names what is on the screen. A new scene is drawn from nothing, so no
// picture of the old one can stay. where is for the log: no names, no IDs.
func (m *Model) scene() (scene, where string) {
	where = string(m.plat)
	if m.plat == core.PlatformAll {
		where = "inbox"
	}
	switch {
	case m.home:
		where = "home"
	case m.link != nil:
		where = "link"
	case m.open != nil:
		where += "/chat"
	}
	if m.view != nil {
		where += "+viewer"
	}
	if m.pop != nil {
		where += "+popup"
	}
	var chat chatKey
	if m.open != nil {
		chat = m.keyOf(m.open.chat)
	}
	return fmt.Sprint(where, m.w, m.h, m.theme.Name, m.theme.Mode, chat), where
}
