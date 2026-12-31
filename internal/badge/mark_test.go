package badge

import (
	"image/png"
	"os"
	"testing"
)

// The mark reads as a Z at every size: bars above and below, a clear corner
// at the middle left and right, and it leaves what is around it alone.
func TestMark(t *testing.T) {
	for _, n := range []int{16, 24, 60, 120, 256} {
		im := Mark(n, n, Mood(n%3))
		at := func(x, y float64) uint8 { return im.RGBAAt(int(x*float64(n)), int(y*float64(n))).A }
		if at(.3, .1) < 200 || at(.75, .9) < 200 || at(.12, .4) > 60 || at(.88, .6) > 60 || at(.5, .5) < 200 || at(0, 0) > 0 {
			t.Errorf("%d: %d %d %d %d %d %d", n, at(.3, .1), at(.75, .9), at(.12, .4), at(.88, .6), at(.5, .5), at(0, 0))
		}
	}
	if p := os.Getenv("ZETA_LOGO"); p != "" { // for docs/images/logo.png
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, Mark(560, 560, Plain)); err != nil {
			t.Fatal(err)
		}
	}
}
