package local

import (
	"encoding/base64"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// A peer ID is the hash of its key. Anyone could claim another peer's ID
// with their own key and have messages filed under that person's name.
func TestForgedPeerIDIsRejected(t *testing.T) {
	victim, attacker := startNode(t, "victim"), startNode(t, "attacker")
	attacker.id = "deadbeefdeadbeef"
	c1, c2 := net.Pipe()
	go victim.serveConn(c1)
	go func() { _, _, _, _ = attacker.handshake(c2); c2.Close() }()
	victim.handleAnnounce(attacker.announceBytes(), "10.0.0.9")
	victim.mu.Lock()
	_, known := victim.peers["deadbeefdeadbeef"]
	victim.mu.Unlock()
	if known {
		t.Fatal("peer with an ID that does not match its key was accepted")
	}
}

func TestReceivedFileStaysInsideFolder(t *testing.T) {
	a := startNode(t, "rx")
	a.messages[chatPrefix+"ab"] = []core.Message{{Out: true}} // somebody I wrote to
	_ = a.receive(wireMsg{Type: "msg", ID: "../../evil", FromID: "ab", FromName: "x",
		FileName: `..\..\run.bat`, Data: base64.StdEncoding.EncodeToString([]byte("x")), TS: 1})
	want := filepath.Join(a.opts.DataDir, "local-files") + string(os.PathSeparator)
	for _, msgs := range a.messages {
		for _, m := range msgs {
			for _, at := range m.Attachments {
				if !strings.HasPrefix(filepath.Clean(at.URL), want) || strings.ContainsAny(at.FileName, `\/`) {
					t.Fatalf("file escaped: %q %q", at.URL, at.FileName)
				}
				fi, err := os.Stat(at.URL)
				if err != nil || runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
					t.Fatalf("received file must be private: %v %v", fi, err)
				}
			}
		}
	}
	if files, _ := os.ReadDir(want); len(files) != 1 {
		t.Fatalf("the file is not there: %v", files)
	}
}

func startNode(t *testing.T, name string) *Adapter {
	a, _, _ := startAdapter(t, name)
	return a
}

// Someone answering on a friend's address must not receive their messages.
func TestSendRefusesImpostorAtPeerAddress(t *testing.T) {
	alice, bob, eve := startNode(t, "Alice"), startNode(t, "Bob"), startNode(t, "Eve")
	bid, bname, bpub := bob.Identity()
	alice.AddPeer(bid, bname, eve.TCPAddr(), bpub)
	if err := alice.SendMessage(chatPrefix+bid, "secret"); err == nil {
		t.Fatal("message was delivered to an impostor")
	}
	select {
	case m := <-eve.Updates():
		t.Fatalf("impostor read %q", m.Text)
	default:
	}
}

// Recording a conversation and replaying it later must not work, and the
// long-term key alone must not decrypt it.
func TestEverySessionHasItsOwnKey(t *testing.T) {
	alice, bob := startNode(t, "Alice"), startNode(t, "Bob")
	seal := func() []byte {
		c1, c2 := net.Pipe()
		defer c1.Close()
		defer c2.Close()
		go func() { _, _, _, _ = bob.handshake(c2) }()
		_, gcm, _, err := alice.handshake(c1)
		if err != nil {
			t.Fatal(err)
		}
		return gcm.out.Seal(nil, make([]byte, gcm.out.NonceSize()), []byte("x"), nil)
	}
	if string(seal()) == string(seal()) {
		t.Fatal("two sessions used the same key")
	}
}

// Anyone on the network can connect. The size of a message is read before it
// is known who sent it, so it must not decide how much memory is taken.
func TestFrameSizeTakesNoMemory(t *testing.T) {
	a := startNode(t, "a")
	b := startNode(t, "b")
	c1, c2 := net.Pipe()
	go b.serveConn(c1)
	_, gcm, _, err := a.handshake(c2)
	if err != nil {
		t.Fatal(err)
	}
	_ = gcm
	r, w := io.Pipe()
	go func() { _, _ = w.Write([]byte{1, 0x7f, 0xff, 0xff, 'x'}); w.Close() }() // says 25 MB
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := readFrame(r, gcm); err == nil {
		t.Fatal("half a message was taken")
	}
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 4<<20 {
		t.Fatalf("%d MB for one byte", n>>20)
	}
	c2.Close()
}

func TestStrangersCannotTakeEveryConnection(t *testing.T) {
	a := startNode(t, "a")
	at := a.tcpLn.Addr().(*net.TCPAddr).Port
	var held []net.Conn
	defer func() {
		for _, c := range held {
			c.Close()
		}
	}()
	for range maxConns + 20 {
		c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(at)))
		if err != nil {
			break
		}
		held = append(held, c)
	}
	time.Sleep(200 * time.Millisecond)
	a.mu.Lock()
	n := a.serving
	a.mu.Unlock()
	if n > maxConns {
		t.Fatalf("%d connections are served", n)
	}
}

// The key is who one is for the others. A damaged file is kept, and a crash
// while it is written cannot damage it.
func TestDamagedIdentityIsKept(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "local-identity.json")
	_ = os.WriteFile(p, []byte(`{"id":"half`), 0o600)
	a := New(Options{DataDir: dir, DisplayName: "x"})
	if err := a.loadIdentity(); err != nil {
		t.Fatal(err)
	}
	if old, _ := filepath.Glob(p + ".damaged-*"); len(old) != 1 {
		t.Fatalf("put aside: %v", old)
	}
	b := New(Options{DataDir: dir, DisplayName: "x"})
	if err := b.loadIdentity(); err != nil || b.id != a.id {
		t.Fatalf("another one the next time: %v", err)
	}
}

// A file that cannot be read now may be fine a moment later.
func TestUnreadableIdentityIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "local-identity.json")
	_ = os.Mkdir(p, 0o700) // reading it fails, but it is there
	if err := New(Options{DataDir: dir, DisplayName: "x"}).loadIdentity(); err == nil {
		t.Fatal("no word about it")
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		t.Fatal("replaced")
	}
	if tmp, _ := filepath.Glob(p + ".tmp"); len(tmp) > 0 {
		t.Fatal("a new identity was made")
	}
}

func TestOneDeviceCannotTakeEveryConnection(t *testing.T) {
	a := startNode(t, "a")
	at := net.JoinHostPort("127.0.0.1", strconv.Itoa(a.tcpLn.Addr().(*net.TCPAddr).Port))
	for range maxConns {
		c, err := net.Dial("tcp", at)
		if err != nil {
			break
		}
		defer c.Close()
	}
	time.Sleep(200 * time.Millisecond)
	other := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)}}
	c, err := other.Dial("tcp", at)
	if err != nil {
		t.Skip("this system has only one address: ", err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n, err := c.Read(make([]byte, 1)); n != 1 {
		t.Fatalf("someone else is not served: %v", err)
	}
}
