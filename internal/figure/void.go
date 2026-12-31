package figure

import (
	"fmt"
	"image/color"
	"math"
)

var (
	pale, paleLow   = rgb(0xf7d8c4), rgb(0xdba992)
	coat, coatFold  = rgb(0x141a3a), rgb(0x222b5c)
	coatEdge        = rgb(0x4d6bff)
	snow, snowLow   = rgb(0xf4f8ff), rgb(0xb3c4ea)
	night           = rgb(0x0a0d22)
	ice, iceL       = rgb(0x4fd8ff), rgb(0xd6f8ff)
	violet, redOrb  = rgb(0x9b5cff), rgb(0xff4668)
	blueOrb, sparkW = rgb(0x3d8bff), rgb(0xffffff)
)

// rings turn around the sorcerer: how many, and how strong.
func (b *brush) rings(n int, flick int) {
	for i := range n {
		r := 30 + 13*float64(i)
		turn := float64(i)*1.9 + float64(flick)*.5
		for s := range 3 {
			from := turn + float64(s)*2*math.Pi/3
			var ps []float64
			for a := range 13 {
				x := from + float64(a)/12*1.5
				ps = append(ps, 50+r*1.08*math.Cos(x), 50+r*.82*math.Sin(x))
			}
			c := coatEdge
			if (i+s)%2 == 0 {
				c = violet
			}
			b.line(alpha(c, .8-.12*float64(i)), 1.5, ps...)
		}
	}
}

func (b *brush) star(c color.RGBA, x, y, r float64) {
	b.path(c, fmt.Sprintf("M %g %g Q %g %g %g %g Q %g %g %g %g Q %g %g %g %g Q %g %g %g %g Z",
		x, y-r, x, y, x+r, y, x, y, x, y+r, x, y, x-r, y, x, y, x, y-r))
}

func (b *brush) orb(c color.RGBA, x, y, r float64) {
	b.glow(c, x, y, r*2.5, .85)
	b.oval(c, x, y, r, r)
	b.oval(alpha(sparkW, .75), x-r*.25, y-r*.25, r*.5, r*.5)
}

func (b *brush) void(p Pose) {
	switch p.Level {
	case 0:
		b.glow(blueOrb, 50, 74, 46, .32)
	case 1:
		b.glow(blueOrb, 50, 66, 52, .45)
		b.rings(1, p.Flick)
	case 2:
		b.glow(blueOrb, 50, 58, 58, .6)
		b.rings(2, p.Flick)
	default:
		b.glow(violet, 50, 50, 66, .75)
		b.rings(3, p.Flick)
		for i := range 7 {
			a := float64(i)*.9 + float64(p.Flick)*.45
			b.star(iceL, 50+(38+float64(i*7%9))*math.Cos(a), 46+36*math.Sin(a), 2.2+float64((i+p.Flick)%2)*1.6)
		}
	}
	// legs and boots
	b.both(func() {
		b.path(night, "M 38 84 L 49 84 L 48.6 97 L 39 97 Z")
		b.path(coatFold, "M 36 95 Q 42 92.4 49 95 L 49 100 L 35.4 100 Z")
	})
	// a long coat with a high collar
	b.path(coat, "M 35 60 Q 50 55 65 60 L 69 91 Q 60 94 52 92 L 50 84 L 48 92 Q 40 94 31 91 Z")
	b.path(coatFold, "M 49.2 62 L 50.8 62 L 51.2 88 L 50 84 L 48.8 88 Z")
	b.both(func() { b.line(coatEdge, .9, 47, 66, 47, 79) })
	b.path(coatEdge, "M 31.3 88.4 Q 40 91.6 48.6 89.6 L 48 92.2 Q 40 94.2 31 91.2 Z M 68.7 88.4 Q 60 91.6 51.4 89.6 L 52 92.2 Q 60 94.2 69 91.2 Z")
	for i, q := range [][3]float64{{39, 72, 1.6}, {61, 84, 1.8}, {38, 86, 1.3}, {60, 75, 1.2}, {43.5, 80, 1}} {
		c := iceL
		if i%2 == 1 {
			c = violet
		}
		b.star(c, q[0], q[1], q[2])
	}
	switch p.Level {
	case 0: // hands in the pockets
		b.both(func() {
			b.path(coatFold, "M 36 60 C 26 63 24 73 29 80 L 38 80 C 35 74 36 69 40 66 Z")
			b.line(coatEdge, 1.1, 30, 81, 38, 81)
		})
	case 1: // one hand comes up
		b.path(coatFold, "M 36 60 C 26 63 24 73 29 80 L 38 80 C 35 74 36 69 40 66 Z")
		b.line(coatEdge, 1.1, 30, 81, 38, 81)
		b.path(coatFold, "M 64 60 C 76 64 76 75 66 79 L 56 76 L 57 69 C 62 70 63 68 60 65 Z")
		b.oval(pale, 55, 72, 4, 4.2)
	case 2: // the sign: two fingers crossed before the chest
		b.path(coatFold, "M 36 60 C 26 63 24 73 29 80 L 38 80 C 35 74 36 69 40 66 Z")
		b.line(coatEdge, 1.1, 30, 81, 38, 81)
		b.path(coatFold, "M 64 60 C 80 63 80 76 68 78 L 60 74 L 62 67 Z")
		b.glow(ice, 59, 60, 16, 1)
		b.oval(pale, 60, 69, 4.4, 4.4)
		b.line(pale, 2.7, 58.4, 67, 61.4, 57)
		b.line(paleLow, 2.7, 61.4, 67, 58.4, 57.6)
		b.line(pale, 2.3, 58.4, 67, 61, 58.4)
	default: // open: red in one hand, blue in the other
		b.both(func() {
			b.path(coatFold, "M 37 59 C 28 58 19 55 13 49 L 9 58 C 16 68 26 72 37 70 Z")
			b.line(coatEdge, 1.2, 13, 49, 9, 58)
			b.oval(pale, 9.6, 51.4, 4.4, 4.2)
		})
		b.orb(blueOrb, 8, 38, 6+float64(p.Flick))
		b.orb(redOrb, 92, 38, 7-float64(p.Flick))
	}
	// collar, over the chin later
	b.path(coat, "M 35 53 Q 50 60 65 53 L 66.4 63 Q 50 69 33.6 63 Z")
	b.voidHead(p)
	b.path(coat, "M 36 55 Q 50 61.6 64 55 L 65.6 62 Q 50 68 34.4 62 Z")
	b.path(coatEdge, "M 36 54.4 Q 50 61 64 54.4 L 64.2 56 Q 50 62.6 35.8 56 Z")
}

func (b *brush) voidHead(p Pose) {
	b.path(snowLow, "M 23 38 L 19 28 L 26 28 L 22 15 L 32 18 L 34 4 L 43 12 L 51 0 L 57 11 L 67 3 L 68 16 L 79 14 L 74 27 L 81 29 L 77 38 Q 50 50 23 38 Z")
	b.both(func() {
		b.oval(pale, 28, 41, 3.4, 4.4)
		b.oval(paleLow, 28.2, 41.4, 1.6, 2.4)
	})
	b.path(pale, "M 28.6 32 C 28 18 72 18 71.4 32 C 73 46 65 58 50 59 C 35 58 27 46 28.6 32 Z")
	// the mark on the brow: a new moon with a star in it
	b.oval(violet, 50, 31, 4.4, 4.4)
	b.oval(pale, 50.9, 29.6, 3.7, 3.7)
	b.star(coatEdge, 51, 30, 2.4)
	open := p.Mood != Blink && p.Mood != Asleep && (p.Level >= 1 || p.Mood != Calm)
	b.both(func() {
		if !open { // at rest the eyes are shut: he sees all the same
			b.line(night, 1.6, 34.6, 41, 38, 43, 42, 43, 45.4, 41.4)
			b.line(night, 1, 34.4, 41.4, 32.8, 40.4)
			return
		}
		if p.Level >= 2 {
			b.glow(ice, 40, 41, 12, 1)
		}
		h := 5.0
		if p.Mood == Startl {
			h = 6
		}
		b.oval(sparkW, 40, 41.4, 5, h)
		b.oval(blueOrb, 40.3, 41.4, 3.9, h-.5)
		b.oval(ice, 40.3, 42, 3, h-1.8)
		b.oval(night, 40.3, 41.2, 1.1, 1.6)
		b.star(sparkW, 39, 39.4, 1.9)
		b.line(snowLow, 1.2, 34.6, 38.6, 38, 36.2, 45, 37.4)
		if p.Mood == Low {
			b.line(snowLow, 1.6, 34.6, 35.4, 45, 32.6)
		} else {
			b.line(snowLow, 1.6, 35, 33.4, 40, 31.8, 45.4, 33.4)
		}
	})
	b.both(func() { b.star(coatEdge, 33, 49, 1.8) })
	switch {
	case p.Level == 3 || p.Mood == Glad:
		b.path(night, "M 42 50 Q 50 52.6 58 50 Q 56 57 50 57 Q 44 57 42 50 Z")
		b.path(sparkW, "M 43.2 50.8 Q 50 53.2 56.8 50.8 L 56 52.8 Q 50 54.6 44 52.8 Z")
	case p.Mood == Startl:
		b.oval(night, 50, 53, 2.4, 2.8)
	case p.Mood == Low:
		b.line(night, 1.2, 46, 54, 50, 52.6, 54, 54)
	default:
		b.line(night, 1.3, 45, 52.4, 50, 53.8, 56, 51.4)
	}
	// hair in front
	b.path(snow, "M 26 38 L 21.6 29.6 L 27.4 29 L 24.4 17.6 L 33 20 L 35.2 6.6 L 43 14 L 51 2.6 L 56 13 L 65.6 5.6 L 66.4 18 L 76.6 16 L 72.6 27.6 L 78.4 30 L 74 38 L 71 30 L 67.6 36 L 63 25.6 L 58 34 L 53.4 24 L 48 34.6 L 43.6 25 L 38 35 L 34.6 27.6 L 30.4 36 Z")
	b.path(snowLow, "M 36 11 L 40.6 16.6 L 36.6 26 Z M 51 7 L 53.4 14.6 L 48.8 23 Z M 64.4 9.6 L 63.8 19 L 59.4 24.6 Z M 27 20.6 L 31.4 22.4 L 30.4 29 Z")
	b.path(violet, "M 35.2 6.6 L 34.5 11 L 38.4 9.8 Z M 51 2.6 L 49.2 6.6 L 52.6 6.4 Z M 65.6 5.6 L 62.4 8.6 L 65.9 10 Z M 24.4 17.6 L 25.3 21.4 L 28.3 18.7 Z M 76.6 16 L 72.6 16.8 L 75.4 19.8 Z")
	if p.Level >= 2 { // light on the tips
		b.both(func() { b.star(ice, 35, 8, 2.4+float64(p.Flick)) })
	}
}
