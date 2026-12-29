package whatsapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/SaiArnav/ZetaChat/core"
)

type fakePhotos struct {
	url   string
	err   error
	asked []types.JID
	big   bool
	known string
}

func (f *fakePhotos) GetProfilePictureInfo(_ context.Context, j types.JID, p *whatsmeow.GetProfilePictureParams) (*types.ProfilePictureInfo, error) {
	f.asked, f.big, f.known = append(f.asked, j), !p.Preview, p.ExistingID
	if f.err != nil {
		return nil, f.err
	}
	if p.ExistingID == "77" {
		return nil, nil // not modified
	}
	return &types.ProfilePictureInfo{ID: "77", URL: f.url}, nil
}

func TestProfilePhoto(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/p" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte("jpeg"))
	}))
	defer srv.Close()
	a, _ := liveAdapter(t)
	to := filepath.Join(t.TempDir(), "x")
	f := &fakePhotos{url: srv.URL + "/p"}
	ctx := context.Background()
	// A chat, and a sender with the device that wrote.
	for _, id := range []string{chatIDPrefix + "919876543210@s.whatsapp.net", "919876543210:12@s.whatsapp.net"} {
		v, err := a.avatar(ctx, f, id, "", true, to)
		if b, _ := os.ReadFile(to); err != nil || v != "77" || string(b) != "jpeg" || !f.big {
			t.Fatalf("%q %v %q", v, err, b)
		}
		if j := f.asked[len(f.asked)-1]; j.String() != "919876543210@s.whatsapp.net" {
			t.Fatalf("asked for %v", j)
		}
	}
	if v, err := a.avatar(ctx, f, "123@g.us", "77", false, to); v != "77" || err != nil || f.big {
		t.Fatal(v, err)
	}
	// Hidden and missing photos are no errors.
	for _, e := range []error{whatsmeow.ErrProfilePictureUnauthorized, whatsmeow.ErrProfilePictureNotSet} {
		f.err = e
		if v, err := a.avatar(ctx, f, "123@g.us", "", false, to); v != "" || err != nil {
			t.Fatal(v, err)
		}
	}
	f.err = errors.New("rate-overlimit")
	if _, err := a.avatar(ctx, f, "123@g.us", "", false, to); err == nil {
		t.Fatal("a real error must not count as: has no photo")
	}
	f.err, f.url = nil, srv.URL+"/gone"
	if _, err := a.avatar(ctx, f, "123@g.us", "", false, to); err == nil {
		t.Fatal("a missing file must not count as a photo")
	}
}

func TestChangedPhotoIsReported(t *testing.T) {
	a, who := liveAdapter(t)
	a.onEvent(&events.Picture{JID: who, PictureID: "78"})
	got := map[string]bool{}
	for range 2 {
		if e := <-a.events; e.Kind == core.EventAvatar {
			got[e.ChatID] = true
		}
	}
	if !got[chatIDPrefix+who.String()] || !got[who.String()] {
		t.Fatal(got)
	}
}
