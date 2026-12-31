package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"sync"

	xdraw "golang.org/x/image/draw"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/badge"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// The sizes of the round signs of the services, in cells. They say where a
// chat is, never what ZetaChat itself is.
var (
	logoLarge = Rect{W: 12, H: 6} // cards on the home screen, linking
	logoMid   = Rect{W: 8, H: 4}  // details, lower cards
	logoSmall = Rect{W: 6, H: 3}  // the rail
	logoMini  = Rect{W: 2, H: 1}  // in a line of text
)

var badges = map[core.Platform]badge.Kind{
	core.PlatformAll: badge.Inbox, core.PlatformTelegram: badge.Telegram, core.PlatformWhatsApp: badge.WhatsApp,
	core.PlatformLocal: badge.Local, core.PlatformDiscord: badge.Discord,
}

func brand(p core.Platform) Color {
	b := badges[baseOrAll(p)].Brand()
	return rgb(uint32(b.R)<<16 | uint32(b.G)<<8 | uint32(b.B))
}

func rgba(c Color) color.RGBA {
	r, g, b := c.parts()
	return color.RGBA{uint8(r), uint8(g), uint8(b), 255}
}

// Discs made of block characters. There are few: services, colours of people
// and the backgrounds of a theme.
var (
	discMu sync.Mutex
	discs  = map[string]*image.RGBA{}
)

// disc puts a round picture that make draws on what is behind r. Where only
// block characters can be shown, a glyph needs four rows; below that letter
// stands in the plain disc. An empty letter means that make has it all.
func (c *Canvas) disc(r Rect, key, letter string, fill Color, t *Theme, make func(w, h int, disc, ink color.RGBA, simple bool) *image.RGBA) bool {
	on := t.Bg
	if q := c.at(r.X, r.Y); q != nil && q.st.BG != 0 {
		on = q.st.BG
	}
	cw, ch := 10, 20
	real := c.made != nil && !c.mono && c.made.screen.Proto != graphics.None && make != nil
	if c.made != nil {
		cw, ch = c.made.screen.Cell()
	}
	key = fmt.Sprintf("disc %s %x %dx%d of %dx%d on %x %v", key, fill, r.W, r.H, cw, ch, on, c.mono)
	white := color.RGBA{255, 255, 255, 255}
	if real {
		c.made.need(picJob{key: key, cols: r.W, rows: r.H, load: func() (image.Image, image.Rectangle, error) {
			im := under(on, make(r.W*cw, r.H*ch, rgba(fill), white, false))
			return im, im.Rect, nil
		}})
	}
	// The blocks are always there: they show where a popup hides part of a row.
	plain := letter != "" && (r.H < 4 || make == nil)
	discMu.Lock()
	im := discs[key]
	if im == nil {
		back, face, ink := on, rgba(fill), white
		if c.mono { // light becomes ink: a full disc with the glyph left out
			back, face, ink = rgb(0), white, color.RGBA{A: 255}
		}
		var big *image.RGBA
		if plain {
			big = badge.Disc(r.W*cw, r.H*ch, face)
		} else {
			big = make(r.W*cw, r.H*ch, face, ink, true)
		}
		im = image.NewRGBA(image.Rect(0, 0, 2*r.W, 2*r.H))
		xdraw.ApproxBiLinear.Scale(im, im.Rect, under(back, big), big.Rect, xdraw.Src, nil)
		if len(discs) > 1000 {
			clear(discs)
		}
		discs[key] = im
	}
	discMu.Unlock()
	if r.H == 1 { // too small to be round
		c.fill(r, fill)
		st := Style{FG: rgb(0xffffff), BG: fill, Bold: true, Mark: true}
		if n := c.textIn(r.X, r.Y, r.W, letter, st); n == 1 && r.W == 2 {
			c.text(r.X+1, r.Y, "▌", Style{FG: fill, BG: on})
		}
	} else {
		c.quads(r, im)
	}
	if plain && r.H > 1 {
		letter = cut(letter, r.W-2)
		c.text(r.X+(r.W-width(letter))/2, r.Y+(r.H-1)/2, letter, Style{FG: rgb(0xffffff), BG: fill, Bold: true, Mark: true})
	}
	return real && c.place(c.made.screen, key, r, nil)
}

// under puts a plain colour behind a picture.
func under(on Color, top *image.RGBA) *image.RGBA {
	im := image.NewRGBA(top.Rect)
	draw.Draw(im, im.Rect, image.NewUniform(rgba(on)), image.Point{}, draw.Src)
	draw.Draw(im, im.Rect, top, image.Point{}, draw.Over)
	return im
}

func (c *Canvas) logo(x, y int, p core.Platform, size Rect, t *Theme) {
	k := badges[baseOrAll(p)]
	c.disc(Rect{x, y, size.W, size.H}, "logo "+k.Initial(), k.Initial(), brand(p), t, func(w, h int, disc, ink color.RGBA, simple bool) *image.RGBA {
		return badge.Draw(k, w, h, disc, ink, simple)
	})
}

// mark is ZetaChat's own.
func (c *Canvas) mark(r Rect, t *Theme) {
	c.disc(r, "mark"+t.Name[:1], "", 0, t, func(w, h int, _, _ color.RGBA, _ bool) *image.RGBA {
		im := badge.Mark(w, h, t.Border == BorderFire)
		if c.mono { // its shape in one colour
			for i := 0; i < len(im.Pix); i += 4 {
				copy(im.Pix[i:], []uint8{im.Pix[i+3], im.Pix[i+3], im.Pix[i+3]})
			}
		}
		return im
	})
}

// sign is the smallest one, in place of the name.
func (c *Canvas) sign(x, y int, p core.Platform, t *Theme) { c.logo(x, y, p, logoMini, t) }

// initials is who has no photo: letters on a colour of their own, and the sign
// of a service if there is one. It says whether that could be drawn.
func (c *Canvas) initials(r Rect, name string, sign core.Platform, t *Theme) bool {
	on := t.Bg
	if q := c.at(r.X, r.Y); q != nil && q.st.BG != 0 {
		on = q.st.BG
	}
	s := initials(name)
	drawn := s
	if r.H == 1 { // one is all that can be read
		eachGlyph(s, func(g string, _ int) bool { drawn = g; return false })
	}
	var make func(w, h int, disc, ink color.RGBA, simple bool) *image.RGBA
	if _, ok := badge.Initials(drawn, 8, 8, color.RGBA{}, color.RGBA{}); ok {
		make = func(w, h int, disc, ink color.RGBA, blocks bool) *image.RGBA {
			im, _ := badge.Initials(drawn, w, h, disc, ink)
			if sign != "" && !blocks {
				signOver(im, sign, on)
			}
			return im
		}
	}
	return c.disc(r, "initials "+s+" "+string(sign.Base()), s, t.avatar(name), t, make)
}
