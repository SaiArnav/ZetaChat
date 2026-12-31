package graphics

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Frame is one full screen.
type Frame struct {
	W, H int
	// Scene names what is on the screen: size, theme, chat, what is open. When
	// it changes, every row is drawn again. It may hold chat IDs: never log it.
	Scene string
	Where string // the same for the log, without names or IDs
	Rows  []string
}

// Placement is a picture on the glass, in cells.
type Placement struct {
	ID         int
	X, Y, W, H int // Y is where the whole picture would start
	From, Rows int // the rows that show: Y+From and the ones below
	Pane       string

	over string // what lies on top of this strip, drawn after it
}

const frameStart = "\x1b_Y"

var frameRe = regexp.MustCompile(`\x1b_Y\d+\x1b\\`)

// Show takes the next frame and returns what to give to Bubble Tea instead of
// it: a mark without width.
//
// Bubble Tea must not draw the frame itself. It moves with line feeds and
// measures text with its own table. When a terminal finds a row wider than
// that, the row wraps and the whole page scrolls: whatever was in the first
// rows is pushed out, a message with its picture takes its place, and because
// Bubble Tea believes that those rows did not change it never repairs them.
// So the Screen alone draws: every row at its own place, without wrapping and
// without line feeds, so nothing can scroll.
func (s *Screen) Show(f Frame) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frame == 0 || f.Scene != s.next.Scene || !slices.Equal(f.Rows, s.next.Rows) {
		s.frame++
		s.next = f
	}
	return frameStart + strconv.Itoa(s.frame) + "\x1b\\"
}

// Redraw makes the next frame draw every row, whatever the glass shows.
func (s *Screen) Redraw() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frame++
	s.glass = nil
}

// Leave takes the pictures out of the terminal's memory.
func (s *Screen) Leave() {
	if s.Proto == Kitty {
		_, _ = s.Write([]byte(ansi.KittyGraphics(nil, "a=d", "d=A", "q=2")))
	}
	s.Drain(time.Second)
}

// Cell is the size of a character in pixels.
func (s *Screen) Cell() (w, h int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cellW, s.cellH
}

// Resized looks whether characters have another size now (the user changed the
// font). If so the pictures are the wrong size: they are dropped.
func (s *Screen) Resized() bool {
	if s.measure == nil {
		return false
	}
	w, h := s.measure()
	s.mu.Lock()
	defer s.mu.Unlock()
	if w == 0 || w == s.seenW && h == s.seenH {
		return false
	}
	s.logf("a character is now %dx%d pixels, was %dx%d", w, h, s.seenW, s.seenH)
	s.cellW, s.cellH, s.seenW, s.seenH = w, h, w, h
	for _, p := range slices.Clone(s.order) {
		s.remove(p)
	}
	return true
}

func (s *Screen) logf(format string, a ...any) {
	if s.Log != nil {
		s.Log("pictures: "+format, a...)
	}
}

// job is something for the terminal: a frame, or anything else as it is.
type job struct {
	frame bool
	raw   []byte
}

// Start gives the terminal a writer of its own. A terminal can take seconds
// for a screen full of pictures, or stop reading while text is selected. The
// interface must not wait for that: Write returns at once, and of the frames
// that pile up only the newest is drawn.
func (s *Screen) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.beside {
		s.beside = true
		go s.writer()
	}
}

func (s *Screen) writer() {
	for {
		s.mu.Lock()
		for len(s.queue) == 0 {
			s.wake.Wait()
		}
		jobs := s.queue
		s.queue, s.busy = nil, true
		s.mu.Unlock()
		for _, j := range jobs {
			_ = s.do(j)
		}
		s.mu.Lock()
		s.busy = false
		s.wake.Broadcast()
		s.mu.Unlock()
	}
}

// Drain waits until the terminal has everything, but not for ever.
func (s *Screen) Drain(most time.Duration) {
	late := false
	t := time.AfterFunc(most, func() {
		s.mu.Lock()
		late = true
		s.wake.Broadcast()
		s.mu.Unlock()
	})
	defer t.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	for (len(s.queue) > 0 || s.busy) && !late {
		s.wake.Wait()
	}
}

var leaveScreen = []byte("\x1b[?1049l")

// Write draws the newest frame when Bubble Tea sends the mark of one, and
// passes everything else on.
func (s *Screen) Write(b []byte) (int, error) {
	j := job{frame: frameRe.Match(b)} // what Bubble Tea put around it would erase the glass
	if !j.frame {
		j.raw = bytes.Clone(b)
	}
	s.mu.Lock()
	if !s.beside {
		s.mu.Unlock()
		if err := s.do(j); err != nil {
			return 0, err
		}
		return len(b), nil
	}
	if j.frame {
		s.queue = slices.DeleteFunc(s.queue, func(o job) bool { return o.frame })
	}
	s.queue = append(s.queue, j)
	s.wake.Broadcast()
	s.mu.Unlock()
	if bytes.Contains(b, leaveScreen) { // next, the terminal's old mode is set again
		s.Drain(3 * time.Second)
	}
	return len(b), nil
}

// do brings one job to the terminal. The lock is not held meanwhile.
func (s *Screen) do(j job) error {
	out := j.raw
	if j.frame {
		h := 0
		if s.Height != nil {
			h = s.Height()
		}
		s.mu.Lock()
		out = s.draw(h)
		s.mu.Unlock()
	} else if bytes.Contains(out, []byte("\x1b[2J")) || bytes.Contains(out, []byte("\x1b[?1049")) {
		s.mu.Lock()
		s.glass, s.placed = nil, nil
		for _, p := range s.byID {
			p.sent = false // the other screen has its own pictures
		}
		s.logf("the glass is empty")
		s.mu.Unlock()
	}
	if len(out) == 0 {
		return nil
	}
	start := time.Now()
	stuck := time.AfterFunc(2*time.Second, func() { s.logf("the terminal has not taken %d KB for 2 seconds", len(out)>>10) })
	_, err := s.out.Write(out)
	stuck.Stop()
	if d := time.Since(start); d > 500*time.Millisecond {
		s.logf("the terminal took %v for %d KB", d.Round(time.Millisecond), len(out)>>10)
	}
	if err != nil && j.frame {
		s.mu.Lock()
		s.glass = nil
		s.mu.Unlock()
	}
	return err
}

// Seg starts a part of a row that is drawn by itself, from column x on. Of a
// row with the same parts as before only those that changed are sent, so what
// moves at one place does not send the photos beside it again.
func Seg(x int) string { return segStart + strconv.Itoa(x) + "\x1b\\" }

const segStart = "\x1b_X"

type part struct {
	x int
	s string
}

func parts(row string) []part {
	var ps []part
	for i, s := range strings.Split(row, segStart) {
		if i == 0 {
			if s != "" {
				ps = append(ps, part{0, s})
			}
			continue
		}
		at, s, _ := strings.Cut(s, "\x1b\\")
		x, _ := strconv.Atoi(at)
		ps = append(ps, part{x, s})
	}
	return ps
}

// unsure finds characters that terminals draw with different widths: they
// can reach into the part beside them, so then the whole row is drawn.
var unsure = regexp.MustCompile(`\x1b\[\d+G`)

// same reports whether only the parts that differ need drawing.
func same(old, now []part) bool {
	if len(old) != len(now) {
		return false
	}
	for i := range now {
		if old[i].x != now[i].x || old[i].s != now[i].s && (unsure.MatchString(old[i].s) || unsure.MatchString(now[i].s)) {
			return false
		}
	}
	return true
}

func (s *Screen) draw(height int) []byte {
	var out bytes.Buffer
	drop := s.drop
	s.drop = ""
	f := s.next
	all := s.glass == nil || f.Scene != s.scene
	var now []Placement
	drawn := false
	// The window may be smaller already than when the frame was made. A sixel
	// for a row that is gone would scroll the page.
	rows := f.Rows
	if height > 0 && height < len(rows) {
		rows = rows[:height-1]
	}
	for y, row := range rows {
		ps := parts(row)
		var old []part
		few := false // only some parts
		if !all && y < len(s.glass) {
			old = parts(s.glass[y])
			few = same(old, ps)
		}
		if !few {
			fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K", y+1)
		}
		for i, p := range ps {
			text, pics := s.split(p.s, y)
			now = append(now, pics...)
			if few && old[i] == p {
				// The first row is cheap and is what the owner saw covered: it is
				// drawn with every change, so nothing foreign can stay on it.
				if y > 0 || len(pics) > 0 {
					continue
				}
			} else {
				drawn = true
			}
			fmt.Fprintf(&out, "\x1b[%d;%dH", y+1, p.x+1)
			if few && strings.Contains(old[i].s, tagStart) {
				// A strip can reach half a cell further than its columns.
				end := f.W
				if i+1 < len(ps) {
					end = ps[i+1].x
				}
				fmt.Fprintf(&out, "\x1b[%dX", max(1, end-p.x))
			}
			out.WriteString(text)
			for _, q := range pics {
				pic := s.byID[q.ID]
				if !pic.sent {
					out.WriteString(pic.first)
					pic.sent = true
				}
				fmt.Fprintf(&out, "\x1b[%d;%dH%s", y+1, q.X+1, pic.rows[y-q.Y])
				out.WriteString(q.over)
			}
		}
	}
	s.account(join(now), f)
	s.glass, s.scene = rows, f.Scene
	if !drawn && !all {
		return []byte(drop)
	}
	// The terminal shows the frame at once, so erasing cannot be seen.
	return slices.Concat([]byte(drop+"\x1b[?2026h\x1b[?7l"), out.Bytes(), []byte("\x1b[?7h\x1b[?2026l"))
}

// split takes the tags out of a row. Behind a tag comes what covers its strip.
func (s *Screen) split(row string, y int) (string, []Placement) {
	text, tags, found := strings.Cut(row, tagStart)
	if !found {
		return row, nil
	}
	var pics []Placement
	for _, t := range strings.Split(tags, tagStart) {
		var id, n, x int
		var pane string
		head, over, _ := strings.Cut(t, "\x1b\\")
		_, err := fmt.Sscanf(head, "%d;%d;%d;%s", &id, &n, &x, &pane)
		if p := s.byID[id]; err == nil && p != nil && n >= 0 && n < len(p.rows) {
			pics = append(pics, Placement{ID: id, X: x, Y: y - n, W: p.cols, H: len(p.rows), From: n, Rows: 1, Pane: pane, over: over})
		}
	}
	return text, pics
}

// join puts the rows of each picture together.
func join(rows []Placement) []Placement {
	var out []Placement
	for _, r := range rows {
		r.over = ""
		i := slices.IndexFunc(out, func(p Placement) bool {
			return p.ID == r.ID && p.X == r.X && p.Y == r.Y && p.Pane == r.Pane
		})
		if i < 0 {
			out = append(out, r)
			continue
		}
		out[i].Rows = r.From + 1 - out[i].From
	}
	return out
}

// Placed says which pictures are on the glass.
func (s *Screen) Placed() []Placement {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.placed)
}

// account logs what this frame puts on the glass and what it takes away.
func (s *Screen) account(now []Placement, f Frame) {
	var put, gone []string
	for _, p := range now {
		if !slices.Contains(s.placed, p) {
			put = append(put, p.String())
		}
	}
	for _, p := range s.placed {
		if !slices.Contains(now, p) {
			gone = append(gone, p.String())
		}
	}
	s.placed = now
	if len(put)+len(gone) > 0 {
		s.logf("frame %d %dx%d %s %v: %d on the glass; put [%s]; cleared [%s]", s.frame, f.W, f.H, f.Where, s.Proto, len(now), strings.Join(put, " "), strings.Join(gone, " "))
	}
}

func (p Placement) String() string {
	return fmt.Sprintf("#%d:%s@%d,%d+%dx%d", p.ID, p.Pane, p.X, p.Y+p.From, p.W, p.Rows)
}
