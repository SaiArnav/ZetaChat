package tui

import (
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/charmbracelet/x/term"
)

// Real cell pixel size, queried from the terminal (CSI 16 t / 14 t).
// Sixel images are sized in pixels: assuming 12x24 when the font is
// smaller makes the image overflow its cell footprint, and Windows
// Terminal scrolls on every repaint (huge tall columns, repeated
// footer in crab-v4). Default stays 12x24 until a query answers.
var (
	cellPxMu       sync.Mutex
	cellPxW, cellPxH = 12, 24
	cellPxQueried  bool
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

// footprintPx is the exact pixel size of a w x h cell footprint.
// Height is floored to a multiple of 6: Sixel bands are 6px tall and
// the terminal advances by whole bands, so a partial band would
// overflow into the row below.
func footprintPx(w, h int) (int, int) {
	cw, ch, _ := CellPixelSize()
	py := h * ch / 6 * 6
	if py < 6 {
		py = 6
	}
	return w * cw, py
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
