package tui

import "github.com/SaiArnav/ZetaChat/core"

// Theme is every colour the app uses, named by meaning. Nothing outside
// this file and the pixel art spells out a colour.
type Theme struct {
	Name  string
	Light bool

	Bg      Color // behind everything
	Surface Color // lists and side panels
	Raised  Color // composer, cards, menus
	Hover   Color
	Sel     Color // the selected thing in the focused pane
	SelDim  Color // the selected thing in other panes
	Bar     Color // header and status bar

	Text, Muted, Faint Color
	Accent, OnAccent   Color
	Good, Warn, Bad    Color
	Link               Color

	Telegram, WhatsApp, Local, Inbox Color

	Mine, Theirs Color // message planes

	// The penguin's habitat. It never uses the theme's own planes, so the
	// black back and the white belly both stay visible.
	SkyTop, SkyLow, Aurora, Snow, SnowShade, Ink Color

	Avatars []Color
}

// Spacing scale. Everything lines up on these.
const (
	gap  = 1
	gap2 = 2
)

var accents = map[string][2]Color{ // dark, light
	"krill":  {rgb(0xff8fa3), rgb(0xc92f55)},
	"ice":    {rgb(0x7fd4f5), rgb(0x0b6e99)},
	"aurora": {rgb(0x6ee7b7), rgb(0x0a7a55)},
	"amber":  {rgb(0xf7c35c), rgb(0x945800)},
	"violet": {rgb(0xb9a5ff), rgb(0x6a48c8)},
}

func newTheme(name, accent string) *Theme {
	a, ok := accents[accent]
	if !ok {
		a = accents["krill"]
	}
	if name == "light" {
		return &Theme{
			Name: "light", Light: true,
			Bg: rgb(0xf3f7fa), Surface: rgb(0xe6edf3), Raised: rgb(0xffffff), Hover: rgb(0xdbe5ed),
			Sel: rgb(0xc4d8e6), SelDim: rgb(0xd5e1ea), Bar: rgb(0xd3dfe8),
			Text: rgb(0x14232f), Muted: rgb(0x4d6373), Faint: rgb(0x8ea1b0),
			Accent: a[1], OnAccent: rgb(0xffffff),
			Good: rgb(0x0f7a48), Warn: rgb(0x8f5a00), Bad: rgb(0xb42318), Link: rgb(0x0b62b0),
			Telegram: rgb(0x1b86c4), WhatsApp: rgb(0x12894a), Local: rgb(0xa86400), Inbox: rgb(0x5a55b8),
			Mine: rgb(0xcfe6f3), Theirs: rgb(0xffffff),
			SkyTop: rgb(0x2f86a8), SkyLow: rgb(0x6fb9cf), Aurora: rgb(0x8fe0c4), Snow: rgb(0xd9eef6), SnowShade: rgb(0x9cc9da), Ink: rgb(0x0f1a2b),
			Avatars: []Color{rgb(0x3b6fb6), rgb(0x0f7f73), rgb(0x9a4f9e), rgb(0xb0532a), rgb(0x55702c), rgb(0x5b5fc0), rgb(0xa8395f), rgb(0x2b7a9a)},
		}
	}
	return &Theme{
		Name: "dark",
		Bg:   rgb(0x0e1a24), Surface: rgb(0x142430), Raised: rgb(0x1c3040), Hover: rgb(0x1a2d3b),
		Sel: rgb(0x2a4a60), SelDim: rgb(0x20384a), Bar: rgb(0x0a141c),
		Text: rgb(0xe4eef5), Muted: rgb(0x8fa6b6), Faint: rgb(0x55697a),
		Accent: a[0], OnAccent: rgb(0x10202b),
		Good: rgb(0x5fd08c), Warn: rgb(0xf0b849), Bad: rgb(0xff6f66), Link: rgb(0x7cc4ff),
		Telegram: rgb(0x37aee2), WhatsApp: rgb(0x2fd06a), Local: rgb(0xf5b83d), Inbox: rgb(0x9d97f2),
		Mine: rgb(0x1f4a63), Theirs: rgb(0x1b2f3d),
		SkyTop: rgb(0x2a7f9e), SkyLow: rgb(0x55abc4), Aurora: rgb(0x7fe0bd), Snow: rgb(0xcfe9f3), SnowShade: rgb(0x8fc0d3), Ink: rgb(0x0d1626),
		Avatars: []Color{rgb(0x4a7fc4), rgb(0x1f8f83), rgb(0xa45fa8), rgb(0xc0643a), rgb(0x68853a), rgb(0x6c70cc), rgb(0xb84a70), rgb(0x3a8cac)},
	}
}

func (t *Theme) platform(p core.Platform) Color {
	switch p.Base() {
	case core.PlatformTelegram:
		return t.Telegram
	case core.PlatformWhatsApp:
		return t.WhatsApp
	case core.PlatformLocal:
		return t.Local
	}
	return t.Inbox
}

func (t *Theme) avatar(name string) Color {
	h := uint32(2166136261)
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	return t.Avatars[h%uint32(len(t.Avatars))]
}
