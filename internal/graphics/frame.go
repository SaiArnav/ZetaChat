package graphics

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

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
		_, _ = s.out.Write([]byte(ansi.KittyGraphics(nil, "a=d", "d=A", "q=2")))
	}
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

// Write draws the newest frame when Bubble Tea sends the mark of one, and
// passes everything else on.
func (s *Screen) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if frameRe.Match(b) { // what Bubble Tea put around it would erase the glass
		if out := s.draw(); len(out) > 0 {
			if _, err := s.out.Write(out); err != nil {
				s.glass = nil
				return 0, err
			}
		}
		return len(b), nil
	}
	if bytes.Contains(b, []byte("\x1b[2J")) || bytes.Contains(b, []byte("\x1b[?1049")) {
		s.glass, s.placed = nil, nil
		for _, p := range s.byID {
			p.sent = false // the other screen has its own pictures
		}
		s.logf("the glass is empty")
	}
	return s.out.Write(b)
}

func (s *Screen) draw() []byte {
	var out bytes.Buffer
	drop := s.drop
	s.drop = ""
	f := s.next
	all := s.glass == nil || f.Scene != s.scene
	var now []Placement
	drawn := 0
	// The window may be smaller already than when the frame was made. A sixel
	// for a row that is gone would scroll the page.
	rows := f.Rows
	if s.Height != nil {
		if h := s.Height(); h > 0 && h < len(rows) {
			rows = rows[:h-1]
		}
	}
	for y, row := range rows {
		text, pics := s.split(row, y)
		now = append(now, pics...)
		// The first row is cheap and is what the owner saw covered: it is drawn
		// with every change, so nothing foreign can stay on it.
		same := !all && y < len(s.glass) && s.glass[y] == row
		if same && (y > 0 || len(pics) > 0) {
			continue
		}
		if !same {
			drawn++
		}
		fmt.Fprintf(&out, "\x1b[%d;1H", y+1)
		if all || y < len(s.glass) && strings.Contains(s.glass[y], tagStart) {
			// Text wipes the pixels under it, but not every terminal does so for
			// the half cell at the edge of a picture: erase the row first.
			out.WriteString("\x1b[2K")
		}
		out.WriteString(text)
		for _, p := range pics {
			pic := s.byID[p.ID]
			if !pic.sent {
				out.WriteString(pic.first)
				pic.sent = true
			}
			fmt.Fprintf(&out, "\x1b[%d;%dH%s", y+1, p.X+1, pic.rows[y-p.Y])
		}
	}
	s.account(join(now), f)
	s.glass, s.scene = rows, f.Scene
	if drawn == 0 && !all {
		return []byte(drop)
	}
	// The terminal shows the frame at once, so erasing cannot be seen.
	return slices.Concat([]byte(drop+"\x1b[?2026h\x1b[?7l"), out.Bytes(), []byte("\x1b[?7h\x1b[?2026l"))
}

// split takes the tags out of a row.
func (s *Screen) split(row string, y int) (string, []Placement) {
	text, tags, found := strings.Cut(row, tagStart)
	if !found {
		return row, nil
	}
	var pics []Placement
	for _, t := range strings.Split(tags, tagStart) {
		var id, n, x int
		var pane string
		_, err := fmt.Sscanf(strings.TrimSuffix(t, "\x1b\\"), "%d;%d;%d;%s", &id, &n, &x, &pane)
		if p := s.byID[id]; err == nil && p != nil && n >= 0 && n < len(p.rows) {
			pics = append(pics, Placement{ID: id, X: x, Y: y - n, W: p.cols, H: len(p.rows), From: n, Rows: 1, Pane: pane})
		}
	}
	return text, pics
}

// join puts the rows of each picture together.
func join(rows []Placement) []Placement {
	var out []Placement
	for _, r := range rows {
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
