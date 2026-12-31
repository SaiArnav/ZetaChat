package tui

import (
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// Pinch the crab, drawn pixel by pixel: two pixels a cell wide, four high.
// The legs stand on the border below and are a row of cells of their own.
const (
	crabW, crabH = 20, 12
	crabCells    = crabW / 2
)

var crabShell = sprite{
	"....................",
	"....................",
	"....................",
	"...K............K...",
	"...KKKKKKKKKKKKKK...",
	"..KOHHOOOOOOOOOOOK..",
	".KOHOOOOOOOOOOOOOOK.",
	".KOOOOOOOOOOOOOOOOK.",
	".KOOOOOOOOOOOOOOOOK.",
	".KOOOOOOOOOOOOOOOOK.",
	".KDDDDDDDDDDDDDDDDK.",
	"..KKDDDDDDDDDDDDKK..",
}

// part is laid over the shell; a dot leaves what is there.
type part struct {
	x, y int
	s    sprite
}

var (
	clawLeft   = sprite{"KK.KK", "KOKOK", "KOOOK", ".KOK."}
	clawRight  = sprite{"KK.KK", "KOKOK", "KOOOK", ".KOK."}
	eyesOpen   = part{6, 1, sprite{".KK..KK.", "KWWKKWWK", "KWEKKWEK", "KOOKKOOK"}}
	eyesShut   = part{6, 1, sprite{".KK..KK.", "KOOKKOOK", "KEEKKEEK", "KOOKKOOK"}}
	eyesWide   = part{6, 0, sprite{".KK..KK.", "KWWKKWWK", "KWEKKWEK", "KWWKKWWK", "KOOKKOOK"}}
	eyesSad    = part{6, 1, sprite{".KK..KK.", "KOWKKWOK", "KEWKKWEK", "KOOKKOOK"}}
	shades     = part{4, 1, sprite{"..KK....KK..", "EEEEEEEEEEEE", ".EWEEOOEWEE.", ".WEEEOOWEEE.", "..EE....EE.."}}
	mouthSmile = part{8, 7, sprite{"K..K", ".KK."}}
	mouthSad   = part{8, 7, sprite{".KK.", "K..K"}}
	mouthOpen  = part{8, 7, sprite{"KKKK", ".RR."}}
	mouthCalm  = part{9, 8, sprite{"KK"}}
	blush      = part{4, 7, sprite{"PP........PP"}}
	letter     = part{8, 5, sprite{"KKKKKKKKKKKK", "KMVMMMMMMVMK", "KMMVMMMMVMMK", "KMMMVRRVMMMK", "KMMMMRRMMMMK", "KMMMMMMMMMMK", "KKKKKKKKKKKK"}}
)

var crabColours = map[byte]color.RGBA{
	'K': {0x3a, 0x14, 0x12, 255}, 'E': {0x14, 0x10, 0x1c, 255}, 'W': {255, 255, 255, 255},
	'O': {0xf0, 0x6a, 0x3c, 255}, 'D': {0xc9, 0x45, 0x2b, 255}, 'H': {0xff, 0xc9, 0x96, 255},
	'P': {0xff, 0x9d, 0x8a, 255}, 'R': {0xe0, 0x2f, 0x3f, 255}, 'M': {0xff, 0xf3, 0xdf, 255},
	'V': {0xe2, 0xb9, 0x7d, 255}, 'T': {0x4d, 0xb5, 0xff, 255},
}

// In the Sukuna theme it is cursed: blood red, golden eyes, marks on its cheeks.
var (
	cursedCrab = map[byte]color.RGBA{
		'K': {0x26, 0x04, 0x0a, 255}, 'E': {0x10, 0x02, 0x05, 255}, 'W': {0xff, 0xd0, 0x4a, 255},
		'O': {0xd8, 0x18, 0x2c, 255}, 'D': {0x8a, 0x0c, 0x1c, 255}, 'H': {0xff, 0x7a, 0x4a, 255},
		'P': {0xff, 0x5a, 0x3c, 255}, 'R': {0xff, 0x9a, 0x3d, 255}, 'M': {0xff, 0xe2, 0xc4, 255},
		'V': {0x8a, 0x0c, 0x1c, 255}, 'T': {0xff, 0x9a, 0x3d, 255},
	}
	cursedMarks = []part{{2, 7, sprite{"KKK", "..."}}, {2, 9, sprite{"KK"}}, {15, 7, sprite{"KKK"}}, {16, 9, sprite{"KK"}}}
)

func (t *Theme) crab() map[byte]color.RGBA {
	if t.Border == BorderFire {
		return cursedCrab
	}
	return crabColours
}

// Without colour: letters.
var crabText = map[petState][]string{
	petIdle:    {`(Y) o  o (Y)`, `  \(_vv_)/  `, `   /|  |\   `},
	petMessage: {`(Y) ^  ^ (Y)`, `  \([><])/  `, `   /|  |\   `},
	petAsleep:  {`(Y) -  - (Y)`, `  \(____)/  `, `   /|  |\   `},
	petOffline: {`(Y) ;  ; (Y)`, `  \(_^^_)/  `, `   /|  |\   `},
	petSent:    {`(Y)[##][##]Y`, `  \(_vv_)/  `, `   /|  |\   `},
	petPoke:    {`(Y) O  O (Y)`, `  \(_oo_)/  `, `   /|  |\   `},
}

// pose is one frame: what lies over the shell, how far the claws are down,
// which legs stand and how high it is above the ground, in pixels.
type pose struct {
	parts       []part
	left, right int
	legs        string
	up          int
	zzz         string
}

func (f pose) key() string {
	k := fmt.Sprint(f.left, f.right, f.up)
	for _, p := range f.parts {
		k += fmt.Sprint(" ", p.x, p.y, p.s)
	}
	return k
}

// pixels is the frame without the legs, or with them while it is in the air.
func (f pose) pixels() [][]byte {
	out := make([][]byte, crabH)
	for y, r := range crabShell {
		out[y] = []byte(r)
	}
	for _, p := range append([]part{{0, f.left, clawLeft}, {crabW - 5, f.right, clawRight}}, f.parts...) {
		for y, r := range p.s {
			for x := range r {
				if r[x] != '.' {
					out[p.y+y][p.x+x] = r[x]
				}
			}
		}
	}
	if f.up > 0 {
		legs := make([]byte, crabW)
		for x := range legs {
			legs[x] = f.legs[x/2]
		}
		out = append(out, legs, legs)
	}
	return out
}

// crab draws a frame with its lowest pixel at the lower edge of r, less off
// pixels. Only what fits into r is drawn.
func (c *Canvas) crab(r Rect, f pose, off int, t *Theme) {
	colours := t.crab()
	if t.Border == BorderFire {
		f.parts = append(slices.Clone(cursedMarks), f.parts...)
	}
	px := f.pixels()
	at := func(w, h int, back color.RGBA) *image.RGBA {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		gh := 4 * r.H
		for y := range h {
			for x := range w {
				col := back
				if gy := y*gh/h - (gh - off - len(px)); gy >= 0 && gy < len(px) {
					if q, ok := colours[px[gy][x*crabW/w]]; ok {
						col = q
					}
				}
				im.SetRGBA(x, y, col)
			}
		}
		return im
	}
	bg := rgba(t.Bg)
	// Block characters have half the height: each takes the pixel of two that
	// says more.
	rank := func(q color.RGBA) int {
		for i, k := range "KDOHPVMTRWE" {
			if q == colours[byte(k)] {
				return i + 1
			}
		}
		return 0
	}
	fine := at(2*r.W, 4*r.H, bg)
	im := image.NewRGBA(image.Rect(0, 0, 2*r.W, 2*r.H))
	for y := range 2 * r.H {
		for x := range 2 * r.W {
			a, b := fine.RGBAAt(x, 2*y), fine.RGBAAt(x, 2*y+1)
			if rank(b) > rank(a) {
				a = b
			}
			im.SetRGBA(x, y, a)
		}
	}
	c.quads(r, im)
	if c.made == nil || c.made.screen.Proto == graphics.None {
		return
	}
	cw, ch := c.made.screen.Cell()
	key := fmt.Sprintf("crab %x %dx%d of %dx%d %d %s", t.Bg, r.W, r.H, cw, ch, off, f.key())
	c.made.need(picJob{key: key, cols: r.W, rows: r.H, load: func() (image.Image, image.Rectangle, error) {
		im := at(r.W*cw, r.H*ch, bg)
		return im, im.Rect, nil
	}})
	c.place(c.made.screen, key, r, nil)
}
