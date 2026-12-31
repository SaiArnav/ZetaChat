package figure

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func TestSheet(t *testing.T) {
	out := os.Getenv("ZETA_SHEET")
	if out == "" {
		t.Skip("only draws a sheet to look at")
	}
	const n = 200
	im := image.NewRGBA(image.Rect(0, 0, 8*n, 2*n+130))
	draw.Draw(im, im.Rect, image.NewUniform(color.RGBA{0x0b, 0x04, 0x08, 255}), image.Point{}, draw.Src)
	for k := range 2 {
		for i, p := range []Pose{{}, {Level: 1}, {Level: 2}, {Level: 3}, {Level: 3, Flick: 1}, {Mood: Glad}, {Mood: Asleep}, {Mood: Low}} {
			draw.Draw(im, image.Rect(i*n, k*n, i*n+n, k*n+n), Draw(Kind(k), p, n, n), image.Point{}, draw.Over)
			draw.Draw(im, image.Rect(i*n/2+k*4*n, 2*n+5, i*n/2+k*4*n+100, 2*n+105), Draw(Kind(k), p, 100, 100), image.Point{}, draw.Over)
		}
	}
	f, _ := os.Create(out)
	defer f.Close()
	_ = png.Encode(f, im)
}

func TestSceneSheet(t *testing.T) {
	out := os.Getenv("ZETA_SCENE")
	if out == "" {
		t.Skip("only draws a sheet to look at")
	}
	im := image.NewRGBA(image.Rect(0, 0, 2*150*6, 45*12))
	for k, bg := range []color.RGBA{{0x0b, 4, 6, 255}, {5, 6, 0x0f, 255}} {
		s := Scene(Kind(k), 150, 45, bg)
		for _, m := range Motes(Kind(k), 150, 45, 3) {
			s.SetRGBA(m.X, m.Y, m.Color)
		}
		for y := range 45 * 12 {
			for x := range 150 * 6 {
				im.SetRGBA(x+k*900, y, s.RGBAAt(x/3, y/6))
			}
		}
	}
	f, _ := os.Create(out)
	defer f.Close()
	_ = png.Encode(f, im)
}
