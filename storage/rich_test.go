package storage

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "d", "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func richMsg() core.Message {
	return core.Message{ID: "5", Platform: core.PlatformTelegram, ChatID: "u1", Text: "hi @Mia", Out: true, Sender: core.User{ID: "me", Platform: core.PlatformTelegram},
		Timestamp: time.Unix(100, 0).UTC(), Status: core.StatusRead,
		ReplyTo:   &core.Quote{ID: "4", Sender: "Mia", Text: "yo"},
		Reactions: []core.Reaction{{Emoji: "👍", Count: 2, Mine: true}},
		Mentions:  []core.Mention{{ID: "9", Name: "Mia"}}, Edited: true, Forwarded: true}
}

func TestMessageRichFieldsRoundTrip(t *testing.T) {
	s := openTest(t)
	want := richMsg()
	if err := s.SaveMessages([]core.Message{want}); err != nil {
		t.Fatal(err)
	}
	got, err := s.RecentMessages(want.Platform, "u1", 10)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("\n got %+v\nwant %+v", got[0], want)
	}
	// A history refetch that only knows "sent" must not undo the read tick.
	stale := want
	stale.Status = core.StatusSent
	s.SaveMessages([]core.Message{stale})
	if got, _ := s.RecentMessages(want.Platform, "u1", 10); got[0].Status != core.StatusRead {
		t.Fatalf("status regressed to %q", got[0].Status)
	}
}

func TestApplyEventPersists(t *testing.T) {
	s := openTest(t)
	s.SaveMessages([]core.Message{richMsg()})
	ev := core.Event{Kind: core.EventDeleted, Platform: core.PlatformTelegram, MessageIDs: []string{"5"}}
	if err := s.ApplyEvent(ev); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RecentMessages(core.PlatformTelegram, "u1", 10)
	if !got[0].Deleted || got[0].Text != "" {
		t.Fatalf("%+v", got[0])
	}
}

func TestHiddenAndClearedMessagesStayGone(t *testing.T) {
	s := openTest(t)
	a, b := richMsg(), richMsg()
	b.ID, b.Timestamp = "6", time.Unix(200, 0).UTC()
	s.SaveChats([]core.Chat{{ID: "u1", Platform: a.Platform, Name: "Mia"}})
	s.SaveMessages([]core.Message{a, b})
	if err := s.HideMessage(a.Platform, "u1", "5"); err != nil {
		t.Fatal(err)
	}
	s.SaveMessages([]core.Message{a}) // redelivered by a history sync
	if got, _ := s.RecentMessages(a.Platform, "u1", 10); len(got) != 1 || got[0].ID != "6" {
		t.Fatalf("hidden message came back: %+v", got)
	}
	if err := s.ClearChat(a.Platform, "u1", time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	s.SaveMessages([]core.Message{a, b})
	if got, _ := s.RecentMessages(a.Platform, "u1", 10); len(got) != 0 {
		t.Fatalf("cleared history came back: %+v", got)
	}
}

func TestChatFlagsDraftsAndState(t *testing.T) {
	s := openTest(t)
	c := core.Chat{ID: "u1", Platform: core.PlatformWhatsApp, Name: "Mia", UpdatedAt: time.Unix(5, 0).UTC(),
		Pinned: true, Archived: true, MutedUntil: core.MuteForever, MarkedUnread: true, Left: true, ReadOnly: true}
	s.SaveChats([]core.Chat{c})
	got, _ := s.CachedChats()
	if !reflect.DeepEqual(got[0], c) {
		t.Fatalf("\n got %+v\nwant %+v", got[0], c)
	}
	d := Draft{Text: "half a", ReplyTo: "5", Attachment: "/x.png"}
	s.SaveDraft(c.Platform, c.ID, d)
	all, err := s.Drafts()
	if err != nil || all[DraftKey{c.Platform, c.ID}] != d {
		t.Fatal(all, err)
	}
	s.SaveDraft(c.Platform, c.ID, Draft{})
	if all, _ := s.Drafts(); len(all) != 0 {
		t.Fatal("empty draft must be removed")
	}
	s.SetState("k", "v")
	if s.State("k") != "v" || s.State("none") != "" {
		t.Fatal("state")
	}
}

func TestSearchAllAndCountFrom(t *testing.T) {
	s := openTest(t)
	var ms []core.Message
	for i := 1; i <= 30; i++ {
		m := core.Message{ID: string(rune('a' + i)), Platform: core.PlatformLocal, ChatID: "c", Text: "msg", Timestamp: time.Unix(int64(i), 0)}
		if i == 3 {
			m.Text = "The 100% needle_x"
		}
		ms = append(ms, m)
	}
	s.SaveMessages(ms)
	got, err := s.SearchMessages("", "NEEDLE_", 10)
	if err != nil || len(got) != 1 || got[0].ChatID != "c" {
		t.Fatal(got, err)
	}
	if n, _ := s.CountFrom(core.PlatformLocal, "c", got[0].ID); n != 28 {
		t.Fatalf("CountFrom = %d, want 28", n)
	}
	page, _ := s.RecentMessages(core.PlatformLocal, "c", 28)
	if page[0].ID != got[0].ID {
		t.Fatal("window does not start at the hit")
	}
}

func TestFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	s := openTest(t)
	fi, _ := os.Stat(filepath.Join(s.Dir(), "cache.db"))
	di, _ := os.Stat(s.Dir())
	if fi.Mode().Perm() != 0o600 || di.Mode().Perm() != 0o700 {
		t.Fatal(fi.Mode(), di.Mode())
	}
}

// A message waiting for its retry time must hold back the ones behind it.
func TestLaterMessageDoesNotOvertakeBackoff(t *testing.T) {
	s := openTest(t)
	a, _ := s.EnqueueOutbox(core.PlatformLocal, "c", "first", "", "")
	s.EnqueueOutbox(core.PlatformLocal, "c", "second", "", "")
	now := time.Now()
	s.ClaimOutbox(a.ID)
	s.FailOutbox(a.ID, 1, now.Add(time.Minute), false, os.ErrClosed)
	if due, _ := s.DueOutbox(now); len(due) != 0 {
		t.Fatalf("second overtook first: %+v", due)
	}
	if due, _ := s.DueOutbox(now.Add(2 * time.Minute)); len(due) != 2 || due[0].Text != "first" {
		t.Fatalf("%+v", due)
	}
}

// The picture I just sent must still open after the queue entry is gone,
// and a later history sync must not forget where a file was saved.
func TestSentAttachmentStaysOpenable(t *testing.T) {
	s := openTest(t)
	src := filepath.Join(t.TempDir(), "a.txt")
	_ = os.WriteFile(src, []byte("x"), 0o600)
	it, err := s.EnqueueOutbox(core.PlatformTelegram, "u1", "", src, "")
	if err != nil {
		t.Fatal(err)
	}
	m := core.Message{ID: "9", Platform: core.PlatformTelegram, ChatID: "u1", Out: true, Timestamp: time.Now(),
		Attachments: []core.Attachment{{FileName: "a.txt", URL: it.Attachment}}}
	_ = s.SaveMessages([]core.Message{m})
	if err := s.CompleteOutbox(it); err != nil {
		t.Fatal(err)
	}
	m.Attachments[0].URL = ""
	_ = s.SaveMessages([]core.Message{m})
	got, ok := s.Message(core.PlatformTelegram, "u1", "9")
	if !ok || len(got.Attachments) != 1 {
		t.Fatal("message lost")
	}
	if b, err := os.ReadFile(got.Attachments[0].URL); err != nil || string(b) != "x" {
		t.Fatalf("%q: %v", got.Attachments[0].URL, err)
	}
	if err := s.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got.Attachments[0].URL); err == nil {
		t.Fatal("clearing the cache must remove media")
	}
}

// An adapter that still remembers where the outbox had the file must not
// undo the move to the media folder.
func TestStaleCopyDoesNotLoseTheFile(t *testing.T) {
	s := openTest(t)
	m := core.Message{ID: "m", Platform: core.PlatformLocal, ChatID: "c", Out: true, Status: core.StatusSent, Timestamp: time.Unix(5, 0),
		Attachments: []core.Attachment{{Kind: core.KindPhoto, URL: "/outbox/1-a.png"}}}
	_ = s.SaveMessages([]core.Message{m})
	if err := s.SetAttachmentPath(m, 0, "/media/1-a.png"); err != nil {
		t.Fatal(err)
	}
	_ = s.SaveMessages([]core.Message{m})
	got, _ := s.CachedMessagesFor(core.PlatformLocal, "c")
	if len(got) != 1 || got[0].Attachments[0].URL != "/media/1-a.png" {
		t.Fatalf("%+v", got)
	}
}
