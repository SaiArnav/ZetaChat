package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// What was deleted must not be readable in the bytes of the files.
func TestDeletedTextLeavesNoTrace(t *testing.T) {
	p, now := core.PlatformWhatsApp, time.Now()
	secret := "the treasure lies under the old oak"
	for name, drop := range map[string]func(s *Store) error{
		"deleted by the sender": func(s *Store) error {
			return s.ApplyEvent(core.Event{Kind: core.EventDeleted, Platform: p, ChatID: "c", MessageIDs: []string{"a"}})
		},
		"deleted for me": func(s *Store) error { return s.HideMessage(p, "c", "a") },
		"chat cleared":   func(s *Store) error { return s.ClearChat(p, "c", now) },
		"unlinked":       func(s *Store) error { return s.DropPlatform(p) },
		"expired":        func(s *Store) error { _, err := s.DropExpired(now.Add(2 * time.Hour)); return err },
		"all":            func(s *Store) error { return s.ClearCache() },
	} {
		dir := t.TempDir()
		s, err := Open(filepath.Join(dir, "c.db"))
		if err != nil {
			t.Fatal(err)
		}
		m := core.Message{ID: "a", Platform: p, ChatID: "c", Text: secret, Timestamp: now, Expires: now.Add(time.Hour)}
		_ = s.SaveMessages([]core.Message{m, {ID: "b", Platform: p, ChatID: "c", Text: "hello", Timestamp: now.Add(-time.Minute)}})
		_ = s.SaveChats([]core.Chat{{ID: "c", Platform: p, Name: "C", UpdatedAt: now, LastMessage: &m}})
		if err := drop(s); err != nil {
			t.Fatal(name, err)
		}
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			if b, _ := os.ReadFile(filepath.Join(dir, e.Name())); bytes.Contains(b, []byte("treasure")) {
				t.Errorf("%s: still in %s", name, e.Name())
			}
		}
		s.Close()
	}
}

// Files of an older version still hold what was deleted then.
func TestOldTracesAreWiped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`PRAGMA secure_delete = 0; PRAGMA user_version = 0;
		CREATE TABLE old (t TEXT); INSERT INTO old VALUES ('the treasure lies here'); DELETE FROM old; DROP TABLE old`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if b, _ := os.ReadFile(path); bytes.Contains(b, []byte("treasure")) {
		t.Fatal("still there")
	}
}

// A chat that was never opened here has only its line in the list.
func TestLastLineRunsOutToo(t *testing.T) {
	s := openTest(t)
	p, now := core.PlatformTelegram, time.Now()
	m := core.Message{ID: "9", Platform: p, ChatID: "c", Text: "gone soon", Timestamp: now, Expires: now.Add(time.Hour)}
	_ = s.SaveChats([]core.Chat{{ID: "c", Platform: p, Name: "C", UpdatedAt: now, LastMessage: &m}})
	cs, _ := s.CachedChats()
	if len(cs) != 1 || cs[0].LastMessage == nil || !cs[0].LastMessage.Gone(now.Add(2*time.Hour)) {
		t.Fatalf("after a restart it does not know its end: %+v", cs)
	}
	if _, err := s.DropExpired(now.Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if cs, _ = s.CachedChats(); cs[0].LastMessage != nil {
		t.Fatalf("still in the list: %+v", cs[0].LastMessage)
	}
}

// A line that belongs to a newer message than the deleted one stays.
func TestNewerLastLineStays(t *testing.T) {
	s := openTest(t)
	p, now := core.PlatformTelegram, time.Now()
	_ = s.SaveMessages([]core.Message{{ID: "1", Platform: p, ChatID: "c", Text: "old", Timestamp: now.Add(-time.Hour)}})
	_ = s.SaveChats([]core.Chat{{ID: "c", Platform: p, Name: "C", UpdatedAt: now, LastMessage: &core.Message{ID: "2", Text: "new", Timestamp: now}}})
	_ = s.HideMessage(p, "c", "1")
	if cs, _ := s.CachedChats(); cs[0].LastMessage == nil || cs[0].LastMessage.Text != "new" {
		t.Fatalf("%+v", cs[0].LastMessage)
	}
}

func TestNothingIsLeftOnTheDisk(t *testing.T) {
	s := openTest(t)
	src := filepath.Join(t.TempDir(), "p.txt")
	_ = os.WriteFile(src, []byte("x"), 0o600)
	a, err := s.EnqueueOutbox(core.PlatformWhatsApp, "c", "", src, "")
	b, err2 := s.EnqueueOutbox(core.PlatformTelegram, "c", "", src, "")
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	there := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if err := s.DropPlatform(core.PlatformWhatsApp); err != nil {
		t.Fatal(err)
	}
	if there(a.Attachment) || !there(b.Attachment) {
		t.Fatalf("unlinked: of WhatsApp %v, of Telegram %v", there(a.Attachment), there(b.Attachment))
	}
	lost := filepath.Join(filepath.Dir(b.Attachment), "from-before.txt")
	damaged := s.path + ".damaged-20260101-000000.000"
	for _, f := range []string{lost, damaged, damaged + "-wal"} {
		_ = os.WriteFile(f, []byte("x"), 0o600)
	}
	if err := s.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if there(lost) || there(damaged) || there(damaged+"-wal") || !there(b.Attachment) || !there(src) {
		t.Fatalf("lost %v, damaged %v %v, waiting %v, own %v", there(lost), there(damaged), there(damaged+"-wal"), there(b.Attachment), there(src))
	}
}
