package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// slow hands out previews only when the test lets it, in the order it likes.
type lateService struct {
	*faces
	file string
	mu   sync.Mutex
	gate map[string]chan bool // by message; false = the service fails
	free bool                 // answer at once
}

func (s *lateService) Preview(ctx context.Context, q core.Message, _ core.Attachment, path string) (core.PreviewKind, error) {
	s.mu.Lock()
	if s.gate[q.ID] == nil {
		s.gate[q.ID] = make(chan bool, 1)
	}
	c := s.gate[q.ID]
	if s.free {
		select {
		case c <- true:
		default:
		}
	}
	s.mu.Unlock()
	select {
	case ok := <-c:
		if !ok {
			return 0, errors.New("the service said no")
		}
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	b, err := os.ReadFile(s.file)
	if err == nil {
		err = os.WriteFile(path, b, 0o600)
	}
	return core.PreviewGood, err
}

func (s *lateService) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for id := range s.gate {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (s *lateService) let(id string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case s.gate[id] <- ok:
	default: // it has its answer
	}
}

func slowGlass(t *testing.T, p graphics.Protocol, w, h int) (*glass, *lateService) {
	g := newGlass(t, p, w, h)
	s := &lateService{file: photo(t, 400, 300), gate: map[string]chan bool{},
		faces: &faces{Adapter: g.demo[wa], ver: map[string]string{"mum": "1", "trek": "2", "priya": "3"}, calls: map[string]int{}}}
	g.m.plats[wa] = s
	return g, s
}

func (g *glass) pictures(chat string, n int) {
	g.t.Helper()
	var ms []core.Message
	for i := range n {
		kind := []core.AttachmentKind{core.KindPhoto, core.KindSticker}[i%2]
		ms = append(ms, core.Message{ID: fmt.Sprintf("%s-%02d", chat, i), Platform: wa, ChatID: chat, Timestamp: g.clock.Add(time.Duration(i) * time.Second),
			Attachments: []core.Attachment{{Kind: kind, FileName: "a.jpg", Width: 400, Height: 300, Ref: "x"}}})
	}
	if err := g.m.store.SaveMessages(ms); err != nil {
		g.t.Fatal(err)
	}
	if g.m.open != nil {
		g.m.reload()
	}
}

// Pictures arrive late, in any order, after the chat was left, and some never.
func TestLatePicturesOnlyShowWhereTheyBelong(t *testing.T) {
	for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.Kitty, graphics.ITerm2, graphics.None} {
		t.Run(fmt.Sprint(proto), func(t *testing.T) {
			t.Parallel()
			g, s := slowGlass(t, proto, 120, 35)
			g.pictures("trek", 6)
			g.pictures("mum", 6)
			g.open(wa, "trek")
			g.wait("two wishes", func() bool { g.show(); return len(s.asked()) == 2 })
			first := s.asked()
			g.open(wa, "mum") // left before anything arrived
			g.check("the other chat")
			s.let(first[1], true) // the later one first
			g.wait("more wishes", func() bool { g.show(); return len(s.asked()) == 3 })
			s.let(first[0], false)
			g.check("late pictures of the chat that was left")
			for _, p := range g.s.Placed() {
				if p.Pane == "messages" {
					t.Fatalf("a picture of another chat: %+v", p)
				}
			}
			for range 60 { // let all of them come, whatever is asked for next
				for _, id := range s.asked() {
					s.let(id, true)
				}
				time.Sleep(5 * time.Millisecond)
				g.settle()
				g.check("pictures arriving")
			}
			if n := len(g.s.Placed()); proto != graphics.None && n == 0 {
				t.Fatal("no picture at all")
			}
			g.keys("ctrl+k")
			g.check("palette")
			g.keys("esc", "esc", "esc")
			g.check("home or list")
		})
	}
}

// A burst of live messages: at the bottom, scrolled up, while typing.
func TestBurstOfMessages(t *testing.T) {
	for _, how := range []string{"bottom", "scrolled up", "typing"} {
		g := newGlass(t, graphics.Sixel, 120, 35)
		g.open(wa, "trek")
		g.keys("esc")
		g.open(wa, "trek")
		var top string
		page := func() string { // the messages without the scroll mark beside them
			r, out := g.m.regions().Body, ""
			c := g.m.draw()
			for y := r.Y; y < r.Y+r.H; y++ {
				for x := r.X; x < r.X+r.W-1; x++ {
					out += c.at(x, y).s
				}
				out += "\n"
			}
			return out
		}
		switch how {
		case "scrolled up":
			for i := range 150 { // more than is loaded at once
				g.demo[wa].Say("trek", "Mina", fmt.Sprintf("before %d", i))
				g.settle()
			}
			g.show()
			g.m.scroll(12)
			g.show()
			top = page()
		case "typing":
			g.typeText("half a sent")
		}
		for i := range 50 {
			g.demo[wa].Say("trek", []string{"Mina", "Tomas"}[i%2], fmt.Sprintf("burst %d 👍🏽", i))
			if i%7 == 0 {
				g.settle()
				g.check(how)
			}
		}
		g.settle()
		g.check(how + ", all")
		switch how {
		case "scrolled up":
			if now := page(); now != top {
				t.Errorf("the page moved:\n%s\nwas\n%s", now[:600], top[:600])
			}
			g.keys("end")
		case "typing":
			g.mustShow("half a sent")
			if x := g.cursor(); x < 0 {
				t.Error("the cursor is gone")
			}
		}
		g.mustShow("burst 49")
	}
}

// cursor finds the cell the composer marks.
func (g *glass) cursor() int {
	c := g.m.draw()
	r := g.m.regions().Composer
	for x := r.X; x < r.X+r.W; x++ {
		if p := c.at(x, r.Y); p != nil && p.st.Mark && p.st.BG == g.m.theme.Accent {
			return x
		}
	}
	return -1
}

// Ten thousand events and hundreds of new window sizes leave nothing behind
// and stay quick enough to type.
func TestManyEventsAndSizes(t *testing.T) {
	g, s := slowGlass(t, graphics.Sixel, 150, 45)
	s.free = true
	g.pictures("trek", 8)
	g.open(wa, "trek")
	g.settle()
	g.show()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	routines := runtime.NumGoroutine()
	r := rand.New(rand.NewSource(1))
	var frames []time.Duration
	events := 10_000
	for i := range events {
		id := []string{"trek", "mum", "priya"}[r.Intn(3)]
		var ev core.Event
		switch r.Intn(4) {
		case 0:
			ev = core.Event{Kind: core.EventTyping, On: r.Intn(2) == 0, User: core.User{DisplayName: fmt.Sprint("P", r.Intn(5))}}
		case 1:
			ev = core.Event{Kind: core.EventPresence, On: r.Intn(2) == 0}
		case 2:
			ev = core.Event{Kind: core.EventAvatar}
		default:
			ev = core.Event{Kind: core.EventReceipt, MessageIDs: []string{"trek-01"}, Status: core.StatusRead}
		}
		ev.Platform, ev.ChatID = wa, id
		g.m.Update(eventMsg{plat: wa, ev: ev})
		if i%25 == 0 {
			start := time.Now()
			g.show()
			frames = append(frames, time.Since(start))
		}
		if i%50 == 0 {
			z := []image.Point{{150, 45}, {80, 24}, {120, 35}, {30, 8}}[r.Intn(4)]
			g.term.Resize(z.X, z.Y)
			g.tea.Resize(z.X, z.Y)
			g.m.Update(tea.WindowSizeMsg{Width: z.X, Height: z.Y})
		}
		if i%500 == 0 {
			g.check(fmt.Sprint("event ", i))
		}
	}
	g.wait("quiet", func() bool { return runtime.NumGoroutine() <= routines+8 })
	runtime.GC()
	runtime.ReadMemStats(&after)
	sort.Slice(frames, func(i, j int) bool { return frames[i] < frames[j] })
	mid, slowest := frames[len(frames)/2], frames[len(frames)*99/100]
	grown := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) >> 20
	t.Logf("%d events: frame %v in the middle, %v for 99 of 100; %d MB more, %d goroutines (%d before)", events, mid, slowest, grown, runtime.NumGoroutine(), routines)
	if mid > 200*time.Millisecond {
		t.Errorf("a frame takes %v", mid)
	}
	if grown > 80 { // 64 MB of finished pictures are kept on purpose
		t.Errorf("%d MB were left behind", grown)
	}
	if strings.Contains(g.screen(), "panic") {
		t.Fatal()
	}
}
