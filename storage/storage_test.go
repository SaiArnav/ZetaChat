package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestCachedChatsKeepPreviewAndUpdatedAt(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ts := time.Unix(1700000000, 0)
	chat := core.Chat{
		ID: "u1", Platform: core.PlatformTelegram, Name: "Priya",
		UnreadCount: 2, UpdatedAt: ts,
		LastMessage: &core.Message{Text: "hello", Timestamp: ts.Add(-time.Hour),
			Sender: core.User{DisplayName: "Priya"}},
	}
	if err := s.SaveChats([]core.Chat{chat}); err != nil {
		t.Fatal(err)
	}
	got, err := s.CachedChats()
	if err != nil || len(got) != 1 {
		t.Fatalf("cached = %+v err=%v", got, err)
	}
	if !got[0].UpdatedAt.Equal(ts) {
		t.Fatalf("UpdatedAt = %v, want %v (chat time, not last message)", got[0].UpdatedAt, ts)
	}
	if got[0].LastMessage == nil || got[0].LastMessage.Text != "hello" {
		t.Fatalf("preview lost: %+v", got[0].LastMessage)
	}
}

func TestCachedMessagesPlatformScoped(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	msgs := []core.Message{
		{ID: "1", Platform: core.PlatformTelegram, ChatID: "same", Text: "tg", Timestamp: time.Unix(1, 0)},
		{ID: "2", Platform: core.PlatformWhatsApp, ChatID: "same", Text: "wa", Timestamp: time.Unix(2, 0)},
	}
	if err := s.SaveMessages(msgs); err != nil {
		t.Fatal(err)
	}
	tg, _ := s.CachedMessagesFor(core.PlatformTelegram, "same")
	if len(tg) != 1 || tg[0].Text != "tg" || tg[0].Platform != core.PlatformTelegram {
		t.Fatalf("telegram cache = %+v", tg)
	}
	wa, _ := s.CachedMessagesFor(core.PlatformWhatsApp, "same")
	if len(wa) != 1 || wa[0].Text != "wa" || wa[0].Platform != core.PlatformWhatsApp {
		t.Fatalf("whatsapp cache = %+v (must not be hardcoded telegram)", wa)
	}
}
