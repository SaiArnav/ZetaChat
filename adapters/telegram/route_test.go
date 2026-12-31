package telegram

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
)

// A small file is asked for once: what lies behind its end is not there, and
// four questions at a time are what Telegram answers with a wait.
func TestSmallPhotoIsOneQuestion(t *testing.T) {
	var asked []tg.InputFileLocationClass
	a := online(t, photoServer(0, &asked))
	to := filepath.Join(t.TempDir(), "p.part")
	if err := a.Download(context.Background(), core.Message{ID: "7", ChatID: "u5"}, core.Attachment{}, to); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 {
		t.Fatalf("%d questions", len(asked))
	}
}

// Photos live in another data centre than the account. When the connection
// there has gone bad, a new one is made instead of failing for good.
func TestBadConnectionToTheFilesIsReplaced(t *testing.T) {
	for _, bad := range []error{tgerr.New(401, "AUTH_KEY_UNREGISTERED"), errors.New("transfer: import from 4"), context.DeadlineExceeded} {
		var asked []tg.InputFileLocationClass
		good := photoServer(-1, &asked)
		broken := photoServer(0, &asked)
		inner := broken.answer
		broken.answer = func(req bin.Encoder) (bin.Encoder, error) {
			if _, ok := req.(*tg.UploadGetFileRequest); ok {
				return nil, bad
			}
			return inner(req)
		}
		a := online(t, broken)
		made, closed := 0, 0
		a.fresh = func(context.Context, int) (*tg.Client, func(), error) {
			made++
			return tg.NewClient(good), func() { closed++ }, nil
		}
		to := filepath.Join(t.TempDir(), "p.part")
		if err := a.Download(context.Background(), core.Message{ID: "7", ChatID: "u5"}, core.Attachment{}, to); err != nil {
			t.Fatalf("%v: %v", bad, err)
		}
		if b, _ := os.ReadFile(to); len(b) != 1100 || made != 1 || closed != 1 {
			t.Fatalf("%v: %d bytes, %d made, %d closed", bad, len(b), made, closed)
		}
	}
}

func TestEmptyFileIsAnError(t *testing.T) {
	var asked []tg.InputFileLocationClass
	f := photoServer(0, &asked)
	inner := f.answer
	f.answer = func(req bin.Encoder) (bin.Encoder, error) {
		if _, ok := req.(*tg.UploadGetFileRequest); ok {
			return &tg.UploadFile{Type: &tg.StorageFileJpeg{}}, nil
		}
		return inner(req)
	}
	a := online(t, f)
	err := a.Download(context.Background(), core.Message{ID: "7", ChatID: "u5"}, core.Attachment{}, filepath.Join(t.TempDir(), "p.part"))
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatal(err)
	}
}

// One setting that Telegram will not tell must not hide the whole profile.
func TestProfileWithoutOnePrivacySetting(t *testing.T) {
	n := 0
	a := online(t, &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		switch req.(type) {
		case *tg.UsersGetFullUserRequest:
			return &tg.UsersUserFull{Users: []tg.UserClass{&tg.User{ID: 1, Self: true, FirstName: "Me"}}}, nil
		case *tg.AccountGetPrivacyRequest:
			if n++; n == 2 {
				return nil, tgerr.New(400, "PRIVACY_KEY_INVALID")
			}
			return &tg.AccountPrivacyRules{Rules: []tg.PrivacyRuleClass{&tg.PrivacyValueAllowAll{}}}, nil
		}
		return nil, nil
	}})
	fs, err := a.Profile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := 5 + len(privacyKeys) - 1; len(fs) != want {
		t.Fatalf("%d fields, want %d", len(fs), want)
	}
}

func TestLongWaitIsToldAtOnce(t *testing.T) {
	var asked []tg.InputFileLocationClass
	f := photoServer(0, &asked)
	inner := f.answer
	f.answer = func(req bin.Encoder) (bin.Encoder, error) {
		if _, ok := req.(*tg.UploadGetFileRequest); ok {
			return nil, tgerr.New(420, "FLOOD_WAIT_600")
		}
		return inner(req)
	}
	a := online(t, f)
	start := time.Now()
	err := a.Download(context.Background(), core.Message{ID: "7", ChatID: "u5"}, core.Attachment{}, filepath.Join(t.TempDir(), "p.part"))
	if err == nil || !strings.Contains(err.Error(), "wait 10 min") || time.Since(start) > 5*time.Second {
		t.Fatal(err)
	}
}
