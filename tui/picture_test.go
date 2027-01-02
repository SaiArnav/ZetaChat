package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/vt"
)

// photo writes a picture with fine detail, so that a preview made from
// anything but the full file shows.
func photo(t *testing.T, w, h int) string {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 60, 255})
		}
	}
	p := filepath.Join(t.TempDir(), "holiday.png")
	f, _ := os.Create(p)
	defer f.Close()
	if err := png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	return p
}

func (a *app) wait(what string, ok func() bool) {
	a.t.Helper()
	for i := 0; i < 400; i++ {
		a.settle()
		_ = a.m.View()
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.t.Fatalf("waited too long: %s\n%s", what, a.screen())
}

func (a *app) addPhoto(id, path string) {
	msg := core.Message{ID: id, Platform: wa, ChatID: "mum", Timestamp: a.clock, Attachments: []core.Attachment{{Kind: core.KindPhoto, FileName: filepath.Base(path), URL: path}}}
	if err := a.m.store.SaveMessages([]core.Message{msg}); err != nil {
		a.t.Fatal(err)
	}
	a.m.reload()
	a.m.open.picked = len(a.m.open.msgs) - 1
	a.m.focus = focusMessages
}

func viewing(t *testing.T, proto graphics.Protocol) (*app, *bytes.Buffer) {
	a := newApp(t, 120, 35, allPlatforms...)
	var out bytes.Buffer
	a.m.useScreen(graphics.New(&out, proto, 10, 20))
	a.m.set.Photos = false // only the viewer has a picture
	a.open(wa, "mum")
	a.addPhoto("big", photo(t, 1600, 1200))
	a.keys("o")
	a.wait("the picture", func() bool { return a.m.view != nil })
	return a, &out
}

func TestViewerUsesTheFullFile(t *testing.T) {
	a, _ := viewing(t, graphics.Sixel)
	if b := a.m.view.img.Bounds(); b.Dx() != 1600 || b.Dy() != 1200 {
		t.Fatalf("shows %v", b)
	}
	a.mustShow("holiday.png", "1600 x 1200")
}

func TestViewerSendsRealPictureAndErasesIt(t *testing.T) {
	a, out := viewing(t, graphics.Sixel)
	a.wait("picture", func() bool { return strings.Contains(a.m.View(), ";viewer\x1b") })
	_, _ = a.m.opt.Screen.Write([]byte(a.m.OnGlass().View()))
	if !strings.Contains(out.String(), "\x1bP") {
		t.Fatal("no sixel was sent")
	}
	// The last row would scroll the window.
	rows := strings.Split(a.m.View(), "\n")
	if strings.Contains(rows[len(rows)-1], ";viewer\x1b") {
		t.Fatal("picture on the last row")
	}
	with := rows[10]
	a.keys("esc")
	rows = strings.Split(a.m.View(), "\n")
	if strings.Contains(a.m.View(), ";viewer\x1b") || rows[10] == with {
		t.Fatal("the picture stays after closing")
	}
}

// The owner's report: with settings open, the pictures and logos beside the box
// were blurred. They were drawn as blocks, faded towards the background.
func TestAPopupLeavesThePicturesBesideItSharp(t *testing.T) {
	for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.Kitty} {
		g := newGlass(t, proto, 150, 45)
		g.m.plats[wa] = &faces{Adapter: g.demo[wa], ver: map[string]string{"mum": "1", "trek": "2", "priya": "3"}, calls: map[string]int{}}
		g.m.pet.on = false // it moves
		g.open(wa, "trek")
		still := func() {
			g.wait("pictures", func() bool { g.show(); return g.m.pics.idle() && g.m.faces.idle() && g.m.photos.idle() })
		}
		still()
		before := g.m.draw()
		g.show()
		for _, open := range []func(){func() { g.run(g.m.openSettings()) }, func() { g.run(g.m.openAbout()) }, func() { g.keys("ctrl+k") }} {
			open()
			still()
			g.check("a popup over the chat")
			now := g.m.draw()
			box := Rect{}
			for _, z := range now.zones {
				if z.ID == "popup" {
					box = z.Rect
				}
			}
			if box.W == 0 {
				t.Fatal("no popup")
			}
			for y := 1; y < now.H-1; y++ {
				for x := range now.W {
					if box.in(x, y) {
						if g.term.Cells[y][x].Pic != "" && now.at(x, y).pic == 0 {
							t.Fatalf("a picture shines through the popup at %d,%d", x, y)
						}
						continue
					}
					a, b := before.at(x, y), now.at(x, y)
					if a.st != b.st || a.pic != b.pic {
						t.Fatalf("%v: %d,%d beside the popup has changed: %v %v", proto, x, y, a, b)
					}
					if (b.pic != 0) != (g.term.Cells[y][x].Pic != "") {
						t.Fatalf("%v: the picture at %d,%d is not sharp any more", proto, x, y)
					}
				}
			}
			g.keys("esc")
			still()
		}
	}
}

func TestWhatCoversAPictureIsDrawnOverIt(t *testing.T) {
	for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.Kitty, graphics.ITerm2} {
		var out bytes.Buffer
		s := graphics.New(&out, proto, 10, 20)
		im := image.NewRGBA(image.Rect(0, 0, 50, 50))
		draw.Draw(im, im.Rect, image.White, image.Point{}, draw.Src)
		_ = s.Prepare("p", im, 20, 8)
		c := newCanvas(40, 10, rgb(0))
		c.pane = "x"
		c.place(s, "p", Rect{2, 1, 20, 8}, nil)
		c.fill(Rect{5, 3, 4, 2}, rgb(0x112233))
		c.text(5, 3, "漢ab", fg(rgb(0xffffff)))
		c.fill(Rect{0, 6, 40, 1}, rgb(0x112233)) // all of it
		_, _ = s.Write([]byte(s.Show(graphics.Frame{W: 40, H: 10, Rows: strings.Split(c.encode(0), "\n")})))
		v := vt.New(40, 10)
		_, _ = v.Write(out.Bytes())
		for y := range 10 {
			for x := range 40 {
				want := x >= 2 && x < 22 && y >= 1 && y < 9 && y != 6 && !(x >= 5 && x < 9 && (y == 3 || y == 4))
				if got := v.Cells[y][x].Pic != ""; got != want {
					t.Fatalf("%v: picture at %d,%d: %v", proto, x, y, got)
				}
			}
		}
		if !strings.Contains(v.Text()[3], "漢ab") {
			t.Errorf("%v: %q", proto, v.Text()[3])
		}
	}
}

func TestZoomPanFitAndNext(t *testing.T) {
	a, _ := viewing(t, graphics.None)
	full := a.m.view.crop(100, 40)
	a.keys("+", "+")
	z := a.m.view.crop(100, 40)
	if z.Dx() >= full.Dx() {
		t.Fatalf("no zoom: %v then %v", full, z)
	}
	a.keys("right")
	if r := a.m.view.crop(100, 40); r.Min.X <= z.Min.X {
		t.Fatalf("no pan: %v then %v", z, r)
	}
	for i := 0; i < 50; i++ {
		a.keys("right", "down")
	}
	if r := a.m.view.crop(100, 40); r.Max.X != 1600 || r.Max.Y != 1200 {
		t.Fatalf("pan left the picture: %v", r)
	}
	for i := 0; i < 30; i++ {
		a.keys("+")
	}
	if r := a.m.view.crop(100, 40); r.Empty() || r.Dx() < 10 {
		t.Fatalf("zoomed to %v", r)
	}
	a.keys("0")
	if r := a.m.view.crop(100, 40); r != full {
		t.Fatalf("fit gives %v, want %v", r, full)
	}
	a.keys("p")
	a.mustShow("balcony.jpg")
	a.keys("n")
	a.mustShow("holiday.png")
	a.keys("n")
	a.mustShow("holiday.png")
	a.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	a.mustShow("holiday.png")
	a.keys("esc")
	if a.m.view != nil {
		t.Fatal("esc does not close")
	}
}

func TestQuadrantsShowTwiceTheColumns(t *testing.T) {
	c := newCanvas(4, 2, rgb(0))
	im := image.NewRGBA(image.Rect(0, 0, 8, 4)) // white columns every other pixel
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			v := uint8(255 * (x % 2))
			im.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	c.quads(Rect{0, 0, 4, 2}, im)
	if got := rows(c)[0]; got != "▌▌▌▌" && got != "▐▐▐▐" {
		t.Fatalf("%q", got)
	}
}

func TestLongFindTextStaysInItsBox(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.keys("1", "/")
	a.typeText(strings.Repeat("abcdefgh", 10) + "END")
	a.mustShow("END")
	if s := a.screen(); strings.Contains(s, "abcdefghabcdefghabcdefghabcdefghabcdefgh") {
		t.Fatalf("it spills over\n%s", s)
	}
}

// What I sent opens from my own copy, under the name it had.
func TestSentPhotoOpensTheOriginal(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	a.m.attach(photo(t, 900, 700))
	a.keys("enter")
	a.wait("it is sent", func() bool { return len(a.m.queue) == 0 })
	a.m.reload()
	a.pickMsg("Photo")
	a.m.open.picked = len(a.m.open.msgs) - 1
	a.keys("o")
	a.wait("the picture", func() bool { return a.m.view != nil })
	if a.m.view == nil || a.m.view.title != "holiday.png" || a.m.view.img.Bounds().Dx() != 900 {
		t.Fatalf("%+v\n%s", a.m.view, a.screen())
	}
}

// One picture that makes the program stumble must not end it, and the others
// are still made.
func TestPictureThatCrashesIsOnlyMissing(t *testing.T) {
	a := newApp(t, 100, 30)
	l := a.m.pics
	good := func() (image.Image, image.Rectangle, error) {
		im := image.NewRGBA(image.Rect(0, 0, 8, 8))
		return im, im.Rect, nil
	}
	l.need(picJob{key: "bad", cols: 2, rows: 1, load: func() (image.Image, image.Rectangle, error) { panic("bad file") }})
	l.need(picJob{key: "worse", cols: 2, rows: 1, load: good, over: func(*image.RGBA) { panic("late") }})
	l.need(picJob{key: "good", cols: 2, rows: 1, load: good})
	a.wait("the good picture", func() bool { return l.old("good") != nil && l.failed("bad") })
}
