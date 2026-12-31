package tui

import "github.com/SaiArnav/ZetaChat/core"

// sprite is pixel art: one letter per pixel, two pixels per cell in height.
// "." is transparent.
type sprite []string

// Logos. B is the brand colour, W white, S in between.
var logoLarge = map[core.Platform]sprite{
	core.PlatformTelegram: {"...BBBBBB...", ".BBBBBBBBBB.", ".BBBBBBBBWB.", "BBBBBBBWWWBB", "BBBBBWWWWWBB", "BBBWWWSSWWBB", "BWWWWSSWWBBB", "BBBWWSWWWBBB", "BBBBSSWWWBBB", ".BBBSBBWWBB.", ".BBBBBBBBBB.", "...BBBBBB..."},
	core.PlatformWhatsApp: {"...BBBBBB...", ".BBBBBBBBBB.", ".BBWWBBBBBB.", "BBWWWBBBBBBB", "BBWWBBBBBBBB", "BBWWWBBBBBBB", "BBBWWWBBWBBB", "BBBBWWWWWWBB", ".BBBBWWWWWB.", ".BBBBBWWWBB.", "BBBBBBBBBB..", "BBB.BBBB...."},
	core.PlatformAll:      {"............", "BBBBBBBBBBBB", "WBBBBBBBBBBW", "BWBBBBBBBBWB", "BBWBBBBBBWBB", "BBBWBBBBWBBB", "BBBBWBBWBBBB", "BBBBBWWBBBBB", "BBBBBBBBBBBB", "BBBBBBBBBBBB", "BBBBBBBBBBBB", "............"},
	core.PlatformLocal:    {"...BBBBBB...", ".BBBBBBBBBB.", ".BBWWWWWWBB.", "BBWBBBBBBWBB", "BWBBBBBBBBWB", "BBBBWWWWBBBB", "BBBWBBBBWBBB", "BBBBBBBBBBBB", "BBBBBWWBBBBB", ".BBBBWWBBBB.", ".BBBBBBBBBB.", "...BBBBBB..."},
}

var logoSmall = map[core.Platform]sprite{
	core.PlatformTelegram: {".BBBBBB.", "BBBBBBWB", "BBBBWWWB", "BBWWSWWB", "BWWSWWBB", "BBBSWWBB", "BBBBBWBB", ".BBBBBB."},
	core.PlatformWhatsApp: {".BBBBBB.", "BBWBBBBB", "BWWBBBBB", "BWWBBBBB", "BBWWBWBB", "BBBWWWWB", "BBBBWWB.", "BB.BB..."},
	core.PlatformAll:      {"BBBBBBBBBB", "WBBBBBBBBW", "BWBBBBBBWB", "BBWBBBBWBB", "BBBWBBWBBB", "BBBBWWBBBB", "BBBBBBBBBB", "BBBBBBBBBB"},
	core.PlatformLocal:    {"..BBBBBBBB..", ".BWWWWWWWWB.", "BWWBBBBBBWWB", "BBBBWWWWBBBB", "BBBWWBBWWBBB", "BBBBBBBBBBBB", ".BBBBWWBBBB.", "..BBBWWBBB.."},
}

// The ZetaChat mark: a Z that ends in a speech bubble's tail.
var logoZeta = sprite{"AAAAAAAAAAA.", "AAAAAAAAAAAA", "......LLLLL.", "....LLLLL...", "..LLLLL.....", ".LLLLL......", "AAAAAAAAAAAA", ".AAAAAAAAAAA", ".AAA........", ".A.........."}

func (c *Canvas) sprite(x, y int, s sprite, pal map[byte]Color) {
	c.pixels(x, y, len(s[0]), len(s), func(px, py int) Color { return pal[s[py][px]] })
}

func (c *Canvas) logo(x, y int, p core.Platform, small bool, t *Theme) {
	s := logoLarge[baseOrAll(p)]
	if small {
		s = logoSmall[baseOrAll(p)]
	}
	w, h := len(s[0]), (len(s)+1)/2
	if c.mono {
		b, wh := t.platformLogo(p), rgb(0xffffff)
		c.sprite(x, y, s, map[byte]Color{'B': b, 'W': wh, 'S': mix(b, wh, 0.55)})
		return
	}
	rect := Rect{x, y, w, h}
	img := logoImage(p, w, h, t)
	if c.logoProto != "" && c.graphicsOK {
		c.graphic(rect, img, c.logoProto, rect, t.Bg)
	} else {
		c.blit(rect, img)
	}
}

// logoSized draws the actual logo image at an exact cell footprint
// (compact sidebar icons), same graphics/fallback pipeline as logo.
func (c *Canvas) logoSized(x, y int, p core.Platform, w, h int, t *Theme) {
	rect := Rect{x, y, w, h}
	img := logoImage(p, w, h, t)
	if c.mono {
		c.blit(rect, img)
		return
	}
	if c.logoProto != "" && c.graphicsOK {
		c.graphic(rect, img, c.logoProto, rect, t.Bg)
	} else {
		c.blit(rect, img)
	}
}

// Text crab for terminals without colour, or with ASCII icons.
var crabText = map[petState][]string{
	petIdle:    {`\_/  \_/`, " (o  o) ", ` /|  |\ `},
	petTyping:  {`\_/  \_/`, " (o  o) ", ` \|  |/ `},
	petMessage: {`\_/  \_/`, " (^  ^)=", ` /|  |\ `},
	petAsleep:  {"    zZ  ", " (-  -) ", ` /|  |\ `},
	petSent:    {"        ", " (o  o)>", ` /|  |\ `},
}

// Hand-drawn crab sprites for normal cell rendering (main-branch
// method: art designed at cell size, two pixels per cell in height,
// not a big image downscaled). O body, e eyes, d legs, K outline/claws.
var crabCells = map[[2]int]sprite{
	{7, 3}: {"K.....K", ".OOOOO.", "OeOOOeO", "OOOOOOO", ".OOOOO.", "d.d.d.d"},
	{8, 4}: {"K......K", ".KOOOOOK.", "OOOOOOOO", "OeOOOOeO", "OOOOOOOO", ".OOOOOO.", ".dddddd.", "d.d..d.d"},
	{5, 2}: {"K...K", ".OOO.", "OeOeO", "d.d.d"},
	{9, 4}: {"K.......K", ".KOOOOOK.", "OOOOOOOOO", "OeOOOOOeO", "OOOOOOOOO", ".OOOOOOO.", ".ddddddd.", "d.d...d.d"},
}

func (c *Canvas) crabSprite(rect Rect, asleep bool) {
	s, ok := crabCells[[2]int{rect.W, rect.H}]
	if !ok {
		s = crabCells[[2]int{7, 3}]
	}
	pal := map[byte]Color{'O': rgb(0xe87440), 'e': rgb(0x2b1412), 'd': rgb(0xcc542c), 'K': rgb(0x2b1412)}
	if asleep {
		pal['e'] = rgb(0xe87440)
	}
	c.pixels(rect.X, rect.Y, len(s[0]), len(s), func(px, py int) Color {
		if px >= len(s[py]) {
			return 0
		}
		return pal[s[py][px]]
	})
}
