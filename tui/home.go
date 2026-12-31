package tui

import (
	"fmt"
	"strings"

	"github.com/SaiArnav/ZetaChat/core"
)

type cardView struct {
	plat   core.Platform
	key    string
	sel    bool
	count  string // unread, "" for none
	sub    string // state, or what to do next
	warn   bool   // sub is a hint, not a fact
	recent []rowView
}

type homeView struct {
	t        *Theme
	greeting string
	summary  string
	cards    []cardView
	recent   []rowView
	petName  string
	petOn    bool
	// pet draws the penguin's strip; it reports false when it is off.
	pet func(c *Canvas, r Rect, at int) bool
}

// lines breaks the line below a card's title. A name is kept in one piece, and
// what does not fit ends in "…".
func (k cardView) lines(w, most int) []string {
	const as = "Connected as "
	if name, ok := strings.CutPrefix(k.sub, as); ok && width(k.sub) > w {
		return []string{cut(strings.TrimSpace(as), w), cut(name, w)}
	}
	ls := wrap(k.sub, w)
	if len(ls) > most {
		ls = append(ls[:most-1], cut(strings.Join(ls[most-1:], " "), w))
	}
	return ls
}

func (m *Model) homeView() homeView {
	t, now := m.theme, m.now()
	msgs, chats := m.unreadTotals()
	v := homeView{t: t, petOn: m.pet.on, petName: petNames[m.pet.kind], pet: func(c *Canvas, r Rect, at int) bool {
		if m.pet.on {
			m.pet.scene(c, r, at, t, now)
		}
		return m.pet.on
	}}
	word := "Good evening"
	switch h := now.Hour(); {
	case h < 5:
		word = "Up late"
	case h < 12:
		word = "Good morning"
	case h < 18:
		word = "Good afternoon"
	}
	v.greeting = word
	if n := m.selfName(); n != "" {
		v.greeting += ", " + n
	}
	row := func(c core.Chat) rowView {
		k := m.keyOf(c)
		return rowView{t: t, chat: c, face: m.faceOf(c), now: now, typing: m.typingText(k, c.IsGroup), draft: m.drafts[k].Text}
	}
	recent := make([]core.Chat, 0, len(m.chats))
	for _, c := range m.chats {
		if !c.Archived && !activity(c).IsZero() {
			recent = append(recent, c)
		}
	}
	byTime(recent)
	for _, c := range recent {
		if len(v.recent) < 8 {
			v.recent = append(v.recent, row(c))
		}
	}
	switch n := msgs[core.PlatformAll]; {
	case n > 0:
		v.summary = fmt.Sprintf("%d unread in %s.", n, plural(chats[core.PlatformAll], "chat", "chats"))
	case len(m.chats) == 0:
		v.summary = "Pick a service to start. Local works right away, without an account."
	default:
		v.summary = "Nothing unread."
	}
	if n := m.waiting(); n > 0 {
		v.summary += fmt.Sprintf(" %s waiting to be sent.", plural(n, "message", "messages"))
	}
	for i, p := range platformsInOrder {
		k := cardView{plat: p, key: fmt.Sprint(i + 1), sel: m.card == i}
		if n := msgs[p]; n > 0 {
			k.count = countText(n)
		}
		if p == core.PlatformAll {
			k.sub = "all services together"
			if n := chats[p]; n > 0 {
				k.sub = plural(n, "chat has", "chats have") + " news"
			}
		} else {
			ok, s := m.platformState(p)
			k.sub, k.warn = s, !ok
		}
		for _, c := range recent {
			if len(k.recent) < 2 && (p == core.PlatformAll || c.Platform.Base() == p) {
				k.recent = append(k.recent, row(c))
			}
		}
		v.cards = append(v.cards, k)
	}
	return v
}

var petNames = map[string]string{"pebble": "Pebble", "ziggy": "Ziggy", "bloc": "Bloc"}

func byTime(cs []core.Chat) {
	for i := range cs {
		cs[i].Pinned = false // a copy: only the order here ignores pins
	}
	sortChats(cs)
}
