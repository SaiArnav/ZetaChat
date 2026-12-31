package graphics

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/vt"
)

// slowTerm is a terminal that stops reading until it is let go.
type slowTerm struct {
	mu     sync.Mutex
	gate   chan struct{}
	got    bytes.Buffer
	frames int
	fail   bool
}

func (s *slowTerm) Write(b []byte) (int, error) {
	<-s.gate
	s.mu.Lock()
	defer s.mu.Unlock()
	if bytes.Contains(b, []byte("\x1b[?2026h")) {
		s.frames++
	}
	if s.fail {
		s.fail = false
		return 0, errors.New("gone")
	}
	return s.got.Write(b)
}

func soon(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waits for the terminal", what)
	}
}

// The owner's report of 2026-12-31: while the theme changed, the screen was
// half old and half new, and then nothing worked any more. A new theme is a
// whole screen with every picture. While the terminal took that in, the
// interface waited for it.
func TestASlowTerminalDoesNotStopTheInterface(t *testing.T) {
	term := &slowTerm{gate: make(chan struct{})}
	s := New(term, Sixel, 10, 20)
	s.Start()
	if err := s.Prepare("p", gradient(100, 100), 4, 2); err != nil {
		t.Fatal(err)
	}
	theme := func(i int) {
		m := s.Show(Frame{W: 20, H: 3, Scene: fmt.Sprint("theme ", i), Rows: []string{fmt.Sprint("top ", i), s.Tag("p", 0, 0, "x"), fmt.Sprint("low ", i)}})
		if n, err := s.Write([]byte(m)); err != nil || n != len(m) {
			t.Errorf("%d %v", n, err)
		}
	}
	soon(t, "the interface", func() {
		theme(0)
		time.Sleep(20 * time.Millisecond) // the first one is on its way now
		for i := 1; i < 50; i++ {
			theme(i)
			s.Ready("p")
			s.Cell()
		}
		_, _ = s.Write([]byte("\x1b]0;title\x07"))
		_ = s.Prepare("q", gradient(50, 50), 2, 1)
	})
	close(term.gate)
	s.Drain(5 * time.Second)
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.frames > 3 {
		t.Errorf("%d frames were drawn: the old ones should be left out", term.frames)
	}
	if !strings.Contains(term.got.String(), "\x1b]0;title\x07") {
		t.Error("the title got lost")
	}
	v := vt.New(20, 3)
	_, _ = v.Write(term.got.Bytes())
	if got := strings.Join(v.Text(), "|"); !strings.Contains(got, "top 49") || !strings.Contains(got, "low 49") {
		t.Errorf("the glass shows %q", got)
	}
}

func TestDrainGivesUp(t *testing.T) {
	term := &slowTerm{gate: make(chan struct{})}
	s := New(term, None, 10, 20)
	s.Start()
	_, _ = s.Write([]byte("x"))
	soon(t, "leaving", func() { s.Drain(30 * time.Millisecond) })
	close(term.gate)
}

// A frame that did not arrive is drawn whole the next time.
func TestAfterAFailedWriteEverythingIsDrawn(t *testing.T) {
	term := &slowTerm{gate: make(chan struct{}), fail: true}
	close(term.gate)
	s := New(term, None, 10, 20)
	s.Start()
	for _, low := range []string{"one", "two"} {
		_, _ = s.Write([]byte(s.Show(Frame{W: 9, H: 2, Rows: []string{"top", low}})))
		s.Drain(time.Second)
	}
	if got := term.got.String(); !strings.Contains(got, "top") || !strings.Contains(got, "two") {
		t.Fatalf("%q", got)
	}
}

// What moves at one place must not send the photo beside it again.
func TestOnlyThePartThatChangedIsSent(t *testing.T) {
	v := vt.New(30, 3)
	var out bytes.Buffer
	s := New(&out, Sixel, 10, 20)
	_ = s.Prepare("p", gradient(100, 100), 4, 1)
	show := func(a, b string) string {
		out.Reset()
		draw(s, "top", Seg(0)+"list"+Seg(10)+a+s.Tag("p", 0, 14, "x")+Seg(20)+b)
		_, _ = v.Write(out.Bytes())
		return out.String()
	}
	show("chat", "| info")
	if got := show("chat", "/ info"); strings.Contains(got, "\x1bP") || strings.Contains(got, "list") || strings.Contains(got, "info") || !strings.Contains(got, "/") {
		t.Errorf("sent %.200q", got)
	}
	if strings.TrimRight(v.Text()[1], " ") != "list      chat      / info" || v.Cells[1][14].Pic == "" {
		t.Errorf("%q", v.Text()[1])
	}
	if got := show("CHAT", "/ info"); strings.Contains(got, "\x1bP") || !strings.Contains(got, "CHAT") || strings.Contains(got, "info") {
		t.Errorf("sent %.200q", got)
	}
	// 🫩 is one column for some terminals: it may have pushed the rest.
	if got := show("\x1b[11G\U0001FAE9", "/ info"); !strings.Contains(got, "info") {
		t.Errorf("the rest of the row is not drawn again: %.200q", got)
	}
}
