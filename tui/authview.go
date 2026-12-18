package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// authPromptState holds the active interactive auth prompt.
type authPromptState struct {
	title string
	body  string
	input textinput.Model
	reply chan string
}

// startAuthPrompt builds the prompt UI for a pending authPromptMsg.
func (m *Model) startAuthPrompt(msg authPromptMsg) tea.Cmd {
	input := textinput.New()
	if msg.kind == authPassword {
		input.EchoMode = textinput.EchoPassword
	}
	input.Prompt = "❯ "
	input.PromptStyle = baseText.Bold(true).Foreground(lime)
	input.Placeholder = "…"
	input.PlaceholderStyle = dimStyle
	input.CharLimit = 512
	input.TextStyle = baseText
	input.Focus()

	m.authPrompt = &authPromptState{
		title: msg.title,
		body:  msg.body,
		input: input,
		reply: msg.reply,
	}
	return nil
}

func (m Model) handleAuthKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.authPrompt == nil {
		m.quitting = true
		return m, tea.Quit
	}

	switch msg.Type {
	case tea.KeyEnter:
		ans := m.authPrompt.input.Value()
		m.authPrompt.reply <- ans
		m.authPrompt = nil
		m.stage = stageDashboard
		m.status = "Authenticating…"
		return m, nil
	case tea.KeyEsc, tea.KeyCtrlC:
		m.authPrompt.reply <- ""
		m.authPrompt = nil
		m.quitting = true
		return m, tea.Quit
	default:
		var cmd tea.Cmd
		m.authPrompt.input, cmd = m.authPrompt.input.Update(msg)
		return m, cmd
	}
}

// authView renders the auth prompt card, or the spinner when idle.
func (m Model) authView() string {
	if m.authPrompt == nil {
		return m.centerView(
			m.spinner.View() + "  " + baseText.Render(m.status),
		)
	}

	w := 60
	if m.width > 0 && m.width-4 < w {
		w = m.width - 4
	}
	if w < 28 {
		w = 28
	}
	m.authPrompt.input.Width = w - 8
	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Background(bg).
		Padding(1, 2).
		Width(w)

	content := titleStyle.Render("ZetaChat — "+m.authPrompt.title) +
		"\n\n" +
		baseText.Render(strings.Join(wrapText(m.authPrompt.body, w-6), "\n")) +
		"\n\n" +
		m.authPrompt.input.View() +
		"\n\n" +
		dimStyle.Render("enter: submit    esc: cancel")

	return m.centerView(card.Render(content))
}
