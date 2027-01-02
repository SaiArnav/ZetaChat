package whatsapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"go.mau.fi/whatsmeow/util/gcmutil"
	"go.mau.fi/whatsmeow/util/hkdfutil"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// fakeMedia is a WhatsApp whose servers have thrown the file away.
type fakeMedia struct {
	a      *Adapter
	paths  []string
	asked  *types.MessageInfo
	answer func(id string, key []byte) *events.MediaRetry
}

func (f *fakeMedia) DownloadToFile(_ context.Context, m whatsmeow.DownloadableMessage, to whatsmeow.File) error {
	f.paths = append(f.paths, m.GetDirectPath())
	if m.GetDirectPath() != "/new" {
		_, _ = to.Write([]byte("half a fi"))
		return whatsmeow.ErrMediaDownloadFailedWith410
	}
	_, err := to.Write([]byte("photo"))
	return err
}

func (f *fakeMedia) SendMediaRetryReceipt(_ context.Context, info *types.MessageInfo, key []byte) error {
	f.asked = info
	if f.answer != nil {
		go f.a.onEvent(f.answer(string(info.ID), key))
	}
	return nil
}

func retryAnswer(t *testing.T, res waMmsRetry.MediaRetryNotification_ResultType, path string) func(string, []byte) *events.MediaRetry {
	return func(id string, key []byte) *events.MediaRetry {
		b, _ := proto.Marshal(&waMmsRetry.MediaRetryNotification{StanzaID: &id, DirectPath: &path, Result: res.Enum()})
		iv := make([]byte, 12)
		c, err := gcmutil.Encrypt(hkdfutil.SHA256(key, nil, []byte("WhatsApp Media Retry Notification"), 32), iv, b, []byte(id))
		if err != nil {
			t.Error(err)
		}
		return &events.MediaRetry{MessageID: types.MessageID(id), IV: iv, Ciphertext: c}
	}
}

func expired(t *testing.T) (*Adapter, *fakeMedia, core.Message, *waE2E.Message, string) {
	a, _ := liveAdapter(t)
	m := core.Message{ID: chatIDPrefix + "M1", Platform: core.PlatformWhatsApp, ChatID: chatIDPrefix + "123@g.us", Sender: core.User{ID: "919876543210@s.whatsapp.net"}}
	w := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{DirectPath: proto.String("/old"), MediaKey: []byte("0123456789abcdef0123456789abcdef")}}
	return a, &fakeMedia{a: a}, m, w, filepath.Join(t.TempDir(), "x.part")
}

func TestExpiredFileIsAskedFromThePhone(t *testing.T) {
	a, f, m, w, to := expired(t)
	f.answer = retryAnswer(t, waMmsRetry.MediaRetryNotification_SUCCESS, "/new")
	if err := a.download(context.Background(), f, m, w, to); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); string(b) != "photo" {
		t.Fatalf("%q", b)
	}
	if !f.asked.IsGroup || f.asked.Sender.User != "919876543210" || f.asked.ID != "M1" || f.asked.Chat.User != "123" {
		t.Fatalf("asked for %+v", f.asked)
	}
	if len(a.retries) != 0 {
		t.Fatal("still waiting for an answer")
	}
}

func TestExpiredFileThePhoneNoLongerHas(t *testing.T) {
	a, f, m, w, to := expired(t)
	f.answer = retryAnswer(t, waMmsRetry.MediaRetryNotification_NOT_FOUND, "")
	if err := a.download(context.Background(), f, m, w, to); err == nil || !strings.Contains(err.Error(), "phone no longer have this file") {
		t.Fatal(err)
	}
	f.answer = func(id string, _ []byte) *events.MediaRetry {
		return &events.MediaRetry{MessageID: types.MessageID(id), Error: &events.MediaRetryError{Code: 2}}
	}
	if err := a.download(context.Background(), f, m, w, to); err == nil || !strings.Contains(err.Error(), "phone no longer have this file") {
		t.Fatal(err)
	}
}

func TestPhoneThatDoesNotAnswer(t *testing.T) {
	a, f, m, w, to := expired(t)
	defer func(d time.Duration) { phoneWait = d }(phoneWait)
	phoneWait = 20 * time.Millisecond
	if err := a.download(context.Background(), f, m, w, to); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatal(err)
	}
}

func TestPreviewsDoNotBotherThePhone(t *testing.T) {
	a, f, _, w, to := expired(t)
	w.ImageMessage.JPEGThumbnail = []byte("small")
	kind, err := a.preview(context.Background(), f, w, to)
	if b, _ := os.ReadFile(to); err != nil || kind != core.PreviewPoor || string(b) != "small" || f.asked != nil {
		t.Fatalf("%v %v %q", kind, err, b)
	}
	w.ImageMessage.DirectPath = proto.String("/new")
	kind, err = a.preview(context.Background(), f, w, to)
	if b, _ := os.ReadFile(to); err != nil || kind != core.PreviewFile || string(b) != "photo" {
		t.Fatalf("%v %v %q", kind, err, b)
	}
	// A big photo or a video costs data: only the small picture inside the message.
	n := len(f.paths)
	w.ImageMessage.FileLength = proto.Uint64(9 << 20)
	if kind, err = a.preview(context.Background(), f, w, to); err != nil || kind != core.PreviewPoor {
		t.Fatal(kind, err)
	}
	v := &waE2E.Message{VideoMessage: &waE2E.VideoMessage{JPEGThumbnail: []byte("poster"), DirectPath: proto.String("/new")}}
	if kind, err = a.preview(context.Background(), f, v, to); err != nil || kind != core.PreviewGood {
		t.Fatal(kind, err)
	}
	if len(f.paths) != n {
		t.Fatal("downloaded without being asked")
	}
}

func TestSentPhotoDoesNotTellThePlace(t *testing.T) {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil)
	raw := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, 16}, "Exif\x00\x00GPS 52.5"...)
	raw = append(raw, b.Bytes()[2:]...)
	p := filepath.Join(t.TempDir(), "cam.jpg")
	_ = os.WriteFile(p, raw, 0o600)
	var sent []byte
	msg, _, err := buildMedia(p, "", nil, func(b []byte, _ whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		sent = b
		return whatsmeow.UploadResponse{}, nil
	})
	if err != nil || msg.GetImageMessage() == nil || len(sent) == 0 || bytes.Contains(sent, []byte("GPS")) {
		t.Fatalf("%v %d bytes", err, len(sent))
	}
}

// flood is a server that never stops sending.
type flood struct{ fakeMedia }

func (f *flood) DownloadToFile(_ context.Context, _ whatsmeow.DownloadableMessage, to whatsmeow.File) error {
	b := make([]byte, 1<<20)
	for range 200 {
		if _, err := to.Write(b); err != nil {
			return err
		}
	}
	return nil
}

func TestFileLargerThanAnnounced(t *testing.T) {
	a, _, m, w, to := expired(t)
	size := func() int64 {
		st, err := os.Stat(to)
		if err != nil {
			t.Fatal(err)
		}
		return st.Size()
	}
	w.ImageMessage.FileLength = proto.Uint64(2 << 20)
	if err := a.download(context.Background(), &flood{}, m, w, to); !errors.Is(err, media.ErrMore) || size() > 3<<20 {
		t.Fatalf("%v after %d bytes", err, size())
	}
	if _, err := a.preview(context.Background(), &flood{}, w, to); !errors.Is(err, media.ErrMore) || size() > autoMax+1<<20 {
		t.Fatalf("seen without being asked: %v after %d bytes", err, size())
	}
	w.ImageMessage.FileLength = nil // some programs do not say
	if err := a.download(context.Background(), &flood{}, m, w, to); !errors.Is(err, media.ErrMore) || size() > unknownMax {
		t.Fatalf("%v after %d bytes", err, size())
	}
}
