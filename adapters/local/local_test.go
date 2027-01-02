package local

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
	"github.com/SaiArnav/ZetaChat/storage"
)

var pipePeers = map[string]*Adapter{}

func pipeDial(addr string) (net.Conn, error) {
	peer, ok := pipePeers[addr]
	if !ok {
		return nil, &net.OpError{Op: "dial", Err: errNoPipe}
	}
	client, server := net.Pipe()
	go peer.serveConn(server)
	return client, nil
}

var errNoPipe = &pipeError{}

type pipeError struct{}

func (*pipeError) Error() string { return "no pipe peer" }

func startAdapter(t *testing.T, name string) (*Adapter, *storage.Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(Options{DataDir: dir, DisplayName: name, Store: store, DisableDisc: true, Dial: pipeDial})
	a.Connect(context.Background())
	select {
	case <-a.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("adapter not ready")
	}
	if err := a.AuthErr(); err != nil {
		t.Fatal(err)
	}
	pipePeers[a.TCPAddr()] = a
	t.Cleanup(func() { a.Close(); store.Close() })
	return a, store, dir
}

func peerUp(a, b *Adapter) {
	bid, bname, bpub := b.Identity()
	a.AddPeer(bid, bname, b.TCPAddr(), bpub)
	aid, aname, apub := a.Identity()
	b.AddPeer(aid, aname, a.TCPAddr(), apub)
}

func waitMsg(t *testing.T, a *Adapter, substr string) core.Message {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m := <-a.Updates():
			if strings.Contains(m.Text, substr) {
				return m
			}
		case <-deadline:
			t.Fatalf("timeout waiting for %q", substr)
		}
	}
}

func TestTwoInstancesTextFileRoom(t *testing.T) {
	alice, _, _ := startAdapter(t, "Alice")
	bob, bobStore, bobDir := startAdapter(t, "Bob")
	peerUp(alice, bob)

	bid, _, _ := bob.Identity()
	if err := alice.SendMessage(chatPrefix+bid, "hello bob"); err != nil {
		t.Fatal(err)
	}
	m := waitMsg(t, bob, "hello bob")
	if m.Sender.DisplayName != "Alice" || m.Platform != core.PlatformLocal {
		t.Fatalf("bad msg %+v", m)
	}

	known(t, bob, alice)
	// File via attachment path.
	src := filepath.Join(t.TempDir(), "note.txt")
	os.WriteFile(src, []byte("file-bytes"), 0o644)
	if err := alice.SendMessageWithClientID(chatPrefix+bid, "see file", "cid-file", src); err != nil {
		t.Fatal(err)
	}
	m = waitMsg(t, bob, "see file")
	if len(m.Attachments) != 1 || m.Attachments[0].FileName != "note.txt" {
		t.Fatalf("attachment missing %+v", m.Attachments)
	}
	data, err := os.ReadFile(m.Attachments[0].URL)
	if err != nil || string(data) != "file-bytes" {
		t.Fatalf("file content %q %v", data, err)
	}
	if !strings.HasPrefix(m.Attachments[0].URL, bobDir) {
		t.Fatalf("file not in bob data dir: %s", m.Attachments[0].URL)
	}

	// Room message.
	if err := alice.SendMessage(RoomChatID, "room hi"); err != nil {
		t.Fatal(err)
	}
	m = waitMsg(t, bob, "room hi")
	if m.ChatID != RoomChatID {
		t.Fatalf("room chat id %s", m.ChatID)
	}

	// History persisted to SQLite cache.
	cached, err := bobStore.CachedMessagesFor(core.PlatformLocal, RoomChatID)
	if err != nil || len(cached) != 1 {
		t.Fatalf("cached room msgs %v %v", cached, err)
	}
	chats, _ := bob.Chats()
	found := false
	for _, c := range chats {
		if c.ID == RoomChatID && c.IsGroup {
			found = true
		}
	}
	if !found {
		t.Fatal("room chat missing")
	}
}

func TestOutboxQueueThenDeliver(t *testing.T) {
	alice, aliceStore, _ := startAdapter(t, "Alice")
	bob, _, _ := startAdapter(t, "Bob")
	bid, _, _ := bob.Identity()
	chatID := chatPrefix + bid

	// Bob unknown/offline: send fails retryably, outbox keeps it queued.
	item, err := aliceStore.EnqueueOutbox(core.PlatformLocal, chatID, "queued hello", "", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = item
	w := &outbox.Worker{Store: aliceStore, Send: map[core.Platform]outbox.Sender{
		core.PlatformLocal: outbox.AdapterSender(alice),
	}}
	res := w.Process(context.Background())
	if len(res) != 1 || res[0].Err == nil || res[0].Permanent {
		t.Fatalf("expected retryable failure, got %+v", res)
	}

	// Peer appears; force due and process again.
	peerUp(alice, bob)
	items, _ := aliceStore.ListOutbox()
	if len(items) != 1 {
		t.Fatalf("outbox items %d", len(items))
	}
	// Backoff put it in the future; simulate time passing.
	w2 := &outbox.Worker{Store: aliceStore, Now: func() time.Time { return time.Now().Add(time.Hour) },
		Send: map[core.Platform]outbox.Sender{core.PlatformLocal: outbox.AdapterSender(alice)}}
	res = w2.Process(context.Background())
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("delivery after rediscovery failed %+v", res)
	}
	waitMsg(t, bob, "queued hello")
}

func TestDiscoveryAnnounce(t *testing.T) {
	// UDP broadcast cannot be exercised in this sandbox (network policy
	// intercepts it); verify the announce datagram round-trips into a
	// registered peer, which is the discovery logic itself.
	a, _, _ := startAdapter(t, "A")
	b, _, _ := startAdapter(t, "B")
	a.handleAnnounce(b.announceBytes(), "192.168.1.50")
	if a.PeerCount() != 1 {
		t.Fatalf("peer not registered, count=%d", a.PeerCount())
	}
	chats, _ := a.Chats()
	found := false
	for _, c := range chats {
		if c.Name == "B" {
			found = true
		}
	}
	if !found {
		t.Fatal("discovered peer chat missing")
	}
	// Own announce is ignored.
	a.handleAnnounce(a.announceBytes(), "192.168.1.51")
	if a.PeerCount() != 1 {
		t.Fatal("self-announce registered")
	}
}

func TestIdentityPersists(t *testing.T) {
	dir := t.TempDir()
	a := New(Options{DataDir: dir, DisplayName: "Persisted", DisableDisc: true})
	a.Connect(context.Background())
	<-a.Ready()
	id1, name1, _ := a.Identity()
	a.Close()
	b := New(Options{DataDir: dir, DisableDisc: true})
	b.Connect(context.Background())
	<-b.Ready()
	defer b.Close()
	id2, name2, _ := b.Identity()
	if id1 != id2 || name1 != name2 || name2 != "Persisted" {
		t.Fatalf("identity changed %s/%s -> %s/%s", id1, name1, id2, name2)
	}
}

// Everybody on the network reads the name.
func TestSuggestedNameSaysNothing(t *testing.T) {
	t.Setenv("USER", "jsmith")
	a := New(Options{DataDir: t.TempDir(), DisableDisc: true})
	if Used(a.opts.DataDir) {
		t.Fatal("never used")
	}
	a.Connect(context.Background())
	<-a.Ready()
	defer a.Close()
	host, _ := os.Hostname()
	if n := a.SelfName(); !regexp.MustCompile(`^ZetaChat user \d{4}$`).MatchString(n) || n == host {
		t.Fatal(n)
	}
	if !Used(a.opts.DataDir) {
		t.Fatal("used now")
	}
}
