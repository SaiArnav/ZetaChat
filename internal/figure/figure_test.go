package figure

import (
	"image/color"
	"testing"
)

// Every size of a window, also silly ones, and every pose can be drawn.
func TestEverySizeCanBeDrawn(t *testing.T) {
	for k := range 2 {
		for _, s := range [][2]int{{1, 1}, {8, 4}, {200, 3}, {9, 60}, {74, 33}, {80, 22}, {120, 33}, {150, 43}, {300, 80}} {
			im := Scene(Kind(k), s[0], s[1], color.RGBA{5, 6, 15, 255})
			if im.Rect.Dx() != 2*s[0] || im.Rect.Dy() != 2*s[1] {
				t.Fatal(im.Rect)
			}
			for n := range Loop {
				for _, m := range Motes(Kind(k), s[0], s[1], n) {
					if m.X < 0 || m.Y < 0 || m.X >= 2*s[0] || m.Y >= 2*s[1] {
						t.Fatalf("%v: a spark at %d,%d", s, m.X, m.Y)
					}
				}
			}
			for l := range 4 {
				for mood := Calm; mood <= Low; mood++ {
					Draw(Kind(k), Pose{Level: l, Mood: mood, Flick: l % 2}, s[0], s[1])
				}
				Around(Kind(k), Pose{Level: l}, im, s[0], s[1])
			}
		}
	}
}

// The figures differ from pose to pose: typing shows.
func TestPosesDiffer(t *testing.T) {
	for k := range 2 {
		seen := map[string]int{}
		for l := range 4 {
			seen[string(Draw(Kind(k), Pose{Level: l}, 60, 60).Pix)]++
		}
		if len(seen) != 4 {
			t.Errorf("%d: only %d poses", k, len(seen))
		}
	}
}
