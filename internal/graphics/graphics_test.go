package graphics

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-sixel"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestDetect(t *testing.T) {
	const wt = "\x1b[?61;4;6;7;14;21;22;23;24;28;32;42c"
	for name, c := range map[string]struct {
		env   func(string) string
		reply string
		want  Protocol
		w, h  int
	}{
		"windows terminal 1.22": {env("WT_SESSION", "x"), "\x1b[6;20;10t" + wt, Sixel, 10, 20},
		"old windows terminal":  {env("WT_SESSION", "x"), "\x1b[?61;6;7;22c", None, 10, 20},
		"kitty":                 {env("TERM", "xterm-kitty"), "\x1bP>|kitty(0.40.0)\x1b\\\x1b[6;34;17t\x1b[?62;52;c", Kitty, 17, 34},
		"ghostty over ssh":      {env("TERM", "xterm-256color"), "\x1bP>|ghostty 1.1.0\x1b\\\x1b[?62;22c", Kitty, 10, 20},
		"iterm2":                {env("TERM_PROGRAM", "iTerm.app"), "\x1bP>|iTerm2 3.5.0\x1b\\\x1b[?64;1;2;4c", ITerm2, 10, 20},
		"wezterm":               {env(), "\x1bP>|WezTerm 20240203\x1b\\\x1b[?65;4;6c", ITerm2, 10, 20},
		"foot":                  {env("TERM", "foot"), "\x1b[6;18;9t\x1b[?62;4;22c", Sixel, 9, 18},
		"tmux is unsafe":        {env("TMUX", "/tmp/x", "TERM", "tmux-256color"), "\x1b[?1;2;4c", None, 10, 20},
		"tmux behind ssh":       {env("TERM", "tmux-256color"), "\x1b[?1;2;4c", None, 10, 20},
		"screen":                {env("TERM", "screen"), wt, None, 10, 20},
		"zellij":                {env("ZELLIJ", "0"), wt, None, 10, 20},
		"silent":                {env(), "", None, 10, 20},
		"4 inside a number":     {env(), "\x1b[?64;14;24;42c", None, 10, 20},
		"class 4 is no sixel":   {env(), "\x1b[?4c", None, 10, 20},
		"asked for blocks":      {env("ZETACHAT_GRAPHICS", "blocks"), wt, None, 10, 20},
		"asked for sixel":       {env("ZETACHAT_GRAPHICS", "sixel"), "", Sixel, 10, 20},
		"silly size":            {env(), "\x1b[6;9999;0t" + wt, Sixel, 10, 20},
	} {
		p, w, h := Detect(c.env, c.reply)
		if p != c.want || w != c.w || h != c.h {
			t.Errorf("%s: %v %dx%d, want %v %dx%d", name, p, w, h, c.want, c.w, c.h)
		}
	}
}

func gradient(w, h int) image.Image {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 90, 255})
		}
	}
	return im
}

// draw shows rows as Bubble Tea would pass them on.
func draw(s *Screen, rows ...string) {
	_, _ = s.Write([]byte("\x1b[H" + s.Show(Frame{W: 80, H: len(rows), Scene: "x", Rows: rows}) + "\x1b[K\x1b[1;H"))
}

func TestSixelStripsAreOneRowHighAndRightColours(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Sixel, 10, 20)
	if err := s.Prepare("p", gradient(400, 300), 30, 12); err != nil {
		t.Fatal(err)
	}
	draw(s, "abc"+s.Tag("p", 5, 2, "p"))
	_, seq, ok := strings.Cut(out.String(), "abc\x1b[1;3H")
	seq, _, end := strings.Cut(seq, "\x1b\\")
	if !ok || !end || !strings.HasPrefix(seq, "\x1bP") {
		t.Fatalf("%.60q", out.String())
	}
	seq += "\x1b\\"
	var im image.Image
	err := sixel.NewDecoder(strings.NewReader(seq)).Decode(&im)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seq[:40], "\"1;1;300;20") {
		t.Fatalf("size %.40q", seq)
	}
	r, g, b, _ := im.At(150, 10).RGBA() // middle column of row 5 of 12
	near := func(v uint32, want int) bool { d := int(v>>8) - want; return d > -12 && d < 12 }
	if !near(r, 127) || !near(g, 117) || !near(b, 90) {
		t.Fatalf("colour %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestKittyIsSentOnceThenPlacedAsText(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Kitty, 10, 20)
	_ = s.Prepare("p", gradient(100, 100), 4, 2)
	draw(s, s.Tag("p", 0, 0, "p"), s.Tag("p", 1, 0, "p"))
	if n := strings.Count(out.String(), "U=1"); n != 1 {
		t.Fatalf("sent %d times", n)
	}
	if n := strings.Count(out.String(), "\U0010EEEE"); n != 8 {
		t.Fatalf("%d cells", n)
	}
	out.Reset()
	draw(s, "text", s.Tag("p", 0, 0, "p"))
	if strings.Contains(out.String(), "\x1b_G") || strings.Count(out.String(), "\U0010EEEE") != 4 {
		t.Fatalf("%q", out.String())
	}
}

func TestITermStrip(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, ITerm2, 10, 20)
	_ = s.Prepare("p", gradient(100, 100), 4, 2)
	draw(s, s.Tag("p", 1, 7, "p"))
	for _, want := range []string{"\x1b[1;8H\x1b]1337;File=", "width=4", "height=1", "inline=1", "preserveAspectRatio=0"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %.120q", want, out.String())
		}
	}
}

func TestWriterPassesOtherBytesOn(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Sixel, 10, 20)
	in := "\x1b[?1049h\x1b[2J"
	n, err := s.Write([]byte(in))
	if err != nil || n != len(in) || out.String() != in {
		t.Fatalf("n=%d err=%v %q", n, err, out.String())
	}
}

func TestUnknownTagsAreLeftOut(t *testing.T) {
	var out bytes.Buffer
	draw(New(&out, Sixel, 10, 20), "hi\x1b_Z99;0;0;p\x1b\\")
	if strings.Contains(out.String(), "_Z") || !strings.Contains(out.String(), "hi") {
		t.Fatalf("%q", out.String())
	}
}

// Bubble Tea measures and cuts lines: the mark must have no width and survive.
func TestMarkSurvivesTruncation(t *testing.T) {
	m := New(&bytes.Buffer{}, Sixel, 10, 20).Show(Frame{Rows: []string{"x"}})
	if ansi.StringWidth(m) != 0 || ansi.Truncate(m, 10, "") != m {
		t.Fatalf("%q", ansi.Truncate(m, 10, ""))
	}
}

// Line feeds and wrapping are what scrolls a screen.
func TestFramesCannotScroll(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, None, 10, 20)
	draw(s, "one", "two")
	if strings.ContainsAny(out.String(), "\n\r") || !strings.Contains(out.String(), "\x1b[?7l") {
		t.Fatalf("%q", out.String())
	}
	out.Reset()
	draw(s, "one", "2")
	if got := out.String(); !strings.Contains(got, "\x1b[2;1H2") {
		t.Fatalf("%q", got)
	}
	out.Reset()
	draw(s, "one", "2")
	if out.Len() > 0 {
		t.Fatalf("nothing changed, but: %q", out.String())
	}
}

func TestLogSaysWhatIsPutAndCleared(t *testing.T) {
	var log strings.Builder
	s := New(&bytes.Buffer{}, Sixel, 10, 20)
	s.Log = func(f string, a ...any) { fmt.Fprintf(&log, f+"\n", a...) }
	_ = s.Prepare("p", gradient(100, 100), 4, 2)
	draw(s, "a", s.Tag("p", 0, 3, "list"), s.Tag("p", 1, 3, "list"))
	draw(s, "a", "b", "c")
	for _, want := range []string{"frame 1 80x3", "sixel: 1 on the glass; put [#4001:list@3,1+4x2]", "frame 2", "0 on the glass; put []; cleared [#4001:list@3,1+4x2]"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("no %q in\n%s", want, log.String())
		}
	}
}

func TestAnotherFontSizeMakesPicturesAnew(t *testing.T) {
	s := New(&bytes.Buffer{}, Sixel, 10, 20)
	w, h := 10, 20
	s.seenW, s.seenH, s.measure = w, h, func() (int, int) { return w, h }
	_ = s.Prepare("p", gradient(100, 100), 4, 2)
	if s.Resized() || !s.Ready("p") {
		t.Fatal("nothing has changed")
	}
	w, h = 14, 28
	if !s.Resized() || s.Ready("p") {
		t.Fatal("pictures of the old size are kept")
	}
	if cw, ch := s.Cell(); cw != 14 || ch != 28 {
		t.Fatal(cw, ch)
	}
}

func TestOldPicturesAreForgotten(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Kitty, 10, 20)
	for _, k := range []string{"a", "b", "c", "d"} {
		_ = s.Prepare(k, gradient(100, 100), 4, 2)
		draw(s, s.Tag(k, 0, 0, "p"))
		s.limit = s.size * 5 / 2 / len(s.order) // room for two
	}
	if s.Ready("a") || !s.Ready("d") || s.Tag("a", 0, 0, "p") != "" {
		t.Fatal("the oldest is still there, or the newest is not")
	}
	if !strings.Contains(out.String(), "a=d") {
		t.Fatal("the terminal was not told to forget it")
	}
}
