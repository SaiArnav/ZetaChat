package media

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Strangers send pictures and stickers: whatever is in them, reading ends
// soon, with frames or an error, never with a crash.
func FuzzPictures(f *testing.F) {
	for _, dir := range []string{"testdata"} {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil && len(b) < 100<<10 {
				f.Add(b)
			}
		}
	}
	f.Add([]byte("GIF89a\x02\x00\x02\x00\x80\x00\x00\xff\x00\x00\x00\xff\x00,\x00\x00\x00\x00\x02\x00\x02\x00\x00\x02\x02\x84Q\x00;"))
	f.Add([]byte(`{"v":"5","fr":30,"ip":0,"op":60,"w":64,"h":64,"layers":[{"ty":4,"ip":0,"op":60,"st":0,"ks":{"o":{"a":0,"k":100},"p":{"a":1,"k":[{"t":0,"s":[0,0]},{"t":60,"s":[64,64]}]},"s":{"a":0,"k":[100,100]}},"shapes":[{"ty":"gr","it":[{"ty":"el","p":{"k":[0,0]},"s":{"k":[20,20]}},{"ty":"fl","c":{"k":[1,0,0,1]},"o":{"k":100}},{"ty":"tr","p":{"k":[0,0]},"s":{"k":[100,100]},"o":{"k":100}}]}]}]}`))
	f.Add([]byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00"))
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, b []byte) {
		// Large ones take their time, more so while the fuzzer measures; the
		// limits for them have tests of their own.
		if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && c.Width*c.Height > 5_000_000 {
			return
		}
		for _, ext := range []string{".gif", ".webp", ".json", ".png"} {
			p := filepath.Join(dir, "x"+ext)
			_ = os.WriteFile(p, b, 0o600)
			began := time.Now()
			c, err := ReadClip(p, 64, 8)
			if err == nil && (c == nil || len(c.Frames) == 0 || c.Step <= 0) {
				t.Fatalf("%s: no error and nothing to show", ext)
			}
			_, _ = Decode(p)
			_, _ = Inspect(p)
			if d := time.Since(began); d > 5*time.Second {
				t.Fatalf("%s took %v", ext, d)
			}
		}
	})
}
