package tui

import (
	"math"
	"time"

	"github.com/charmbracelet/harmonica"
)

type petState int

// In order of strength: a stronger state interrupts a weaker one.
const (
	petIdle petState = iota
	petAsleep
	petOffline
	petTyping
	petPeer
	petMessage
	petSent
	petPoke
)

// How long a state lasts after its event; 0 = until something else happens.
var petLasts = map[petState]time.Duration{
	petTyping: 1500 * time.Millisecond, petPeer: 2 * time.Second, petMessage: 3 * time.Second,
	petSent: 1500 * time.Millisecond, petPoke: time.Second,
}

const (
	petStep     = time.Second / 12 // one step of the springs
	sleepAfter  = 3 * time.Minute
	bubbleFor   = 4 * time.Second
	bubbleEvery = 20 * time.Second
	walkEvery   = 25 * time.Second
)

// pet is the penguin. Where it is and what it shows depends only on the
// events and times it was given, so any frame can be checked in a test.
type pet struct {
	home    bool // on the home screen, where it stands in the snow
	kind    string
	on      bool
	bubbles bool
	still   bool // reduced motion
	focused bool
	offline bool

	state        petState
	since, until time.Time
	lastBusy     time.Time
	clock        time.Time // the springs have been moved up to here

	say        string
	sayUntil   time.Time
	lastBubble time.Time

	hop, hopVel   float64 // pixels above the border
	back, backVel float64 // cells walked away from home, to the left
	target        float64
	nextWalk      time.Time
	bounce, walk  harmonica.Spring
}

func newPet(now time.Time) *pet {
	return &pet{
		kind: "pebble", on: true, bubbles: true, focused: true,
		since: now, lastBusy: now, clock: now, nextWalk: now.Add(walkEvery),
		bounce: harmonica.NewSpring(petStep.Seconds(), 11, 0.32),
		walk:   harmonica.NewSpring(petStep.Seconds(), 1.8, 1),
	}
}

// event tells the penguin what happened. say is its bubble, "" for none.
func (p *pet) event(s petState, say string, now time.Time) {
	p.advance(now)
	if s != petOffline {
		p.lastBusy = now
	}
	if s < p.state && now.Before(p.until) {
		return
	}
	fresh := s != p.state
	p.state, p.until = s, now.Add(petLasts[s])
	if fresh {
		p.since = now
	}
	if !p.still {
		switch s {
		case petMessage, petPeer:
			p.hopVel = 34
		case petPoke:
			p.hopVel = 28
		}
	}
	if say != "" && p.bubbles && (s == petPoke || p.lastBubble.IsZero() || now.Sub(p.lastBubble) >= bubbleEvery) {
		p.say, p.sayUntil, p.lastBubble = say, now.Add(bubbleFor), now
	}
}

// setOffline follows the open chat's connection.
func (p *pet) setOffline(off bool, now time.Time) {
	if off == p.offline {
		return
	}
	p.offline = off
	if off {
		p.event(petOffline, "offline", now)
	} else {
		p.event(petPeer, "back online!", now)
	}
}

// advance brings state and springs up to now.
func (p *pet) advance(now time.Time) {
	if l := petLasts[p.state]; l > 0 && !now.Before(p.until) || l == 0 {
		rest := petIdle
		switch {
		case p.offline:
			rest = petOffline
		case now.Sub(p.lastBusy) >= sleepAfter:
			rest = petAsleep
		}
		if rest != p.state {
			p.state, p.since = rest, now
		}
	}
	if !now.Before(p.sayUntil) {
		p.say = ""
	}
	if p.still || now.Sub(p.clock) > 2*time.Second { // nobody watched: no need to replay it
		p.clock, p.hop, p.hopVel, p.back, p.backVel = now, 0, 0, p.target, 0
		return
	}
	for ; now.Sub(p.clock) >= petStep; p.clock = p.clock.Add(petStep) {
		if p.state == petIdle && !p.home && !p.clock.Before(p.nextWalk) {
			p.nextWalk = p.clock.Add(walkEvery)
			if p.target == 0 {
				p.target = 10
			} else {
				p.target = 0
			}
		}
		p.hop, p.hopVel = p.bounce.Update(p.hop, p.hopVel, 0)
		if math.Abs(p.hop) < 0.2 && math.Abs(p.hopVel) < 1.5 {
			p.hop, p.hopVel = 0, 0
		}
		p.back, p.backVel = p.walk.Update(p.back, p.backVel, p.target)
		if math.Abs(p.back-p.target) < 0.2 {
			p.back, p.backVel = p.target, 0
		}
	}
}

func (p *pet) walking() bool { return p.back != p.target }

// next is how long the current frame may stay on screen; 0 = no timer.
func (p *pet) next(now time.Time) time.Duration {
	if !p.on || !p.focused {
		return 0
	}
	wait := time.Second / 2
	switch p.state {
	case petTyping:
		wait = time.Second / 6
	case petPeer, petMessage, petSent, petPoke:
		wait = petStep
	case petOffline:
		wait = time.Second
		if now.Sub(p.since) < 3*time.Second {
			wait = time.Second / 6
		}
	case petAsleep:
		wait = time.Second
	}
	if p.home && p.state == petIdle { // here it only blinks
		const step = time.Second / 6
		into := now.Sub(p.since) % (24 * step)
		if wait = 22*step - into; wait <= 0 {
			wait = 24*step - into
		}
	}
	if p.walking() && !p.home {
		wait = 2 * petStep
	}
	if p.hop != 0 {
		wait = petStep
	}
	if d := p.sayUntil.Sub(now); d > 0 {
		wait = min(wait, d)
	}
	if p.still { // only wake up to end a state or a bubble
		wait = 0
		for _, t := range []time.Time{p.until, p.sayUntil} {
			if d := t.Sub(now); d > 0 && (wait == 0 || d < wait) {
				wait = d
			}
		}
	}
	return wait
}

// pose is one frame: the body, a shift in pixels, and what it carries.
type pose struct {
	body   sprite
	feet   string // "" when they do not touch the border
	dx, up int
	mail   bool
	zzz    string
}

func (p *pet) pose(art perchedArt, now time.Time) pose {
	n := int(now.Sub(p.since) / (time.Second / 6))
	if p.still {
		n = 0
	}
	stand := "." + "OO.OO" + "."
	left, right := ".OO....", "....OO."
	if len(art.awake[0]) > 7 {
		stand, left, right = ".OOO..OOO.", ".OOO......", "......OOO."
	}
	f := pose{body: art.awake, feet: stand, up: int(math.Round(math.Abs(p.hop)))}
	switch p.state {
	case petIdle:
		switch t := n % 24; {
		case p.still:
		case t == 11 || t == 12:
			f.body = art.blink
		case t/3%2 == 1:
			f.body = bob(art.awake)
		}
	case petTyping:
		f.feet = left
		f.dx = -1
		if n%2 == 1 {
			f.feet, f.dx = right, 1
		}
	case petMessage:
		f.mail = true
	case petAsleep:
		f.body, f.zzz = art.asleep, "z"
		if n/6%2 == 1 {
			f.zzz = "zZ"
		}
	case petOffline:
		if n%2 == 1 && !p.still {
			f.dx = 1
		}
	case petSent:
		f.body, f.feet = art.slide, ""
	case petPoke:
		f.body = art.squeak
	}
	if p.walking() && p.state == petIdle {
		f.body, f.feet = art.awake, left
		if int(math.Abs(p.back))%2 == 1 {
			f.feet = right
		}
	}
	if p.still {
		f.dx = 0
	}
	if f.up > 0 {
		f.feet = "" // drawn as part of the body in the air
		f.body = append(append(sprite{}, f.body...), stand)
		f.up--
	}
	return f
}

// bob is the same penguin one belly row shorter.
func bob(s sprite) sprite {
	n := len(s) - 2
	return append(append(sprite{}, s[:n]...), s[n+1:]...)
}

func (p *pet) colours(t *Theme) map[byte]Color {
	w := rgb(0xffffff)
	return map[byte]Color{'K': t.Ink, 'E': t.Ink, 'W': w, 'O': rgb(0xff9a2e), 'R': t.Accent, 'S': mix(t.Accent, w, 0.55),
		'M': w, 'V': t.platformLogo("all"), 'I': t.Ice}
}

// outlined puts a one pixel ice-blue edge around a sprite (not below it).
func outlined(s sprite, below bool) sprite {
	h, w := len(s)+1, len(s[0])+2
	if below {
		h++
	}
	solid := func(x, y int) bool {
		return y >= 0 && y < len(s) && x >= 0 && x < len(s[0]) && s[y][x] != '.'
	}
	out := make(sprite, h)
	for y := range out {
		b := make([]byte, w)
		for x := range b {
			sx, sy := x-1, y-1
			switch {
			case solid(sx, sy):
				b[x] = s[sy][sx]
			case solid(sx-1, sy) || solid(sx+1, sy) || solid(sx, sy+1) || below && solid(sx, sy-1):
				b[x] = 'I'
			default:
				b[x] = '.'
			}
		}
		out[y] = string(b)
	}
	return out
}

// drawPerched puts the penguin on the border row of the composer. body is
// the message area above it. It only ever stands on cells that are free, and
// takes no room of its own.
func (p *pet) drawPerched(c *Canvas, body, border Rect, large bool, t *Theme, now time.Time) {
	if !p.on {
		return
	}
	p.advance(now)
	art := penguinPerched[p.kind]
	if large {
		art = penguinPerchedLarge[p.kind]
	}
	if art.awake == nil {
		art = penguinPerched["pebble"]
	}
	if c.mono {
		p.drawText(c, body, border, t)
		return
	}
	f := p.pose(art, now)
	pic := outlined(f.body, f.up > 0)
	w := len(pic[0])
	rows := (len(pic) + f.up + 1) / 2
	need := w + 2
	if f.mail {
		need += 5
	}
	x, ok := p.place(c, body, border, need, rows)
	for !ok && f.up > 0 { // low ceiling: a smaller hop
		f.up--
		rows = (len(pic) + f.up + 1) / 2
		x, ok = p.place(c, body, border, need, rows)
	}
	if !ok && f.mail {
		f.mail = false
		need -= 5
		x, ok = p.place(c, body, border, need, rows)
	}
	if !ok { // no room for all of it: peek over the border
		f = pose{body: art.awake[:3]}
		pic, rows = outlined(f.body, false), 2
		if x, ok = p.place(c, body, border, w+2, rows); !ok {
			return
		}
	}
	x += 1 + f.dx
	if p.state == petSent && !p.still {
		x -= int(6 * now.Sub(p.since).Seconds())
		x = max(x, body.X)
		if !free(c, Rect{x, border.Y - rows, w, rows}, t) {
			return
		}
	}
	pal := p.colours(t)
	top := border.Y*2 - f.up - len(pic)
	draw := func(x, top int, s sprite) {
		for py, row := range s {
			for px := range row {
				if col := pal[row[px]]; col != 0 {
					c.pixel(x+px, top+py, col)
				}
			}
		}
	}
	draw(x, top, pic)
	if f.mail {
		draw(x+w-1, top+3, outlined(mailIcon, true))
	}
	if f.feet != "" {
		draw(x+1, border.Y*2, sprite{f.feet})
	}
	c.zone(Rect{x, border.Y - rows, w, rows + 1}, "pet", 0)
	if f.zzz != "" && free(c, Rect{x + w, border.Y - rows, 2, 1}, t) {
		c.text(x+w, border.Y-rows, f.zzz, fg(t.Muted))
	}
	p.bubble(c, body, x, border.Y-rows, w, t)
}

// bubble goes above the penguin, or beside its head when there is no room.
func (p *pet) bubble(c *Canvas, body Rect, x, y, w int, t *Theme) {
	if p.say == "" {
		return
	}
	n := width(p.say) + 2
	st := Style{FG: rgb(0x101a30), BG: rgb(0xffffff)}
	if t.Light {
		st = Style{FG: rgb(0xffffff), BG: rgb(0x101a30)}
	}
	if c.mono {
		st = Style{}.marked()
	}
	for _, r := range []Rect{{min(x, body.X+body.W-n), y - 1, n, 1}, {x - n - 1, y, n, 1}} {
		if r.X >= body.X && r.Y >= body.Y && free(c, r, t) {
			c.text(r.X, r.Y, " "+p.say+" ", st)
			return
		}
	}
}

func (p *pet) drawText(c *Canvas, body, border Rect, t *Theme) {
	art, ok := penguinText[p.state]
	if !ok {
		art = penguinText[petIdle]
	}
	x, ok := p.place(c, body, border, len(art[0])+2, len(art))
	if !ok {
		return
	}
	for i, l := range art {
		c.text(x+1, border.Y-len(art)+i, l, Style{})
	}
	c.zone(Rect{x + 1, border.Y - len(art), len(art[0]), len(art)}, "pet", 0)
	p.bubble(c, body, x+1, border.Y-len(art), len(art[0]), t)
}

// place finds w free columns above the border: as far from the right end as
// the penguin has walked, or else the nearest that are free.
func (p *pet) place(c *Canvas, body, border Rect, w, rows int) (int, bool) {
	if border.Y-rows < body.Y {
		return 0, false
	}
	home := border.X + border.W - w - 1
	want := home - int(math.Round(p.back))
	for d := 0; d < border.W; d++ {
		for _, x := range []int{want + d, want - d} {
			if x >= border.X+1 && x <= home && freeCol(c, x, border.Y-rows, w, rows+1) {
				return x, true
			}
		}
	}
	return 0, false
}

// freeCol: nothing is written in these cells. The last row is the border,
// where a line may be.
func freeCol(c *Canvas, x, y, w, h int) bool {
	bg := Color(0)
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if i < 0 || i >= c.W || j < 0 || j >= c.H {
				return false
			}
			cl := &c.cells[j*c.W+i]
			if j == y+h-1 {
				if cl.s != " " && cl.s != "─" && cl.s != "▄" {
					return false
				}
				continue
			}
			if bg == 0 {
				bg = cl.st.BG
			}
			if cl.s != " " || cl.st.BG != bg {
				return false
			}
		}
	}
	return true
}

func free(c *Canvas, r Rect, t *Theme) bool {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if x < 0 || y < 0 || x >= c.W || y >= c.H || c.cells[y*c.W+x].s != " " || c.cells[y*c.W+x].st.BG != t.Bg {
				return false
			}
		}
	}
	return true
}

// pixel sets one half of a cell and keeps the other.
func (c *Canvas) pixel(x, py int, col Color) {
	p := c.at(x, py>>1)
	if p == nil {
		return
	}
	top, bot := p.st.BG, p.st.BG
	switch p.s {
	case "▀":
		top = p.st.FG
	case "▄":
		bot = p.st.FG
	}
	if py&1 == 0 {
		top = col
	} else {
		bot = col
	}
	c.release(x, py>>1)
	*p = cell{s: "▀", st: Style{FG: top, BG: bot}}
}
