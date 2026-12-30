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
	petHover
	petAct
	petPeer
	petMessage
	petFile
	petSent
	petPoke
)

// How long a state lasts after its event; 0 = until something else happens.
var petLasts = map[petState]time.Duration{
	petTyping: 1500 * time.Millisecond, petHover: 1200 * time.Millisecond,
	petAct: 3600 * time.Millisecond, petPeer: 2 * time.Second, petMessage: 3 * time.Second,
	petFile: 3 * time.Second, petSent: 1500 * time.Millisecond, petPoke: time.Second,
}

const (
	petStep     = time.Second / 12 // one step of the springs
	sleepAfter  = 3 * time.Minute
	bubbleFor   = 4 * time.Second
	bubbleEvery = 20 * time.Second
	walkEvery   = 25 * time.Second
)

// pet is Clawd the crab. Where it is and what it shows depends only on the
// events and times it was given, so any frame can be checked in a test.
type pet struct {
	home    bool // on the home screen, where it stands in the snow
	kind    string
	on      bool
	bubbles bool
	still   bool // reduced motion
	focused bool
	offline bool
	size    string // auto, small, large
	acts    string // off, rare, often
	render  string // auto, graphics, cells

	actKind int // 0 sunglasses, 1 spin, 2 stretch
	nextAct time.Time
	lastHov time.Time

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
		kind: "crab", on: true, bubbles: true, focused: true, size: "auto", acts: "rare", render: "auto",
		nextAct: now.Add(20 * time.Second),
		since:   now, lastBusy: now, clock: now, nextWalk: now.Add(walkEvery),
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
	if !p.still {
		switch s {
		case petMessage, petPeer, petFile, petHover:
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

// hover is the pointer resting on the pet: a wave, at most every few seconds.
func (p *pet) hover(now time.Time) {
	if now.Sub(p.lastHov) < 4*time.Second {
		return
	}
	p.lastHov = now
	p.event(petHover, "", now)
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
	if p.on && p.focused && !p.still && !p.home && p.state == petIdle && p.acts != "off" && p.acts != "" && !now.Before(p.nextAct) {
		p.state, p.since, p.until = petAct, now, now.Add(petLasts[petAct])
		p.actKind = (p.actKind + 1) % 3
		every := 90 * time.Second
		if p.acts == "often" {
			every = 35 * time.Second
		}
		p.nextAct = now.Add(every)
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
	case petPeer, petMessage, petFile, petSent, petPoke, petHover, petAct:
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

// drawPerched puts the pet on the border row of the composer, at about
// half the old penguin's footprint. body is the message area above it. It
// only ever stands on cells that are free, and takes no room of its own.
func (p *pet) drawPerched(c *Canvas, body, border Rect, large bool, t *Theme, now time.Time) {
	if !p.on {
		return
	}
	p.advance(now)
	if c.mono {
		p.drawText(c, body, border, t)
		return
	}
	// One step smaller than the approved preview size (11x5 -> 9x4):
	// still clearly readable against the bigger chat box.
	w, h := 9, 4
	switch {
	case p.size == "small":
		w, h = 7, 3
	case p.size == "large" && large:
		w, h = 11, 5
	}
	need := w + 2
	x, ok := p.place(c, body, border, need, h)
	if !ok { // peek over the border with a smaller pet
		w, h = 7, 3
		if x, ok = p.place(c, body, border, w+2, h); !ok {
			w, h = 7, 3
			if x, ok = p.place(c, body, border, w+2, h); !ok {
				return
			}
		}
	}
	x++
	dx := 0
	if p.state == petOffline && !p.still && int(now.Sub(p.since)/(time.Second/6))%2 == 1 {
		dx = 1
	}
	if p.state == petSent && !p.still {
		dx -= int(6 * now.Sub(p.since).Seconds())
	}
	if x+dx < body.X+1 || x+dx+w > border.X+border.W {
		dx = 0
	}
	x += dx
	rect := Rect{x, border.Y - h, w, h}
	img := p.image(w, h, t, now)
	if proto := p.graphicsProto(); proto != "" && c.graphicsOK {
		c.graphic(rect, img, proto, Rect{border.X, border.Y - h, border.W, h}, t.Bg)
	} else {
		c.blit(rect, img)
	}
	c.zone(Rect{x, border.Y - h, w, h + 1}, "pet", 0)
	if p.state == petAsleep {
		zzz := "z"
		if int(now.Sub(p.since)/time.Second)%2 == 1 {
			zzz = "zZ"
		}
		if free(c, Rect{x + w, border.Y - h, 2, 1}, t) {
			c.text(x+w, border.Y-h, zzz, fg(t.Muted))
		}
	}
	p.bubble(c, body, x, border.Y-h, w, t)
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
