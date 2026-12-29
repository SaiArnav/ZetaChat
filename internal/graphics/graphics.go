// Package graphics shows real pictures in terminals that can.
//
// A picture is cut into strips of one text row. A line of a frame carries a
// tag for each strip on it, and Screen, which sits between Bubble Tea and the
// terminal, turns tags into pictures. So a strip is sent only when its line is
// drawn again, and drawing other text on the line wipes it: nothing is left
// behind after scrolling, resizing or changing the screen.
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
	rows  []string
	size  int
}

// Screen writes frames to the terminal and holds the prepared pictures.
type Screen struct {
	Proto        Protocol
	CellW, CellH int

	out   io.Writer
	mu    sync.Mutex
	byKey map[string]*picture
	byID  map[int]*picture
	order []*picture // least recently used first
	size  int
	limit int
	last  int
	drop  string // tells the terminal to forget pictures
}

func New(out io.Writer, p Protocol, cellW, cellH int) *Screen {
	return &Screen{Proto: p, CellW: cellW, CellH: cellH, out: out, byKey: map[string]*picture{}, byID: map[int]*picture{}, limit: 64 << 20, last: 4000}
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
	if s.Proto == None || cols < 1 || rows < 1 || s.Ready(key) {
		return nil
	}
	w, h := cols*s.CellW, rows*s.CellH
	pic, ok := im.(*image.RGBA)
	if !ok || pic.Rect != image.Rect(0, 0, w, h) {
		pic = image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.BiLinear.Scale(pic, pic.Rect, im, im.Bounds(), xdraw.Src, nil)
	}
	s.mu.Lock()
	s.last++
	p := &picture{key: key, id: s.last}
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
			strip := &image.RGBA{Pix: pic.Pix[y*s.CellH*pic.Stride:], Stride: pic.Stride, Rect: image.Rect(0, 0, w, s.CellH)}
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
				enc.Transparent, enc.Dither = true, true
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
	if s.byKey[key] != nil {
		return nil // prepared twice at the same time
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

// Tag marks where one row of a picture goes; x is its first column. It is
// empty while the picture is not ready.
func (s *Screen) Tag(key string, row, x int) string {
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
	return fmt.Sprintf("\x1b_Z%d;%d;%d\x1b\\", p.id, row, x)
}

const tagStart = "\x1b_Z"

// Write passes a frame on, with each tag replaced by its strip.
func (s *Screen) Write(b []byte) (int, error) {
	s.mu.Lock()
	drop := s.drop
	if drop == "" && !bytes.Contains(b, []byte(tagStart)) {
		s.mu.Unlock()
		return s.out.Write(b)
	}
	s.drop = ""
	var out bytes.Buffer
	out.WriteString(drop)
	rest := b
	for {
		i := bytes.Index(rest, []byte(tagStart))
		if i < 0 {
			break
		}
		end := bytes.Index(rest[i:], []byte("\x1b\\"))
		if end < 0 {
			break
		}
		out.Write(rest[:i])
		var id, row, x int
		_, err := fmt.Sscanf(string(rest[i+len(tagStart):i+end]), "%d;%d;%d", &id, &row, &x)
		if p := s.byID[id]; err == nil && p != nil && row >= 0 && row < len(p.rows) {
			out.WriteString(p.first)
			p.first = ""
			fmt.Fprintf(&out, "\x1b7\x1b[%dG%s\x1b8", x+1, p.rows[row])
		}
		rest = rest[i+end+2:]
	}
	out.Write(rest)
	s.mu.Unlock()
	if _, err := s.out.Write(out.Bytes()); err != nil {
		return 0, err
	}
	return len(b), nil
}
