package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/SaiArnav/ZetaChat/core"
)

// Shape is how many panes fit.
type Shape int

const (
	Single Shape = iota // one pane at a time
	Two                 // panes beside each other
)

func shapeFor(w int) Shape {
	if w >= 100 {
		return Two
	}
	return Single
}

// Regions says where everything on the chat screen goes. A part that is not
// shown has no size.
type Regions struct {
	Header, Rail, ListHead, List, Head, Body, Border, Composer, Info, Footer Rect

	listBox, mainBox, infoBox Rect // whole panes, borders included
}

type chromeView struct {
	t        *Theme
	plat     core.Platform // chosen platform
	unread   map[core.Platform]int
	tabs     []string // ways to look at the list
	tab      int      // the chosen one
	title    string
	face     face
	sub      string
	subGood  bool
	chatPlat core.Platform
	focus    focus
	hasChat  bool
	info     bool // the details are open
	canInfo  bool // and there is room for them
}

var platformsInOrder = []core.Platform{core.PlatformAll, core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal, core.PlatformDiscord}

func platformTitle(p core.Platform) string {
	n := map[core.Platform]string{core.PlatformAll: "Inbox", core.PlatformTelegram: "Telegram", core.PlatformWhatsApp: "WhatsApp", core.PlatformLocal: "Local", core.PlatformDiscord: "Discord"}[baseOrAll(p)]
	if a := p.Account(); a > 1 {
		n += fmt.Sprintf(" %d", a)
	}
	return n
}

func platformShort(p core.Platform) string {
	return map[core.Platform]string{core.PlatformAll: "all", core.PlatformTelegram: "tg", core.PlatformWhatsApp: "wa", core.PlatformLocal: "lan", core.PlatformDiscord: "dc"}[baseOrAll(p)]
}

func (c *Canvas) box(r Rect, st Style, title string, titleStyle Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	c.edgeH(r.X+1, r.Y, r.W-2, st)
	c.edgeH(r.X+1, r.Y+r.H-1, r.W-2, st)
	c.edgeV(r.X, r.Y+1, r.H-2, st)
	c.edgeV(r.X+r.W-1, r.Y+1, r.H-2, st)
	k := "╭╮╰╯"
	if c.square {
		k = "┌┐└┘"
	}
	for i, g := range []rune(k) {
		c.text(r.X+i%2*(r.W-1), r.Y+i/2*(r.H-1), string(g), st)
	}
	if title != "" && r.W > 6 {
		c.text(r.X+2, r.Y, " "+cut(title, r.W-6)+" ", titleStyle)
	}
}

func (c *Canvas) vline(x, y, h int, s string, st Style) {
	for i := 0; i < h; i++ {
		c.put(x, y+i, s, 1, st)
	}
}

func initials(name string) string {
	out := ""
	for _, w := range strings.Fields(name) {
		eachGlyph(w, func(g string, gw int) bool {
			if r := []rune(g)[0]; gw == 1 && (r >= '0' && r <= '9' || unicode.IsLetter(r)) || gw == 2 {
				out += strings.ToUpper(g)
			}
			return false
		})
		if width(out) >= 2 {
			break
		}
	}
	if out == "" {
		return "#"
	}
	return out
}

// badge draws an unread count ending at column x and returns its width.
func (c *Canvas) badge(x, y, n int, quiet bool, t *Theme) int {
	s := " " + countText(n) + " "
	st := Style{FG: t.OnAccent, BG: t.Accent, Bold: true, Mark: true}
	if quiet {
		st = Style{FG: t.Bg, BG: t.Muted, Mark: true}
	}
	return c.right(x, y, s, st)
}

func countText(n int) string {
	if n > 999 {
		return "999+"
	}
	return fmt.Sprint(n)
}

type hint struct{ key, what string }

func (c *Canvas) hints(r Rect, t *Theme, hs []hint) {
	x := r.X
	for _, h := range hs {
		if x+width(h.key)+1+width(h.what) > r.X+r.W {
			return
		}
		x += c.text(x, r.Y, h.key, fg(t.accentText()).bold()) + 1
		x += c.text(x, r.Y, h.what, fg(t.Muted)) + 3
	}
}

func shortTime(ts, now time.Time) string {
	if ts.IsZero() {
		return ""
	}
	ts = ts.In(now.Location())
	days := dayNumber(now) - dayNumber(ts)
	switch {
	case days == 0:
		return ts.Format("15:04")
	case days > 0 && days < 7:
		return ts.Format("Mon")
	case ts.Year() == now.Year():
		return ts.Format("2 Jan")
	}
	return ts.Format("2 Jan 06")
}

func dayNumber(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func dayName(ts, now time.Time) string {
	ts = ts.In(now.Location())
	switch d := dayNumber(now) - dayNumber(ts); {
	case d == 0:
		return "Today"
	case d == 1:
		return "Yesterday"
	case d > 1 && d < 7:
		return ts.Format("Monday")
	case ts.Year() == now.Year():
		return ts.Format("Monday, 2 January")
	}
	return ts.Format("2 January 2006")
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// zeta draws the ZetaChat mark, 12 columns by 5 or 6 rows.
func (c *Canvas) zeta(x, y int, t *Theme) {
	c.sprite(x, y, logoZeta, map[byte]Color{'A': t.Accent, 'L': mix(t.Accent, t.Bg, 0.35)})
}
