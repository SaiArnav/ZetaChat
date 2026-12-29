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
	core.PlatformDiscord:  {"...BBBBBB...", ".BBBBBBBBBB.", ".BBBBBBBBBB.", "BBBWWBBWWBBB", "BBWWWWWWWWBB", "BWWWWWWWWWWB", "BWWBBWWBBWWB", "BWWBBWWBBWWB", "BWWWWWWWWWWB", ".BWWBBBBWWB.", ".BBBBBBBBBB.", "...BBBBBB..."},
}

var logoSmall = map[core.Platform]sprite{
	core.PlatformTelegram: {".BBBBBB.", "BBBBBBWB", "BBBBWWWB", "BBWWSWWB", "BWWSWWBB", "BBBSWWBB", "BBBBBWBB", ".BBBBBB."},
	core.PlatformWhatsApp: {".BBBBBB.", "BBWBBBBB", "BWWBBBBB", "BWWBBBBB", "BBWWBWBB", "BBBWWWWB", "BBBBWWB.", "BB.BB..."},
	core.PlatformAll:      {"BBBBBBBBBB", "WBBBBBBBBW", "BWBBBBBBWB", "BBWBBBBWBB", "BBBWBBWBBB", "BBBBWWBBBB", "BBBBBBBBBB", "BBBBBBBBBB"},
	core.PlatformLocal:    {"..BBBBBBBB..", ".BWWWWWWWWB.", "BWWBBBBBBWWB", "BBBBWWWWBBBB", "BBBWWBBWWBBB", "BBBBBBBBBBBB", ".BBBBWWBBBB.", "..BBBWWBBB.."},
	core.PlatformDiscord:  {".BBBBBB.", "BBBBBBBB", "BBWBBWBB", "BWWWWWWB", "BWBWWBWB", "BWWWWWWB", "BBWBBWBB", ".BBBBBB."},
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
	b, w := t.platformLogo(p), rgb(0xffffff)
	c.sprite(x, y, s, map[byte]Color{'B': b, 'W': w, 'S': mix(b, w, 0.55)})
}

// Penguins. K black, W white, E eye, O orange, R scarf, hat or badge,
// S a lighter shade of it.
//
// Home: the big one on the ice strip.
var penguinHome = map[string][2]sprite{ // standing, waving
	"pebble": {{"..KKKKKKKKKK..", ".KKKKKKKKKKKK.", ".KKWWWKKWWWKK.", ".KKWEWKKWEWKK.", ".KKWWWOOWWWKK.", ".RRRRRRRRRRRR.", "KKRRWWWWWWWWKK", "KKRRWWWWWWWWKK", "KKWWWWWWWWWWKK", ".KWWWWWWWWWWK.", ".KKWWWWWWWWKK.", "..OOO....OOO.."}, {"KK..KKKKKKKKKK....", "KK.KKKKKKKKKKKK...", "KK.KKWWWKKWWWKK...", "KKKKKWEWKKWEWKK...", ".KKKKWWWOOWWWKK...", "...RRRRROORRRRR...", "...KRRWWWWWWWWKKK.", "...KRRWWWWWWWWWKKK", "...KWWWWWWWWWWK.KK", "...KKWWWWWWWWKK...", "....OOO....OOO....", ".................."}},
	"ziggy":  {{"....RRRRRRR...", "...RRRRRRRRR..", ".KKSSSSSSSSKK.", ".KWWWWWWWWWWK.", ".KWEEWWWWEEWK.", ".KWEEWOOWEEWK.", ".KWWWWOOWWWWK.", "KKKKWWWWWWKKKK", "KKKWWWWWWWWKKK", "K.KWWWWWWWWK.K", "..KWWWWWWWWK..", "..OOOO..OOOO.."}, {"....RRRRRRR...", "K..RRRRRRRRR.K", "KKKSSSSSSSSKKK", "KKWWWWWWWWWWKK", ".KWEWWWWWWEWK.", ".KWWEWOOWEWWK.", ".KWWWWOOWWWWK.", ".KKKWWWWWWKKK.", "..KWWWWWWWWK..", "..KWWWWWWWWK..", "..OOOO..OOOO..", ".............."}},
	"bloc":   {{"..KKKKKKKKKKKK..", "..KKKKKKKKKKKK..", "..KKEEKKKKEEKK..", "..KKEEKOOKEEKK..", "..KKKKOOOOKKKK..", "KKKKWWWWWWWWKKKK", "KKKWWWWWWWWWWKKK", "..KWWWWRRWWWWK..", "..KWWWWWWWWWWK..", "..KKWWWWWWWWKK..", "..OOO......OOO.."}, {"KK..KKKKKKKKKK..KK", "KK.KKKKKKKKKKKK.KK", "KK.KEEKKKKKKEEK.KK", "KKKKEEKKOOKKEEKKKK", ".KKKKKKOOOOKKKKKK.", "...KKWWWWWWWWKK...", "...KWWWWWWWWWWK...", "...KWWWWRRWWWWK...", "...KWWWWWWWWWWK...", "...OOO......OOO...", ".................."}},
}

// Perched on the composer: seven pixels of body, the feet go on the border.
type perchedArt struct {
	awake, blink, squeak, asleep, slide sprite
}

var penguinPerched = map[string]perchedArt{
	"pebble": {
		awake:  sprite{".KKKKK.", ".KWKWK.", ".KKOKK.", ".RRRRR.", "KWWWWWK", "KWWWWWK", ".WWWWW."},
		blink:  sprite{".KKKKK.", ".KKKKK.", ".KKOKK.", ".RRRRR.", "KWWWWWK", "KWWWWWK", ".WWWWW."},
		squeak: sprite{".KKKKK.", ".KWKWK.", ".KOOOK.", ".RRRRR.", "KWWWWWK", "KWWWWWK", ".WWWWW."},
		asleep: sprite{".KKKKK.", ".KKKKK.", ".KKOKK.", "KRRRRRK", "KWWWWWK"},
		slide:  sprite{"......KKK.", ".KKKKRKWKO", "OKWWWRKKK.", "OWWWWR...."},
	},
	"ziggy": {
		awake:  sprite{"..RRR..", ".RRRRR.", "KWEWEWK", "KWWOWWK", "KWWWWWK", "KWWWWWK", ".WWWWW."},
		blink:  sprite{"..RRR..", ".RRRRR.", "KWWWWWK", "KWWOWWK", "KWWWWWK", "KWWWWWK", ".WWWWW."},
		squeak: sprite{"..RRR..", ".RRRRR.", "KWEWEWK", "KWOOOWK", "KWWWWWK", "KWWWWWK", ".WWWWW."},
		asleep: sprite{"..RRR..", ".RRRRR.", "KWWWWWK", "KWWOWWK", "KWWWWWK"},
		slide:  sprite{"......KRR.", ".KKKKKWWRR", "OKWWWWEWR.", "OWWWWWWO.."},
	},
	"bloc": {
		awake:  sprite{"KKKKKKK", "KWKKKWK", "KKKOKKK", "KKWWWKK", "KWWRWWK", "KWWWWWK", "KWWWWWK"},
		blink:  sprite{"KKKKKKK", "KKKKKKK", "KKKOKKK", "KKWWWKK", "KWWRWWK", "KWWWWWK", "KWWWWWK"},
		squeak: sprite{"KKKKKKK", "KWKKKWK", "KKOOOKK", "KKWWWKK", "KWWRWWK", "KWWWWWK", "KWWWWWK"},
		asleep: sprite{"KKKKKKK", "KKKKKKK", "KKKOKKK", "KKWWWKK", "KWWWWWK"},
		slide:  sprite{"......KKK.", ".KKKKKKWKO", "OKWWWKKKK.", "OWWRWWK..."},
	},
}

// The large perched size reuses the penguins' ten pixel wide bodies.
var penguinPerchedLarge = map[string]perchedArt{
	"pebble": {awake: sprite{".KKKKKKKK.", ".KWWKKWWK.", ".KWEOOEWK.", ".RRRRRRRR.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, blink: sprite{".KKKKKKKK.", ".KKKKKKKK.", ".KKKOOKKK.", ".RRRRRRRR.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, squeak: sprite{".KKKKKKKK.", ".KEWKKWEK.", ".KWEOOEWK.", ".RRRRRRRR.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, asleep: sprite{".KKKKKKKK.", ".KKKKKKKK.", ".KKKOOKKK.", ".RRRRRRRR.", "KKWWWWWWKK", ".KWWWWWWK."}, slide: sprite{"..........KKKK..", "..KKKKKKKRKWWKO.", "KKKKKKKKKRKEWKOO", "OOWWWWWWWRKKKK..", ".OWWWWWWWR......"}},
	"ziggy":  {awake: sprite{"..RRRRRR..", ".KSSSSSSK.", ".KWWWWWWK.", ".KEWOOWEK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, blink: sprite{"..RRRRRR..", ".KSSSSSSK.", ".KWWWWWWK.", ".KWWOOWWK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, squeak: sprite{"..RRRRRR..", ".KSSSSSSK.", ".KEWWWWEK.", ".KWEOOEWK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, asleep: sprite{"..RRRRRR..", ".KSSSSSSK.", ".KWWWWWWK.", ".KWWOOWWK.", "KKWWWWWWKK", ".KWWWWWWK."}, slide: sprite{"..........KSRR..", "..KKKKKKKKWWSRR.", "KKKKKKKKKKWESRR.", "OOWWWWWWWWWWOO..", ".OWWWWWWWWK....."}},
	"bloc":   {awake: sprite{".KKKKKKKK.", ".KWKKKKWK.", ".KKKOOKKK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWRRWWK.", ".KWWWWWWK."}, blink: sprite{".KKKKKKKK.", ".KKKKKKKK.", ".KKKOOKKK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWRRWWK.", ".KWWWWWWK."}, squeak: sprite{".KKKKKKKK.", ".KWKKKKWK.", ".KKOOOOKK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWRRWWK.", ".KWWWWWWK."}, asleep: sprite{".KKKKKKKK.", ".KKKKKKKK.", ".KKKOOKKK.", "KKWWWWWWKK", "KKWWWWWWKK", ".KWWWWWWK."}, slide: sprite{"..........KKKK..", "..KKKKKKKKKKKKO.", "KKKKKKKKKKKWKKOO", "OOWWWWRRWWKKKK..", ".OWWWWWWWW......"}},
}

var mailIcon = sprite{"VMMMV", "MVMVM", "MMVMM"}

// Text penguins for terminals without colour, or with ASCII icons.
var penguinText = map[petState][]string{
	petIdle:    {" .--. ", "( o>o)", "/(  )\\"},
	petTyping:  {" .--. ", "( o>o)", "\\(  )/"},
	petMessage: {" .--. ", "( ^>^)", "/(  )="},
	petAsleep:  {"    zZ", " .--. ", "( ->-)"},
	petSent:    {"      ", " ____ ", "/___o>"},
}
