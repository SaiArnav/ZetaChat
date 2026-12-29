package telegram

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestTelegramProfilePhotos(t *testing.T) {
	var asked []*tg.InputPeerPhotoFileLocation
	f := &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		if r, ok := req.(*tg.UploadGetFileRequest); ok {
			l := r.Location.(*tg.InputPeerPhotoFileLocation)
			asked = append(asked, l)
			return &tg.UploadFile{Type: &tg.StorageFileJpeg{}, Bytes: []byte("jpeg")[min(4, int(r.Offset)):]}, nil
		}
		return nil, nil
	}}
	a := online(t, f)
	a.refreshPeers([]tg.UserClass{
		&tg.User{ID: 5, AccessHash: 55, Photo: &tg.UserProfilePhoto{PhotoID: 500}},
		&tg.User{ID: 6, AccessHash: 66, Photo: &tg.UserProfilePhotoEmpty{}},
	}, []tg.ChatClass{
		&tg.Chat{ID: 7, Photo: &tg.ChatPhoto{PhotoID: 700}},
		&tg.Channel{ID: 8, AccessHash: 88, Photo: &tg.ChatPhoto{PhotoID: 800}},
	})
	to := filepath.Join(t.TempDir(), "x")
	ctx := context.Background()
	for id, want := range map[string]string{"u5": "500", "5": "500", "u6": "", "g7": "700", "s8": "800", "8": "800"} {
		asked = nil
		v, err := a.Avatar(ctx, id, "", id == "g7", to)
		if err != nil || v != want {
			t.Fatalf("%s: %q %v", id, v, err)
		}
		if want == "" {
			continue
		}
		if b, _ := os.ReadFile(to); string(b) != "jpeg" || asked[0].Big != (id == "g7") {
			t.Fatalf("%s: %q %+v", id, b, asked[0])
		}
	}
	asked = nil
	if v, err := a.Avatar(ctx, "u5", "500", false, to); v != "500" || err != nil || len(asked) != 0 {
		t.Fatal("the same photo was fetched again", v, err)
	}
	// Another photo is news; the first look at someone is not.
	for len(a.events) > 0 {
		<-a.events
	}
	a.refreshPeers([]tg.UserClass{&tg.User{ID: 5, AccessHash: 55, Photo: &tg.UserProfilePhoto{PhotoID: 501}}, &tg.User{ID: 9, AccessHash: 9, Photo: &tg.UserProfilePhoto{PhotoID: 900}}}, nil)
	if e := <-a.events; e.Kind != core.EventAvatar || e.ChatID != "u5" {
		t.Fatalf("%+v", e)
	}
	if e := <-a.events; e.ChatID != "5" || len(a.events) != 0 {
		t.Fatalf("%+v, %d more", e, len(a.events))
	}
}
