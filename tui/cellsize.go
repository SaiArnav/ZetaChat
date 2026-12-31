package tui

import (
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/charmbracelet/x/term"
)

// Cell pixel size, queried from the terminal (CSI 16 t / 14 t).
// Windows Terminal/ConPTY answers CSI 16 t with a FIXED 10x20
// (SixelParser::CellSizeForLevel) whatever the font/DPI, and lays
// Sixel images out on that 10x20 cell geometry. So 10x20 is both the
// default and the cap for image sizing: an image sized for a larger
// assumed cell occupies extra ConPTY cells and its cursor advance
// scrolls the screen (tall columns, repeated footer, crab-v4/v5).
var (
	cellPxMu         sync.Mutex
	cellPxW, cellPxH = 10, 20
	cellPxQueried    bool
)

func SetCellPixelSize(w, h int) bool {
	if w < 4 || w > 40 || h < 6 || h > 60 {
		return false
	}
	cellPxMu.Lock()
	cellPxW, cellPxH, cellPxQueried = w, h, true
	cellPxMu.Unlock()
	return true
}

func CellPixelSize() (int, int, bool) {
	cellPxMu.Lock()
	defer cellPxMu.Unlock()
	return cellPxW, cellPxH, cellPxQueried
}

// bandPx is the pixel height of one text row's Sixel slice: the cell
// height capped at ConPTY's 20px and floored to a 6px Sixel band, so
// a slice never occupies more than one cell row on any terminal.
func bandPx() int {
	_, ch, _ := CellPixelSize()
	if ch > 20 {
		ch = 20
	}
	if b := ch / 6 * 6; b >= 6 {
		return b
	}
	return 6
}

// footprintPx is the pixel size of a w x h cell footprint, capped at
// ConPTY's 10x20 cell geometry (see above) so the image can never
// overflow its cells. Height is h whole row-bands.
func footprintPx(w, h int) (int, int) {
	cw, _, _ := CellPixelSize()
	if cw > 10 {
		cw = 10
	}
	return w * cw, h * bandPx()
}

var (
	cellSizeRe = regexp.MustCompile("\x1b\\[6;(\\d+);(\\d+)t")
	textAreaRe = regexp.MustCompile("\x1b\\[4;(\\d+);(\\d+)t")
)

// ParseCellSizeResponse extracts cell pixels from CSI 16 t
// (CSI 6;height;width t) or CSI 14 t text-area pixels divided by
// cols/rows. Returns ok=false when neither is present/sane.
func ParseCellSizeResponse(s string, cols, rows int) (int, int, bool) {
	if m := cellSizeRe.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[1])
		w, _ := strconv.Atoi(m[2])
		if w >= 4 && w <= 40 && h >= 6 && h <= 60 {
			return w, h, true
		}
	}
	if m := textAreaRe.FindStringSubmatch(s); m != nil && cols > 0 && rows > 0 {
		h, _ := strconv.Atoi(m[1])
		w, _ := strconv.Atoi(m[2])
		cw, ch := w/cols, h/rows
		if cw >= 4 && cw <= 40 && ch >= 6 && ch <= 60 {
			return cw, ch, true
		}
	}
	return 0, 0, false
}

// QueryCellPixelSize asks the terminal for its cell pixel size before
// Bubble Tea starts, with a short timeout. Safe no-op when stdin is
// not a terminal or the terminal does not answer.
func QueryCellPixelSize() (int, int, bool) {
	fd := os.Stdin.Fd()
	if !term.IsTerminal(fd) {
		return 0, 0, false
	}
	cols, rows, err := term.GetSize(fd)
	if err != nil || cols <= 0 || rows <= 0 {
		return 0, 0, false
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return 0, 0, false
	}
	defer term.Restore(fd, old)
	// CSI 16 t: cell size; CSI 14 t: text area size. Either answers.
	os.Stdout.WriteString("\x1b[16t\x1b[14t")
	ch := make(chan []byte, 4)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				ch <- cp
			}
			if err != nil {
				return
			}
		}
	}()
	var got []byte
	deadline := time.After(250 * time.Millisecond)
	for {
		select {
		case b := <-ch:
			got = append(got, b...)
			if w, h, ok := ParseCellSizeResponse(string(got), cols, rows); ok {
				SetCellPixelSize(w, h)
				return w, h, true
			}
		case <-deadline:
			return 0, 0, false
		}
	}
}
