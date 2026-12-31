package tui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
)

// faces is a service whose people have a plain red or blue photo.
type faces struct {
	*demo.Adapter
	mu    sync.Mutex
	ver   map[string]string // by chat ID; "" = no photo
	err   error
	calls map[string]int
	big   int
}

func (s *faces) Avatar(_ context.Context, id, known string, big bool, path string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[id]++
	if big {
		s.big++
	}
	if s.err != nil {
		return "", s.err
	}
	v := s.ver[id]
	if v == "" || v == known {
		return v, nil
	}
	im := image.NewRGBA(image.Rect(0, 0, 96, 96))
	c := color.RGBA{R: 250, A: 255}
	if v == "2" {
		c = color.RGBA{B: 250, A: 255}
	}
	for i := 0; i < len(im.Pix); i += 4 {
		copy(im.Pix[i:], []byte{c.R, c.G, c.B, c.A})
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return v, png.Encode(f, im)
}

func (s *faces) asked(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[id]
}

func withFaces(t *testing.T) (*app, *faces) {
	a := newApp(t, 120, 35, allPlatforms...)
	s := &faces{Adapter: a.demo[wa], ver: map[string]string{"mum": "1"}, calls: map[string]int{}}
	a.m.plats[wa] = s
	a.open(wa, "mum")
	return a, s
}

// paint counts cells in the list whose colour is mostly red or blue.
func (a *app) paint(blue bool) (n int) {
	_ = a.screen()
	c := a.m.canvas
	g := a.m.regions()
	for y := g.List.Y; y < g.List.Y+g.List.H; y++ {
		for x := g.List.X; x < g.List.X+g.List.W; x++ {
			r, green, b := c.at(x, y).st.BG.parts()
			if green < 120 && (!blue && r > 200 && b < 60 || blue && b > 200 && r < 60) { // the signs of services are not meant
				n++
			}
		}
	}
	return n
}

func TestProfilePhotoReplacesInitials(t *testing.T) {
	a, s := withFaces(t)
	a.wait("the photo", func() bool { return a.paint(false) >= 8 })
	for range 20 {
		_ = a.screen()
	}
	if n := s.asked("mum"); n > 2 { // the list and the chat need the same small one, details a big one
		t.Fatalf("asked %d times", n)
	}
	// Someone without a photo keeps the initials, and is not asked for again.
	a.mustShow("PN")
	if n := s.asked("priya"); n != 1 {
		t.Fatalf("asked %d times for a photo that does not exist", n)
	}
	// Round: the corners show what is behind.
	c, g := a.m.canvas, a.m.regions()
	found := false
	for y := g.List.Y; y < g.List.Y+g.List.H-2; y++ {
		if r, _, _ := c.at(g.List.X+4, y+1).st.BG.parts(); r > 200 {
			r, _, _ = c.at(g.List.X+2, y).st.BG.parts()
			found = found || r < 200 || c.at(g.List.X+2, y).s != " "
		}
	}
	if !found {
		t.Fatal("the photo has square corners")
	}
}

func TestPhotosWorkOfflineAndAreCheckedAgain(t *testing.T) {
	a, s := withFaces(t)
	a.wait("the photo", func() bool { return a.paint(false) >= 8 })
	first := s.asked("mum")
	// A new start without a connection: straight from the disk.
	s.mu.Lock()
	s.err = core.ErrOffline
	s.mu.Unlock()
	a.m.useScreen(nil)
	a.wait("the photo from disk", func() bool { return a.paint(false) >= 8 })
	if s.asked("mum") != first {
		t.Fatal("asked although the photo was fresh")
	}
	// The person changes it: the service says so.
	s.mu.Lock()
	s.err, s.ver["mum"] = nil, "2"
	s.mu.Unlock()
	a.send(eventMsg{wa, core.Event{Platform: wa, Kind: core.EventAvatar, ChatID: "mum"}})
	a.wait("the new photo", func() bool { return a.paint(true) >= 8 })
	// And removes it.
	s.mu.Lock()
	s.ver["mum"] = ""
	s.mu.Unlock()
	a.send(eventMsg{wa, core.Event{Platform: wa, Kind: core.EventAvatar, ChatID: "mum"}})
	a.wait("initials", func() bool { return a.paint(true) == 0 })
}

func TestOldPhotosAreRefreshedWhileShown(t *testing.T) {
	a, s := withFaces(t)
	a.wait("the photo", func() bool { return a.paint(false) >= 8 })
	s.mu.Lock()
	s.ver["mum"] = "2"
	s.mu.Unlock()
	for _, big := range []bool{false, true} {
		_ = os.Chtimes(a.m.facePath(wa, "mum", big)+".v", time.Time{}, time.Now().Add(-30*time.Hour))
	}
	a.m.useScreen(nil)
	a.wait("the new photo", func() bool { return a.paint(true) >= 8 })
}

func TestPhotoErrorsStayQuiet(t *testing.T) {
	a, s := withFaces(t)
	s.mu.Lock()
	s.err = errors.New("rate-overlimit")
	s.mu.Unlock()
	a.m.toast = ""
	a.m.useScreen(nil)
	for range 30 {
		_ = a.screen()
		time.Sleep(5 * time.Millisecond)
	}
	if a.m.toast != "" || s.asked("priya") > 2 {
		t.Fatalf("%q, asked %d times", a.m.toast, s.asked("priya"))
	}
	a.mustShow("PN")
}

func TestOnlyVisibleChatsAreAsked(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	s := &faces{Adapter: a.demo[wa], ver: map[string]string{}, calls: map[string]int{}}
	a.m.plats[wa] = s
	var cs []core.Chat
	for i := range 1200 {
		cs = append(cs, core.Chat{ID: "x" + strings.Repeat("y", i%7) + string(rune('a'+i%26)) + time.Duration(i).String(), Platform: wa, Name: "Someone", UpdatedAt: a.clock.Add(time.Duration(i) * time.Second)})
	}
	a.m.putChats(cs...)
	a.open(wa, "mum")
	for range 30 {
		_ = a.screen()
		time.Sleep(5 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.calls) == 0 || len(s.calls) > 30 {
		t.Fatalf("asked for %d people", len(s.calls))
	}
}

func TestFullProfilePhotoOpens(t *testing.T) {
	a, s := withFaces(t)
	a.m.focus = focusList
	a.keys("P")
	a.wait("the viewer", func() bool { return a.m.view != nil })
	if s.big == 0 {
		t.Fatal("the small one was shown")
	}
	a.keys("n", "esc")
	if a.m.view != nil {
		t.Fatal("still open")
	}
	a.open(wa, "priya")
	a.m.focus = focusList
	a.keys("P")
	a.wait("the message", func() bool { return strings.Contains(a.screen(), "no profile photo") })
}

// The list and the chat want the same photo at the same time.
func TestSamePhotoIsFetchedOnce(t *testing.T) {
	a, s := withFaces(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := a.m.loadFace(s, wa, "mum", true); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

type ownPhoto struct {
	core.LiveMessenger
	path string
	err  error
}

func (o *ownPhoto) SetAvatar(p string) error { o.path = p; return o.err }
func (o *ownPhoto) HasAvatar() bool          { return o.path != "" && o.err == nil }

func TestOwnPhotoForLocal(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	o := &ownPhoto{LiveMessenger: a.m.plats[core.PlatformLocal]}
	a.m.plats[core.PlatformLocal] = o
	file := photo(t, 300, 300)
	pick := func(label string) {
		t.Helper()
		for _, c := range a.m.pop.list("") {
			if c.label == label {
				a.run(c.run())
				return
			}
		}
		t.Fatalf("no %q\n%s", label, a.screen())
	}
	a.run(a.m.openSettings())
	pick("My photo in Local")
	a.m.pop.query.set(file)
	a.keys("enter")
	if o.path != file {
		t.Fatalf("%q\n%s", o.path, a.screen())
	}
	a.run(a.m.openSettings())
	pick("My photo in Local")
	pick("Remove my photo")
	if o.path != "" {
		t.Fatal("still there")
	}
	o.err = errors.New("image: unknown format")
	a.run(a.m.openSettings())
	pick("My photo in Local")
	a.m.pop.query.set(file)
	a.keys("enter")
	if s := a.screen(); !strings.Contains(s, "not a picture") {
		t.Fatal(s)
	}
}
