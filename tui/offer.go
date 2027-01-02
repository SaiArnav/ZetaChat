package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// allOffers are the files of people nobody wrote to yet. They are not stored
// before the user says yes.
func (m *Model) allOffers() []core.Offer {
	if src, ok := m.plats[core.PlatformLocal].(core.OfferSource); ok {
		return src.Offers()
	}
	return nil
}

func offerText(o core.Offer) string {
	who := strings.Join(strings.Fields(o.From.DisplayName), " ")
	return fmt.Sprintf("%s wants to send %s, %s", cut(who, 20), cut(o.Name, 40), sizeText(o.Size))
}

func (m *Model) openOffer(o core.Offer) tea.Cmd {
	src, ok := m.plats[core.PlatformLocal].(core.OfferSource)
	if !ok {
		return nil
	}
	answer := func(yes bool, done string) func() tea.Cmd {
		return func() tea.Cmd {
			if err := src.AnswerOffer(o, yes); err != nil {
				m.say(true, "%s: %v", o.Name, err)
			} else {
				m.say(false, "%s", done)
			}
			m.reload()
			return nil
		}
	}
	m.show(&popup{title: "A file from " + cut(o.From.DisplayName, 24), sub: offerText(o) + ". You never wrote to this person, so nothing is stored yet.", foot: "esc decides later", list: func(string) []choice {
		return []choice{
			{label: "Decide later", run: func() tea.Cmd { return nil }}, // first, so that a hasty enter takes nothing
			{label: "Accept", note: "it is saved in this chat", run: answer(true, "It comes now")},
			{label: "Refuse", run: answer(false, "Refused")},
		}
	}})
	return nil
}

// drawOffer draws the question below the chat and returns its height. c may
// be nil.
func drawOffer(c *Canvas, r Rect, o core.Offer, t *Theme) int {
	w := max(4, min(r.W-4, 70))
	y := r.Y + 1
	put := func(s string, st func() Style) {
		if c != nil {
			c.text(r.X+2, y, s, st())
		}
		y++
	}
	for _, l := range wrap(offerText(o), w) {
		put(l, func() Style { return fg(t.Text) })
	}
	put(cut("Accept or refuse", w), func() Style { return fg(t.Link).under() })
	if c != nil {
		c.vline(r.X, r.Y+1, y-r.Y-1, "│", fg(t.Accent))
	}
	return y - r.Y
}
