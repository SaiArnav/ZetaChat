package tui

import (
	"fmt"
	"github.com/muesli/termenv"
	"image"
	"image/color"
	"log"
	"maps"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// loader prepares pictures away from the interface. Drawing asks for what it
// needs and shows something simpler until that is ready.
type loader struct {
	running *sync.WaitGroup
	screen  *graphics.Screen
	done    chan struct{}
	stop    <-chan struct{}

	mu      sync.Mutex
	jobs    []picJob
	busy    map[string]bool
	stale   map[string]bool        // forgotten while being made
	have    map[string]*image.RGBA // the block version; nil = cannot be shown
	workers int
}

type picJob struct {
	key        string
	cols, rows int
	load       func() (image.Image, image.Rectangle, error)
	on         Color             // what is behind it; 0 = white
	round      bool              // cut out a circle
	drawn      bool              // by ZetaChat: few colours
	base       string            // the key without the colour; it fails for every colour
	over       func(*image.RGBA) // draws on the finished picture, not on the blocks
}

type picMsg struct{}

const (
	picWorkers = 2
	picQueue   = 80
	picKept    = 600
)

func newLoader(s *graphics.Screen, stop <-chan struct{}, running *sync.WaitGroup) *loader {
	return &loader{running: running, screen: s, stop: stop, done: make(chan struct{}, 1), busy: map[string]bool{}, stale: map[string]bool{}, have: map[string]*image.RGBA{}}
}

// need returns the block version of a picture, or asks for it. known is false
// while it is still being made.
func (l *loader) need(j picJob) (im *image.RGBA, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	im, known = l.have[j.key]
	if l.busy[j.key] || known && (im == nil || l.screen.Proto == graphics.None || l.screen.Ready(j.key)) {
		return im, known
	}
	l.busy[j.key] = true
	l.jobs = append(l.jobs, j)
	if len(l.jobs) > picQueue { // scrolled past long ago
		delete(l.busy, l.jobs[0].key)
		delete(l.stale, l.jobs[0].key)
		l.jobs = l.jobs[1:]
	}
	if l.workers < picWorkers {
		l.workers++
		l.running.Add(1)
		go l.work()
	}
	return im, known
}

// failed is true for a picture that cannot be shown.
func (l *loader) failed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	im, known := l.have[key]
	return known && im == nil
}

// old returns a picture that was made before, without asking for it.
func (l *loader) old(key string) *image.RGBA {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.have[key]
}

// forget makes the pictures whose key starts like this anew.
func (l *loader) forget(prefix string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.DeleteFunc(l.have, func(k string, _ *image.RGBA) bool { return strings.HasPrefix(k, prefix) })
	for k := range l.busy {
		if strings.HasPrefix(k, prefix) {
			l.stale[k] = true
		}
	}
	l.screen.Forget(prefix)
}

// retry forgets what failed.
func (l *loader) retry() {
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.DeleteFunc(l.have, func(_ string, im *image.RGBA) bool { return im == nil })
}

// work makes the newest wishes first and ends when there are none.
func (l *loader) work() {
	defer l.running.Done()
	for {
		l.mu.Lock()
		n := len(l.jobs)
		if n == 0 || stopped(l.stop) {
			l.workers--
			l.mu.Unlock()
			return
		}
		j := l.jobs[n-1]
		l.jobs = l.jobs[:n-1]
		l.mu.Unlock()

		small := l.make(j)
		l.mu.Lock()
		if len(l.have) > picKept {
			clear(l.have)
		}
		if l.stale[j.key] {
			l.screen.Forget(j.key)
			delete(l.stale, j.key)
		} else {
			l.have[j.key] = small
			if small == nil && j.base != "" {
				l.have[j.base] = nil
			}
		}
		delete(l.busy, j.key)
		l.mu.Unlock()
		select {
		case l.done <- struct{}{}:
		default:
		}
	}
}

// make loads one picture and prepares it. It returns nil when it cannot be
// shown, also when the work on it crashes.
func (l *loader) make(j picJob) (small *image.RGBA) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("a picture could not be made, the work on it crashed: %v", p)
			small = nil
		}
	}()
	if im, part, err := j.load(); err == nil {
		shape := func(w, h int) *image.RGBA {
			on := color.RGBA{255, 255, 255, 255}
			if j.on != 0 {
				on = rgba(j.on)
			}
			p := media.ScaleOn(im, part, w, h, on)
			if j.round {
				media.Round(p, on)
			}
			return p
		}
		small = shape(2*j.cols, 2*j.rows)
		if l.screen.Proto != graphics.None {
			cw, ch := l.screen.Cell()
			p := shape(j.cols*cw, j.rows*ch)
			if j.over != nil {
				j.over(p)
			}
			if j.drawn {
				_ = l.screen.PrepareDrawn(j.key, p, j.cols, j.rows)
			} else {
				_ = l.screen.Prepare(j.key, p, j.cols, j.rows)
			}
		}
	}
	return small
}

func stopped(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// listenPics redraws when a picture is ready.
func (m *Model) listenPics() tea.Cmd {
	l := m.pics
	return func() tea.Msg {
		select {
		case <-l.stop:
			return nil
		case <-l.done:
			return picMsg{}
		}
	}
}

func (m *Model) useScreen(s *graphics.Screen) {
	if s == nil {
		s = graphics.New(nil, graphics.None, 10, 20)
	}
	m.opt.Screen = s
	m.pics, m.photos = newLoader(s, m.ctx.Done(), &m.loading), newLoader(s, m.ctx.Done(), &m.loading)
	m.faces, m.faceNews = newLoader(s, m.ctx.Done(), &m.loading), newLoader(s, m.ctx.Done(), &m.loading)
	m.photos.done, m.faces.done, m.faceNews.done = m.pics.done, m.pics.done, m.pics.done
}

// placed is a picture on the canvas. Its cells know its number, so whatever
// is drawn over it later hides it.
type placed struct {
	screen *graphics.Screen
	key    string
	r      Rect
	pane   string // the part of the screen that owns it
}

// place shows a picture in r: blocks now, the real thing where the terminal
// can and once it is ready.
func (c *Canvas) place(s *graphics.Screen, key string, r Rect, blocks *image.RGBA) (real bool) {
	if blocks != nil {
		c.quads(r, blocks)
	}
	if c.mono || !s.Ready(key) {
		return false
	}
	c.pics = append(c.pics, placed{s, key, r, c.pane})
	if c.fire != nil && (c.pane == "chrome" || c.pane == "home") { // it stands in a row that burns
		c.cuts = append(c.cuts, r.X, r.X+r.W)
	}
	for y := r.Y; y < min(r.Y+r.H, c.H-1); y++ { // the last row would scroll
		for x := r.X; x < r.X+r.W; x++ {
			if p := c.at(x, y); p != nil {
				p.pic = len(c.pics)
			}
		}
	}
	return true
}

// strips writes the tags for the pictures on row y that start in these columns
// and are not all covered. What lies over a part of one (a popup, a name) is
// written again after its tag: the terminal draws it over the picture.
func (c *Canvas) strips(b *strings.Builder, y, from, to int, prof termenv.Profile) {
	for i, p := range c.pics {
		if y < p.r.Y || y >= p.r.Y+p.r.H || p.r.X < from || p.r.X >= to || p.r.X+p.r.W > c.W {
			continue
		}
		row := c.cells[y*c.W:]
		end := p.r.X + p.r.W
		seen := 0
		for x := p.r.X; x < end; x++ {
			if row[x].pic == i+1 {
				seen++
			}
		}
		tag := ""
		if seen > 0 {
			tag = p.screen.Tag(p.key, y-p.r.Y, p.r.X, p.pane)
		}
		if tag == "" {
			continue
		}
		b.WriteString(tag)
		for x := p.r.X; x < end && seen < p.r.W; x++ {
			if row[x].pic == i+1 {
				continue
			}
			till := x + 1
			for till < end && row[till].pic != i+1 {
				till++
			}
			if row[x].s == "" && x > 0 {
				x--
			}
			fmt.Fprintf(b, "\x1b[%d;%dH", y+1, x+1)
			c.run(b, y, x, till, prof)
			x = till
		}
	}
}

// quadrant characters by which of the four pixels are set: 1 top left,
// 2 top right, 4 bottom left, 8 bottom right.
var quadrants = [16]string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}

// quads draws a picture with four pixels in each cell. A cell has only two
// colours, so its pixels are split into a light and a dark group.
func (c *Canvas) quads(r Rect, im *image.RGBA) {
	b := im.Bounds()
	for cy := 0; cy < r.H; cy++ {
		for cx := 0; cx < r.W; cx++ {
			if c.at(r.X+cx, r.Y+cy) == nil {
				continue
			}
			var px [4][3]int
			lo, hi := 1<<30, -1
			for i := range px {
				q := im.RGBAAt(b.Min.X+min(2*cx+i%2, b.Dx()-1), b.Min.Y+min(2*cy+i/2, b.Dy()-1))
				px[i] = [3]int{int(q.R), int(q.G), int(q.B)}
				l := luma(px[i])
				lo, hi = min(lo, l), max(hi, l)
			}
			mask, n := 0, [2]int{}
			var sum [2][3]int
			for i, p := range px {
				g := 0
				if c.mono && luma(p) > 140_000 || !c.mono && hi-lo > 4000 && 2*luma(p) > hi+lo {
					g = 1
					mask |= 1 << i
				}
				n[g]++
				for k := range p {
					sum[g][k] += p[k]
				}
			}
			if c.mono {
				c.put(r.X+cx, r.Y+cy, quadrants[mask], 1, Style{})
				continue
			}
			avg := func(g int) Color {
				d := max(1, n[g])
				return rgb(uint32(sum[g][0]/d)<<16 | uint32(sum[g][1]/d)<<8 | uint32(sum[g][2]/d))
			}
			st := Style{BG: avg(0)}
			if mask != 0 {
				st.FG = avg(1)
			}
			c.put(r.X+cx, r.Y+cy, quadrants[mask], 1, st)
		}
	}
}

func luma(p [3]int) int { return p[0]*299 + p[1]*587 + p[2]*114 }
