package tui

import (
	"strings"
	"testing"

	"github.com/muesli/termenv"
)

func rows(c *Canvas) []string {
	out := make([]string, c.H)
	for y := range out {
		var b strings.Builder
		for x := 0; x < c.W; x++ {
			b.WriteString(c.cells[y*c.W+x].s)
		}
		out[y] = b.String()
	}
	return out
}

func TestWideCharacterAtTheEdge(t *testing.T) {
	c := newCanvas(5, 1, rgb(0))
	c.text(0, 0, "abcd世", Style{})
	if got := rows(c)[0]; got != "abcd " {
		t.Fatalf("half a character is left: %q", got)
	}
	c.text(1, 0, "世", Style{})
	c.text(2, 0, "x", Style{})
	if got := rows(c)[0]; got != "a xd " {
		t.Fatalf("overdrawing the right half: %q", got)
	}
}

func TestTextCannotControlTheTerminal(t *testing.T) {
	c := newCanvas(20, 1, rgb(0))
	c.text(0, 0, "\x1b[31mhi\x07\u202egnp", Style{})
	if got := strings.TrimSpace(rows(c)[0]); got != "[31mhignp" {
		t.Fatalf("got %q", got)
	}
	if out := c.encode(termenv.Ascii); strings.Contains(out, "\x1b[31m") || strings.Contains(out, "\x07") {
		t.Fatalf("control characters reach the terminal: %q", out)
	}
}

func TestTopmostZoneWins(t *testing.T) {
	c := newCanvas(10, 2, rgb(0))
	c.zone(Rect{0, 0, 10, 2}, "below", 1)
	c.zone(Rect{2, 0, 3, 1}, "above", 2)
	if z, _ := c.hit(3, 0); z.ID != "above" {
		t.Fatalf("hit %q", z.ID)
	}
	if z, _ := c.hit(9, 1); z.ID != "below" {
		t.Fatalf("hit %q", z.ID)
	}
	if _, ok := c.hit(10, 0); ok {
		t.Fatal("hit outside")
	}
}

func TestFewerColours(t *testing.T) {
	c := newCanvas(3, 1, rgb(0x123456))
	c.text(0, 0, "x", fg(rgb(0xff8800)))
	if out := c.encode(termenv.ANSI256); strings.Contains(out, "38;2") || !strings.Contains(out, "38;5") {
		t.Fatalf("256 colours: %q", out)
	}
	if out := c.encode(termenv.Ascii); strings.Contains(out, "38;") || strings.Contains(out, "48;") {
		t.Fatalf("no colours: %q", out)
	}
}

func TestWrapKeepsWordsAndSplitsLongOnes(t *testing.T) {
	got := wrap("one two three\nabcdefghijkl", 8)
	want := []string{"one two", "three", "abcdefgh", "ijkl"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}
