package storage

import (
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
