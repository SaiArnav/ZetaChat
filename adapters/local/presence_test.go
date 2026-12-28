package local

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func waitPresence(t *testing.T, a *Adapter, online bool) core.PresenceEvent {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev := <-a.Presence():
			if ev.Online == online {
				return ev
			}
		case <-deadline:
			t.Fatalf("timeout waiting for presence online=%v", online)
		}
	}
}

// announceFor builds the announcement of a stranger with a genuine key.
func announceFor(t *testing.T, name string) (id string, data []byte) {
	t.Helper()
	other, _, _ := startAdapter(t, "KeyDonor")
	id, _, pub := other.Identity()
	data, _ = json.Marshal(announce{V: 1, ID: id, Name: name, TCP: 9999,
		Pub: base64.StdEncoding.EncodeToString(pub)})
	return id, data
}

// Peer join via discovery emits a live presence event; silence past
// expiry emits leave (the UI updates with no navigation/refresh).
func TestPresenceJoinAndExpiryLeave(t *testing.T) {
	a, _, _ := startAdapter(t, "Alice")
	peer1, hello := announceFor(t, "Friend")
	a.handleAnnounce(hello, "192.168.1.50")
	ev := waitPresence(t, a, true)
	if ev.Chat.Name != "Friend" || ev.PeerCount != 1 {
		t.Fatalf("join event = %+v", ev)
	}
	// Repeat announce: no duplicate join event.
	a.handleAnnounce(hello, "192.168.1.50")
	select {
	case ev := <-a.Presence():
		t.Fatalf("duplicate presence event: %+v", ev)
	case <-time.After(150 * time.Millisecond):
	}
	// Expire: backdate and prune via PeerCount (reaper does the same).
	a.mu.Lock()
	a.peers[peer1].LastSeen = time.Now().Add(-peerExpiry - time.Second)
	a.mu.Unlock()
	if n := a.PeerCount(); n != 0 {
		t.Fatalf("PeerCount after expiry = %d, want 0", n)
	}
	ev = waitPresence(t, a, false)
	if ev.PeerCount != 0 {
		t.Fatalf("leave event = %+v", ev)
	}
}

// Switching networks (college Wi-Fi -> hotspot) drops old peers,
// emits leaves, and rescans; no change = no-op. Refresh forces it.
func TestNetworkChangeRescan(t *testing.T) {
	dir := t.TempDir()
	var ifMu sync.Mutex
	ifaces := []IfaceAddr{{IP: net.ParseIP("10.0.0.5"), Mask: net.CIDRMask(24, 32)}}
	setIfaces := func(v []IfaceAddr) { ifMu.Lock(); ifaces = v; ifMu.Unlock() }
	a := New(Options{
		DataDir: dir, DisplayName: "Alice", DiscoveryPort: 47931,
		Interfaces: func() []IfaceAddr {
			ifMu.Lock()
			defer ifMu.Unlock()
			return append([]IfaceAddr{}, ifaces...)
		},
	})
	a.Connect(context.Background())
	select {
	case <-a.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("not ready")
	}
	defer a.Close()

	// Subnet-directed broadcast is among the announce targets.
	found := false
	for _, tgt := range a.broadcastTargets() {
		if tgt == "10.0.0.255:47931" {
			found = true
		}
	}
	if !found {
		t.Fatalf("broadcast targets %v missing subnet broadcast", a.broadcastTargets())
	}

	_, hello := announceFor(t, "Friend")
	a.handleAnnounce(hello, "10.0.0.9")
	waitPresence(t, a, true)
	if a.checkNetwork() {
		t.Fatal("checkNetwork reported change with same interfaces")
	}
	// Hotspot switch: new subnet.
	setIfaces([]IfaceAddr{{IP: net.ParseIP("172.20.10.2"), Mask: net.CIDRMask(28, 32)}})
	if !a.checkNetwork() {
		t.Fatal("checkNetwork missed network switch")
	}
	if n := a.PeerCount(); n != 0 {
		t.Fatalf("old-network peer survived switch: count=%d", n)
	}
	waitPresence(t, a, false)

	// Refresh() also picks up a switch immediately.
	_, hello = announceFor(t, "Friend2")
	a.handleAnnounce(hello, "172.20.10.3")
	waitPresence(t, a, true)
	setIfaces([]IfaceAddr{{IP: net.ParseIP("192.168.43.10"), Mask: net.CIDRMask(24, 32)}})
	a.Refresh()
	if n := a.PeerCount(); n != 0 {
		t.Fatalf("Refresh did not rescan on new network: count=%d", n)
	}
	waitPresence(t, a, false)
}
