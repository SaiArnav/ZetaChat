package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/figure"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// Two themes are a domain: a scene behind everything, a figure in place of the
// crab, and what happens to both while someone types.
//
// The scene is only ever painted on cells that have the plain background of
// the theme, after everything else, so it moves nothing. Below a letter its
// colour stays dark enough to read the letter.

const (
	sceneStep  = 250 * time.Millisecond // 4 frames a second at most
	flickStep  = 400 * time.Millisecond // of the fire around the figure
	busyFor    = 600 * time.Millisecond // the scene waits this long after a key
	quietAfter = 20 * time.Second       // nobody there: a frame a second is enough
	quietStep  = time.Second
	settleFor  = 1500 * time.Millisecond
	fallStep   = 120 * time.Millisecond
	effectFor  = 480 * time.Millisecond
	effectStep = 80 * time.Millisecond
	maxLevel   = 8
	perKey     = .5
)

// stage is the clock of everything that moves for its own sake. Only the timer
// moves it on: a key press or a new message draws the scene as it was, so there
// is nothing of it to send.
type stage struct {
	at     time.Duration
	last   time.Time
	busyAt time.Time // the last key or turn of the wheel

	level  float64 // how far typing has opened the domain
	keyAt  time.Time
	effect time.Time // when the last message went out
}

// busy: someone is doing something, and that comes first.
func (m *Model) busy() bool {
	return m.pop != nil || m.view != nil || !m.focused || m.now().Sub(m.stage.busyAt) < busyFor
}

func (m *Model) touch() { m.stage.busyAt = m.now() }

// tick moves the stage on, unless it has to wait.
func (m *Model) tick() {
	now := m.now()
	if d := now.Sub(m.stage.last); !m.busy() && d > 0 {
		m.stage.at += min(d, 2*sceneStep)
	}
	m.stage.last = now
}

// levelNow: 0 = shut, 8 = open. It falls when nobody has typed for a while.
func (m *Model) levelNow() float64 {
	if m.set.Animation == "off" {
		return 0
	}
	l := m.stage.level
	if d := m.now().Sub(m.stage.keyAt) - settleFor; d > 0 {
		l -= float64(d/fallStep) + 1
	}
	return max(0, l)
}

func (m *Model) charge() {
	m.stage.level = min(maxLevel, m.levelNow()+perKey)
	m.stage.keyAt = m.now()
}

// wide: the whole screen is one scene, not only the part with the messages.
func (m *Model) wide() bool { return m.home || m.link != nil }

// release lets it all out: a message has gone.
func (m *Model) release() {
	m.stage.level = m.levelNow()
	m.stage.keyAt = m.now().Add(effectFor - settleFor)
	if m.theme.Domain != nil && m.set.Animation == "full" && m.focused {
		m.stage.effect = m.now()
	}
}

// nextStage is when the domain has to be drawn again; 0 = it stands still.
func (m *Model) nextStage() time.Duration {
	if m.theme.Domain == nil || !m.focused || m.set.Animation == "off" || m.w < minW || m.h < minH || m.link != nil {
		return 0
	}
	now := m.now()
	if m.view == nil {
		if now.Sub(m.stage.effect) < effectFor {
			return effectStep
		}
		if m.levelNow() > 0 {
			if d := m.stage.keyAt.Add(settleFor).Sub(now); d > 0 {
				if m.set.Animation == "full" && m.petVisible() {
					return min(d, flickStep)
				}
				return d
			}
			return fallStep
		}
	}
	if m.set.Animation != "full" || m.pop != nil || m.view != nil {
		return 0
	}
	if m.busy() {
		return m.stage.busyAt.Add(busyFor).Sub(now)
	}
	if now.Sub(m.stage.busyAt) >= quietAfter {
		return quietStep
	}
	return sceneStep
}

// Domain is what a theme needs for it.
type Domain struct {
	Kind figure.Kind
	heat []Color // from the tip of a flame to its heart
	word Color   // the darkest words: the scene stays below what they can bear
}

// scenery is one scene, ready to be painted.
type scenery struct {
	w, h  int
	cells [2][]sceneCell // shut and open
	px    [2]*image.RGBA
	motes [figure.Loop][]figure.Mote
}

type sceneCell struct {
	cell  cell
	plain Color // below a letter
}

type sceneKey struct {
	kind figure.Kind
	w, h int
	home bool
	bg   Color
}

var (
	sceneMu sync.Mutex
	scenes  = map[sceneKey]*scenery{}
)

func (t *Theme) scene(w, h int, home bool) *scenery {
	k := sceneKey{t.Domain.Kind, w, h, home, t.Bg}
	sceneMu.Lock()
	defer sceneMu.Unlock()
	if s := scenes[k]; s != nil {
		return s
	}
	s := &scenery{w: w, h: h}
	full := figure.Scene(k.kind, w, h, rgba(t.Bg))
	for i, keep := range [2]float64{.42, 1} {
		if home {
			keep = .85
		}
		im := image.NewRGBA(full.Rect)
		for p := 0; p < len(im.Pix); p += 4 {
			c := mix(t.Bg, rgb(uint32(full.Pix[p])<<16|uint32(full.Pix[p+1])<<8|uint32(full.Pix[p+2])), keep)
			q := rgba(c)
			im.Pix[p], im.Pix[p+1], im.Pix[p+2], im.Pix[p+3] = q.R, q.G, q.B, 255
		}
		s.px[i] = im
		c := newCanvas(w, h, t.Bg)
		c.quads(c.all(), im)
		s.cells[i] = make([]sceneCell, len(c.cells))
		seen := map[Color]Color{}
		for n, cl := range c.cells {
			under := cl.st.BG
			if cl.st.FG != 0 {
				under = mix(under, cl.st.FG, .5)
			}
			calm, ok := seen[under]
			if !ok {
				for calm = under; contrast(calm, t.Domain.word) < 4.6 && calm != t.Bg; {
					calm = mix(calm, t.Bg, .34)
				}
				seen[under] = calm
			}
			s.cells[i][n] = sceneCell{cl, calm}
		}
	}
	for n := range s.motes {
		s.motes[n] = figure.Motes(k.kind, w, h, n)
	}
	if len(scenes) > 12 { // sizes of windows that are gone
		clear(scenes)
	}
	scenes[k] = s
	return s
}

// heart is where the domain opens from: the place of the figure.
func heart(g Regions) (x, y float64) {
	return float64(g.Border.X+g.Border.W) - 10, float64(g.Border.Y) - 3
}

// drawDomain paints the scene on what is left free in r.
func (m *Model) drawDomain(c *Canvas, r Rect, hx, hy float64) {
	t := m.theme
	if t.Domain == nil || c.mono || r.W < 8 || r.H < 4 {
		return
	}
	s := t.scene(r.W, r.H, m.wide())
	level := m.levelNow()
	reach := 0.0
	if !m.wide() {
		reach = level / maxLevel * (math.Hypot(float64(r.W), 2*float64(r.H)) + 6)
	}
	open := func(x, y int) bool {
		dx, dy := float64(x)-hx, 2*(float64(y)-hy)
		return reach > 0 && dx*dx+dy*dy < reach*reach
	}
	bare := func(x, y int) bool {
		q := &c.cells[y*c.W+x]
		return q.s == " " && q.pic == 0 && q.st.BG == t.Bg
	}
	word := func(x, y int) bool {
		return x >= r.X && x < r.X+r.W && c.cells[y*c.W+x].s != " " && c.cells[y*c.W+x].pic == 0
	}
	var free []bool // known before the first cell is changed
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			free = append(free, bare(x, y) && !word(x-1, y) && !word(x+1, y))
		}
	}
	for y := range r.H {
		for x := range r.W {
			q := &c.cells[(r.Y+y)*c.W+r.X+x]
			if q.pic != 0 || q.st.BG != t.Bg {
				continue
			}
			i := 0
			if m.wide() || open(r.X+x, r.Y+y) {
				i = 1
			}
			sc := &s.cells[i][y*s.w+x]
			if free[y*r.W+x] {
				*q = sc.cell
			} else {
				q.st.BG = sc.plain
			}
		}
	}
	n := 0
	if m.set.Animation == "full" {
		n = int(m.stage.at/sceneStep) % figure.Loop
	}
	for _, mo := range s.motes[n] {
		if x, y := mo.X/2, mo.Y/2; free[y*r.W+x] {
			q := &c.cells[(r.Y+y)*c.W+r.X+x]
			i := 0
			if m.wide() || open(r.X+x, r.Y+y) {
				i = 1
			}
			sc := s.cells[i][y*s.w+x].cell.st
			bg := sc.BG
			if sc.FG != 0 {
				bg = mix(sc.BG, sc.FG, .5)
			}
			col := rgb(uint32(mo.Color.R)<<16 | uint32(mo.Color.G)<<8 | uint32(mo.Color.B))
			if i == 0 {
				col = mix(bg, col, .6)
			}
			*q = cell{s: quadrants[1<<(mo.X%2+2*(mo.Y%2))], st: Style{FG: col, BG: bg}}
		}
	}
	if d := m.now().Sub(m.stage.effect); d >= 0 && d < effectFor {
		m.drawEffect(c, r, free, float64(d)/float64(effectFor), hx, hy)
	}
}

// drawEffect answers a message that goes out: cuts through the shrine, or a
// ring that runs away from the figure.
func (m *Model) drawEffect(c *Canvas, r Rect, free []bool, p, hx, hy float64) {
	heat := m.theme.Domain.heat
	W, H := float64(r.W), float64(r.H)
	for y := range r.H {
		for x := range r.W {
			if !free[y*r.W+x] {
				continue
			}
			q := &c.cells[(r.Y+y)*c.W+r.X+x]
			if m.theme.Domain.Kind == figure.Void {
				d := math.Hypot(float64(r.X+x)-hx, 2*(float64(r.Y+y)-hy))
				at := p * math.Hypot(W, 2*H)
				if off := at - d; off >= 0 && off < 5 {
					q.st.BG = mix(heat[len(heat)-1], q.st.BG, .35+off/8)
				}
				continue
			}
			for k := range 3 { // each cut begins a little later and fades
				q0 := p*1.5 - .22*float64(k)
				if q0 <= 0 || q0 > 1.1 {
					continue
				}
				fx, fy := float64(x)/W, float64(y)/H
				lean := []float64{.9, -.7, .5}[k]
				line := .5 + lean*(fx-.5) + .22*float64(k-1)
				if math.Abs(fy-line)*H < .55+.5*math.Sin(math.Pi*fx) && fx < q0*1.6 {
					q.s, q.st.FG = []string{"▚", "▞", "▚"}[k], heat[len(heat)-1-min(3, int(q0*4))]
				}
			}
		}
	}
}

// slot is a picture of the owner's own for a figure.
type slot struct {
	mu      sync.Mutex
	checked time.Time
	stamp   string
	clip    *media.Clip
	busy    bool
}

var slotNames = map[figure.Kind]string{figure.King: cursed, figure.Void: limitless}

// ownPicture looks for ~/.zetachat/sukuna.png or .gif, and gojo likewise. It is
// read beside the interface; until then, and when it is broken, the figure of
// ZetaChat stands there.
func (m *Model) ownPicture(k figure.Kind) (*media.Clip, string) {
	if m.opt.Config == nil || m.opt.Config.DataDir == "" {
		return nil, ""
	}
	s := &m.slots[k]
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := m.now(); !s.busy && (s.checked.IsZero() || now.Sub(s.checked) > 3*time.Second) {
		s.checked = now
		path, stamp := "", ""
		for _, ext := range []string{".gif", ".png", ".webp", ".jpg"} {
			p := filepath.Join(m.opt.Config.DataDir, slotNames[k]+ext)
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				path, stamp = p, fmt.Sprint(ext, st.Size(), st.ModTime().UnixNano())
				break
			}
		}
		if stamp != s.stamp {
			s.stamp, s.clip = stamp, nil
			if path != "" {
				s.busy = true
				m.loading.Add(1)
				go func() {
					defer m.loading.Done()
					clip, err := media.ReadClip(path, 480, 24)
					if err != nil {
						var im image.Image
						if im, err = media.DecodeOwn(path); err == nil {
							b := im.Bounds()
							w, h := media.Fit(b.Dx(), b.Dy(), 480)
							clip = &media.Clip{Frames: []*image.RGBA{media.ScaleOn(im, b, w, h, color.Transparent)}, Step: time.Second}
						}
					}
					if err != nil {
						log.Printf("own picture %s: %s", filepath.Base(path), logText(err))
					}
					s.mu.Lock()
					s.clip, s.busy = clip, false
					s.mu.Unlock()
					select {
					case m.pics.done <- struct{}{}:
					default:
					}
				}()
			}
		}
	}
	return s.clip, s.stamp
}

// The sizes a figure can have, the largest that fits is taken.
var (
	homeSizes = []Rect{{W: 24, H: 11}, {W: 20, H: 9}, {W: 16, H: 7}, {W: 12, H: 5}, {W: 9, H: 4}}
	chatSizes = []Rect{{W: 18, H: 8}, {W: 16, H: 7}, {W: 12, H: 5}, {W: 9, H: 4}}
)

// Without colour: letters.
var figureText = map[figure.Kind][2][]string{
	figure.King: {{` \^^^/ `, `(>_<=)`, ` /|#|\ `}, {`\\^^^//`, `(>w<=)`, `^/|#|\^`}},
	figure.Void: {{` /VVV\ `, ` (-_-) `, ` /|:|\ `}, {`*/VVV\*`, ` (o_o) `, `(/|:|\)`}},
}

// drawFigure stands where the crab stands in the other themes, under the same
// rule: only on cells that are free.
func (m *Model) drawFigure(c *Canvas, body, border Rect) {
	p, t := m.pet, m.theme
	if !p.on {
		return
	}
	now := m.now()
	p.advance(now)
	k := t.Domain.Kind
	level := m.levelNow()
	pose := figure.Pose{Level: []int{0, 1, 1, 2, 2, 2, 3, 3, 3}[int(level)]}
	switch p.state {
	case petAsleep:
		pose.Mood = figure.Asleep
	case petOffline:
		pose.Mood = figure.Low
	case petPeer, petMessage, petSent:
		pose.Mood = figure.Glad
	case petPoke:
		pose.Mood = figure.Startl
	case petIdle:
		if n := now.Sub(p.since) / (time.Second / 6) % 24; m.set.Animation == "full" && (n == 22 || n == 23) {
			pose.Mood = figure.Blink
		}
	}
	if level > 0 && m.set.Animation == "full" {
		pose.Flick = int(now.UnixMilli()/flickStep.Milliseconds()) % 2
	}
	if c.mono {
		art := figureText[k][min(1, pose.Level)]
		if x, ok := p.place(c, body, border, 9, len(art)); ok {
			for i, l := range art {
				c.text(x+1, border.Y-len(art)+i, l, Style{})
			}
			c.zone(Rect{x + 1, border.Y - len(art), 7, len(art)}, "pet", 0)
			p.bubble(c, body, x+1, border.Y-len(art), 7, t)
		}
		return
	}
	sizes := chatSizes
	if m.wide() {
		sizes = homeSizes
	}
	for _, s := range sizes {
		x, ok := p.place(c, body, border, s.W+1, s.H)
		if !ok {
			continue
		}
		r := Rect{x, border.Y - s.H, s.W, s.H}
		m.paintFigure(c, r, k, pose)
		c.zone(r, "pet", 0)
		p.bubble(c, body, r.X, r.Y, r.W, t)
		return
	}
}

// paintFigure puts it before the scene, which goes on behind it.
func (m *Model) paintFigure(c *Canvas, r Rect, k figure.Kind, pose figure.Pose) {
	t := m.theme
	own, stamp := m.ownPicture(k)
	frame := 0
	if own != nil {
		pose.Mood = figure.Calm
		if n := len(own.Frames); n > 1 && m.set.Animation == "full" {
			frame = int(m.stage.at/max(own.Step, sceneStep)) * max(1, int(sceneStep/own.Step)) % n
		}
	}
	room, i := m.sceneRoom(), 0
	if m.wide() || pose.Level > 0 {
		i = 1
	}
	back := t.scene(room.W, room.H, m.wide()).px[i]
	cw, ch := 10, 20
	real := c.made != nil && c.made.screen.Proto != graphics.None
	if c.made != nil {
		cw, ch = c.made.screen.Cell()
	}
	spot := fmt.Sprintf("figure %d %v in %v of %dx%d %s", k, r, room, cw, ch, stamp)
	name := func(p figure.Pose, frame int) string { return fmt.Sprintf("%s %v %d %v", spot, p, frame, i) }
	paint := func(p figure.Pose, frame, w, h int) *image.RGBA {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		ox, oy := 2*(r.X-room.X), 2*(r.Y-room.Y)
		for y := range h {
			for x := range w {
				im.SetRGBA(x, y, back.RGBAAt(ox+x*2*r.W/w, oy+y*2*r.H/h))
			}
		}
		var top *image.RGBA
		if own != nil {
			top = figure.Around(k, p, own.Frames[frame%len(own.Frames)], w, h)
		} else {
			top = figure.Draw(k, p, w, h)
		}
		draw.Draw(im, im.Rect, top, image.Point{}, draw.Over)
		return im
	}
	key := name(pose, frame)
	discMu.Lock()
	small := discs[key]
	discMu.Unlock()
	if small == nil {
		small = image.NewRGBA(image.Rect(0, 0, 2*r.W, 2*r.H))
		big := paint(pose, frame, 2*r.W*2, 2*r.H*4)
		small = media.ScaleOn(big, big.Rect, 2*r.W, 2*r.H, color.Black)
		discMu.Lock()
		if len(discs) > 1000 {
			clear(discs)
		}
		discs[key] = small
		discMu.Unlock()
	}
	c.quads(r, small)
	if !real {
		return
	}
	want := func(p figure.Pose, frame int) {
		c.made.need(picJob{key: name(p, frame), drawn: own == nil, cols: r.W, rows: r.H, load: func() (image.Image, image.Rectangle, error) {
			im := paint(p, frame, r.W*cw, r.H*ch)
			return im, im.Rect, nil
		}})
	}
	if pose.Level == 0 && !m.wide() && m.set.Animation != "off" { // ready before the first letter
		for l := 3; l > 0; l-- {
			for f := range 2 {
				want(figure.Pose{Level: l, Flick: f}, frame)
			}
		}
	}
	want(pose, frame)
	if c.made.screen.Ready(key) {
		m.faceShown["figure"] = key
	} else if last := m.faceShown["figure"]; len(last) > len(spot) && last[:len(spot)] == spot {
		key = last // the one before stays until this is ready
	}
	c.place(c.made.screen, key, r, nil)
}

// sceneRoom is the part of the screen that the scene fills.
func (m *Model) sceneRoom() Rect {
	if m.wide() {
		return Rect{0, 1, m.w, m.h - 2}
	}
	r := m.regions().mainBox
	return Rect{r.X, max(1, r.Y), r.W, min(r.Y+r.H, m.h-1) - max(1, r.Y)}
}
