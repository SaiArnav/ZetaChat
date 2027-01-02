package local

import (
	"encoding/base64"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/core"
)

func texts(a *Adapter, chat string) (out []string) {
	ms, _ := a.Messages(chat)
	for _, m := range ms {
		out = append(out, m.Sender.DisplayName+":"+m.Text)
	}
	return out
}

// Somebody in the room can see the ID of a message and use it again. Neither
// message may vanish, and nobody may change the other's.
func TestSameIDFromTwoPeople(t *testing.T) {
	b := startNode(t, "b")
	msg := func(from, text string) wireMsg {
		return wireMsg{Type: "msg", Room: true, ID: "local-1", FromID: from, FromName: from, Text: text, TS: 1}
	}
	for _, m := range []wireMsg{msg("eve", "fake"), msg("ann", "real"), msg("ann", "real"), msg("eve", "fake")} {
		if err := b.receive(m); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(texts(b, RoomChatID), ","); got != "eve:fake,ann:real" {
		t.Fatal(got)
	}
	b.receiveEvent(wireMsg{Kind: "edit", Room: true, ID: "local-1", FromID: "ann", Text: "better"})
	if got := strings.Join(texts(b, RoomChatID), ","); got != "eve:fake,ann:better" {
		t.Fatal(got)
	}
	// After a restart it is the same.
	c := New(Options{DataDir: b.opts.DataDir, Store: b.store, DisableDisc: true})
	c.restoreCache()
	_ = c.receive(msg("ann", "real"))
	_ = c.receive(msg("eve", "fake"))
	if got := strings.Join(texts(c, RoomChatID), ","); got != "eve:fake,ann:better" {
		t.Fatal(got)
	}
	_ = b.receive(wireMsg{ID: "local-1~ann", Room: true, FromID: "eve", Text: "x", TS: 1})
	if len(texts(b, RoomChatID)) != 2 {
		t.Fatal("an ID that looks like one of ours")
	}
}

// What one person sends must not replace the file of another.
func TestSameIDDoesNotReplaceAFile(t *testing.T) {
	b := startNode(t, "b")
	for _, who := range []string{"ann", "eve"} {
		b.messages[chatPrefix+who] = []core.Message{{Out: true}}
		if err := b.receive(wireMsg{ID: "local-1", Room: true, FromID: who, FileName: "x.txt", TS: 1,
			Data: base64.StdEncoding.EncodeToString([]byte(who))}); err != nil {
			t.Fatal(err)
		}
	}
	ms, _ := b.Messages(RoomChatID)
	if len(ms) != 2 {
		t.Fatal(len(ms))
	}
	if got, _ := os.ReadFile(ms[0].Attachments[0].URL); string(got) != "ann" {
		t.Fatalf("%q", got)
	}
}

// Somebody who gets a message first can send its ID back before the sender
// has written it down.
func TestOwnIDIsReserved(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	dial := a.opts.Dial
	a.opts.Dial = func(addr string) (net.Conn, error) {
		_ = a.receive(wireMsg{ID: "local-1", Room: true, FromID: "eve", FromName: "eve", Text: "fake", TS: 1})
		if dial == nil {
			return net.Dial("tcp", addr)
		}
		return dial(addr)
	}
	m, err := a.Deliver(core.Outgoing{ChatID: RoomChatID, Text: "mine", ClientID: "1"})
	if err != nil || m.ID != "local-1" {
		t.Fatal(m.ID, err)
	}
	if got := strings.Join(texts(a, RoomChatID), ","); got != "eve:fake,a:mine" {
		t.Fatal(got)
	}
	if q, ok := a.find(RoomChatID, "local-1"); !ok || !q.Out {
		t.Fatal("the ID means somebody else's message")
	}
}
