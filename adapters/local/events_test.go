package local

import (
	"errors"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func waitEvent(t *testing.T, a *Adapter, k core.EventKind) core.Event {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-a.Events():
			if ev.Kind == k {
				return ev
			}
		case <-deadline:
			t.Fatalf("timeout waiting for event %d", k)
		}
	}
}

func pair(t *testing.T) (alice, bob *Adapter, toBob, toAlice string) {
	alice, bob = startNode(t, "Alice"), startNode(t, "Bob")
	peerUp(alice, bob)
	bid, _, _ := bob.Identity()
	aid, _, _ := alice.Identity()
	return alice, bob, chatPrefix + bid, chatPrefix + aid
}

func TestAbsentPeerIsOfflineNotFailure(t *testing.T) {
	a := startNode(t, "A")
	if err := a.SendMessage(chatPrefix+"0011223344556677", "x"); !errors.Is(err, core.ErrOffline) {
		t.Fatalf("got %v", err)
	}
	if err := a.SendMessage(RoomChatID, "x"); !errors.Is(err, core.ErrOffline) {
		t.Fatalf("got %v", err)
	}
}

func TestReplyMentionReceiptTypingReaction(t *testing.T) {
	alice, bob, toBob, toAlice := pair(t)
	m, err := alice.Deliver(core.Outgoing{ChatID: toBob, Text: "hi @Bob", ClientID: "c1", Mentions: []core.Mention{{ID: toBob[len(chatPrefix):], Name: "Bob"}}})
	if err != nil || m.Status != core.StatusDelivered {
		t.Fatalf("%+v %v", m, err)
	}
	got := waitMsg(t, bob, "hi @Bob")
	if !got.MentionsMe {
		t.Fatal("mention lost")
	}
	if _, err := bob.Deliver(core.Outgoing{ChatID: toAlice, Text: "yo", ClientID: "c2", ReplyTo: got.ID}); err != nil {
		t.Fatal(err)
	}
	r := waitMsg(t, alice, "yo")
	if r.ReplyTo == nil || r.ReplyTo.ID != m.ID || r.ReplyTo.Text != "hi @Bob" || r.ReplyTo.Sender != "Alice" {
		t.Fatalf("quote: %+v", r.ReplyTo)
	}
	if err := bob.MarkChatRead(toAlice, got.ID); err != nil {
		t.Fatal(err)
	}
	if ev := waitEvent(t, alice, core.EventReceipt); ev.Status != core.StatusRead || ev.ChatID != toBob || ev.MessageIDs[0] != m.ID {
		t.Fatalf("%+v", ev)
	}
	_ = bob.SendTyping(toAlice, true)
	if ev := waitEvent(t, alice, core.EventTyping); !ev.On || ev.ChatID != toBob {
		t.Fatalf("%+v", ev)
	}
	if err := bob.React(toAlice, got.ID, "👍"); err != nil {
		t.Fatal(err)
	}
	if ev := waitEvent(t, alice, core.EventReaction); ev.Emoji != "👍" || ev.Mine {
		t.Fatalf("%+v", ev)
	}
}

func TestOnlyTheAuthorCanEditOrDelete(t *testing.T) {
	alice, bob, toBob, toAlice := pair(t)
	m, err := alice.Deliver(core.Outgoing{ChatID: toBob, Text: "original", ClientID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	waitMsg(t, bob, "original")
	if err := bob.EditMessage(toAlice, m.ID, "forged"); err == nil {
		t.Fatal("edited someone else's message")
	}
	// A modified client could still send it; the receiver must refuse.
	aid, _, _ := alice.Identity()
	_ = bob.tell(chatPrefix+aid, wireMsg{Type: "event", Kind: "edit", ID: m.ID, Text: "forged"})
	time.Sleep(100 * time.Millisecond)
	msgs, _ := alice.Messages(toBob)
	if msgs[0].Text != "original" {
		t.Fatalf("forged edit applied: %q", msgs[0].Text)
	}
	if err := alice.EditMessage(toBob, m.ID, "better"); err != nil {
		t.Fatal(err)
	}
	if ev := waitEvent(t, bob, core.EventEdited); ev.Text != "better" {
		t.Fatalf("%+v", ev)
	}
	if err := alice.DeleteMessage(toBob, m.ID, true); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, bob, core.EventDeleted)
}

func TestReadChatStaysReadAfterRestart(t *testing.T) {
	alice, bob, toBob, toAlice := pair(t)
	if err := alice.SendMessage(toBob, "hello"); err != nil {
		t.Fatal(err)
	}
	waitMsg(t, bob, "hello")
	_ = bob.MarkChatRead(toAlice, "")
	cs, _ := bob.store.CachedChatsFor(core.PlatformLocal)
	for _, c := range cs {
		if c.UnreadCount != 0 {
			t.Fatalf("unread %d survived", c.UnreadCount)
		}
	}
}
