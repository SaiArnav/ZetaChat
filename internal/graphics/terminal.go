package graphics

import (
	"os"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/muesli/cancelreader"
)

// Terminal is a Screen that Bubble Tea accepts as the terminal itself.
type Terminal struct {
	*os.File
	*Screen
}

func (t Terminal) Write(b []byte) (int, error) { return t.Screen.Write(b) }

// Open asks the terminal what it can show. It must run before Bubble Tea
// starts reading keys.
func Open(in, out *os.File) Terminal {
	reply := ""
	if term.IsTerminal(in.Fd()) && term.IsTerminal(out.Fd()) {
		reply = ask(in, out, time.Second)
	}
	p, w, h := Detect(os.Getenv, reply)
	cw, ch := cellSize(out)
	if !cellRe.MatchString(reply) && cw > 0 {
		w, h = cw, ch
	}
	s := New(out, p, w, h)
	s.seenW, s.seenH, s.measure = cw, ch, func() (int, int) { return cellSize(out) }
	s.Height = func() int {
		_, h, _ := term.GetSize(out.Fd())
		return h
	}
	s.Start()
	return Terminal{out, s}
}

func ask(in, out *os.File, wait time.Duration) string {
	old, err := term.MakeRaw(in.Fd())
	if err != nil {
		return ""
	}
	defer func() { _ = term.Restore(in.Fd(), old) }()
	r, err := cancelreader.NewReader(in)
	if err != nil {
		return ""
	}
	defer r.Close()
	if _, err := out.WriteString(Questions); err != nil {
		return ""
	}
	got := make(chan string, 1)
	go func() {
		var all []byte
		b := make([]byte, 256)
		for !doneRe.Match(all) && len(all) < 4096 {
			n, err := r.Read(b)
			all = append(all, b[:n]...)
			if err != nil {
				break
			}
		}
		got <- string(all)
	}()
	select {
	case s := <-got:
		return s
	case <-time.After(wait):
	}
	if r.Cancel() {
		return <-got
	}
	return ""
}
