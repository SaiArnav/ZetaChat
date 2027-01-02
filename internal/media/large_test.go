package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"golang.org/x/image/webp"

	"github.com/SaiArnav/ZetaChat/core"
)

// hugePNG claims a size; a bomb does not need to keep the promise.
func hugePNG(w, h int, depth, kind byte) []byte {
	b := []byte("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, body []byte) {
		b = binary.BigEndian.AppendUint32(b, uint32(len(body)))
		at := len(b)
		b = append(append(b, kind...), body...)
		b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[at:]))
	}
	hd := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(w)), uint32(h))
	chunk("IHDR", append(hd, depth, kind, 0, 0, 0))
	chunk("IDAT", []byte{0x78, 0x9c, 3, 0, 0, 0, 0, 1})
	chunk("IEND", nil)
	return b
}

// scanned repeats the last scan of a JPEG.
func scanned(t *testing.T, w, h, n int, progressive bool) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	d := b.Bytes()
	sos := bytes.Index(d, []byte("\xff\xda"))
	out := bytes.Clone(d[:sos])
	if progressive {
		out[bytes.Index(out, []byte("\xff\xc0"))+1] = 0xc2
	}
	for range n {
		out = append(out, d[sos:len(d)-2]...)
	}
	return append(out, 0xff, 0xd9)
}

func TestReceivedPicturesAreLimited(t *testing.T) {
	var g bytes.Buffer
	_ = gif.Encode(&g, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black}), nil)
	wide := g.Bytes()
	binary.LittleEndian.PutUint16(wide[6:], 9000)
	binary.LittleEndian.PutUint16(wide[8:], 9000)
	for name, b := range map[string][]byte{
		"pixels.png":  hugePNG(8000, 5001, 1, 0),  // over 40 megapixels
		"deep.png":    hugePNG(6000, 5000, 16, 6), // 30, of 8 bytes each
		"wide.gif":    wide,
		"scans.jpg":   scanned(t, 8, 8, 101, false),
		"gradual.jpg": scanned(t, 7000, 6000, 1, true),
	} {
		p := put(t, name, b)
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		before := m.TotalAlloc
		_, err := Decode(p)
		runtime.ReadMemStats(&m)
		if !errors.Is(err, ErrTooLarge) || m.TotalAlloc-before > 20<<20 {
			t.Errorf("%s: %v after %d MB", name, err, (m.TotalAlloc-before)>>20)
		}
		if in, err := InspectReceived(p); err != nil || in.Kind != core.KindPhoto || in.Thumb != nil {
			t.Errorf("%s is still a photo: %v %v", name, in.Kind, err)
		}
	}
	for name, b := range map[string][]byte{
		"scans.jpg": scanned(t, 8, 8, 1, false),
		"flat.jpg":  scanned(t, 7000, 5000, 1, false), // a camera of 35 megapixels
	} {
		if _, err := Decode(put(t, name, b)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A camera of 50 megapixels makes pictures that their owner can still send.
func TestOwnLargePicturesStillWork(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	p := put(t, "own.jpg", scanned(t, 8200, 6100, 1, false))
	if _, err := Decode(p); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if im, err := DecodeOwn(p); err != nil || im.Bounds().Dx() != 8200 {
		t.Fatal(err)
	}
	if in, err := Inspect(p); err != nil || in.Kind != core.KindPhoto || in.Thumb == nil {
		t.Fatalf("%v %v", in.Kind, err)
	}
	if _, w, _, err := JPEG(p, 100); err != nil || w != 100 {
		t.Fatal(err)
	}
}

func TestFrameLargerThanItSays(t *testing.T) {
	// A lossless WebP of 16384x16384 in a frame that claims 10x10.
	f := []byte("VP8L\x05\x00\x00\x00\x2f\xff\xff\xff\x0f\x00")
	if _, err := stillWebP(f, 10, 10); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}

func TestMovingPicturesAreLimited(t *testing.T) {
	b := hugePNG(7000, 6000, 8, 6)
	if _, err := pngClip(b, 100, 10); err == nil {
		t.Fatal("shown")
	}
	webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x57\x1b\x00\x6f\x17\x00")
	if _, err := webpClip(append(webp, make([]byte, 20)...), 100, 10); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if _, err := firstFrame(bytes.NewReader(append(webp, make([]byte, 20)...))); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}

// Found by FuzzPictures: a picture of 4 megapixels in 41 bytes. At the end
// of the file the library asked the disk again for every pixel.
func TestWebPThatEndsTooEarlyIsQuick(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.webp")
	b := []byte("RIFF\x1a\x00\x00\x00WEBPVP8L\r\x00\x00\x00/\a\x10\x11\x11\x88\x88\x18\x88")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, ok := quickly(f, "webp").(*os.File); ok {
		t.Error("reads from the disk, one piece for every pixel")
	}
	// Measured against the library alone on the same computer, which may be
	// slow: it is unpacked twice here. It was about 30 times as long before.
	began := time.Now()
	_, _ = webp.Decode(bytes.NewReader(b))
	once := time.Since(began)
	began = time.Now()
	_, _ = Decode(p)
	_, _ = Inspect(p)
	if d := time.Since(began); d > 8*once {
		t.Fatalf("took %v, the library alone %v", d, once)
	}
}
