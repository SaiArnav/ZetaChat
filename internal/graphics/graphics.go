// Package graphics shows real pictures in terminals that can.
//
// A picture is cut into strips of one text row. A line of a frame carries a
// tag for each strip on it, and Screen, which sits between Bubble Tea and the
// terminal, turns tags into pictures. Screen is the only one that draws, so it
// knows every picture on the glass: see frame.go.
package graphics

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/iterm2"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/mattn/go-sixel"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/sync/errgroup"
)

type Protocol int

const (
	None Protocol = iota
	Kitty
	ITerm2
	Sixel
)

func (p Protocol) String() string { return [...]string{"blocks", "kitty", "iterm2", "sixel"}[p] }

// Questions asks for the terminal's name, its cell size and what it can do.
// Every terminal answers the last one, so its answer ends the wait.
const Questions = "\x1b[>q\x1b[16t\x1b[c"

var (
	cellRe = regexp.MustCompile(`\x1b\[6;(\d+);(\d+)t`)
	nameRe = regexp.MustCompile(`\x1bP>\|([^\x1b\x07]*)`)
	doneRe = regexp.MustCompile(`\x1b\[\?([\d;]*)c`)
)

// Detect decides from the environment and the terminal's answers.
func Detect(getenv func(string) string, reply string) (p Protocol, cellW, cellH int) {
	cellW, cellH = 10, 20 // also what Windows Terminal uses for sixel
	if m := cellRe.FindStringSubmatch(reply); m != nil {
		h, _ := strconv.Atoi(m[1])
		w, _ := strconv.Atoi(m[2])
		if w >= 4 && w <= 100 && h >= 6 && h <= 200 {
			cellW, cellH = w, h
		}
	}
	switch want := strings.ToLower(getenv("ZETACHAT_GRAPHICS")); want {
	case "blocks", "none", "off":
		return None, cellW, cellH
	case "kitty":
		return Kitty, cellW, cellH
	case "iterm2":
		return ITerm2, cellW, cellH
	case "sixel":
		return Sixel, cellW, cellH
	}
	// Multiplexers redraw text without knowing about the pictures on it.
	term := getenv("TERM")
	if getenv("TMUX") != "" || getenv("STY") != "" || getenv("ZELLIJ") != "" || strings.HasPrefix(term, "tmux") || strings.HasPrefix(term, "screen") {
		return None, cellW, cellH
	}
	name := term + " " + getenv("TERM_PROGRAM") + " " + getenv("LC_TERMINAL")
	if m := nameRe.FindStringSubmatch(reply); m != nil {
		name = m[1] // the terminal's own word wins over inherited variables
	}
	name = strings.ToLower(name)
	switch {
	case strings.Contains(name, "kitty"), strings.Contains(name, "ghostty"):
		return Kitty, cellW, cellH
	case strings.Contains(name, "iterm"), strings.Contains(name, "wezterm"):
		return ITerm2, cellW, cellH
	}
	if m := doneRe.FindStringSubmatch(reply); m != nil {
		for _, a := range strings.Split(m[1], ";")[1:] { // the first is the class
			if a == "4" {
				return Sixel, cellW, cellH
			}
		}
	}
	return None, cellW, cellH
}

type picture struct {
	key   string
	id    int
	first string // sent before the first strip
	sent  bool
	cols  int
	rows  []string
	size  int
}

// Screen writes frames to the terminal and holds the prepared pictures.
type Screen struct {
	Proto Protocol
	Log   func(format string, a ...any)

	Height func() int // rows of the window now; nil = as in the frame

	cellW, cellH int
	measure      func() (w, h int) // what the system says about the cell now
	seenW, seenH int               // what it said last

	out   io.Writer
	mu    sync.Mutex
	byKey map[string]*picture
	byID  map[int]*picture
	order []*picture // least recently used first
	size  int
	limit int
	last  int
	drop  string // tells the terminal to forget pictures

	// With a writer of its own (Start), Write only leaves work here.
	beside bool
	queue  []job
	wake   *sync.Cond // the queue or busy has changed
	busy   bool       // the terminal is being written to

	frame  int      // number of the newest frame
	next   Frame    // the newest frame
	scene  string   // of what is on the glass
	glass  []string // the rows on the glass, nil = unknown
	placed []Placement
	was    []glyph // kept to save work
}

func New(out io.Writer, p Protocol, cellW, cellH int) *Screen {
	if out == nil {
		out = io.Discard
	}
	s := &Screen{Proto: p, cellW: cellW, cellH: cellH, out: out, byKey: map[string]*picture{}, byID: map[int]*picture{}, limit: 64 << 20, last: 4000}
	s.wake = sync.NewCond(&s.mu)
	return s
}

// Forget drops the pictures whose key starts like this.
func (s *Screen) Forget(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range slices.Clone(s.order) {
		if strings.HasPrefix(p.key, prefix) {
			s.remove(p)
		}
	}
}

// Prepare turns im into strips that fill cols by rows cells. It takes time:
// call it away from the interface.
func (s *Screen) Prepare(key string, im image.Image, cols, rows int) error {
	return s.prepare(key, im, cols, rows, true)
}

// PrepareDrawn is Prepare for what was drawn with few colours. Without the fine
// pattern that a photo needs it is a third of the size.
func (s *Screen) PrepareDrawn(key string, im image.Image, cols, rows int) error {
	return s.prepare(key, im, cols, rows, false)
}

func (s *Screen) prepare(key string, im image.Image, cols, rows int, photo bool) error {
	if s.Proto == None || cols < 1 || rows < 1 || s.Ready(key) {
		return nil
	}
	cellW, cellH := s.Cell()
	w, h := cols*cellW, rows*cellH
	pic, ok := im.(*image.RGBA)
	if !ok || pic.Rect != image.Rect(0, 0, w, h) {
		pic = image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.BiLinear.Scale(pic, pic.Rect, im, im.Bounds(), xdraw.Src, nil)
	}
	s.mu.Lock()
	s.last++
	p := &picture{key: key, id: s.last, cols: cols}
	s.mu.Unlock()

	if s.Proto == Kitty {
		var b bytes.Buffer
		if err := kitty.EncodeGraphics(&b, pic, &kitty.Options{Action: kitty.TransmitAndPut, Transmission: kitty.Direct, Format: kitty.PNG, ID: p.id, Quite: 2, VirtualPlacement: true, Columns: cols, Rows: rows, Chunk: true}); err != nil {
			return err
		}
		p.first = b.String()
	}
	p.rows = make([]string, rows)
	var g errgroup.Group
	g.SetLimit(max(1, runtime.NumCPU()-1))
	for y := 0; y < rows; y++ {
		g.Go(func() error {
			strip := &image.RGBA{Pix: pic.Pix[y*cellH*pic.Stride:], Stride: pic.Stride, Rect: image.Rect(0, 0, w, cellH)}
			var row string
			switch s.Proto {
			case Kitty:
				// Placeholder characters: the terminal treats the picture as text.
				var b strings.Builder
				fmt.Fprintf(&b, "\x1b[0;38;2;%d;%d;%dm", p.id>>16&255, p.id>>8&255, p.id&255)
				for x := 0; x < cols; x++ {
					b.WriteRune(kitty.Placeholder)
					b.WriteRune(kitty.Diacritic(y))
					b.WriteRune(kitty.Diacritic(x))
				}
				b.WriteString("\x1b[0m")
				row = b.String()
			case ITerm2:
				var b bytes.Buffer
				if err := jpeg.Encode(&b, strip, &jpeg.Options{Quality: 92}); err != nil {
					return err
				}
				row = ansi.ITerm2(iterm2.File{Size: int64(b.Len()), Width: iterm2.Cells(cols), Height: iterm2.Cells(1), IgnoreAspectRatio: true, Inline: true, DoNotMoveCursor: true, Content: []byte(base64.StdEncoding.EncodeToString(b.Bytes()))})
			case Sixel:
				var b bytes.Buffer
				// A strip may end inside a band of six: the rest stays transparent,
				// or it would cover the top of the next row.
				enc := sixel.NewEncoder(&b)
				enc.Transparent, enc.Dither = true, photo
				if !photo {
					enc.Colors = 32 // in each row of cells
				}
				if err := enc.Encode(strip); err != nil {
					return err
				}
				row = b.String()
			}
			p.rows[y] = row
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	p.size = len(p.first)
	for _, r := range p.rows {
		p.size += len(r)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byKey[key] != nil || cellW != s.cellW || cellH != s.cellH {
		return nil // prepared twice at the same time, or for another font size
	}
	s.byKey[key], s.byID[p.id] = p, p
	s.order = append(s.order, p)
	s.size += p.size
	for s.size > s.limit && len(s.order) > 1 {
		s.remove(s.order[0])
	}
	return nil
}

func (s *Screen) remove(p *picture) {
	s.order = slices.DeleteFunc(s.order, func(o *picture) bool { return o == p })
	s.size -= p.size
	delete(s.byKey, p.key)
	delete(s.byID, p.id)
	if s.Proto == Kitty {
		s.drop += ansi.KittyGraphics(nil, "a=d", "d=I", "i="+strconv.Itoa(p.id), "q=2")
	}
}

func (s *Screen) Ready(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byKey[key] != nil
}

// Tag marks where one row of a picture goes; x is its first column and pane
// the part of the screen that owns it. It is empty while the picture is not
// ready.
func (s *Screen) Tag(key string, row, x int, pane string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.byKey[key]
	if p == nil || row < 0 || row >= len(p.rows) {
		return ""
	}
	for i, o := range s.order { // now the most recently used
		if o == p {
			s.order = append(append(s.order[:i:i], s.order[i+1:]...), p)
			break
		}
	}
	return fmt.Sprintf("\x1b_Z%d;%d;%d;%s\x1b\\", p.id, row, x, pane)
}

const tagStart = "\x1b_Z"
