package tui

import (
	"image"
	"image/color"
	"math"

	"github.com/SaiArnav/ZetaChat/core"
)

// Platform logos drawn as smooth shapes (the same rendering as the pet:
// a real image via Kitty/Sixel where supported, anti-aliased quadrant
// cells elsewhere), instead of the old half-block sprites. Coordinates
// are in a 24x24 box; each pixel is supersampled for clean edges.

type shape func(x, y float64) (Color, bool)

func disc(cx, cy, r float64, col Color) shape {
	return func(x, y float64) (Color, bool) {
		return col, math.Hypot(x-cx, y-cy) <= r
	}
}

func ring(cx, cy, r, thick float64, col Color) shape {
	return func(x, y float64) (Color, bool) {
		d := math.Hypot(x-cx, y-cy)
		return col, d <= r && d >= r-thick
	}
}

func poly(col Color, pts ...[2]float64) shape {
	return func(x, y float64) (Color, bool) {
		inside := false
		for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
			xi, yi, xj, yj := pts[i][0], pts[i][1], pts[j][0], pts[j][1]
			if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
				inside = !inside
			}
		}
		return col, inside
	}
}

func seg(x1, y1, x2, y2, thick float64, col Color) shape {
	return func(x, y float64) (Color, bool) {
		dx, dy := x2-x1, y2-y1
		t := max(0.0, min(1.0, ((x-x1)*dx+(y-y1)*dy)/(dx*dx+dy*dy)))
		return col, math.Hypot(x-(x1+t*dx), y-(y1+t*dy)) <= thick/2
	}
}

func rrect(x0, y0, x1, y1, r float64, col Color) shape {
	return func(x, y float64) (Color, bool) {
		cx := max(x0+r, min(x1-r, x))
		cy := max(y0+r, min(y1-r, y))
		return col, x >= x0 && x <= x1 && y >= y0 && y <= y1 && math.Hypot(x-cx, y-cy) <= r
	}
}

// logoShapes: main-branch badge method — a brand disc with a SIMPLE
// bold glyph (detail 0), designed to stay recognisable as quadrant
// blocks, not a detailed logo outline downscaled into mush.
func logoShapes(p core.Platform, t *Theme) []shape {
	b, w := t.platformLogo(p), rgb(0xffffff)
	switch baseOrAll(p) {
	case core.PlatformTelegram:
		return []shape{disc(12, 12, 11.5, rgb(0x229ed9)),
			poly(w, [2]float64{19.5, 5.5}, [2]float64{4, 11}, [2]float64{9, 13}, [2]float64{10.5, 19}, [2]float64{13, 14.5}, [2]float64{16.5, 17.5})}
	case core.PlatformWhatsApp:
		return []shape{disc(12, 12, 11.5, rgb(0x25d366)),
			disc(12.5, 11.5, 6.5, w),
			poly(w, [2]float64{7, 15}, [2]float64{5.5, 19.5}, [2]float64{10, 17.5}),
			seg(9.8, 8.8, 15.2, 14.2, 2.6, rgb(0x25d366))}
	case core.PlatformLocal:
		return []shape{disc(12, 12, 11.5, b),
			poly(w, [2]float64{12, 5}, [2]float64{19, 12}, [2]float64{16.8, 12}, [2]float64{16.8, 18.5}, [2]float64{7.2, 18.5}, [2]float64{7.2, 12}, [2]float64{5, 12}),
			disc(12, 15, 1.8, b)}
	default: // Inbox envelope
		return []shape{disc(12, 12, 11.5, b),
			rrect(4.5, 7.5, 19.5, 17, 1.5, w),
			seg(5, 8, 12, 13.5, 1.8, b), seg(19, 8, 12, 13.5, 1.8, b)}
	}
}

var logoImgCache = map[string]*image.RGBA{}

// logoImage renders the logo smoothly at the pixel size of a w x h footprint.
func logoImage(p core.Platform, w, h int, t *Theme) *image.RGBA {
	cw, ch, _ := CellPixelSize()
	key := string(p) + "/" + itoa(w) + "x" + itoa(h) + "@" + itoa(cw) + "x" + itoa(ch) + "/" + itoa(int(t.platformLogo(p)))
	petImgMu.Lock()
	img, ok := logoImgCache[key]
	petImgMu.Unlock()
	if ok {
		return img
	}
	shapes := logoShapes(p, t)
	px, py := footprintPx(w, h)
	img = image.NewRGBA(image.Rect(0, 0, px, py))
	scale := min(float64(px), float64(py)) / 24
	ox, oy := (float64(px)-24*scale)/2, (float64(py)-24*scale)/2
	for y := 0; y < py; y++ {
		for x := 0; x < px; x++ {
			var r, g, bb, a float64
			// Later shapes paint over earlier ones.
			for sy := 0; sy < 3; sy++ {
				for sx := 0; sx < 3; sx++ {
					fx := (float64(x) + (float64(sx)+0.5)/3 - ox) / scale
					fy := (float64(y) + (float64(sy)+0.5)/3 - oy) / scale
					for i := len(shapes) - 1; i >= 0; i-- {
						if col, hit := shapes[i](fx, fy); hit {
							cr, cg, cb := col.parts()
							r, g, bb, a = r+float64(cr), g+float64(cg), bb+float64(cb), a+1
							break
						}
					}
				}
			}
			if a > 0 {
				img.SetRGBA(x, y, color.RGBA{uint8(r / a), uint8(g / a), uint8(bb / a), uint8(a / 9 * 255)})
			}
		}
	}
	petImgMu.Lock()
	if len(logoImgCache) > 128 {
		clear(logoImgCache)
	}
	logoImgCache[key] = img
	petImgMu.Unlock()
	return img
}
