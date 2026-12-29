package storage

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestChatCountsGroupedByPlatform(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	chats := []core.Chat{
		{ID: "u1", Platform: core.PlatformTelegram, Name: "A", UnreadCount: 2},
		{ID: "u2", Platform: core.PlatformTelegram, Name: "B"},
		{ID: "wa-1", Platform: core.PlatformWhatsApp, Name: "C", UnreadCount: 5},
		{ID: "legacy", Platform: "", Name: "D", UnreadCount: 1},
	}
	if err := s.SaveChats(chats); err != nil {
		t.Fatal(err)
	}
	counts, err := s.ChatCounts()
	if err != nil {
		t.Fatal(err)
	}
	if got := counts[core.PlatformTelegram]; got.Chats != 3 || got.Unread != 3 {
		t.Errorf("telegram counts = %+v, want 3 chats/3 unread (incl. legacy)", got)
	}
	if got := counts[core.PlatformWhatsApp]; got.Chats != 1 || got.Unread != 5 {
		t.Errorf("whatsapp counts = %+v, want 1 chat/5 unread", got)
	}
}

func TestSaveMessagesDedupeAndAttachments(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ts := time.Unix(1700000000, 0).UTC()
	msg := core.Message{
		ID: "wa-M1", Platform: core.PlatformWhatsApp, ChatID: "wa-91@s.whatsapp.net",
		Text: "look", Timestamp: ts,
		Sender:      core.User{ID: "91@s.whatsapp.net", DisplayName: "Priya", Handle: "+91"},
		Attachments: []core.Attachment{{FileName: "photo.jpg", MimeType: "image/jpeg", SizeBytes: 42}},
	}
	// Same message re-delivered (history + live) with less metadata:
	// one row, known fields preserved.
	dupe := msg
	dupe.Text = ""
	dupe.Sender = core.User{}
	dupe.Attachments = nil
	if err := s.SaveMessages([]core.Message{msg, dupe}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMessages([]core.Message{dupe}); err != nil {
		t.Fatal(err)
	}
	got, err := s.CachedMessagesFor(core.PlatformWhatsApp, msg.ChatID)
	if err != nil || len(got) != 1 {
		t.Fatalf("cached = %+v err=%v, want 1 deduped row", got, err)
	}
	if got[0].Text != "look" || got[0].Sender.DisplayName != "Priya" || got[0].Sender.Handle != "+91" {
		t.Errorf("fields lost on dupe upsert: %+v", got[0])
	}
	if len(got[0].Attachments) != 1 || got[0].Attachments[0].FileName != "photo.jpg" {
		t.Errorf("attachments lost: %+v", got[0].Attachments)
	}
	found, err := s.SearchMessages(core.PlatformWhatsApp, "LOOK", 0)
	if err != nil || len(found) != 1 || found[0].ChatID != msg.ChatID {
		t.Errorf("search = %+v err=%v", found, err)
	}
}

func TestSaveChatsMonotonicAndPhone(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ts := time.Unix(1700000000, 0).UTC()
	full := core.Chat{
		ID: "wa-91@s.whatsapp.net", Platform: core.PlatformWhatsApp,
		Name: "Priya Sharma", Phone: "+919876543210", UpdatedAt: ts,
		LastMessage: &core.Message{Text: "hello", Timestamp: ts, Sender: core.User{DisplayName: "Priya Sharma"}},
	}
	if err := s.SaveChats([]core.Chat{full}); err != nil {
		t.Fatal(err)
	}
	// A stale partial snapshot (group-list style: no preview, older
	// time, no phone) must not erase name/phone/preview/activity.
	stale := core.Chat{ID: full.ID, Platform: core.PlatformWhatsApp, UpdatedAt: ts.Add(-time.Hour)}
	if err := s.SaveChats([]core.Chat{stale}); err != nil {
		t.Fatal(err)
	}
	got, err := s.CachedChatsFor(core.PlatformWhatsApp)
	if err != nil || len(got) != 1 {
		t.Fatalf("cached = %+v err=%v", got, err)
	}
	c := got[0]
	if c.Name != "Priya Sharma" || c.Phone != "+919876543210" || !c.UpdatedAt.Equal(ts) {
		t.Errorf("chat regressed: %+v", c)
	}
	if c.LastMessage == nil || c.LastMessage.Text != "hello" {
		t.Errorf("preview erased: %+v", c.LastMessage)
	}
}

func TestOddFolderNames(t *testing.T) {
	root := t.TempDir()
	names := []string{"a#1", "c%20d", "e f"}
	if runtime.GOOS != "windows" { // which forbids it
		names = append(names, "b?x=y")
	}
	for _, d := range names {
		p := filepath.Join(root, d, "cache.db")
		s, err := Open(p)
		if err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		_ = s.Close()
		if st, err := os.Stat(p); err != nil || st.Size() == 0 {
			t.Fatalf("%s: the data went elsewhere: %v", d, err)
		}
	}
}
