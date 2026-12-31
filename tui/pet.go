package tui

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/harmonica"
)

// petCry is what it says when it is poked.
func (m *Model) petCry() string {
	switch m.theme.Name {
	case cursed:
		return "you dare?"
	case limitless:
		return "too slow!"
	}
	return "squeak!"
}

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

// pet is Pinch the crab. Where it is and what it shows depends only on the
// events and times it was given, so any frame can be checked in a test.
type pet struct {
	home    bool // on the home screen, where it only blinks
	on      bool
	bubbles bool
	still   bool // no animation
	calm    bool // only when something happens
	stands  bool // a figure in place of the crab: it does not walk or hop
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
		on: true, bubbles: true, focused: true,
		since: now, lastBusy: now, clock: now, nextWalk: now.Add(walkEvery),
		bounce: harmonica.NewSpring(petStep.Seconds(), 11, 0.32),
		walk:   harmonica.NewSpring(petStep.Seconds(), 1.8, 1),
	}
}

// event tells the crab what happened. say is its bubble, "" for none.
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
	if !p.still && !p.stands {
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
		if p.state == petIdle && !p.home && !p.calm && !p.stands && !p.clock.Before(p.nextWalk) {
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
	if (p.home || p.stands) && p.state == petIdle { // here it only blinks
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
	if p.stands && (p.state == petTyping || p.state >= petPeer) { // its face stays, see nextStage
		wait = max(petStep, p.until.Sub(now))
	}
	if p.still || p.calm && (p.state == petIdle || p.state == petAsleep || p.state == petOffline) { // only wake up to end a state or a bubble
		wait = 0
		for _, t := range []time.Time{p.until, p.sayUntil} {
			if d := t.Sub(now); d > 0 && (wait == 0 || d < wait) {
				wait = d
			}
		}
	}
	return wait
}

func (p *pet) pose(now time.Time) pose {
	n := int(now.Sub(p.since) / (time.Second / 6))
	if p.still || p.calm && p.state == petIdle {
		n = 0
	}
	const stand, left, right = ".D.D..D.D.", ".D....D...", "...D....D."
	f := pose{parts: []part{eyesOpen, mouthSmile}, legs: stand, up: int(math.Round(2 * math.Abs(p.hop)))}
	switch p.state {
	case petIdle:
		switch t := n % 24; {
		case p.still:
		case t == 11 || t == 12:
			f.parts[0] = eyesShut
		case !p.home && t/3%2 == 1:
			f.left, f.right = 1, 1
		}
	case petTyping:
		f.legs, f.left = left, 2
		if n%2 == 1 {
			f.legs, f.left, f.right = right, 0, 2
		}
	case petPeer:
		f.parts = []part{eyesOpen, mouthOpen, blush}
		f.right = n % 2 // it waves
	case petMessage:
		f.parts = []part{eyesOpen, blush, letter}
	case petAsleep:
		f.parts, f.left, f.right, f.zzz = []part{eyesShut, mouthCalm}, 2, 2, "z"
		if n/6%2 == 1 {
			f.zzz = "zZ"
		}
	case petOffline:
		tear := part{12, 5 + n%3, sprite{"T", "T"}}
		f.parts, f.left, f.right = []part{eyesSad, mouthSad, tear}, 2, 2
	case petSent:
		f.parts = []part{shades, mouthSmile}
	case petPoke:
		f.parts = []part{eyesWide, mouthOpen}
	}
	if p.walking() && p.state == petIdle {
		f.legs, f.left, f.right = left, 0, 1
		if int(math.Abs(p.back))%2 == 1 {
			f.legs, f.left, f.right = right, 1, 0
		}
	}
	return f
}

// drawPerched puts the crab on the border row of the composer. body is the
// message area above it. It only ever stands on cells that are free, and
// takes no room of its own.
func (p *pet) drawPerched(c *Canvas, body, border Rect, t *Theme, now time.Time) {
	if !p.on {
		return
	}
	p.advance(now)
	if c.mono {
		p.drawText(c, body, border, t)
		return
	}
	f := p.pose(now)
	// Its legs reach half a row, two pixels, into the border.
	rows := func() int { return (crabH + f.up + 3) / 4 }
	x, ok := p.place(c, body, border, crabCells+2, rows())
	for !ok && f.up > 0 { // low ceiling: a smaller hop
		f.up--
		x, ok = p.place(c, body, border, crabCells+2, rows())
	}
	r := Rect{x + 1, border.Y - rows(), crabCells, rows()}
	off := max(0, f.up-2)
	for h := 2; !ok && h > 0; h-- { // no room for all of it: peek over the border
		x, ok = p.place(c, body, border, crabCells+2, h)
		r, off = Rect{x + 1, border.Y - h, crabCells, h}, 4*h-crabH
	}
	if !ok {
		return
	}
	c.crab(r, f, off, t)
	if f.up == 0 && off == 0 {
		for i := range f.legs {
			if f.legs[i] != '.' {
				q := crabColours['D']
				c.pixel(r.X+i, border.Y*2, rgb(uint32(q.R)<<16|uint32(q.G)<<8|uint32(q.B)))
			}
		}
	}
	c.zone(Rect{r.X, r.Y, r.W, r.H + 1}, "pet", 0)
	if f.zzz != "" && free(c, Rect{r.X + r.W, r.Y, 2, 1}, t) {
		c.text(r.X+r.W, r.Y, f.zzz, fg(t.Muted))
	}
	p.bubble(c, body, r.X, r.Y, r.W, t)
}

// bubble goes above the crab, or beside its head when there is no room.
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
	art, ok := crabText[p.state]
	if !ok {
		art = crabText[petIdle]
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
// the crab has walked, or else the nearest that are free.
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
				if cl.s != " " && cl.s != "─" && cl.s != "━" && !strings.Contains(rising, cl.s) {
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
	case "▃", "▄", "▅", "▆", "▇":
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
