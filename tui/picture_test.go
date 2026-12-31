package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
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

func TestPopupOverPictureHidesOnlyThoseRows(t *testing.T) {
	c := newCanvas(40, 10, rgb(0))
	s := graphics.New(&bytes.Buffer{}, graphics.Sixel, 10, 20)
	_ = s.Prepare("p", image.NewRGBA(image.Rect(0, 0, 50, 50)), 20, 8)
	c.place(s, "p", Rect{2, 1, 20, 8}, nil)
	c.fill(Rect{5, 3, 4, 2}, rgb(0x112233))
	rows := strings.Split(c.encode(0), "\n")
	for y, r := range rows {
		want := y >= 1 && y < 9 && y != 3 && y != 4
		if strings.Contains(r, "\x1b_Z") != want {
			t.Errorf("row %d: picture %v", y, !want)
		}
	}
	c.dim(c.all(), rgb(0), .5)
	if strings.Contains(c.encode(0), "\x1b_Z") {
		t.Error("a dimmed picture shines through")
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
