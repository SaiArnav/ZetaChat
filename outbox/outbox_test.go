package outbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

func openStore(t *testing.T) (*storage.Store, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.db")
	s, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func TestQueueWhileDownThenDeliver(t *testing.T) {
	s, _ := openStore(t)
	it, err := s.EnqueueOutbox(core.PlatformTelegram, "u1", "hello", "", "")
	if err != nil {
		t.Fatal(err)
	}
	down := &Worker{Store: s, Send: map[core.Platform]Sender{
		core.PlatformTelegram: func(context.Context, storage.OutboxItem) error {
			return errors.New("network unreachable")
		},
	}, Jitter: func() float64 { return 0.5 }}
	res := down.Process(context.Background())
	if len(res) != 1 || res[0].Err == nil || res[0].Permanent {
		t.Fatalf("down result = %+v", res)
	}
	items, _ := s.ListOutbox()
	if len(items) != 1 || items[0].Attempts != 1 || items[0].NextRetryAt.IsZero() {
		t.Fatalf("after failure items = %+v", items)
	}
	// Fast-forward past backoff, adapter back up: delivered with same ID.
	var gotID string
	up := &Worker{Store: s, Now: func() time.Time { return time.Now().Add(time.Hour) },
		Send: map[core.Platform]Sender{
			core.PlatformTelegram: func(_ context.Context, item storage.OutboxItem) error {
				gotID = item.ID
				return nil
			},
		}}
	res = up.Process(context.Background())
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("up result = %+v", res)
	}
	if gotID != it.ID {
		t.Fatalf("client ID changed across retry: %q vs %q", gotID, it.ID)
	}
	if items, _ := s.ListOutbox(); len(items) != 0 {
		t.Fatalf("outbox not drained: %+v", items)
	}
}

func TestPersistenceAcrossRestartAndCrashReset(t *testing.T) {
	s, path := openStore(t)
	it, err := s.EnqueueOutbox(core.PlatformWhatsApp, "9199@s.whatsapp.net", "hi", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.ClaimOutbox(it.ID); !ok {
		t.Fatal("claim failed")
	}
	s.Close()
	// Simulate restart after crash mid-send.
	s2, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if err := s2.ResetSendingOutbox(); err != nil {
		t.Fatal(err)
	}
	items, _ := s2.ListOutbox()
	if len(items) != 1 || items[0].Status != core.StatusQueued || items[0].ID != it.ID {
		t.Fatalf("after restart = %+v", items)
	}
}

func TestPerChatFIFOOrdering(t *testing.T) {
	s, _ := openStore(t)
	for _, text := range []string{"one", "two", "three"} {
		if _, err := s.EnqueueOutbox(core.PlatformTelegram, "u1", text, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.EnqueueOutbox(core.PlatformTelegram, "u2", "other chat", "", ""); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var sent []string
	failFirst := true
	w := &Worker{Store: s, Jitter: func() float64 { return 0.5 },
		Send: map[core.Platform]Sender{
			core.PlatformTelegram: func(_ context.Context, it storage.OutboxItem) error {
				mu.Lock()
				defer mu.Unlock()
				if it.Text == "one" && failFirst {
					failFirst = false
					return errors.New("boom")
				}
				sent = append(sent, it.Text)
				return nil
			},
		}}
	w.Process(context.Background())
	// u1 blocked at "one": two/three must not overtake; u2 still sent.
	joined := strings.Join(sent, ",")
	if joined != "other chat" {
		t.Fatalf("sent = %q, want only other chat", joined)
	}
	w.Now = func() time.Time { return time.Now().Add(time.Hour) }
	w.Process(context.Background())
	joined = strings.Join(sent, ",")
	if joined != "other chat,one,two,three" {
		t.Fatalf("sent order = %q", joined)
	}
}

func TestPermanentFailureAndManualRetry(t *testing.T) {
	s, _ := openStore(t)
	it, _ := s.EnqueueOutbox(core.PlatformTelegram, "u1", "hi", "", "")
	w := &Worker{Store: s, Send: map[core.Platform]Sender{
		core.PlatformTelegram: func(context.Context, storage.OutboxItem) error {
			return errors.New("chat not found")
		},
	}}
	res := w.Process(context.Background())
	if len(res) != 1 || !res[0].Permanent {
		t.Fatalf("result = %+v, want permanent", res)
	}
	items, _ := s.ListOutbox()
	if len(items) != 1 || items[0].Status != core.StatusFailed {
		t.Fatalf("items = %+v, want failed", items)
	}
	if err := s.RetryOutbox(it.ID); err != nil {
		t.Fatal(err)
	}
	w.Send[core.PlatformTelegram] = func(context.Context, storage.OutboxItem) error { return nil }
	if res := w.Process(context.Background()); len(res) != 1 || res[0].Err != nil {
		t.Fatalf("retry result = %+v", res)
	}
}

func TestAttachmentCopiedAndOriginalDeleted(t *testing.T) {
	s, _ := openStore(t)
	src := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(src, []byte("jpegdata"), 0o644); err != nil {
		t.Fatal(err)
	}
	it, err := s.EnqueueOutbox(core.PlatformWhatsApp, "x@s.whatsapp.net", "caption", src, "")
	if err != nil {
		t.Fatal(err)
	}
	if it.Attachment == src || !strings.Contains(it.Attachment, "outbox") {
		t.Fatalf("attachment not copied into outbox dir: %q", it.Attachment)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	var delivered string
	w := &Worker{Store: s, Send: map[core.Platform]Sender{
		core.PlatformWhatsApp: func(_ context.Context, item storage.OutboxItem) error {
			data, err := os.ReadFile(item.Attachment)
			delivered = string(data)
			return err
		},
	}}
	if res := w.Process(context.Background()); len(res) != 1 || res[0].Err != nil {
		t.Fatalf("result = %+v", res)
	}
	if delivered != "jpegdata" {
		t.Fatalf("delivered attachment = %q", delivered)
	}
	if _, err := os.Stat(it.Attachment); !os.IsNotExist(err) {
		t.Fatal("attachment copy not cleaned after delivery")
	}
}

func TestEditAndDeleteQueued(t *testing.T) {
	s, _ := openStore(t)
	it, _ := s.EnqueueOutbox(core.PlatformTelegram, "u1", "draft", "", "")
	if err := s.UpdateOutboxText(it.ID, "edited"); err != nil {
		t.Fatal(err)
	}
	items, _ := s.ListOutbox()
	if items[0].Text != "edited" || items[0].Status != core.StatusQueued {
		t.Fatalf("after edit = %+v", items[0])
	}
	if err := s.DeleteOutbox(it.ID); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.ListOutbox(); len(items) != 0 {
		t.Fatalf("after delete = %+v", items)
	}
}
