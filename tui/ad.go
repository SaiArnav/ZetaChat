package tui

import (
	"context"
	"log"
	"net/url"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

type adMsg struct {
	key chatKey
	ad  *core.Ad
}

func (m *Model) fetchAd(k chatKey) tea.Cmd {
	src, ok := m.plats[k.Platform].(core.AdSource)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ctx, stop := context.WithTimeout(m.ctx, 30*time.Second)
		defer stop()
		ad, err := src.Ad(ctx, k.ChatID)
		if err != nil {
			log.Printf("sponsored message: %v", err)
			return nil
		}
		return adMsg{k, ad}
	}
}

// tellAd says once that a sponsored message was on the screen in full.
func (m *Model) tellAd() tea.Cmd {
	cv := m.open
	if cv == nil || cv.ad == nil || !cv.adShown || cv.adTold {
		return nil
	}
	src, ok := m.plats[cv.chat.Platform].(core.AdSource)
	if !ok {
		return nil
	}
	cv.adTold = true
	chat, id := cv.chat.ID, cv.ad.ID
	return func() tea.Msg { _ = src.AdSeen(chat, id); return nil }
}

// openAd asks first: the address is somebody else's.
func (m *Model) openAd() tea.Cmd {
	cv := m.open
	if cv == nil || cv.ad == nil {
		return nil
	}
	ad, chat, told := *cv.ad, cv.chat.ID, m.tellAd()
	u, err := url.Parse(ad.URL)
	web := err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
	m.show(&popup{title: adLabel(&ad), foot: "esc closes", list: func(string) []choice {
		var cs []choice
		if web {
			cs = append(cs, choice{label: "Open " + u.Host + " in the browser", run: func() tea.Cmd {
				src, _ := m.plats[cv.chat.Platform].(core.AdSource)
				return tea.Batch(m.openOutside(u.String()), func() tea.Msg {
					if src != nil {
						_ = src.AdOpened(chat, ad.ID)
					}
					return nil
				})
			}})
		}
		cs = append(cs, choice{label: "Copy the address", run: func() tea.Cmd { return m.copyText(ad.URL) }})
		for _, l := range wrap(strings.TrimSpace(ad.Sponsor), max(20, min(56, m.w-14))) {
			if l != "" {
				cs = append(cs, choice{label: l})
			}
		}
		return cs
	}})
	return told
}

func adLabel(ad *core.Ad) string {
	if ad.Recommended {
		return "Recommended"
	}
	return "Sponsored"
}

// drawAd draws a sponsored message below the chat, plainly not one of its
// messages, and returns its height. c may be nil.
func drawAd(c *Canvas, r Rect, ad *core.Ad, t *Theme) int {
	w := max(4, min(r.W-4, 70))
	y := r.Y + 1
	put := func(s string, st func() Style) {
		if c != nil {
			c.text(r.X+2, y, s, st())
		}
		y++
	}
	put(cut(adLabel(ad), w), func() Style { return fg(t.Muted).italic() })
	if ad.Title != "" {
		put(cut(strings.Join(strings.Fields(ad.Title), " "), w), func() Style { return fg(t.accentText()).bold() })
	}
	for _, l := range wrap(ad.Text, w) {
		put(l, func() Style { return fg(t.Text) })
	}
	if ad.Button != "" {
		put(cut(ad.Button, w), func() Style { return fg(t.Link).under() })
	}
	if c != nil {
		c.vline(r.X, r.Y+1, y-r.Y-1, "│", fg(t.Faint))
	}
	return y - r.Y
}
