package tui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/internal/safe"
	"github.com/SaiArnav/ZetaChat/internal/update"
)

// Updater looks for a newer ZetaChat and puts it in place.
type Updater interface {
	Latest(ctx context.Context) (*update.Release, error)
	Get(ctx context.Context, r *update.Release, tell func(done, all int64)) error
	Load() update.State
	Change(func(*update.State)) error
}

// gettingMsg shows how far a download is, again and again.
type gettingMsg func() tea.Cmd

// newer is what the interface knows about a newer version.
type newer struct {
	rel     *update.Release
	found   string    // its number, also from the last start; "" = none
	next    time.Time // no question to GitHub before this
	asking  bool
	getting bool
	restart bool
}

// Restart says whether the new version is to be started after the end.
func (m *Model) Restart() bool { return m.newer.restart }

// lookForNewer asks GitHub once a day. An hour passes after a failure.
func (m *Model) lookForNewer() tea.Cmd {
	u, now := m.opt.Updater, m.now()
	if u == nil || !m.set.Updates || m.newer.asking || now.Before(m.newer.next) {
		return nil
	}
	if last := u.Load().Looked; now.Sub(last) < 24*time.Hour && !last.After(now) {
		m.newer.next = last.Add(24 * time.Hour)
		if m.newer.found != "" {
			m.tellNewer(m.newer.found)
		}
		return nil
	}
	return m.askNewer(func(r *update.Release, err error) tea.Cmd {
		if err != nil {
			log.Printf("no answer about a new version: %v", err)
		} else if r != nil {
			m.tellNewer(r.Version)
		}
		return nil
	})
}

func (m *Model) askNewer(then func(*update.Release, error) tea.Cmd) tea.Cmd {
	u := m.opt.Updater
	m.newer.asking = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		defer cancel()
		r, err := u.Latest(ctx)
		return laterMsg(func() tea.Cmd {
			m.newer.asking, m.newer.next = false, m.now().Add(time.Hour)
			if err == nil {
				m.newer.rel, m.newer.next = r, m.now().Add(24*time.Hour)
				m.newer.found = ""
				if r != nil {
					m.newer.found = r.Version
				}
				_ = u.Change(func(s *update.State) { s.Looked, s.Found = m.now(), m.newer.found })
			}
			return then(r, err)
		})
	}
}

func (m *Model) tellNewer(version string) {
	if m.opt.Updater.Load().Skip == version {
		return
	}
	m.say(false, "ZetaChat %s is ready. Press %s to see it", version, m.key("update"))
	m.toastUntil = m.now().Add(20 * time.Second)
}

// openNewer shows the newer version, or looks for one.
func (m *Model) openNewer() tea.Cmd {
	switch {
	case m.opt.Updater == nil:
		return m.openAbout()
	case m.newer.getting || m.newer.asking:
		return nil
	case m.newer.rel != nil:
		m.showNewer(m.newer.rel)
		return nil
	}
	m.say(false, "Looking for a new version…")
	return m.askNewer(func(r *update.Release, err error) tea.Cmd {
		switch {
		case err != nil:
			m.say(true, "GitHub could not be asked: %v", err)
		case r == nil:
			m.say(false, "You have the newest version, %s", m.opt.Version)
		default:
			m.toastUntil = time.Time{}
			m.showNewer(r)
		}
		return nil
	})
}

func (m *Model) showNewer(r *update.Release) {
	cs := []choice{
		{label: "Update and restart", run: func() tea.Cmd { return m.getNewer(r) }},
		{label: "Later", run: func() tea.Cmd { return nil }},
		{label: "Skip this version", run: func() tea.Cmd {
			_ = m.opt.Updater.Change(func(s *update.State) { s.Skip = r.Version })
			m.say(false, "You will hear again when there is a version after %s", r.Version)
			return nil
		}},
	}
	w := max(20, min(64, m.w-14))
	for i, l := range strings.Split(strings.TrimSpace(safe.Text(r.Notes)), "\n") {
		if i == 200 {
			break
		}
		for _, l := range wrap(strings.TrimSpace(strings.TrimLeft(l, "#")), w) {
			cs = append(cs, choice{label: l})
		}
	}
	m.show(&popup{title: "ZetaChat " + r.Version + " is ready", foot: "↑↓ read   enter chooses   esc closes", list: func(string) []choice { return cs }})
	m.pop.sub = fmt.Sprintf("You have %s. The download from GitHub is %s, and is checked before anything changes.", m.opt.Version, sizeText(r.Size))
}

func (m *Model) getNewer(r *update.Release) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	var have atomic.Int64
	p := &popup{title: "Getting ZetaChat " + r.Version, sub: "Starting…", leave: cancel, list: func(string) []choice {
		return []choice{{label: "Stop", run: func() tea.Cmd { cancel(); return nil }}}
	}}
	m.show(p)
	m.newer.getting = true
	var watch func() tea.Cmd
	watch = func() tea.Cmd {
		if !m.newer.getting {
			return nil
		}
		switch n := have.Load(); {
		case n >= r.Size && n > 0:
			p.sub = "Checking it…"
		case n > 0:
			p.sub = fmt.Sprintf("%s of %s", sizeText(n), sizeText(r.Size))
		}
		return later(250*time.Millisecond, gettingMsg(watch))
	}
	return tea.Batch(watch(), func() tea.Msg {
		err := m.opt.Updater.Get(ctx, r, func(done, _ int64) { have.Store(done) })
		stopped := ctx.Err() != nil
		cancel()
		return laterMsg(func() tea.Cmd {
			m.newer.getting = false
			if m.pop == p {
				m.pop = nil
			}
			switch {
			case err == nil && stopped: // too late to stop
				m.say(false, "ZetaChat %s is in place. It counts from the next start on", r.Version)
				m.newer.rel, m.newer.found = nil, ""
			case err == nil:
				m.newer.restart = true
				m.quit()
			case stopped || errors.Is(err, context.Canceled):
				m.say(false, "Stopped. Nothing was changed")
			default:
				log.Printf("the update did not work: %v", err)
				m.ask("The update did not work",
					choice{label: "Open the page of this version", run: func() tea.Cmd { return m.openOutside(r.Page) }},
					choice{label: "Close", run: func() tea.Cmd { return nil }})
				m.pop.sub = "Your version is as it was. The reason: " + plain(err) + "."
			}
			return nil
		})
	})
}

// openAbout is also where somebody looks for updates.
func (m *Model) openAbout() tea.Cmd { return m.aboutAt(nil) }

func (m *Model) aboutAt(back func()) tea.Cmd {
	m.page("About ZetaChat", back, func() []choice {
		var cs []choice
		if m.opt.Version != "" {
			cs = append(cs, choice{label: "Version " + m.opt.Version})
		}
		if m.opt.Updater != nil {
			if v := m.newer.found; v != "" {
				cs = append(cs, choice{label: "See version " + v, note: "new", run: m.openNewer})
			}
			cs = append(cs, m.toggle("Look for updates", &m.set.Updates), choice{label: "Look now", note: "asks GitHub", run: func() tea.Cmd {
				m.newer.rel = nil
				return m.openNewer()
			}})
		} else {
			for _, l := range wrap("This copy does not look for updates. New versions: "+strings.TrimPrefix(update.Page, "https://"), max(20, min(56, m.w-14))) {
				cs = append(cs, choice{label: l})
			}
		}
		for _, l := range wrap(legal, max(20, min(56, m.w-14))) {
			cs = append(cs, choice{label: l})
		}
		return cs
	})
	m.pop.mark = true
	return nil
}
