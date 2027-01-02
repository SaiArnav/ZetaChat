package local

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/core"
)

// linked is a connection between two people, and what each can do with it.
func linked(t *testing.T) (a, b *frames) {
	x, y := startNode(t, "a"), startNode(t, "b")
	c1, c2 := net.Pipe()
	t.Cleanup(func() { c1.Close(); c2.Close() })
	got := make(chan *frames, 1)
	go func() { _, f, _, _ := y.handshake(c2); got <- f }()
	_, a, _, err := x.handshake(c1)
	if b = <-got; err != nil || b == nil {
		t.Fatal(err)
	}
	return a, b
}

func TestFramesCannotBeRepeatedOrDropped(t *testing.T) {
	frame := func(f *frames, s string) []byte {
		var w bytes.Buffer
		if err := writeFrame(&w, f, []byte(s)); err != nil {
			t.Fatal(err)
		}
		return w.Bytes()
	}
	read := func(f *frames, b []byte) (string, error) {
		out, err := readFrame(bytes.NewReader(b), f)
		return string(out), err
	}
	a, b := linked(t)
	one := frame(a, "one")
	if s, err := read(b, one); err != nil || s != "one" {
		t.Fatal(s, err)
	}
	if _, err := read(b, one); err == nil {
		t.Fatal("the same frame twice")
	}
	a, b = linked(t)
	_ = frame(a, "one")
	if _, err := read(b, frame(a, "two")); err == nil {
		t.Fatal("one was left out, and nobody noticed")
	}
	a, _ = linked(t)
	if _, err := read(a, frame(a, "mine")); err == nil {
		t.Fatal("my own frame came back as theirs")
	}
}

// Somebody between two computers changes the name in a greeting.
func TestGreetingsCannotBeChanged(t *testing.T) {
	x, y := startNode(t, "a"), startNode(t, "b")
	c1, m1 := net.Pipe()
	m2, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	pass := func(to, from net.Conn, change bool) {
		buf := make([]byte, 4096)
		n, _ := from.Read(buf)
		b := buf[:n]
		if change {
			b = bytes.Replace(b, []byte(`"name":"a"`), []byte(`"name":"z"`), 1)
		}
		_, _ = to.Write(b)
	}
	go pass(m2, m1, true)
	go pass(m1, m2, false)
	got := make(chan *frames, 1)
	go func() { _, f, _, _ := y.handshake(c2); got <- f }()
	_, a, _, err := x.handshake(c1)
	b := <-got
	if err != nil || b == nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	_ = writeFrame(&w, a, []byte("x"))
	if _, err := readFrame(&w, b); err == nil {
		t.Fatal("b believes that a is called z")
	}
}

func TestOtherVersionsAreNamed(t *testing.T) {
	a := startNode(t, "a")
	for v, want := range map[int]string{0: "an older version", wireVersion + 1: "a newer version"} {
		c1, c2 := net.Pipe()
		go func() {
			line, _ := json.Marshal(hello{V: v, ID: "x"})
			go func() { _, _ = c2.Read(make([]byte, 4096)) }()
			_, _ = c2.Write(append(line, '\n'))
		}()
		_, _, _, err := a.handshake(c1)
		if err == nil || !strings.Contains(err.Error(), want) || !errors.Is(err, core.ErrOffline) {
			t.Fatal(v, err)
		}
		c1.Close()
		c2.Close()
	}
}

func TestDevicesAreCountedByNetwork(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.7": "192.168.1.7", "::ffff:192.168.1.7": "192.168.1.7",
		"2001:db8:1:2:aaaa::1": "2001:db8:1:2::/64", "2001:db8:1:2:bbbb::9": "2001:db8:1:2::/64", "2001:db8:1:3::1": "2001:db8:1:3::/64",
		"fe80::1%eth0": "fe80::/64",
	} {
		if got := device(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
