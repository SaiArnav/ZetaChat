package demo

import (
	"context"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"os"
)

// WithFaces is a sample service whose people have profile photos.
type WithFaces struct{ *Adapter }

// Avatar draws a made-up person, the same one for the same ID. Some have no
// photo, as in life.
func (WithFaces) Avatar(_ context.Context, id, known string, _ bool, path string) (string, error) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	n := h.Sum32()
	if n%6 == 0 {
		return "", nil
	}
	if known == "1" {
		return known, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return "1", jpeg.Encode(f, drawFace(n), &jpeg.Options{Quality: 92})
}

func drawFace(n uint32) image.Image {
	pick := func(shift uint, cs ...uint32) color.RGBA {
		c := cs[int(n>>shift)%len(cs)]
		return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255}
	}
	back := pick(3, 0x8ecae6, 0xffb703, 0xa7c957, 0xcdb4db, 0xf28482, 0x84a59d)
	skin := pick(7, 0xf6d5b8, 0xe0ac7e, 0xb87a4b, 0x7d4e2d, 0xffe0c7)
	hair := pick(11, 0x2b1d14, 0x5c3a21, 0xc98b3b, 0x101820, 0x9a9a9a, 0x8c2f1b)
	shirt := pick(15, 0x264653, 0xe76f51, 0x2a9d8f, 0x6d597a, 0x355070)
	long, glasses := n>>19%2 == 0, n>>21%3 == 0
	const size = 320
	in := func(x, y, cx, cy, rx, ry float64) bool {
		dx, dy := (x-cx)/rx, (y-cy)/ry
		return dx*dx+dy*dy < 1
	}
	im := image.NewRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			x, y := float64(px)/size, float64(py)/size
			c := back
			if long && in(x, y, .5, .5, .3, .38) || in(x, y, .5, .36, .27, .27) {
				c = hair
			}
			if in(x, y, .5, 1.08, .42, .32) {
				c = shirt
			}
			if in(x, y, .5, .72, .09, .14) || in(x, y, .5, .47, .21, .27) && !in(x, y, .42, .22, .25, .13) {
				c = skin
			}
			dark := color.RGBA{30, 24, 24, 255}
			for _, ex := range []float64{.41, .59} {
				if in(x, y, ex, .46, .025, .032) || glasses && in(x, y, ex, .46, .075, .065) && !in(x, y, ex, .46, .06, .05) {
					c = dark
				}
			}
			if in(x, y, .5, .59, .085, .05) && y > .59 {
				c = color.RGBA{160, 52, 52, 255}
			}
			im.SetRGBA(px, py, c)
		}
	}
	return im
}
