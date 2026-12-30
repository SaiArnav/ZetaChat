package tui

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/SaiArnav/ZetaChat/core"
)

// Pictures of real frames, for looking at and for the README:
//
//	ZETA_SHOTS=/some/folder go test ./tui -run TestShots
const cellW, cellH = 12, 24

type fonts struct{ normal, bold, other font.Face }

func loadFonts(t *testing.T) fonts {
	face := func(names ...string) font.Face {
		for _, dir := range []string{os.Getenv("ZETA_FONTS"), "/usr/share/fonts", "/usr/local/share/fonts"} {
			var found string
			_ = filepath.Walk(dir, func(p string, i os.FileInfo, err error) error {
				if err == nil {
					for _, n := range names {
						if i.Name() == n {
							found = p
						}
					}
				}
				return nil
			})
			if found == "" {
				continue
			}
			b, err := os.ReadFile(found)
			if err != nil {
				continue
			}
			f, err := opentype.Parse(b)
			if err != nil {
				t.Fatal(err)
			}
			fc, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 19.8, DPI: 72, Hinting: font.HintingFull})
			if err != nil {
				t.Fatal(err)
			}
			return fc
		}
		t.Skipf("font %v is not installed", names)
		return nil
	}
	return fonts{face("JetBrainsMono-Regular.ttf", "DejaVuSansMono.ttf"), face("JetBrainsMono-Bold.ttf", "DejaVuSansMono-Bold.ttf"), face("DejaVuSansMono.ttf")}
}

func nrgba(c Color) color.NRGBA {
	r, g, b := c.parts()
	return color.NRGBA{uint8(r), uint8(g), uint8(b), 255}
}

func picture(c *Canvas, f fonts) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.W*cellW, c.H*cellH))
	fill := func(x0, y0, x1, y1 int, col Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(nrgba(col)), image.Point{}, draw.Src)
	}
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			cl := c.cells[y*c.W+x]
			X, Y := x*cellW, y*cellH
			if cl.s == "" {
				continue
			}
			w := cellW
			if cl.wide {
				w *= 2
			}
			fill(X, Y, X+w, Y+cellH, cl.st.BG)
			switch cl.s {
			case " ":
			case "▀":
				fill(X, Y, X+w, Y+cellH/2, cl.st.FG)
			case "▄":
				fill(X, Y+cellH/2, X+w, Y+cellH, cl.st.FG)
			case "▌":
				fill(X, Y, X+w/2, Y+cellH, cl.st.FG)
			case "▐":
				fill(X+w/2, Y, X+w, Y+cellH, cl.st.FG)
			case "│", "┃":
				d := 1
				if cl.s == "┃" {
					d = 2
				}
				fill(X+w/2-d, Y, X+w/2+d, Y+cellH, cl.st.FG)
			case "─":
				fill(X, Y+cellH/2-1, X+w, Y+cellH/2+1, cl.st.FG)
			case "▘", "▝", "▖", "▗", "▞", "▚", "▛", "▜", "▙", "▟", "█":
				// Quadrant cells (the no-graphics fallback): 2x2 blocks.
				bits := map[string]int{"▘": 1, "▝": 2, "▖": 4, "▗": 8, "▞": 6, "▚": 9, "▛": 7, "▜": 11, "▙": 13, "▟": 14, "█": 15}[cl.s]
				for i, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					if bits&(1<<i) != 0 {
						fill(X+d[0]*w/2, Y+d[1]*cellH/2, X+(d[0]+1)*w/2, Y+(d[1]+1)*cellH/2, cl.st.FG)
					}
				}
			default:
				fc := f.normal
				if cl.st.Bold {
					fc = f.bold
				}
				if _, ok := fc.GlyphAdvance([]rune(cl.s)[0]); !ok {
					fc = f.other
				}
				d := font.Drawer{Dst: img, Src: image.NewUniform(nrgba(cl.st.FG)), Face: fc, Dot: fixed.P(X, Y+cellH*3/4+1)}
				d.DrawString(cl.s)
				if cl.st.Under {
					fill(X, Y+cellH-3, X+w, Y+cellH-2, cl.st.FG)
				}
			}
		}
	}
	// Composite the graphics layer exactly as Windows Terminal would:
	// the Sixel/Kitty image over its cells, at native pixel size.
	for _, g := range c.graphics {
		b := g.img.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				p := g.img.RGBAAt(b.Min.X+x, b.Min.Y+y)
				if p.A == 0 {
					continue
				}
				X, Y := g.rect.X*cellW+x, g.rect.Y*cellH+y
				if X < 0 || Y < 0 || X >= img.Bounds().Dx() || Y >= img.Bounds().Dy() {
					continue
				}
				if p.A == 255 {
					img.SetNRGBA(X, Y, color.NRGBA{p.R, p.G, p.B, 255})
				} else {
					dst := img.NRGBAAt(X, Y)
					a := float64(p.A) / 255
					img.SetNRGBA(X, Y, color.NRGBA{
						uint8(float64(p.R)*a + float64(dst.R)*(1-a)),
						uint8(float64(p.G)*a + float64(dst.G)*(1-a)),
						uint8(float64(p.B)*a + float64(dst.B)*(1-a)), 255})
				}
			}
		}
	}
	return img
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestShots(t *testing.T) {
	// Simulate Windows Terminal: Sixel graphics on, as Arnav sees it.
	// (ZETA_SHOTS_CELLS=1 renders the no-graphics fallback instead.)
	if os.Getenv("ZETA_SHOTS_CELLS") == "" {
		t.Setenv("WT_SESSION", "shots")
	}
	dir := os.Getenv("ZETA_SHOTS")
	if dir == "" {
		t.Skip("set ZETA_SHOTS to a folder")
	}
	f := loadFonts(t)
	for _, size := range sizes[:3] {
		a := newApp(t, size[0], size[1], allPlatforms...)
		shot := func(name string) {
			savePNG(t, filepath.Join(dir, name+".png"), picture(a.m.draw(), f))
		}
		eachLook(func(theme, mode string) {
			a.m.goHome()
			a.m.setTheme(theme, mode)
			tag := theme + "-" + mode + "-" + map[int]string{80: "80x24", 120: "120x35", 150: "150x45"}[size[0]]
			a.m.pet = newPet(a.clock)
			a.m.applySettings()
			a.m.card = 0
			shot("home-" + tag)
			if size[0] == 80 {
				a.keys("1")
				shot("list-" + tag)
			}
			a.m.chat(chatKey{Platform: core.PlatformWhatsApp, ChatID: "trek"}).UnreadCount = 3
			a.open(core.PlatformWhatsApp, "trek")
			a.m.edit.set("On it, six seats by the window")
			a.m.replyTo = &a.m.open.msgs[5]
			a.m.pet = newPet(a.clock)
			a.m.applySettings()
			a.m.pet.event(petMessage, "3 new", a.clock)
			now := a.clock
			a.clock = now.Add(1200 * time.Millisecond)
			shot("chat-" + tag)
			a.m.set.SidebarCompact = true
			shot("chat-compact-" + tag)
			a.m.set.SidebarCompact = false
			a.clock = now
			a.m.edit.set("")
			a.m.replyTo = nil
		})
	}
}

// TestPetFrames writes every penguin in every state, as drawn on the
// composer's edge, frame by frame.
func TestPetFrames(t *testing.T) {
	if os.Getenv("ZETA_SHOTS_CELLS") == "" {
		t.Setenv("WT_SESSION", "shots")
	}
	dir := os.Getenv("ZETA_SHOTS")
	if dir == "" {
		t.Skip("set ZETA_SHOTS to a folder")
	}
	f := loadFonts(t)
	states := []string{"idle", "typing", "message", "peer", "sent", "offline", "poke", "asleep", "hover", "act", "file"}
	const W, H = 26, 8
	eachLook(func(theme, mode string) {
		th := newTheme(theme, mode, "auto")
		c := newCanvas(W*4+2, (H+1)*3, th.Bg)
		for k, kind := range []string{"crab"} {
			for i, st := range states {
				ox, oy := i%4*W+1, (k*3+i/4)*(H+1)
				border := Rect{ox, oy + H - 1, W - 1, 1}
				if th.Border == BorderNone {
					c.hline(border.X, border.Y, border.W, "▄", Style{FG: th.Raised})
				} else {
					c.hline(border.X, border.Y, border.W, "─", fg(th.Faint))
				}
				c.text(ox, oy+H, kind+" "+st, fg(th.Muted))
				start := time.Unix(1000, 0)
				p := newPet(start)
				p.kind = kind
				petEvents[st](p, start)
				d := 250 * time.Millisecond
				if st == "act" {
					d = time.Second
				}
				if st == "typing" {
					d = 170 * time.Millisecond
				}
				p.drawPerched(c, Rect{ox, oy, W - 1, H - 1}, border, false, th, start.Add(d))
			}
		}
		savePNG(t, filepath.Join(dir, "pets-"+theme+"-"+mode+".png"), picture(c, f))
	})
}

// TestLinkShots pictures the WhatsApp screen with a made-up code.
func TestLinkShots(t *testing.T) {
	dir := os.Getenv("ZETA_SHOTS")
	if dir == "" {
		t.Skip("set ZETA_SHOTS to a folder")
	}
	f := loadFonts(t)
	for _, s := range []struct {
		w, h        int
		theme, name string
	}{{80, 24, "aurora", "80x24"}, {120, 35, "aurora", "120x35"}, {120, 35, "ledger", "120x35"}, {120, 35, "frame", "120x35"}, {150, 45, "aurora", "150x45"}} {
		a := linkable(t, s.w, s.h)
		a.m.setTheme(s.theme, "dark")
		a.press("3")
		a.wa.codes <- sampleCode
		a.pump()
		savePNG(t, filepath.Join(dir, "link-"+s.theme+"-"+s.name+".png"), picture(a.m.draw(), f))
	}
}

// TestPopupShots pictures the menus, the search and the picture viewer.
func TestPopupShots(t *testing.T) {
	dir := os.Getenv("ZETA_SHOTS")
	if dir == "" {
		t.Skip("set ZETA_SHOTS to a folder")
	}
	f := loadFonts(t)
	for _, s := range []struct {
		w, h int
		name string
	}{{80, 24, "80x24"}, {120, 35, "120x35"}} {
		a := newApp(t, s.w, s.h, allPlatforms...)
		shot := func(name string) {
			savePNG(t, filepath.Join(dir, name+"-"+s.name+".png"), picture(a.m.draw(), f))
			a.m.closePopup()
		}
		a.open(core.PlatformWhatsApp, "trek")
		a.keys("ctrl+k")
		shot("commands")
		a.m.openSearch()
		a.typeText("dra")
		a.run(a.m.pop.typed("dra"))
		shot("search")
		a.pickMsg("I can bring")
		shot("picked")
		a.pickMsg("I can bring")
		a.keys("enter")
		shot("actions")
		a.pickMsg("I can bring")
		a.keys("e")
		shot("editing")
		a.keys("esc")
		a.open(core.PlatformWhatsApp, "mum")
		a.pickMsg("Photo")
		a.keys("o")
		shot("photo")
		a.keys("esc")
	}
}

// TestTelegramShots pictures setting up Telegram and signing in.
func TestTelegramShots(t *testing.T) {
	dir := os.Getenv("ZETA_SHOTS")
	if dir == "" {
		t.Skip("set ZETA_SHOTS to a folder")
	}
	f := loadFonts(t)
	for _, s := range []struct {
		w, h int
		name string
	}{{80, 24, "80x24"}, {120, 35, "120x35"}} {
		a := linkable(t, s.w, s.h)
		shot := func(name string) {
			savePNG(t, filepath.Join(dir, "tg-"+name+"-"+s.name+".png"), picture(a.m.draw(), f))
		}
		a.press("2")
		a.typeText("12345")
		shot("setup")
		a.press("esc")
		a.toPhone()
		for _, q := range []struct {
			k             core.PromptKind
			hint, problem string
			typed         string
		}{
			{core.PromptPhone, "International format, for example +15550100", "", "+15550100"},
			{core.PromptCode, "Telegram sent the code to the Telegram app on your other devices. Leave empty and press enter to get it another way", "That code is not right. Check it and try again", "246"},
			{core.PromptPassword, "Your two-step verification password (hint: the usual)", "", "hunter two"},
		} {
			a.tg.ask(q.k, q.hint, q.problem)
			a.pump()
			a.typeText(q.typed)
			shot(string(q.k))
		}
	}
}

func TestSettingsShots(t *testing.T) {
	dir := os.Getenv("ZETA_SHOTS")
	if dir == "" {
		t.Skip("set ZETA_SHOTS to a folder")
	}
	f := loadFonts(t)
	for _, s := range []struct {
		w, h int
		name string
	}{{80, 24, "80x24"}, {120, 35, "120x35"}} {
		a := newApp(t, s.w, s.h, allPlatforms...)
		shot := func(name string) {
			savePNG(t, filepath.Join(dir, "set-"+name+"-"+s.name+".png"), picture(a.m.draw(), f))
		}
		a.m.welcome()
		shot("welcome")
		a.keys("esc")
		shot("penguin")
		a.keys("esc", ",")
		shot("settings")
		a.keys("esc", "?")
		shot("keys")
		a.keys("esc")
		a.open(core.PlatformWhatsApp, "trek")
		a.typeText("/theme")
		a.keys("enter", "down", "down", "down")
		shot("theme")
		a.keys("esc")
		a.typeText("/pet")
		a.keys("enter", "down")
		shot("pet")
	}
}
