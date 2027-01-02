package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// A video is taken apart by a large program that has had holes, so nobody may
// start it from afar just by sending something.
func TestVideosOfStrangersWait(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	a := newApp(t, 120, 35, allPlatforms...)
	clip := filepath.Join(t.TempDir(), "clip.mp4")
	if b, err := exec.Command(ff, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=duration=1:size=64x64", "-pix_fmt", "yuv420p", "-y", clip).CombinedOutput(); err != nil {
		t.Skip(string(b))
	}
	a.m.putChats(core.Chat{ID: "new", Platform: wa, Name: "Stranger", UpdatedAt: a.clock})
	a.open(wa, "new")
	q := core.Message{ID: "v", Platform: wa, ChatID: "new", Timestamp: a.clock, Attachments: []core.Attachment{{Kind: core.KindVideo, URL: clip, MimeType: "video/mp4", Width: 64, Height: 64}}}
	look := func() bool { // is the preview made?
		poster := filepath.Join(a.m.store.MediaDir(), "previews", filepath.Base(a.m.mediaPath(q))+".jpg")
		_ = os.Remove(poster)
		if p := a.m.preview(q, 30, 10); p != nil {
			_, _, _ = p.load()
		}
		_, err := os.Stat(poster)
		return err == nil
	}
	if look() {
		t.Fatal("taken apart without being asked for")
	}
	s := q // a moving sticker is a video too
	s.ID, s.Attachments = "s", []core.Attachment{{Kind: core.KindSticker, URL: clip, MimeType: "video/mp4", Width: 64, Height: 64}}
	if p := a.m.preview(s, 30, 10); p == nil || p.find() != "" {
		t.Fatal("a sticker moves without being asked for")
	} else if _, _, err := p.load(); err == nil {
		t.Fatal("a picture was taken out of a sticker")
	}

	a.m.opt.Open = func(string) error { return nil }
	_ = a.m.fetchMedia(q, t.TempDir()) // saving is not looking
	if look() {
		t.Fatal("saved, not opened")
	}
	a.m.transfers = map[string]*transfer{}
	_ = a.m.fetchMedia(q, "")
	if !look() {
		t.Fatal("no preview after it was opened")
	}

	other := q
	other.ID = "w"
	q = other
	if look() {
		t.Fatal("only the one that was opened")
	}
	if err := a.m.store.SaveMessages([]core.Message{{ID: "me", Platform: wa, ChatID: "new", Out: true, Text: "hello", Timestamp: a.clock.Add(time.Second)}}); err != nil {
		t.Fatal(err)
	}
	a.m.reload()
	if !look() {
		t.Fatal("no preview although answered")
	}
	a.m.set.Videos = false
	if look() || a.m.preview(q, 30, 10) != nil {
		t.Fatal("previews are off")
	}
}
