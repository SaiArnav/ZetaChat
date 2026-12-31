package telegram

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
)

// photoServer has one photo. Its first expire references are out of date.
func photoServer(expire int, asked *[]tg.InputFileLocationClass) *fakeServer {
	body := []byte(strings.Repeat("full photo ", 100))
	refs := 0
	return &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		switch r := req.(type) {
		case *tg.MessagesGetMessagesRequest:
			refs++
			return &tg.MessagesMessages{Messages: []tg.MessageClass{&tg.Message{ID: 7, PeerID: &tg.PeerUser{UserID: 5},
				Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 1, AccessHash: 2, DCID: 4, FileReference: []byte{byte(refs)}, Sizes: []tg.PhotoSizeClass{
					&tg.PhotoStrippedSize{Type: "i", Bytes: []byte{1}},
					&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 100},
					&tg.PhotoSizeProgressive{Type: "y", W: 1280, H: 960, Sizes: []int{10, len(body)}},
				}}}}}}, nil
		case *tg.UploadGetFileRequest:
			*asked = append(*asked, r.Location)
			if refs <= expire {
				return nil, tgerr.New(400, "FILE_REFERENCE_EXPIRED")
			}
			end := min(len(body), int(r.Offset)+r.Limit)
			return &tg.UploadFile{Type: &tg.StorageFileJpeg{}, Bytes: body[min(int(r.Offset), len(body)):end]}, nil
		}
		return nil, nil
	}}
}

func TestPhotoDownloadsInFullSize(t *testing.T) {
	var asked []tg.InputFileLocationClass
	a := online(t, photoServer(0, &asked))
	to := filepath.Join(t.TempDir(), "p.part")
	if err := a.Download(context.Background(), core.Message{ID: "7", ChatID: "u5"}, core.Attachment{Kind: core.KindPhoto}, to); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); len(b) != 1100 {
		t.Fatalf("%d bytes", len(b))
	}
	if l := asked[0].(*tg.InputPhotoFileLocation); l.ThumbSize != "y" {
		t.Fatalf("asked for size %q, the full one is y", l.ThumbSize)
	}
}

func TestExpiredReferenceIsRefreshedOnce(t *testing.T) {
	var asked []tg.InputFileLocationClass
	a := online(t, photoServer(1, &asked))
	to := filepath.Join(t.TempDir(), "p.part")
	msg := core.Message{ID: "7", ChatID: "u5"}
	if err := a.Download(context.Background(), msg, core.Attachment{}, to); err != nil {
		t.Fatal(err)
	}
	asked = nil
	a = online(t, photoServer(99, &asked))
	err := a.Download(context.Background(), msg, core.Attachment{}, to)
	if err == nil || len(asked) < 2 || len(asked) > 8 || strings.Contains(err.Error(), "_") {
		t.Fatalf("%d tries: %v", len(asked), err)
	}
}

func TestPreviewIsSmall(t *testing.T) {
	sizes := []tg.PhotoSizeClass{&tg.PhotoStrippedSize{Type: "i"}, &tg.PhotoSize{Type: "m", W: 320, H: 240}, &tg.PhotoSize{Type: "x", W: 800, H: 600}, &tg.PhotoSize{Type: "y", W: 1280, H: 960}}
	if got := smallSize(sizes); got != "x" {
		t.Fatalf("size %q", got)
	}
	if got := smallSize(sizes[:2]); got != "m" {
		t.Fatalf("size %q", got)
	}
	var asked []tg.InputFileLocationClass
	a := online(t, photoServer(0, &asked))
	to := filepath.Join(t.TempDir(), "p.part")
	kind, err := a.Preview(context.Background(), core.Message{ID: "7", ChatID: "u5"}, core.Attachment{Kind: core.KindPhoto}, to)
	if err != nil || kind != core.PreviewGood {
		t.Fatal(kind, err)
	}
}
