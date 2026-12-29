package tui

import (
	"math"

	"github.com/SaiArnav/ZetaChat/core"
)

// Border is how a theme separates its parts.
type Border int

const (
	BorderNone  Border = iota // aurora: planes of colour
	BorderLine                // ledger: thin lines
	BorderRound               // frame: rounded boxes
)

// Theme is everything that makes one look: layout (the skin), borders and
// colours, named by meaning. Nothing outside this file, the skins and the
// pixel art spells out a colour.
type Theme struct {
	Name, Mode string
	Light      bool
	Border     Border
	skin       skin

	Bg      Color // behind everything
	Surface Color // lists and side panels
	Raised  Color // composer, cards, menus
	Sel     Color // the selected thing
	Bar     Color // header and status bar

	Text, Muted, Faint Color // Faint is for lines and ornaments, not for words
	Accent, OnAccent   Color
	Good, Warn, Bad    Color
	Link               Color
	Mine, Theirs       Color // message planes

	logo, word map[core.Platform]Color // the brand colour, and a shade of it that reads as text

	// The penguin's world. It never uses the theme's own planes, so the black
	// back and the white belly both stay visible.
	SkyTop, SkyLow, Aurora, Snow, SnowShade, Flake, Ice, Ink Color

	Avatars []Color
}

type palette struct {
	bg, surface, raised, sel, bar, text, muted, faint, accent, good, warn, link uint32
	tg, wa, local, inbox, mine, theirs                                          uint32
}

var palettes = map[[2]string]palette{
	{"aurora", "dark"}:  {bg: 0x0e1a24, surface: 0x142430, raised: 0x1c3040, sel: 0x2a4a60, bar: 0x0a141c, text: 0xe4eef5, muted: 0x8fa6b6, faint: 0x55697a, accent: 0xff8fa3, good: 0x5fd08c, warn: 0xf0b849, link: 0x7cc4ff, tg: 0x37aee2, wa: 0x25c45f, local: 0xf5b83d, inbox: 0x9d97f2, mine: 0x1f4a63, theirs: 0x1b2f3d},
	{"aurora", "light"}: {bg: 0xf3f7fa, surface: 0xe3ebf1, raised: 0xffffff, sel: 0xc0d6e5, bar: 0xd0dde6, text: 0x14232f, muted: 0x4d6373, faint: 0x8ea1b0, accent: 0xc92f55, good: 0x0f7a48, warn: 0x8f5a00, link: 0x0b62b0, tg: 0x1b86c4, wa: 0x12894a, local: 0xb87200, inbox: 0x5a55b8, mine: 0xcfe6f3, theirs: 0xffffff},
	{"ledger", "dark"}:  {bg: 0x191521, surface: 0x191521, raised: 0x241e2f, sel: 0x3a3050, bar: 0x191521, text: 0xeee9f5, muted: 0xa598b8, faint: 0x5b5070, accent: 0xf7c35c, good: 0x7fd49a, warn: 0xf7c35c, link: 0x9cc4ff, tg: 0x4bb4e6, wa: 0x37cc70, local: 0xf0a13a, inbox: 0xb9a5ff, mine: 0x241e2f, theirs: 0x191521},
	{"ledger", "light"}: {bg: 0xf7f4fb, surface: 0xf7f4fb, raised: 0xebe5f4, sel: 0xdad0ec, bar: 0xf7f4fb, text: 0x241c33, muted: 0x67597d, faint: 0xb5a9c8, accent: 0x8a5200, good: 0x18713c, warn: 0x8a5200, link: 0x2358b8, tg: 0x1878b4, wa: 0x14803f, local: 0xa65f00, inbox: 0x6a48c8, mine: 0xebe5f4, theirs: 0xf7f4fb},
	{"frame", "dark"}:   {bg: 0x0d1f1e, surface: 0x0d1f1e, raised: 0x16302e, sel: 0x1f4643, bar: 0x0d1f1e, text: 0xe3f3ef, muted: 0x8db3ab, faint: 0x3f6660, accent: 0x6ee7b7, good: 0x6ee7b7, warn: 0xf2bf5b, link: 0x8fd0ff, tg: 0x37aee2, wa: 0x2fd06a, local: 0xf5b83d, inbox: 0xa9a3f5, mine: 0x1c4f47, theirs: 0x1a3532},
	{"frame", "light"}:  {bg: 0xf1f8f5, surface: 0xf1f8f5, raised: 0xe2efea, sel: 0xc9e4da, bar: 0xf1f8f5, text: 0x10302a, muted: 0x4b6f66, faint: 0x9dbdb3, accent: 0x0a7a55, good: 0x0a7a55, warn: 0x8f5a00, link: 0x0b62b0, tg: 0x1b86c4, wa: 0x12894a, local: 0xb87200, inbox: 0x5a55b8, mine: 0xc3e6d8, theirs: 0xffffff},
}

var accents = map[string][2]Color{ // dark, light
	"krill":  {rgb(0xff8fa3), rgb(0xc92f55)},
	"ice":    {rgb(0x7fd4f5), rgb(0x0b6e99)},
	"aurora": {rgb(0x6ee7b7), rgb(0x0a7a55)},
	"amber":  {rgb(0xf7c35c), rgb(0x8a5200)},
	"violet": {rgb(0xb9a5ff), rgb(0x6a48c8)},
}

// newTheme builds one of the six looks. Unknown names give the default.
// accent "auto" is the theme's own.
func newTheme(name, mode, accent string) *Theme {
	light := mode == "light"
	if !light {
		mode = "dark"
	}
	p, ok := palettes[[2]string{name, mode}]
	if !ok {
		name = "aurora"
		p = palettes[[2]string{name, mode}]
	}
	t := &Theme{
		Name: name, Mode: mode, Light: light,
		Bg: rgb(p.bg), Surface: rgb(p.surface), Raised: rgb(p.raised), Sel: rgb(p.sel), Bar: rgb(p.bar),
		Text: rgb(p.text), Faint: rgb(p.faint), Mine: rgb(p.mine), Theirs: rgb(p.theirs),
		SkyTop: rgb(0x1f6f92), SkyLow: rgb(0x58b4cb), Aurora: rgb(0x74e0b8), Snow: rgb(0xcfe9f3), SnowShade: rgb(0x86b9cd),
		Flake: rgb(0xe8f7fc), Ice: rgb(0x8fd3ea), Ink: rgb(0x101a30),
		Avatars: []Color{rgb(0x3f73b5), rgb(0x1a7f74), rgb(0x9a559e), rgb(0xb0582f), rgb(0x5d7833), rgb(0x6266c2), rgb(0xb04468), rgb(0x2f7d9b)},
	}
	switch name {
	case "aurora":
		t.skin = auroraSkin{}
	case "ledger":
		t.Border, t.skin = BorderLine, ledgerSkin{}
	case "frame":
		t.Border, t.skin = BorderRound, frameSkin{}
	}
	bad, i := rgb(0xff7b72), 0
	if light {
		bad, i = rgb(0xb42318), 1
		t.SkyTop, t.SkyLow, t.Aurora = rgb(0x3a93b8), rgb(0x86cbdd), rgb(0x9aedd0)
		t.Snow, t.SnowShade, t.Flake, t.Ice = rgb(0xe4f4f9), rgb(0xa3cddc), rgb(0xffffff), rgb(0x5fb4d2)
	}
	t.Accent = rgb(p.accent)
	if a, ok := accents[accent]; ok {
		t.Accent = a[i]
	}
	t.OnAccent = rgb(0xffffff)
	if contrast(rgb(0x14161c), t.Accent) > contrast(t.OnAccent, t.Accent) {
		t.OnAccent = rgb(0x14161c)
	}
	// Whatever is used for words must be readable on every plane it can be on.
	planes := []Color{t.Bg, t.Surface, t.Raised, t.Sel, t.Bar, t.Mine, t.Theirs}
	read := func(c Color) Color { return readable(c, t.Text, planes) }
	t.Muted, t.Good, t.Warn, t.Link, t.Bad = read(rgb(p.muted)), read(rgb(p.good)), read(rgb(p.warn)), read(rgb(p.link)), read(bad)
	t.logo = map[core.Platform]Color{core.PlatformTelegram: rgb(p.tg), core.PlatformWhatsApp: rgb(p.wa), core.PlatformLocal: rgb(p.local), core.PlatformDiscord: rgb(0x5865f2), core.PlatformAll: rgb(p.inbox)}
	t.word = map[core.Platform]Color{}
	for k, c := range t.logo {
		t.word[k] = read(c)
	}
	return t
}

// readable moves c towards the text colour until it has 4.5:1 on every plane.
func readable(c, text Color, planes []Color) Color {
	for i := 0; i <= 20; i++ {
		x, ok := mix(c, text, float64(i)/20), true
		for _, p := range planes {
			ok = ok && contrast(x, p) >= 4.5
		}
		if ok {
			return x
		}
	}
	return text
}

func luminance(c Color) float64 {
	r, g, b := c.parts()
	f := func(v int) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
}

// contrast is the WCAG ratio, 1 to 21.
func contrast(a, b Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// accentText is the accent for words; the plain accent is for fills and marks.
func (t *Theme) accentText() Color {
	return readable(t.Accent, t.Text, []Color{t.Bg, t.Surface, t.Raised, t.Sel, t.Bar, t.Mine, t.Theirs})
}

func (t *Theme) platformLogo(p core.Platform) Color { return t.logo[baseOrAll(p)] }
func (t *Theme) platformWord(p core.Platform) Color { return t.word[baseOrAll(p)] }

func baseOrAll(p core.Platform) core.Platform {
	switch b := p.Base(); b {
	case core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal, core.PlatformDiscord:
		return b
	}
	return core.PlatformAll
}

func (t *Theme) avatar(name string) Color {
	h := uint32(2166136261)
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	return t.Avatars[h%uint32(len(t.Avatars))]
}

// sender is a person's colour as text.
func (t *Theme) sender(name string) Color {
	c := t.avatar(name)
	if !t.Light {
		c = mix(c, rgb(0xffffff), 0.35)
	}
	return readable(c, t.Text, []Color{t.Bg, t.Surface, t.Theirs})
}
