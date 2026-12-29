package local

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

func TestPeersShowEachOthersPhoto(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	bid, _, _ := b.Identity()
	aid, _, _ := a.Identity()
	to := filepath.Join(t.TempDir(), "x")
	ctx := context.Background()
	if v, err := a.Avatar(ctx, chatPrefix+bid, "", false, to); v != "" || err != nil {
		t.Fatal("no photo yet", v, err)
	}
	src := filepath.Join(t.TempDir(), "me.png")
	f, _ := os.Create(src)
	_ = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1200, 900)))
	f.Close()
	if err := b.SetAvatar(src); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for told := false; !told; {
		select {
		case e := <-a.events:
			told = e.Kind == core.EventAvatar && e.ChatID == chatPrefix+bid
		case <-deadline:
			t.Fatal("nobody was told about the new photo")
		}
	}
	v, err := a.Avatar(ctx, bid, "", true, to) // by sender
	if err != nil || v == "" {
		t.Fatal(v, err)
	}
	im, err := media.Decode(to)
	if err != nil || im.Bounds().Dx() != 640 || im.Bounds().Dy() != 480 {
		t.Fatal(err, im)
	}
	_ = os.Remove(to)
	if again, err := a.Avatar(ctx, bid, v, true, to); again != v || err != nil {
		t.Fatal(again, err)
	}
	if _, err := os.Stat(to); err == nil {
		t.Fatal("the same photo was sent again")
	}
	if own, err := b.Avatar(ctx, bid, "", false, to); err != nil || own != v {
		t.Fatal("my own photo", own, err)
	}
	if v, err := a.Avatar(ctx, RoomChatID, "", false, to); v != "" || err != nil {
		t.Fatal("the room has no photo", v, err)
	}
	if err := b.SetAvatar(""); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Avatar(ctx, bid, v, false, to); v != "" || err != nil {
		t.Fatal("it was taken away", v, err)
	}
	_ = aid
}
