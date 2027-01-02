package local

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
)

func listed(a *Adapter) (n int) {
	cs, _ := a.Chats()
	for _, c := range cs {
		if !c.IsGroup {
			n++
		}
	}
	return n
}

func TestTextDateAndQuoteAreLimited(t *testing.T) {
	b := startNode(t, "b")
	get := func(wm wireMsg) core.Message {
		t.Helper()
		wm.FromID = "ann"
		if err := b.receive(wm); err != nil {
			t.Fatal(err)
		}
		ms, _ := b.Messages(chatPrefix + "ann")
		return ms[len(ms)-1]
	}
	if err := b.receive(wireMsg{ID: "0", FromID: "ann", Text: strings.Repeat("x", maxText+1), TS: 1}); err == nil || len(b.messages[chatPrefix+"ann"]) != 0 {
		t.Fatal("a text without an end was taken")
	}
	if m := get(wireMsg{ID: "1", Text: strings.Repeat("x", maxText), TS: 1}); len(m.Text) != maxText {
		t.Fatal(len(m.Text))
	}
	if m := get(wireMsg{ID: "2", Text: "x", TS: time.Now().AddDate(30, 0, 0).Unix()}); m.Timestamp.After(time.Now().Add(time.Second)) {
		t.Fatalf("on top of the list until %v", m.Timestamp)
	}
	soon := time.Now().Add(4 * time.Minute).Unix() // their clock is a bit fast
	if m := get(wireMsg{ID: "3", Text: "x", TS: soon}); m.Timestamp.Unix() != soon {
		t.Fatal(m.Timestamp)
	}
	m := get(wireMsg{ID: "4", Text: "x", TS: 1, Mentions: make([]core.Mention, 5000),
		ReplyTo: &core.Quote{ID: strings.Repeat("i", 5000), Sender: strings.Repeat("s", 5000), Text: strings.Repeat("ä", 5000)}})
	if q := m.ReplyTo; len(q.ID) > 200 || len(q.Sender) > 200 || len(q.Text) > 1024 || !strings.HasPrefix(q.Text, "ää") || strings.ContainsRune(q.Text, '\ufffd') || len(m.Mentions) > 100 {
		t.Fatalf("%d %d %d %d", len(q.ID), len(q.Sender), len(q.Text), len(m.Mentions))
	}
	b.receiveEvent(wireMsg{Kind: "edit", ID: "4", FromID: "ann", Text: strings.Repeat("x", maxText+1)})
	if m, _ := b.find(chatPrefix+"ann", "4"); m.Text != "x" {
		t.Fatal("the way around it, by editing")
	}
	_, err := b.Deliver(core.Outgoing{ChatID: RoomChatID, Text: strings.Repeat("x", maxText+1)})
	if !outbox.IsPermanent(err) {
		t.Fatalf("the sender has to hear it at once: %v", err)
	}
}

func TestPeopleWhoWalkPastAreForgotten(t *testing.T) {
	b, friend := startNode(t, "b"), startNode(t, "friend")
	peerUp(b, friend)
	known(t, b, friend)
	for i := range 3000 {
		b.learn(fmt.Sprint("forged", i), "Anna", "10.0.0.1:1", nil)
	}
	if n := listed(b); n > maxUnknown+1 || n < 100 {
		t.Fatalf("%d chats", n)
	}
	b.mu.Lock()
	for _, p := range b.peers {
		p.Manual, p.LastSeen = false, time.Now().Add(-time.Hour)
	}
	b.mu.Unlock()
	if n := listed(b); n != 1 {
		t.Fatalf("%d chats after they left", n)
	}
	// Somebody the user knows always finds a place.
	for i := range 3000 {
		b.learn(fmt.Sprint("forged", i), "Anna", "10.0.0.1:1", nil)
	}
	b.learn(friend.id, "friend", "10.0.0.2:1", friend.priv.PublicKey().Bytes())
	if b.peers[friend.id] == nil {
		t.Fatal("strangers kept a friend out")
	}
}

func TestStrangersWhoWriteAreLimited(t *testing.T) {
	b := startNode(t, "b")
	last := error(nil)
	for i := range 300 {
		last = b.receive(wireMsg{ID: "1", FromID: fmt.Sprint("s", i), Text: "hi", TS: time.Now().Unix()})
	}
	if n := listed(b); n != maxUnknown || last == nil {
		t.Fatalf("%d chats, %v", n, last)
	}
	if err := b.receive(wireMsg{ID: "2", FromID: "s1", Text: "hi", TS: 1}); err != nil {
		t.Fatalf("one who is in the list already: %v", err)
	}
	b.messages[chatPrefix+"friend"] = []core.Message{{Out: true}}
	if err := b.receive(wireMsg{ID: "2", FromID: "friend", Text: "hi", TS: 1}); err != nil {
		t.Fatal(err)
	}
}
