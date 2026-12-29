package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func write(t *testing.T, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func pngBytes(w, h int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range im.Pix {
		im.Pix[i] = byte(i)
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}

func box(typ string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	h := make([]byte, 8)
	binary.BigEndian.PutUint32(h, uint32(len(b)+8))
	copy(h[4:], typ)
	return append(h, b...)
}

func mp4Bytes(brand string) []byte {
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:], 1000)
	binary.BigEndian.PutUint32(mvhd[16:], 7500)
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[76:], 640<<16)
	binary.BigEndian.PutUint32(tkhd[80:], 360<<16)
	return append(box("ftyp", []byte(brand), []byte{0, 0, 2, 0}),
		append(box("mdat", make([]byte, 64)), box("moov", box("mvhd", mvhd), box("trak", box("tkhd", tkhd)))...)...)
}

func oggOpus(seconds int) []byte {
	page := func(granule uint64, body []byte) []byte {
		h := make([]byte, 27)
		copy(h, "OggS")
		binary.LittleEndian.PutUint64(h[6:], granule)
		h[26] = 1
		return append(append(h, byte(len(body))), body...)
	}
	return append(page(0, []byte("OpusHead\x01\x01")), page(uint64(48000*seconds), []byte("data"))...)
}

func TestInspectUsesContentNotName(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		kind core.AttachmentKind
		mime string
	}{
		{"holiday.png", pngBytes(8, 4), core.KindPhoto, "image/png"},
		{"no-extension", pngBytes(8, 4), core.KindPhoto, "image/png"},
		{"fake.jpg", []byte("just some text, not a picture"), core.KindFile, "text/plain; charset=utf-8"},
		{"clip.mp4", mp4Bytes("isom"), core.KindVideo, "video/mp4"},
		{"song.m4a", mp4Bytes("M4A "), core.KindAudio, "audio/mp4"},
		{"note.ogg", oggOpus(3), core.KindVoice, "audio/ogg; codecs=opus"},
		{"tune.mp3", append([]byte("ID3\x03"), make([]byte, 64)...), core.KindAudio, "audio/mpeg"},
		{"doc.pdf", []byte("%PDF-1.7 ..."), core.KindFile, "application/pdf"},
		{"empty.png", nil, core.KindFile, ""},
	} {
		in, err := Inspect(write(t, c.name, c.data))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if in.Kind != c.kind || (c.mime != "" && in.Mime != c.mime) {
			t.Errorf("%s: got %s %q, want %s %q", c.name, in.Kind, in.Mime, c.kind, c.mime)
		}
	}
}

func TestInspectDimensionsDurationThumb(t *testing.T) {
	in, _ := Inspect(write(t, "a.png", pngBytes(400, 200)))
	if in.Width != 400 || in.Height != 200 {
		t.Fatal(in.Width, in.Height)
	}
	th, err := jpeg.DecodeConfig(bytes.NewReader(in.Thumb))
	if err != nil || th.Width != 100 || th.Height != 50 {
		t.Fatal(th, err)
	}
	v, _ := Inspect(write(t, "v.mp4", mp4Bytes("isom")))
	if v.Width != 640 || v.Height != 360 || v.Duration != 7500*time.Millisecond {
		t.Fatalf("%+v", v)
	}
	o, _ := Inspect(write(t, "v.ogg", oggOpus(3)))
	if o.Duration != 3*time.Second {
		t.Fatal(o.Duration)
	}
}

func TestAnimatedGIFIsNotAPhoto(t *testing.T) {
	fr := func() *image.Paletted {
		return image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White})
	}
	enc := func(n int) []byte {
		g := &gif.GIF{}
		for i := 0; i < n; i++ {
			g.Image, g.Delay = append(g.Image, fr()), append(g.Delay, 5)
		}
		var b bytes.Buffer
		gif.EncodeAll(&b, g)
		return b.Bytes()
	}
	one, _ := Inspect(write(t, "a.gif", enc(1)))
	two, _ := Inspect(write(t, "a.gif", enc(2)))
	if one.Animated || !two.Animated {
		t.Fatal(one.Animated, two.Animated)
	}
}

func TestJPEGConversionFlattensAndBounds(t *testing.T) {
	b, w, h, err := JPEG(write(t, "big.png", pngBytes(3000, 1500)), 1600)
	if err != nil || w != 1600 || h != 800 {
		t.Fatal(w, h, err)
	}
	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(b)); err != nil || cfg.Width != 1600 {
		t.Fatal(cfg, err)
	}
}

func TestCleanPath(t *testing.T) {
	p := write(t, "my pic.png", pngBytes(2, 2))
	home, _ := os.UserHomeDir()
	in := []string{p, `"` + p + `"`, "'" + p + "'", "file://" + filepath.ToSlash(p), "  " + p + "  "}
	if runtime.GOOS == "windows" {
		in = append(in, "file:///"+filepath.ToSlash(p))
	} else { // there a backslash separates folders
		in = append(in, filepath.Dir(p)+`/my\ pic.png`)
	}
	for _, in := range in {
		if got := CleanPath(in); got != p {
			t.Errorf("CleanPath(%q) = %q", in, got)
		}
	}
	if CleanPath("hello there") != "" || CleanPath(filepath.Dir(p)) != "" || CleanPath("") != "" {
		t.Error("non-files must give an empty path")
	}
	_ = home
}

// Shrinking must average what it leaves out: thin lines that a quick resize
// skips over have to come out grey.
func TestScaleAverages(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 1600, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 1600; x++ {
			v := uint8(0)
			if x%16 >= 4 && x%16 < 12 {
				v = 255
			}
			im.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	out := Scale(im, 100, 10)
	for x := 2; x < 98; x++ {
		if v := out.RGBAAt(x, 5).R; v < 100 || v > 155 {
			t.Fatalf("pixel %d is %d, want about 127", x, v)
		}
	}
}

func TestStickersAreKnown(t *testing.T) {
	in, err := Inspect("testdata/sticker.webp")
	if err != nil || in.Kind != core.KindSticker || in.Animated || in.Width != 512 || in.Mime != "image/webp" {
		t.Fatalf("%+v %v", in, err)
	}
	head := make([]byte, 40)
	copy(head, "RIFF\x20\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\xff\x01\x00\xff\x01\x00")
	moving, large := filepath.Join(t.TempDir(), "a.webp"), filepath.Join(t.TempDir(), "b.webp")
	_ = os.WriteFile(moving, head, 0o600)
	if in, _ := Inspect(moving); in.Kind != core.KindSticker || !in.Animated {
		t.Fatalf("%+v", in)
	}
	head[25] = 4 // wider
	_ = os.WriteFile(large, head, 0o600)
	if in, _ := Inspect(large); in.Kind == core.KindSticker {
		t.Fatalf("%+v", in)
	}
}
