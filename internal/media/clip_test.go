package media

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func put(t testing.TB, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// A square goes from left to right; how far is it?
func where(im *image.RGBA) int {
	n, sum := 0, 0
	for y := range im.Rect.Dy() {
		for x := range im.Rect.Dx() {
			if c := im.RGBAAt(x, y); c.A > 128 && c.R > 150 && c.B < 100 {
				n++
				sum += x
			}
		}
	}
	if n == 0 {
		return -1
	}
	return sum * 100 / n / im.Rect.Dx()
}

func goesRight(t *testing.T, c *Clip, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Frames) < 4 {
		t.Fatalf("only %d frames", len(c.Frames))
	}
	last := -1
	for i, f := range c.Frames {
		x := where(f)
		if x < last || x < 0 {
			t.Fatalf("frame %d: the square is at %d after %d", i, x, last)
		}
		last = x
	}
	if a := where(c.Frames[0]); last-a < 30 {
		t.Fatalf("the square went only from %d to %d", a, last)
	}
}

const movingSquare = `{"v":"5","fr":60,"ip":0,"op":120,"w":512,"h":512,"layers":[{"ty":4,"ind":1,"ip":0,"op":120,"st":0,
"ks":{"o":{"a":0,"k":100},"r":{"a":0,"k":0},"a":{"a":0,"k":[0,0,0]},"s":{"a":0,"k":[100,100,100]},
"p":{"a":1,"k":[{"t":0,"s":[100,256,0],"i":{"x":0.8,"y":1},"o":{"x":0.2,"y":0}},{"t":119,"s":[400,256,0]}]}},
"shapes":[{"ty":"gr","it":[{"ty":"rc","p":{"a":0,"k":[0,0]},"s":{"a":0,"k":[120,120]},"r":{"a":0,"k":10}},
{"ty":"fl","c":{"a":0,"k":[1,0.2,0.1,1]},"o":{"a":0,"k":100}},
{"ty":"tr","p":{"a":0,"k":[0,0]},"a":{"a":0,"k":[0,0]},"s":{"a":0,"k":[100,100]},"r":{"a":0,"k":0},"o":{"a":0,"k":100}}]}]}]}`

func TestLottieMoves(t *testing.T) {
	c, err := ReadClip(put(t, "a.json", []byte(movingSquare)), 128, 24)
	goesRight(t, c, err)
	var z bytes.Buffer
	g := gzip.NewWriter(&z)
	_, _ = g.Write([]byte(movingSquare))
	g.Close()
	c, err = ReadClip(put(t, "a.tgs", z.Bytes()), 128, 24)
	goesRight(t, c, err)
	z.Reset()
	w := zip.NewWriter(&z)
	f, _ := w.Create("animation/animation.json")
	_, _ = f.Write([]byte(movingSquare))
	w.Close()
	c, err = ReadClip(put(t, "a.was", z.Bytes()), 128, 24)
	goesRight(t, c, err)
	if d := time.Duration(len(c.Frames)) * c.Step; d < 1900*time.Millisecond || d > 2200*time.Millisecond {
		t.Errorf("2 s became %v", d)
	}
}

// Holes, strokes, trimmed paths, gradients, nested layers, mattes and masks.
func TestLottieShapes(t *testing.T) {
	tr := `{"ty":"tr","p":{"a":0,"k":[50,50]},"a":{"a":0,"k":[0,0]},"s":{"a":0,"k":[100,100]},"r":{"a":0,"k":0},"o":{"a":0,"k":100}}`
	el := `{"ty":"el","p":{"a":0,"k":[0,0]},"s":{"a":0,"k":[80,80]}}`
	red := `{"ty":"fl","c":{"a":0,"k":[1,0,0,1]},"o":{"a":0,"k":100}}`
	ks := `"ks":{"o":{"k":100},"r":{"k":0},"p":{"k":[0,0,0]},"a":{"k":[0,0,0]},"s":{"k":[100,100,100]}}`
	layer := func(more, shapes string) string {
		return `{"ty":4,"ip":0,"op":60,"st":0,` + ks + more + `,"shapes":[{"ty":"gr","it":[` + shapes + `,` + tr + `]}]}`
	}
	file := func(layers string) string {
		return `{"fr":30,"ip":0,"op":60,"w":100,"h":100,"assets":[{"id":"x","layers":[` + layer("", el+","+red) + `]}],"layers":[` + layers + `]}`
	}
	left := `{"ty":"sh","ks":{"a":0,"k":{"c":true,"v":[[-50,-50],[0,-50],[0,50],[-50,50]],"i":[[0,0],[0,0],[0,0],[0,0]],"o":[[0,0],[0,0],[0,0],[0,0]]}}}`
	for name, c := range map[string]struct {
		layers        string
		mid, out, top bool // the middle, left of it, above it
	}{
		"fill":     {layer("", el+","+red), true, true, true},
		"stroke":   {layer("", el+`,{"ty":"st","c":{"k":[1,0,0]},"o":{"k":100},"w":{"k":30}}`), false, true, true},
		"trimmed":  {layer("", el+`,{"ty":"tm","s":{"k":50},"e":{"k":100},"o":{"k":0},"m":1},{"ty":"st","c":{"k":[1,0,0]},"o":{"k":100},"w":{"k":30}}`), false, true, true},
		"gradient": {layer("", el+`,{"ty":"gf","o":{"k":100},"t":1,"s":{"k":[-40,0]},"e":{"k":[40,0]},"g":{"p":2,"k":{"k":[0,1,0,0,1,1,0,0]}}}`), true, true, true},
		"nested":   {`{"ty":0,"refId":"x","ip":0,"op":60,"st":0,` + ks + `}`, true, true, true},
		"matte":    {layer(`,"td":1`, left+","+red) + "," + layer(`,"tt":2`, el+","+red), true, false, true},
		"hidden":   {layer(`,"hd":true`, el+","+red), false, false, false},
	} {
		clip, err := ReadClip(put(t, "a.json", []byte(file(c.layers))), 100, 24)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		on := func(x, y int) bool { q := clip.Frames[0].RGBAAt(x, y); return q.A > 200 && q.R > 200 }
		if on(53, 50) != c.mid || on(15, 50) != c.out || on(53, 14) != c.top {
			t.Errorf("%s: middle %v, left %v, top %v", name, on(53, 50), on(15, 50), on(53, 14))
		}
	}
}

func squareGIF(n int) []byte {
	pal := color.Palette{color.RGBA{}, color.RGBA{255, 40, 20, 255}}
	g := &gif.GIF{}
	for i := range n {
		im := image.NewPaletted(image.Rect(0, 0, 100, 40), pal)
		for y := 10; y < 30; y++ {
			for x := range 20 {
				im.SetColorIndex(x+i*80/n, y, 1)
			}
		}
		g.Image, g.Delay, g.Disposal = append(g.Image, im), append(g.Delay, 15), append(g.Disposal, gif.DisposalBackground)
	}
	var b bytes.Buffer
	_ = gif.EncodeAll(&b, g)
	return b.Bytes()
}

func TestGIFMoves(t *testing.T) {
	c, err := ReadClip(put(t, "a.gif", squareGIF(10)), 100, 24)
	goesRight(t, c, err)
	if _, err := ReadClip(put(t, "a.gif", squareGIF(1)), 100, 24); !errors.Is(err, ErrStill) {
		t.Errorf("one picture: %v", err)
	}
}

// Files that another program made. WebM needs ffmpeg in ZetaChat too.
func TestFilesOfOthersMove(t *testing.T) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg here")
	}
	from := put(t, "in.gif", squareGIF(12))
	for name, args := range map[string][]string{
		"a.webp": {"-c:v", "libwebp_anim", "-lossless", "1"},
		"b.webp": {"-c:v", "libwebp_anim", "-q:v", "90"},
		"a.png":  {"-f", "apng", "-plays", "0"},
		"a.webm": {"-c:v", "libvpx-vp9", "-pix_fmt", "yuva420p"},
		"a.mp4":  {"-c:v", "libx264", "-pix_fmt", "yuv420p"},
	} {
		out := filepath.Join(t.TempDir(), name)
		if b, err := exec.Command(bin, append(append([]string{"-v", "error", "-i", from}, args...), out)...).CombinedOutput(); err != nil {
			t.Logf("%s is not tested: %s", name, b)
			continue
		}
		c, err := ReadClip(out, 100, 24)
		t.Run(name, func(t *testing.T) { goesRight(t, c, err) })
	}
}

func FuzzClip(f *testing.F) {
	f.Add([]byte(movingSquare))
	f.Add(squareGIF(3))
	if b, err := os.ReadFile("testdata/sticker.webp"); err == nil {
		f.Add(b)
	}
	f.Add([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x1afcTL"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 4 && b[0] == 0x1a || len(b) > 12 && string(b[4:8]) == "ftyp" {
			return // that is for ffmpeg
		}
		p := filepath.Join(t.TempDir(), "x")
		_ = os.WriteFile(p, b, 0o600)
		c, err := ReadClip(p, 32, 4)
		if err == nil && (len(c.Frames) == 0 || len(c.Frames) > 4 || c.Step <= 0) {
			t.Fatalf("%d frames of %v", len(c.Frames), c.Step)
		}
	})
}

// bits writes numbers as WebP does, the lowest bit first.
type bits struct {
	b []byte
	n int
}

func (w *bits) put(v, n int) {
	for i := range n {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.n/8] |= byte(v>>i&1) << (w.n % 8)
		w.n++
	}
}

func webpChunk(kind string, body []byte) []byte {
	b := append([]byte(kind), byte(len(body)), byte(len(body)>>8), byte(len(body)>>16), 0)
	b = append(b, body...)
	return append(b, make([]byte, len(body)%2)...)
}

// oneColour is a WebP picture of any size in a few bytes.
func oneColour(w, h int) []byte {
	var z bits
	z.put(0x2f, 8)
	z.put(w-1, 14)
	z.put(h-1, 14)
	z.put(0, 1+3+1+1+1) // no transparency, version, transforms, cache, groups
	for range 5 {
		z.put(1, 1) // a code with one letter
		z.put(0, 1)
		z.put(0, 1)
		z.put(1, 1)
	}
	return webpChunk("VP8L", z.b)
}

func stormWebP(page, side, n int) []byte {
	u24 := func(v int) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16)} }
	out := webpChunk("VP8X", slices.Concat([]byte{2, 0, 0, 0}, u24(page-1), u24(page-1)))
	for range n {
		out = append(out, webpChunk("ANMF", slices.Concat(u24(0), u24(0), u24(side-1), u24(side-1), u24(100), []byte{0}, oneColour(side, side)))...)
	}
	return slices.Concat([]byte("RIFF"), []byte{byte(len(out) + 4), byte((len(out) + 4) >> 8), byte((len(out) + 4) >> 16), 0}, []byte("WEBP"), out)
}

// A few KB from a stranger must not keep the computer busy.
func TestSmallFilesCannotCostMuch(t *testing.T) {
	if c, err := ReadClip(put(t, "ok.webp", stormWebP(40, 40, 6)), 40, 32); err != nil || len(c.Frames) < 2 {
		t.Fatalf("the test's own WebP is wrong: %v", err)
	}
	deep := `{"w":9,"h":9,"fr":30,"ip":0,"op":60,"layers":[{"ty":4,"op":60,"shapes":[` + strings.Repeat(`{"ty":"gr","it":[`, 3000) + strings.Repeat("0,", 1<<20) + "0" + strings.Repeat("]}", 3000) + `]}]}`
	wide := `{"w":9,"h":9,"fr":30,"ip":0,"op":60,"layers":[{"ty":4,"op":60,"shapes":[` + strings.Repeat(`{"ty":"gr","it":[`, 11) + strings.Repeat(`{"ty":"fl"},`, maxLottie/12-100) + `{"ty":"fl"}` + strings.Repeat("]}", 11) + `]}]}`
	for name, b := range map[string][]byte{"big.webp": stormWebP(40, 6000, 900), "deep.json": []byte(deep), "wide.json": []byte(wide)} {
		begin := time.Now()
		_, _ = ReadClip(put(t, name, b), 100, 32)
		if d := time.Since(begin); d > 20*time.Second {
			t.Errorf("%s: %d KB took %v", name, len(b)>>10, d)
		} else {
			t.Logf("%s: %d KB took %v", name, len(b)>>10, d)
		}
	}
}
