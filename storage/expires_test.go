package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestExpiredMessagesAreGone(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	p := core.PlatformWhatsApp
	msg := func(id string, age, life time.Duration) core.Message {
		m := core.Message{ID: id, Platform: p, ChatID: "c", Text: "text " + id, Timestamp: now.Add(-age)}
		if life > 0 {
			m.Expires = m.Timestamp.Add(life)
		}
		return m
	}
	stays, later, old := msg("a", 3*time.Hour, 0), msg("b", 2*time.Hour, 5*time.Hour), msg("c", time.Hour, time.Minute)
	if err := s.SaveMessages([]core.Message{stays, later, old}); err != nil {
		t.Fatal(err)
	}
	_ = s.SaveChats([]core.Chat{{ID: "c", Platform: p, Name: "C", UpdatedAt: now.Add(-time.Hour), LastMessage: &core.Message{Text: "text c", Timestamp: now.Add(-time.Hour)}}})
	if ms, _ := s.RecentMessages(p, "c", 9); len(ms) != 2 || !ms[1].Expires.Equal(later.Expires.Truncate(time.Second).UTC()) {
		t.Fatalf("%+v", ms)
	}
	if ms, _ := s.SearchMessages("", "text", 9); len(ms) != 2 {
		t.Fatalf("search finds %d", len(ms))
	}
	later.Expires = time.Time{} // a copy that does not know the time keeps it
	_ = s.SaveMessages([]core.Message{later})
	gone, err := s.DropExpired(now)
	if err != nil || len(gone) != 1 || gone[0].ID != "c" || gone[0].ChatID != "c" {
		t.Fatalf("%+v %v", gone, err)
	}
	if cs, _ := s.CachedChats(); len(cs) != 1 || cs[0].LastMessage == nil || cs[0].LastMessage.Text != "text b" {
		t.Fatalf("the list of chats: %+v", cs[0].LastMessage)
	}
	if gone, _ = s.DropExpired(now.Add(4 * time.Hour)); len(gone) != 1 || gone[0].ID != "b" {
		t.Fatalf("%+v", gone)
	}
}

// Whatever takes a message away takes its files too, and only those.
func TestFilesGoWithTheirMessages(t *testing.T) {
	p, now := core.PlatformWhatsApp, time.Now()
	for name, drop := range map[string]func(s *Store) error{
		"deleted by the sender": func(s *Store) error {
			return s.ApplyEvent(core.Event{Kind: core.EventDeleted, Platform: p, ChatID: "c", MessageIDs: []string{"a"}})
		},
		"deleted for me": func(s *Store) error { return s.HideMessage(p, "c", "a") },
		"chat cleared":   func(s *Store) error { return s.ClearChat(p, "c", now) },
		"unlinked":       func(s *Store) error { return s.DropPlatform(p) },
		"expired":        func(s *Store) error { _, err := s.DropExpired(now.Add(2 * time.Hour)); return err },
	} {
		s, err := Open(filepath.Join(t.TempDir(), "c.db"))
		if err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(t.TempDir(), "mine.jpg")
		a := core.Message{ID: "a", Platform: p, ChatID: "c", Timestamp: now, Expires: now.Add(time.Hour), Attachments: []core.Attachment{{FileName: "x.jpg"}}}
		b := core.Message{ID: "b", Platform: p, ChatID: "c", Timestamp: now, Expires: now.Add(time.Hour), Attachments: []core.Attachment{{FileName: "x.jpg", URL: other}}}
		keep := core.Message{ID: "a", Platform: core.PlatformTelegram, ChatID: "c", Timestamp: now, Attachments: []core.Attachment{{FileName: "x.jpg"}}}
		_ = s.SaveMessages([]core.Message{a, b, keep})
		_ = os.MkdirAll(filepath.Join(s.MediaDir(), "previews"), 0o700)
		mine := []string{filepath.Join(s.MediaDir(), FilePrefix(a)+"x.jpg"), filepath.Join(s.MediaDir(), "previews", FilePrefix(a)+"x.jpg.jpg")}
		others := []string{other, filepath.Join(s.MediaDir(), FilePrefix(keep)+"x.jpg")}
		for _, f := range append(mine, others...) {
			if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := drop(s); err != nil {
			t.Fatal(name, err)
		}
		for _, f := range mine {
			if _, err := os.Stat(f); err == nil {
				t.Errorf("%s: %s is still there", name, filepath.Base(f))
			}
		}
		for _, f := range others {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("%s: %s is gone", name, f)
			}
		}
		s.Close()
	}
}
