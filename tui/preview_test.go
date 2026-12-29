package tui

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
)

// smallPics is a service that can show pictures without a full download.
type smallPics struct {
	*demo.Adapter
	file  string
	kind  core.PreviewKind
	fail  atomic.Bool
	calls atomic.Int64
}

func (s *smallPics) Preview(_ context.Context, m core.Message, _ core.Attachment, path string) (core.PreviewKind, error) {
	if m.ID != "pic" { // not from this chat
		return 0, errors.New("another one")
	}
	s.calls.Add(1)
	if s.fail.Load() {
		return 0, errors.New("no network")
	}
	b, err := os.ReadFile(s.file)
	if err != nil {
		return 0, err
	}
	return s.kind, os.WriteFile(path, b, 0o600)
}

func chatWithPicture(t *testing.T, a core.Attachment) (*app, *smallPics) {
	p := newApp(t, 120, 35, allPlatforms...)
	s := &smallPics{Adapter: p.demo[wa], file: photo(t, 400, 300), kind: core.PreviewGood}
	p.m.plats[wa] = s
	p.open(wa, "priya") // no other pictures here
	_ = p.m.store.SaveMessages([]core.Message{{ID: "pic", Platform: wa, ChatID: "priya", Timestamp: p.clock, Attachments: []core.Attachment{a}}})
	return p, s
}

// blocks counts the characters that only pictures are made of.
func blocks(s string) (n int) {
	for _, r := range s {
		if strings.ContainsRune("▘▝▀▖▞▛▗▚▜▄▙▟", r) {
			n++
		}
	}
	return n
}

func TestPhotosAreSeenInTheChat(t *testing.T) {
	for _, kind := range []core.AttachmentKind{core.KindPhoto, core.KindVideo, core.KindSticker} {
		a, s := chatWithPicture(t, core.Attachment{Kind: kind, Width: 400, Height: 300})
		none := blocks(a.screen())
		a.m.reload()
		lines := strings.Count(a.screen(), "\n")
		rows := a.m.open.rows
		a.wait(string(kind), func() bool { return blocks(a.screen()) > none+20 })
		if a.m.open.rows != rows || strings.Count(a.screen(), "\n") != lines {
			t.Fatal("the chat jumped when the picture came")
		}
		for i := 0; i < 20; i++ {
			_ = a.screen()
		}
		if n := s.calls.Load(); n != 1 {
			t.Fatalf("%s asked for %d times", kind, n)
		}
	}
}

func TestPreviewComesFromTheFullFileIfItIsHere(t *testing.T) {
	a, s := chatWithPicture(t, core.Attachment{Kind: core.KindPhoto, URL: photo(t, 800, 600), Width: 800, Height: 600})
	none := blocks(a.screen())
	a.m.reload()
	a.wait("the picture", func() bool { return blocks(a.screen()) > none+20 })
	if s.calls.Load() != 0 {
		t.Fatal("the service was asked although the file is here")
	}
}

func TestMissingPreviewLeavesTheCard(t *testing.T) {
	a, s := chatWithPicture(t, core.Attachment{Kind: core.KindPhoto, Width: 400, Height: 300})
	s.fail.Store(true)
	none := blocks(a.screen())
	a.m.reload()
	tall := func() int { _ = a.screen(); return a.m.open.rows }
	first := tall()
	a.wait("the plain card", func() bool { return tall() < first })
	a.mustShow("Photo")
	if s.calls.Load() != 1 || a.m.toast != "" {
		t.Fatalf("%d calls, message %q", s.calls.Load(), a.m.toast)
	}
	// Back online it is worth another try.
	s.fail.Store(false)
	a.send(eventMsg{wa, core.Event{Platform: wa, Kind: core.EventConn, On: true}})
	a.wait("the picture", func() bool { return blocks(a.screen()) > none+20 })
}

func TestPreviewsCanBeTurnedOff(t *testing.T) {
	a, s := chatWithPicture(t, core.Attachment{Kind: core.KindPhoto, Width: 400, Height: 300})
	a.m.set.Photos = false
	a.m.reload()
	for i := 0; i < 5; i++ {
		_ = a.screen()
	}
	if s.calls.Load() != 0 {
		t.Fatal("asked although photos are off")
	}
}

func TestPreviewShape(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	for _, c := range []struct{ w, h, cols, rows int }{
		{400, 300, 32, 12}, {1600, 400, 36, 5}, {300, 1200, 8, 12}, {0, 0, 32, 12}, {5000, 10, 36, 3},
	} {
		cols, rows := a.m.previewSize(core.Attachment{Kind: core.KindPhoto, Width: c.w, Height: c.h}, 36, 12)
		if cols != c.cols || rows != c.rows {
			t.Errorf("%dx%d: %d x %d, want %d x %d", c.w, c.h, cols, rows, c.cols, c.rows)
		}
	}
}
