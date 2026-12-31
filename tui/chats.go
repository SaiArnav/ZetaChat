package tui

import (
	"sort"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

type rowView struct {
	sign   bool // which service: not needed in the list of one
	t      *Theme
	chat   core.Chat
	face   face
	sel    bool
	open   bool
	typing string
	draft  string
	now    time.Time
}

func (v rowView) muted() bool { return v.chat.Muted(v.now) }

// flags are the small words after the name.
func (v rowView) flags() string {
	var f []string
	if v.chat.Pinned {
		f = append(f, "pinned")
	}
	if v.muted() {
		f = append(f, "muted")
	}
	if v.chat.Left {
		f = append(f, "left")
	}
	return strings.Join(f, " ")
}

func (v rowView) time() string {
	if v.chat.UpdatedAt.IsZero() && v.chat.LastMessage != nil {
		return shortTime(v.chat.LastMessage.Timestamp, v.now)
	}
	return shortTime(v.chat.UpdatedAt, v.now)
}

func (v rowView) preview() (string, Color) {
	if v.typing != "" {
		return v.typing, v.t.Good
	}
	if v.draft != "" {
		return "Draft: " + strings.Join(strings.Fields(v.draft), " "), v.t.Warn
	}
	m := v.chat.LastMessage
	if m == nil || m.Gone(v.now) {
		return "", v.t.Muted
	}
	s := m.Preview()
	switch {
	case m.Out && m.Status == core.StatusQueued:
		return "Waiting: " + s, v.t.Warn
	case m.Out && m.Status == core.StatusFailed:
		return "Not sent: " + s, v.t.Bad
	case m.Out:
		return "You: " + s, v.t.Muted
	case v.chat.IsGroup && m.Sender.DisplayName != "":
		return m.Sender.DisplayName + ": " + s, v.t.Muted
	}
	return s, v.t.Muted
}

func (v rowView) name() string {
	if v.chat.Name != "" {
		return v.chat.Name
	}
	if v.chat.Phone != "" {
		return v.chat.Phone
	}
	return "Unknown"
}

func activity(c core.Chat) time.Time {
	if c.LastMessage != nil && c.LastMessage.Timestamp.After(c.UpdatedAt) {
		return c.LastMessage.Timestamp
	}
	return c.UpdatedAt
}

// sortChats: pinned first, then newest, then by name.
func sortChats(cs []core.Chat) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if x, y := activity(a), activity(b); !x.Equal(y) {
			return x.After(y)
		}
		return a.Name < b.Name
	})
}

const (
	filterAll = iota
	filterUnread
	filterGroups
	filterArchived
	filterFolder
)

func unread(c core.Chat) int {
	if c.UnreadCount == 0 && c.MarkedUnread {
		return 1
	}
	return c.UnreadCount
}

// visibleChats is the list as shown for the chosen platform and filter.
func (m *Model) visibleChats() []core.Chat {
	var out []core.Chat
	q := strings.ToLower(m.listQuery)
	for _, c := range m.chats {
		if m.plat != core.PlatformAll && c.Platform.Base() != m.plat.Base() {
			continue
		}
		if q == "" && !m.inView(c) { // a name is looked for everywhere
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Name+" "+c.Phone), q) {
			continue
		}
		out = append(out, c)
	}
	sortChats(out)
	return out
}

// unreadTotals counts messages per platform; muted and archived chats do
// not ask for attention.
func (m *Model) unreadTotals() (msgs, chats map[core.Platform]int) {
	msgs, chats = map[core.Platform]int{}, map[core.Platform]int{}
	for _, c := range m.chats {
		n := unread(c)
		if n == 0 || c.Archived || c.Muted(m.now()) {
			continue
		}
		p := c.Platform.Base()
		msgs[p] += n
		msgs[core.PlatformAll] += n
		chats[p]++
		chats[core.PlatformAll]++
	}
	return msgs, chats
}

func (m *Model) drawList(c *Canvas, r Rect) {
	t := m.theme
	list := m.visibleChats()
	h := rowHeight
	fit := max(1, (r.H+1)/h)
	sel := m.selIndex(list)
	m.listTop = max(0, min(m.listTop, len(list)-fit))
	if m.follow {
		m.follow = false
		if sel < m.listTop {
			m.listTop = sel
		} else if sel >= m.listTop+fit {
			m.listTop = sel - fit + 1
		}
	}
	if len(list) == 0 {
		m.drawEmptyList(c, r)
		return
	}
	open := m.openKey()
	c.within(r, func() {
		for i := m.listTop; i < len(list) && (i-m.listTop)*h < r.H; i++ {
			row := Rect{r.X, r.Y + (i-m.listTop)*h, r.W, h}
			if row.Y+2 > r.Y+r.H {
				break
			}
			ch := list[i]
			k := m.keyOf(ch)
			v := rowView{t: t, chat: ch, face: m.faceOf(ch), sel: i == sel, open: k == open, sign: m.plat == core.PlatformAll, now: m.now(), typing: m.typingText(k, ch.IsGroup)}
			if k != open {
				v.draft = m.drafts[k].Text
			}
			drawRow(c, row, v)
			c.zone(row, "chat", i)
			c.zone(faceIn(row), "face", i)
		}
	})
}

func (m *Model) drawEmptyList(c *Canvas, r Rect) {
	t := m.theme
	head, sub := "No chats yet", ""
	switch {
	case m.listQuery != "":
		head, sub = "No chat has this name", "esc clears the search"
	case m.look.filter == filterUnread:
		head, sub = "Nothing unread", "press u for all chats"
	case m.look.filter == filterFolder:
		head, sub = "No chats in this folder", "press u for all chats"
	case m.look.filter == filterGroups:
		head, sub = "No groups here", "press u for all chats"
	case m.plat != core.PlatformAll:
		_, sub = m.platformState(m.plat)
		if g, ok := m.plats[m.plat].(core.Guided); ok && m.conn[m.plat].on {
			if _, link := g.Guide(); link != "" {
				head, sub = "The bot is in no server yet", "Open this link in a browser and pick a server. "+m.key("commands")+", \"bot\" copies it. "+link
			}
		}
	default:
		sub = "Go home and pick a service to link"
	}
	y := r.Y + max(0, r.H/3-1)
	c.middle(r, y, head, fg(t.Text).bold())
	for i, l := range wrap(sub, max(10, r.W-6)) {
		c.middle(r, y+1+i, l, fg(t.Muted))
	}
}

func (m *Model) selIndex(list []core.Chat) int {
	for i, c := range list {
		if m.keyOf(c) == m.sel {
			return i
		}
	}
	return 0
}
