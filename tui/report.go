package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/internal/applog"
)

// openReport shows what a log for support would say, and saves exactly that.
func (m *Model) openReport(back func()) tea.Cmd {
	lines, err := applog.Tail(m.opt.Config.DataDir, 300)
	if err != nil {
		m.say(true, "The log could not be read: %v", err)
		return nil
	}
	lines = append([]string{fmt.Sprintf("ZetaChat %s, %s %s", m.opt.Version, runtime.GOOS, runtime.GOARCH)}, lines...)
	text := strings.Join(lines, "\n") + "\n"
	cs := []choice{{label: "Save this text in " + m.set.Downloads, run: func() tea.Cmd {
		to, err := saveText(m.set.Downloads, "zetachat-log.txt", text)
		if err != nil {
			m.say(true, "The log could not be saved: %v", err)
			return nil
		}
		m.say(false, "Saved %s in %s", filepath.Base(to), filepath.Dir(to)) // a long folder is cut, the name is not
		return nil
	}}}
	w := max(20, min(70, m.w-12))
	for i := len(lines) - 1; i >= 0; i-- { // the newest first
		for _, l := range wrap(lines[i], w) {
			cs = append(cs, choice{label: l})
		}
	}
	m.page("A log for support", back, func() []choice { return cs })
	m.pop.sub = "Numbers, addresses, keys and file names are taken out. Look through it, the newest line is the first. Nothing is sent: you decide who gets the file."
	m.pop.foot = "↑↓ read   enter saves   esc goes back"
	return nil
}

func saveText(dir, name, text string) (string, error) {
	tmp, err := os.MkdirTemp("", "zetachat")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	from := filepath.Join(tmp, name)
	if err := os.WriteFile(from, []byte(text), 0o600); err != nil {
		return "", err
	}
	return copyInto(dir, name, from)
}
