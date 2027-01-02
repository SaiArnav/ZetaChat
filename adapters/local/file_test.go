package local

import (
	"bytes"
	"errors"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func bigFile(t *testing.T, n int) (string, []byte) {
	b := make([]byte, n)
	rand.New(rand.NewSource(1)).Read(b)
	p := filepath.Join(t.TempDir(), "c-film.bin")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p, b
}

func received(t *testing.T, b *Adapter, want []byte) {
	t.Helper()
	m := waitMsg(t, b, "film")
	if len(m.Attachments) != 1 || m.Attachments[0].FileName != "film.bin" {
		t.Fatalf("%+v", m.Attachments)
	}
	got, err := os.ReadFile(m.Attachments[0].URL)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%d bytes of %d: %v", len(got), len(want), err)
	}
	if left, _ := filepath.Glob(filepath.Join(b.opts.DataDir, "local-files", "*.part")); len(left) != 0 {
		t.Fatalf("left behind %v", left)
	}
}

func TestBigFileWithProgress(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	bid, _, _ := b.Identity()
	known(t, b, a)
	p, want := bigFile(t, 20<<20) // more than one old frame could hold
	var last, calls int64
	_, err := a.Deliver(core.Outgoing{ChatID: chatPrefix + bid, Text: "film", ClientID: "c", Attachment: p, Progress: func(done, total int64) {
		if done < last || total != int64(len(want)) {
			t.Errorf("progress %d of %d after %d", done, total, last)
		}
		last = done
		calls++
	}})
	if err != nil {
		t.Fatal(err)
	}
	if last != int64(len(want)) || calls < 10 {
		t.Fatalf("progress ended at %d after %d calls", last, calls)
	}
	received(t, b, want)
}

// cutConn breaks after some bytes, like a laptop that leaves the Wi-Fi.
type cutConn struct {
	net.Conn
	left *atomic.Int64
}

func (c cutConn) Write(b []byte) (int, error) {
	if c.left.Add(-int64(len(b))) < 0 {
		c.Conn.Close()
		return 0, errors.New("connection reset")
	}
	return c.Conn.Write(b)
}

func TestFileGoesOnWhereItStopped(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	bid, _, _ := b.Identity()
	known(t, b, a)
	p, want := bigFile(t, 6<<20)
	dial := a.opts.Dial
	var left atomic.Int64
	left.Store(4 << 20)
	a.opts.Dial = func(addr string) (net.Conn, error) {
		c, err := dial(addr)
		if err != nil {
			return nil, err
		}
		return cutConn{c, &left}, nil
	}
	first := int64(-1)
	o := core.Outgoing{ChatID: chatPrefix + bid, Text: "film", ClientID: "c", Attachment: p}
	if _, err := a.Deliver(o); !errors.Is(err, core.ErrOffline) {
		t.Fatalf("a dropped peer must wait, not fail: %v", err)
	}
	left.Store(1 << 40)
	o.Progress = func(done, _ int64) {
		if first < 0 {
			first = done
		}
	}
	if _, err := a.Deliver(o); err != nil {
		t.Fatal(err)
	}
	if first < 1<<20 {
		t.Fatalf("it began again at %d", first)
	}
	received(t, b, want)
}

func TestDamagedPartStartsAgain(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	aid, _, _ := a.Identity()
	bid, _, _ := b.Identity()
	known(t, b, a)
	p, want := bigFile(t, 1<<20)
	part := b.partPath(aid, "local-c")
	_ = os.MkdirAll(filepath.Dir(part), 0o700)
	_ = os.WriteFile(part, []byte(strings.Repeat("wrong", 1000)), 0o600)
	o := core.Outgoing{ChatID: chatPrefix + bid, Text: "film", ClientID: "c", Attachment: p}
	if _, err := a.Deliver(o); err != nil {
		if _, err = a.Deliver(o); err != nil {
			t.Fatal(err)
		}
	}
	received(t, b, want)
}

func TestPartsAreBounded(t *testing.T) {
	b := startNode(t, "b")
	b.messages[chatPrefix+"p"] = []core.Message{{Out: true}} // somebody I wrote to
	for _, m := range []wireMsg{
		{ID: "x", FromID: "p", Total: maxFile + 1},
		{ID: "x", FromID: "p", Total: 10, Off: 5, Data: "YWJj"},           // not where it stopped
		{ID: "x", FromID: "p", Total: 2, Data: "YWJjZGVm"},                // more than was said
		{ID: strings.Repeat("x", 200), FromID: "p", Total: 3, Data: "YQ"}, // silly name
	} {
		if n, err := b.takePart(m); err == nil || errors.Is(err, errWait) {
			t.Errorf("%+v was taken, %d", m, n)
		}
	}
	time.Sleep(time.Millisecond)
}
