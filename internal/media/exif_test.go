package media

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// cameraPhoto is a JPEG that is red on its left, blue on its right, turned by
// a rotation mark, with a place in its hidden data.
func cameraPhoto(t *testing.T, orientation byte) string {
	im := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			c := color.RGBA{R: 255, A: 255}
			if x >= 32 {
				c = color.RGBA{B: 255, A: 255}
			}
			im.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, im, nil)
	exif := []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00")
	exif = append(exif, orientation, 0, 0, 0, 0, 0, 0, 0)
	exif = append(exif, "GPS 52.5200"...)
	n := len(exif) + 2
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte(n >> 8), byte(n)}, exif...)
	out = append(out, b.Bytes()[2:]...)
	p := filepath.Join(t.TempDir(), "cam.jpg")
	if err := os.WriteFile(p, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func red(im image.Image, x, y int) bool {
	r, _, b, _ := im.At(x, y).RGBA()
	return r > b
}

func TestCameraPhotosStandUpright(t *testing.T) {
	// What the mark says and where the red side then is.
	for o, at := range map[byte]image.Point{1: {2, 16}, 2: {61, 16}, 3: {61, 16}, 4: {2, 16}, 5: {16, 2}, 6: {16, 2}, 7: {16, 61}, 8: {16, 61}} {
		p := cameraPhoto(t, o)
		im, err := Decode(p)
		if err != nil {
			t.Fatal(err)
		}
		in, _ := Inspect(p)
		b := im.Bounds()
		if b.Dx() != in.Width || b.Dy() != in.Height || (o >= 5) != (b.Dy() > b.Dx()) {
			t.Fatalf("%d: picture %v, said %dx%d", o, b, in.Width, in.Height)
		}
		if !red(im, at.X, at.Y) || red(im, b.Dx()-1-at.X, b.Dy()-1-at.Y) {
			t.Fatalf("%d: red is not at %v", o, at)
		}
	}
}

func TestCleanJPEGHasNoHiddenData(t *testing.T) {
	for _, o := range []byte{1, 6} {
		p := cameraPhoto(t, o)
		b, w, h, err := CleanJPEG(p)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("GPS")) || bytes.Contains(b, []byte("Exif")) {
			t.Fatal("the place is still inside")
		}
		im, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil || im.Bounds().Dx() != w || im.Bounds().Dy() != h || (o == 6) != (h > w) {
			t.Fatalf("%v %dx%d %v", err, w, h, im.Bounds())
		}
	}
	bad := filepath.Join(t.TempDir(), "bad.jpg")
	_ = os.WriteFile(bad, []byte{0xff, 0xd8, 0xff, 0xe1, 0xff}, 0o600)
	if _, _, _, err := CleanJPEG(bad); err == nil {
		t.Fatal("a broken file was accepted")
	}
}

func TestTransparencyBecomesWhite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "logo.png")
	f, _ := os.Create(p)
	_ = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 20, 20)))
	f.Close()
	b, _, _, err := JPEG(p, 100)
	if err != nil {
		t.Fatal(err)
	}
	im, _ := jpeg.Decode(bytes.NewReader(b))
	if r, _, _, _ := im.At(10, 10).RGBA(); r < 0xf000 {
		t.Fatalf("%x", r)
	}
}
