package graphics

import (
	"bytes"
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

func TestSixelStripsAreOneRowHighAndRightColours(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Sixel, 10, 20)
	if err := s.Prepare("p", gradient(400, 300), 30, 12); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("abc" + s.Tag("p", 5, 2))); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	pre := "abc\x1b7\x1b[3G"
	if !strings.HasPrefix(got, pre+"\x1bP") || !strings.HasSuffix(got, "\x1b\\\x1b8") {
		t.Fatalf("%.60q", got)
	}
	seq := strings.TrimSuffix(strings.TrimPrefix(got, "abc\x1b7\x1b[3G"), "\x1b8")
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
	_, _ = s.Write([]byte(s.Tag("p", 0, 0) + "\n" + s.Tag("p", 1, 0)))
	if n := strings.Count(out.String(), "U=1"); n != 1 {
		t.Fatalf("sent %d times", n)
	}
	if n := strings.Count(out.String(), "\U0010EEEE"); n != 8 {
		t.Fatalf("%d cells", n)
	}
	out.Reset()
	_, _ = s.Write([]byte(s.Tag("p", 1, 0)))
	if strings.Contains(out.String(), "\x1b_G") || strings.Count(out.String(), "\U0010EEEE") != 4 {
		t.Fatalf("%q", out.String())
	}
}

func TestITermStrip(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, ITerm2, 10, 20)
	_ = s.Prepare("p", gradient(100, 100), 4, 2)
	_, _ = s.Write([]byte(s.Tag("p", 1, 7)))
	for _, want := range []string{"\x1b[8G\x1b]1337;File=", "width=4", "height=1", "inline=1", "preserveAspectRatio=0"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %.120q", want, out.String())
		}
	}
}

func TestWriterKeepsOtherBytesAndDropsUnknownTags(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Sixel, 10, 20)
	in := "\x1b[1mhi\x1b[0m \x1b_Z99;0;0\x1b\\there"
	n, err := s.Write([]byte(in))
	if err != nil || n != len(in) {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if out.String() != "\x1b[1mhi\x1b[0m there" {
		t.Fatalf("%q", out.String())
	}
}

// Bubble Tea measures and cuts lines: a tag must have no width and survive.
func TestTagSurvivesTruncation(t *testing.T) {
	s := New(&bytes.Buffer{}, Sixel, 10, 20)
	_ = s.Prepare("p", gradient(20, 20), 2, 2)
	line := "0123456789" + s.Tag("p", 1, 0)
	if ansi.StringWidth(line) != 10 || ansi.Truncate(line, 10, "") != line {
		t.Fatalf("%q", ansi.Truncate(line, 10, ""))
	}
}

func TestOldPicturesAreForgotten(t *testing.T) {
	var out bytes.Buffer
	s := New(&out, Kitty, 10, 20)
	for _, k := range []string{"a", "b", "c", "d"} {
		_ = s.Prepare(k, gradient(100, 100), 4, 2)
		_, _ = s.Write([]byte(s.Tag(k, 0, 0)))
		s.limit = s.size * 5 / 2 / len(s.order) // room for two
	}
	if s.Ready("a") || !s.Ready("d") || s.Tag("a", 0, 0) != "" {
		t.Fatal("the oldest is still there, or the newest is not")
	}
	if !strings.Contains(out.String(), "a=d") {
		t.Fatal("the terminal was not told to forget it")
	}
}
