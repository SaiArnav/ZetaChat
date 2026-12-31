package figure

import (
	"fmt"
	"image/color"
	"math"
)

var (
	skin, skinLow     = rgb(0xf3c6a5), rgb(0xd99a7c)
	robe, robeEdge    = rgb(0x1c0d14), rgb(0xa3142a)
	robeFold          = rgb(0x33121d)
	crimson, crimsonL = rgb(0xc2283d), rgb(0xf0596a)
	crimsonD          = rgb(0x7a1026)
	inkMark           = rgb(0x1a0508)
	gold              = rgb(0xffc64a)
	bone              = rgb(0xf4e6d2)
)

// flames stand behind the king; high is how tall they are, in units.
func (b *brush) flames(high float64, flick int) {
	if high <= 0 {
		return
	}
	n := 9
	for layer, c := range []struct {
		col  uint32
		size float64
	}{{0x8c0f1d, 1}, {0xe8331f, .74}, {0xff9a3d, .45}} {
		for i := range n {
			x := 10 + 80*float64(i)/float64(n-1)
			s := math.Sin(float64(i)*2.3+float64(flick)*2.1+float64(layer))*.24 + .8 - math.Abs(x-50)/160
			if side := math.Abs(x-50) / 50; side > .6 { // nothing is cut off at the sides
				s *= max(.25, 1-(side-.6)*2.2)
			}
			t := high * c.size * s
			lean := math.Sin(float64(i)*1.7+float64(flick)*3) * 5
			w := 9 * (c.size + .25)
			b.tongue(rgb(c.col), x, 100, w, t, lean)
		}
	}
}

// tongue is one flame with its foot at x, y.
func (b *brush) tongue(c color.RGBA, x, y, w, h, lean float64) {
	b.path(c, fmt.Sprintf("M %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g Z",
		x-w, y, x-w*1.1, y-h*.45, x-w*.1+lean*.3, y-h*.5, x+lean, y-h,
		x+w*.35+lean*.6, y-h*.55, x+w*1.2, y-h*.4, x+w, y))
}

func (b *brush) king(p Pose) {
	switch p.Level {
	case 0:
		b.glow(rgb(0xff3a1c), 50, 78, 44, .30)
	case 1:
		b.glow(rgb(0xff3a1c), 50, 70, 50, .45)
		b.flames(24, p.Flick)
	case 2:
		b.glow(rgb(0xff3a1c), 50, 62, 58, .6)
		b.flames(52, p.Flick)
	default:
		b.glow(rgb(0xff4a1c), 50, 52, 64, .8)
		b.flames(88, p.Flick)
	}
	// legs and feet
	b.both(func() {
		b.path(robeFold, "M 37 84 L 49 84 L 48 97 L 38 97 Z")
		b.path(bone, "M 35 95 Q 42 92 49 95 L 49 100 L 34 100 Z")
	})
	// the robe: wide sleeves, crimson at every hem
	b.path(robe, "M 34 60 Q 50 54 66 60 L 71 90 Q 50 95 29 90 Z")
	b.path(robeEdge, "M 29.5 87 Q 50 92 70.5 87 L 71 90.5 Q 50 96 29 90.5 Z")
	b.path(bone, "M 43 57 L 50 71 L 57 57 L 54 56 L 50 64 L 46 56 Z")
	b.path(robeEdge, "M 40 57 L 50 77 L 60 57 L 57 56.5 L 50 71 L 43 56.5 Z")
	b.path(bone, "M 32.5 73 Q 50 77.5 67.5 73 L 68.3 78.5 Q 50 83 31.7 78.5 Z")
	b.path(robeEdge, "M 47 76 L 53 76 L 55 89 L 50 86 L 45 89 Z")
	switch p.Level {
	case 0: // one arm hangs, one hand on the hip
		b.path(robeFold, "M 35 60 C 25 64 22 74 23 83 L 34 84 C 35 76 37 70 39 66 Z")
		b.path(robeEdge, "M 22.6 81 L 34 82 L 34 85 L 22.6 84 Z")
		b.oval(skin, 28, 86, 4.4, 4.2)
		b.path(robeFold, "M 65 60 C 78 63 82 71 76 79 L 66 79 C 68 73 66 70 61 68 Z")
		b.path(robeEdge, "M 76.5 77 L 66 77.5 L 66 80.5 L 75 80.5 Z")
		b.oval(skin, 67.5, 80, 4, 3.6)
	case 1: // the hands meet
		b.both(func() {
			b.path(robeFold, "M 35 60 C 24 66 26 78 38 80 L 47 77 L 45 69 C 40 70 39 68 40 65 Z")
			b.path(robeEdge, "M 45 68 L 48 77 L 45.5 78 L 42.6 69 Z")
			b.oval(skin, 48.5, 72, 3.4, 4.4)
		})
	case 2: // the sign: hands together, the fingers a gate
		b.glow(rgb(0xffb347), 50, 64, 17, .95)
		b.both(func() {
			b.path(robeFold, "M 35 60 C 23 65 25 79 38 80 L 47 76 L 45 69 C 40 70 39 68 40 65 Z")
			b.path(robeEdge, "M 45 67 L 48 76 L 45.5 77 L 42.6 68 Z")
			b.oval(skin, 47.8, 71, 4, 4.4)
			b.line(skin, 2.6, 47.5, 69, 48.9, 60)
			b.line(skin, 2.4, 45.6, 69, 45.4, 63)
			b.line(skinLow, .7, 46.8, 69, 46.9, 64)
		})
	default: // open: both arms wide, fire in the hands
		b.both(func() {
			b.path(robeFold, "M 36 59 C 26 58 16 54 9 47 L 5 57 C 12 68 24 73 36 71 Z")
			b.path(robeEdge, "M 10 45.5 L 4 58 L 7 60 L 12.8 47.5 Z")
			b.oval(skin, 6.6, 49.5, 4.6, 4.4)
			for i, a := range []float64{-150, -115, -80} {
				s, c := math.Sincos(a * math.Pi / 180)
				b.line(skin, 2.3, 6.6+3*c, 49+3*s, 6.6+(7.4-float64(i%2))*c, 49+(7.6-float64(i%2))*s)
			}
			b.glow(rgb(0xffb347), 6.6, 41, 11, .9)
			b.tongue(rgb(0xff5a24), 7, 45, 4, 17+3*float64(p.Flick), 1)
			b.tongue(rgb(0xffc870), 7, 45, 2.2, 9, 1)
		})
	}
	b.kingHead(p)
}

func (b *brush) kingHead(p Pose) {
	// hair behind the head
	b.path(crimsonD, "M 24 40 C 20 28 24 16 30 10 L 33 16 L 38 4 L 44 12 L 52 0 L 57 11 L 66 3 L 68 14 L 76 10 C 80 20 80 30 76 40 Z")
	// ears and face
	b.both(func() {
		b.oval(skin, 27.5, 41, 3.6, 4.6)
		b.oval(skinLow, 27.7, 41.4, 1.7, 2.6)
		b.line(gold, 1.5, 26.4, 46, 26.4, 49.4)
	})
	b.path(skin, "M 28 32 C 28 18 72 18 72 32 C 73 46 66 58 50 59 C 34 58 27 46 28 32 Z")
	b.path(skinLow, "M 33 50 C 38 57 44 59 50 59 C 56 59 62 57 67 50 C 62 55 56 56.6 50 56.6 C 44 56.6 38 55 33 50 Z")
	// marks: two strokes on each cheek, a small crown on the brow
	b.both(func() {
		b.path(inkMark, "M 29 44 Q 34 45 38 49 Q 33 47.4 29.8 47 Z")
		b.path(inkMark, "M 30.6 49 Q 35 50 39 53.4 Q 34.6 52.4 32.2 52 Z")
	})
	b.path(inkMark, "M 45.4 27 L 47.3 31 L 50 26 L 52.7 31 L 54.6 27 L 53.6 33.6 L 46.4 33.6 Z")
	// eyes
	fire := p.Level >= 2
	b.both(func() {
		switch p.Mood {
		case Blink, Asleep:
			b.line(inkMark, 1.7, 35, 41.4, 39, 43, 44, 42)
			return
		}
		b.path(inkMark, "M 33 37 Q 40 34 46 40.6 L 45 42.4 Q 39 37 33.4 39.4 Z")
		h := 4.0
		if p.Mood == Startl {
			h = 5.4
		}
		if fire {
			b.glow(rgb(0xff2a1a), 40, 41.4, 10, .9)
		}
		b.oval(bone, 40, 41.6, 4.7, h)
		c := rgb(0xd4182c)
		if fire {
			c = rgb(0xff3a1c)
		}
		b.oval(c, 40.6, 41.4, 3, min(h, 3.8))
		b.oval(inkMark, 40.7, 41.4, 1.1, 2.6)
		b.oval(rgb(0xffffff), 39.4, 39.8, .9, 1)
		if p.Mood == Low {
			b.path(skinLow, "M 34.4 38 Q 40 35.4 46 38.6 L 45.6 41 L 34.6 41 Z")
			b.line(crimsonD, 1.8, 34, 36.6, 45.6, 33.6)
		} else if p.Mood != Startl { // the brow comes down
			b.path(crimsonD, "M 33 34.4 L 46.4 37.6 L 45.8 40 L 33.4 36.8 Z")
		}
	})
	// mouth
	switch {
	case p.Level == 3 || p.Mood == Glad:
		b.path(inkMark, "M 40 48.6 Q 50 51.6 60 48 Q 58 56.4 50 56.4 Q 42 56.4 40 48.6 Z")
		b.path(bone, "M 41.4 49.4 Q 50 52.2 58.8 48.9 L 58 51.4 Q 50 54 42.2 51.6 Z")
		b.path(bone, "M 44 51.6 L 45.4 54 L 46.8 52 Z M 53.2 52 L 54.6 54 L 56 51.4 Z")
	case p.Mood == Startl:
		b.oval(inkMark, 50, 52, 2.8, 3.2)
	case p.Mood == Low:
		b.line(inkMark, 1.3, 45, 53.4, 50, 51.6, 55, 53.4)
	default: // a smile at one side only
		b.line(inkMark, 1.4, 44, 51.8, 50, 52.8, 56, 51, 58, 49)
	}
	// hair in front: spikes that stand up and lean back
	b.path(crimson, "M 27 34 C 23 26 25 16 31 11 L 33.4 17.4 L 39 5 L 44 13.6 L 52.4 1.4 L 56.4 12.6 L 65 4.6 L 67 15.6 L 74.6 12 C 78 20 77 27 73 34 L 70 27 L 67 32 L 62.6 23.6 L 57 29.6 L 52 21 L 46 29 L 42 22.6 L 37 31 L 33 25.4 Z")
	b.path(crimsonL, "M 39.6 8.6 L 43 15.6 L 38.4 24 Z M 52.4 5 L 54.6 14 L 49 21 Z M 64.6 8.4 L 65.4 17 L 60.6 22 Z M 31.6 14.6 L 32.8 19.6 L 29.4 26 Z")
	if p.Level == 3 { // the crown burns
		for i, x := range []float64{36, 50, 64} {
			b.tongue(rgb(0xff5a24), x, 7, 3.4, 12+float64((i+p.Flick)%2)*4, 1.5)
			b.tongue(rgb(0xffc870), x, 7, 1.7, 7, 1)
		}
	}
}
