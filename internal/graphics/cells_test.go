package graphics

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"
)

// frames shows one frame after the other and returns what the last one cost.
func lastFrame(t *testing.T, s *Screen, out *bytes.Buffer, rows ...string) string {
	t.Helper()
	for _, r := range rows {
		out.Reset()
		mark := s.Show(Frame{W: 20, H: 1, Scene: "x", Rows: []string{r}})
		if _, err := s.Write([]byte(mark)); err != nil {
			t.Fatal(err)
		}
	}
	return out.String()
}

const red, blue = "\x1b[0;38;2;255;0;0m", "\x1b[0;38;2;0;0;255m"

func TestOnlyChangedCellsAreSent(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, None, 10, 20)
	got := lastFrame(t, s, &out, "", red+"abcdefghijklmnopqrst\x1b[0m", red+"abcdefXhijklmnopqrst\x1b[0m")
	if !strings.Contains(got, "\x1b[1;7H"+red+"X") || strings.ContainsAny(got[strings.Index(got, "X"):], "abcfgnpqrst") {
		t.Fatalf("%q", got)
	}
	// the same letters in another colour are a change too
	got = lastFrame(t, s, &out, red+"abcdefXh"+blue+"ijklmnopqrst\x1b[0m")
	if !strings.Contains(got, "\x1b[1;9H"+blue+"ijkl") || strings.Contains(got, "ab") {
		t.Fatalf("%q", got)
	}
}

// Characters of doubtful width: when one of them changes the row is drawn whole.
func TestDoubtfulCharactersDrawTheRow(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, None, 10, 20)
	a := red + "ab  \x1b[3G😀\x1b[5Gcdef\x1b[0m"
	got := lastFrame(t, s, &out, "", a, strings.Replace(a, "cdef", "cdeX", 1))
	if strings.Contains(got, "😀") || !strings.Contains(got, "\x1b[1;8H") {
		t.Fatalf("beside it: %q", got)
	}
	// one that is wide although its number is low
	plain := red + "abxycdef\x1b[0m"
	if got = lastFrame(t, s, &out, plain, red+"ab  \x1b[3G⏰\x1b[5Gcdef\x1b[0m"); !strings.Contains(got, "\x1b[2K") {
		t.Fatalf("a clock: %q", got)
	}
	if got = lastFrame(t, s, &out, a, strings.Replace(a, "😀", "😅", 1)); !strings.Contains(got, "\x1b[2K") {
		t.Fatalf("itself: %q", got)
	}
}

// Two frames of a figure that share a strip: only the other strip is sent.
func TestEqualStripsStay(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Sixel, 10, 20)
	pic := func(key string, low color.RGBA) {
		im := image.NewRGBA(image.Rect(0, 0, 40, 40))
		for i := range 40 * 40 {
			c := color.RGBA{200, 0, 0, 255}
			if i >= 800 {
				c = low
			}
			im.SetRGBA(i%40, i/40, c)
		}
		if err := s.Prepare(key, im, 4, 2); err != nil {
			t.Fatal(err)
		}
	}
	pic("one", color.RGBA{0, 200, 0, 255})
	pic("two", color.RGBA{0, 0, 200, 255})
	show := func(key string) string {
		out.Reset()
		mark := s.Show(Frame{W: 20, H: 3, Scene: "x", Rows: []string{red + "top\x1b[0m", Seg(0) + "....  " + s.Tag(key, 0, 0, "p"), Seg(0) + "....  " + s.Tag(key, 1, 0, "p")}})
		_, _ = s.Write([]byte(mark))
		return out.String()
	}
	show("one")
	if got := show("two"); strings.Count(got, "\x1bP") != 1 {
		t.Fatalf("%d strips sent", strings.Count(got, "\x1bP"))
	}
}
