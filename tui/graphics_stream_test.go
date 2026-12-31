package tui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/muesli/termenv"
)

// The crab-v6 stream contract, from the crab-v4/v5 failure on
// Windows Terminal 1.25: whole-image Sixel overlays after the frame
// advance the cursor below the image and scroll the alt screen;
// DECSDM ?80 is unimplemented in WT. So: inline one-row bands only,
// never on the last row, no absolute cursor overlay, no ?80, frame
// line count == canvas rows, every band <= one cell row tall at
// ConPTY's fixed 10x20 geometry.
func TestGraphicsStreamNoScroll(t *testing.T) {
	t.Setenv("WT_SESSION", "stream-test")
	t.Setenv("ZETACHAT_RENDER", "sixel") // opt-in only; normal Windows rendering is cells
	defer SetCellPixelSize(10, 20)
	SetCellPixelSize(10, 20)
	for _, size := range [][2]int{{160, 45}, {120, 35}, {80, 24}} {
		a := newApp(t, size[0], size[1], allPlatforms...)
		a.m.goHome()
		c := a.m.draw()
		out := c.encode(termenv.TrueColor)
		if n := strings.Count(out, "\n"); n != c.H-1 {
			t.Fatalf("%v: %d newlines, want %d (frame lines == rows)", size, n, c.H-1)
		}
		for _, banned := range []string{"\x1b[?80", "\x1b7", "\x1b8"} {
			if strings.Contains(out, banned) {
				t.Fatalf("%v: banned sequence %q in stream", size, banned)
			}
		}
		// Simulate the terminal cursor: lines advance one row, a
		// sixel band advances one row, ESC[A moves back up. The
		// cursor must never reach/past the bottom (scroll).
		bandRe := regexp.MustCompile("\x1bP0;1;0q\"1;1;(\\d+);(\\d+)")
		lines := strings.Split(out, "\n")
		bands := 0
		for y, line := range lines {
			for _, m := range bandRe.FindAllStringSubmatch(line, -1) {
				bands++
				w, _ := strconv.Atoi(m[1])
				h, _ := strconv.Atoi(m[2])
				if h > 20 || h%6 != 0 {
					t.Fatalf("%v row %d: band %dx%d taller than one ConPTY cell row", size, y, w, h)
				}
				if y >= c.H-1 {
					t.Fatalf("%v: band on last row %d would scroll", size, y)
				}
			}
			if got, want := strings.Count(line, "\x1bP"), strings.Count(line, "\x1b[A"); got != want {
				t.Fatalf("%v row %d: %d bands but %d cursor-up restores", size, y, got, want)
			}
		}
		if bands == 0 {
			t.Fatalf("%v: no sixel bands emitted", size)
		}
		// Pet footprint: auto crab is 7x3 in chat, 8x4 on home.
		for _, g := range c.graphics {
			if g.rect.W == 10 && g.rect.H == 5 {
				t.Fatalf("%v: home crab still old 10x5 footprint", size)
			}
		}
		t.Logf("%v: %d bands, frame %d bytes, lines %d", size, bands, len(out), len(lines))
	}
}
