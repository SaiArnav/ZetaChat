package local

import (
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	a.receive(wireMsg{Type: "msg", ID: "../../evil", FromID: "ab", FromName: "x",
		FileName: `..\..\run.bat`, Data: base64.StdEncoding.EncodeToString([]byte("x")), TS: 1})
	want := filepath.Join(a.opts.DataDir, "local-files") + string(os.PathSeparator)
	for _, msgs := range a.messages {
		for _, m := range msgs {
			for _, at := range m.Attachments {
				if !strings.HasPrefix(filepath.Clean(at.URL), want) || strings.ContainsAny(at.FileName, `\/`) {
					t.Fatalf("file escaped: %q %q", at.URL, at.FileName)
				}
				fi, err := os.Stat(at.URL)
				if err != nil || fi.Mode().Perm()&0o077 != 0 {
					t.Fatalf("received file must be private: %v %v", fi, err)
				}
			}
		}
	}
	_ = core.PlatformLocal
}
