package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func riffChunk(id string, body []byte) []byte {
	b := append([]byte(id), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	b = append(b, body...)
	if len(body)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func u24(n int) []byte { return []byte{byte(n), byte(n >> 8), byte(n >> 16)} }

// movingWebP puts the picture of a still WebP at x, y of a 512 by 512 one.
func movingWebP(still []byte, x, y, w, h int) []byte {
	body := still[12:]
	if string(body[:4]) == "VP8X" {
		body = body[18:]
	}
	frame := bytes.Join([][]byte{u24(x / 2), u24(y / 2), u24(w - 1), u24(h - 1), u24(40), {0}, body}, nil)
	all := append([]byte("WEBP"), riffChunk("VP8X", bytes.Join([][]byte{{0x12, 0, 0, 0}, u24(511), u24(511)}, nil))...)
	all = append(all, riffChunk("ANIM", make([]byte, 6))...)
	all = append(all, riffChunk("ANMF", frame)...)
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(all)))...), all...)
}

// Go's decoder refuses moving WebP files, which most WhatsApp stickers are.
func TestMovingStickerShowsAPicture(t *testing.T) {
	still, err := os.ReadFile("testdata/sticker.webp")
	if err != nil {
		t.Fatal(err)
	}
	want, err := Decode("testdata/sticker.webp")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "a.webp")
	b := movingWebP(still, 0, 0, 512, 512)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	im, err := Decode(p)
	if err != nil {
		t.Fatal(err)
	}
	if im.Bounds() != image.Rect(0, 0, 512, 512) {
		t.Fatal(im.Bounds())
	}
	for _, at := range []image.Point{{0, 0}, {256, 256}, {100, 300}} {
		r, g, bl, a := im.At(at.X, at.Y).RGBA()
		r2, g2, b2, a2 := want.At(at.X, at.Y).RGBA()
		near := func(a, b uint32) bool { return a>>8 <= b>>8+1 && b>>8 <= a>>8+1 }
		if !near(r, r2) || !near(g, g2) || !near(bl, b2) || !near(a, a2) {
			t.Errorf("%v: %x %x %x %x, want %x %x %x %x", at, r, g, bl, a, r2, g2, b2, a2)
		}
	}
	for n := range len(b) / 97 { // broken files end in an error, not in a crash
		_ = os.WriteFile(p, b[:n*97], 0o600)
		_, _ = Decode(p)
	}
}
