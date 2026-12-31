package tui

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// Shape is how many panes fit.
type Shape int

const (
	Single Shape = iota // one pane at a time
	Two                 // chats and messages
	Three               // and details
)

func shapeFor(w int) Shape {
	switch {
	case w >= 140:
		return Three
	case w >= 100:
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

// skin is the part of a theme that is not colour: where things go and how
// one row, one message and the home screen look. Everything else is shared.
type skin interface {
	regions(w, h, composerLines int, s Shape, chatOpen, compact bool) Regions
	chrome(c *Canvas, g Regions, v chromeView)
	rowHeight() int
	row(c *Canvas, r Rect, v rowView)
	// message draws v at the top of r and returns the rows it needs. With a
	// nil canvas it only measures.
	message(c *Canvas, r Rect, v msgView) int
	home(c *Canvas, r Rect, v homeView)
}

type chromeView struct {
	t        *Theme
	plat     core.Platform // chosen platform
	unread   map[core.Platform]int
	filter   int // all, unread, groups
	title    string
	sub      string
	subGood  bool
	chatPlat core.Platform
	reply    string // composer title in Frame
	focus    focus
	hasChat  bool
	compact  bool // sidebar compacted to icons
}

var platformsInOrder = []core.Platform{core.PlatformAll, core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal}

func platformTitle(p core.Platform) string {
	n := map[core.Platform]string{core.PlatformAll: "Inbox", core.PlatformTelegram: "Telegram", core.PlatformWhatsApp: "WhatsApp", core.PlatformLocal: "Local"}[baseOrAll(p)]
	if a := p.Account(); a > 1 {
		n += fmt.Sprintf(" %d", a)
	}
	return n
}

func platformShort(p core.Platform) string {
	return map[core.Platform]string{core.PlatformAll: "all", core.PlatformTelegram: "tg", core.PlatformWhatsApp: "wa", core.PlatformLocal: "lan"}[baseOrAll(p)]
}

var filterNames = []string{"All", "Unread", "Groups"}

func (c *Canvas) box(r Rect, st Style, title string, titleStyle Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	c.hline(r.X+1, r.Y, r.W-2, "─", st)
	c.hline(r.X+1, r.Y+r.H-1, r.W-2, "─", st)
	c.vline(r.X, r.Y+1, r.H-2, "│", st)
	c.vline(r.X+r.W-1, r.Y+1, r.H-2, "│", st)
	c.text(r.X, r.Y, "╭", st)
	c.text(r.X+r.W-1, r.Y, "╮", st)
	c.text(r.X, r.Y+r.H-1, "╰", st)
	c.text(r.X+r.W-1, r.Y+r.H-1, "╯", st)
	if title != "" && r.W > 6 {
		c.text(r.X+2, r.Y, " "+cut(title, r.W-6)+" ", titleStyle)
	}
}

func (c *Canvas) vline(x, y, h int, s string, st Style) {
	for i := 0; i < h; i++ {
		c.put(x, y+i, s, 1, st)
	}
}

func (c *Canvas) avatar(x, y int, name string, t *Theme) {
	bg := t.avatar(name)
	c.fill(Rect{x, y, 4, 2}, bg)
	st := Style{FG: rgb(0xffffff), BG: bg, Bold: true}
	c.middle(Rect{x, y, 4, 1}, y, initials(name), st)
}

func initials(name string) string {
	out := ""
	for _, w := range strings.Fields(name) {
		eachGlyph(w, func(g string, gw int) bool {
			if r := []rune(g)[0]; gw == 1 && (r >= '0' && r <= '9' || strings.ToUpper(g) != strings.ToLower(g)) || gw == 2 {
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

// scene draws the crab's strip into r: sky, snow, and Clawd smooth-rendered.
func (p *pet) scene(c *Canvas, r Rect, at int, t *Theme, now time.Time) {
	p.advance(now)
	r = r.cross(c.clip)
	W, H := r.W, r.H*2
	if W < 18 || r.H < 7 {
		return
	}
	const snow = 4
	ground := func(x int) int {
		return H - snow + int(math.Round(1.2*math.Sin(float64(x)/9+4)))
	}
	img := make([]Color, W*H)
	for y := 0; y < H; y++ {
		sky := mix(t.SkyTop, t.SkyLow, float64(y)/float64(H-1))
		for x := 0; x < W; x++ {
			q := sky
			for _, b := range [][4]float64{{.22, .10, 0, 2.6}, {.42, .12, 1.7, 1.8}} {
				fx, h := float64(x), float64(H)
				d := math.Abs(float64(y) - (h*b[0] + h*b[1]*math.Sin(fx/11+b[2]) + h*b[1]/2*math.Sin(fx/5+b[2])))
				if d < b[3] {
					q = mix(q, t.Aurora, (1-d/b[3])*.55)
				}
			}
			if y >= ground(x) {
				q = t.Snow
			}
			img[y*W+x] = q
		}
	}
	rnd := rand.New(rand.NewSource(4))
	for i := 0; i < W*H/26; i++ {
		x, y := rnd.Intn(W), rnd.Intn(H-snow-1)
		img[y*W+x] = t.Flake
	}
	// Smaller per Arnav (crab-v6): home crab 8x4, 7x3 on short strips.
	pw, ph := 8, 4
	if r.H < 9 {
		pw, ph = 7, 3
	}
	ox := (W - pw) / 2
	if at >= r.X {
		ox = min(max(1, at-r.X), W-pw-1)
	}
	if c.mono {
		art := crabText[petIdle]
		if a, ok := crabText[p.state]; ok {
			art = a
		}
		for i, l := range art {
			c.text(r.X+ox, r.Y+r.H-len(art)+i, l, Style{})
		}
		c.zone(Rect{r.X + ox, r.Y + r.H - len(art), len(art[0]), len(art)}, "pet", 0)
		return
	}
	c.pixels(r.X, r.Y, W, H, func(x, y int) Color { return img[y*W+x] })
	rect := Rect{r.X + ox, r.Y + r.H - ph, pw, ph}
	pic := p.image(pw, ph, t, now)
	if proto := p.graphicsProto(); proto != "" && c.graphicsOK {
		c.graphic(rect, pic, proto, Rect{r.X, rect.Y, r.W, ph}, t.Snow)
	} else {
		c.crabSprite(rect, p.state == petAsleep)
	}
	c.zone(rect, "pet", 0)
	say := p.say
	if p.state == petAsleep {
		say = "zZ"
	}
	if n := width(say) + 2; say != "" && rect.X+n+1 <= r.X+r.W {
		c.text(rect.X+pw+1, rect.Y, " "+say+" ", Style{FG: rgb(0x101a30), BG: rgb(0xffffff)})
	}
}
