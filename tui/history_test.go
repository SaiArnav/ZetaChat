package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// archive is a service that keeps the messages 1 to 1000 of a chat.
type archive struct {
	core.LiveMessenger
	last  int
	asked int
	err   error
}

func (s *archive) msg(i int) core.Message {
	text := fmt.Sprintf("message number %d.", i)
	if i == 123 {
		text = "the needle"
	}
	return core.Message{ID: fmt.Sprint(i), Platform: wa, ChatID: "long", Text: text, Sender: core.User{ID: "x", DisplayName: "Mia"},
		Status: core.StatusSent, Timestamp: time.Date(2026, 10, 1, 0, i, 0, 0, time.UTC)}
}
func (s *archive) run(from, to int) (ms []core.Message) {
	for i := max(1, from); i <= min(to, s.last); i++ {
		ms = append(ms, s.msg(i))
	}
	return ms
}
func (s *archive) Messages(string) ([]core.Message, error) { return s.run(s.last-99, s.last), nil }
func (s *archive) Older(_ context.Context, _ string, b core.Message) ([]core.Message, bool, error) {
	s.asked++
	var n int
	_, _ = fmt.Sscan(b.ID, &n)
	ms := s.run(n-100, n-1)
	return ms, len(ms) == 0, s.err
}
func (s *archive) Around(_ context.Context, _, id string) ([]core.Message, error) {
	var n int
	_, _ = fmt.Sscan(id, &n)
	if n > s.last {
		return nil, core.ErrGone
	}
	return s.run(n-50, n+49), s.err
}
func (s *archive) Search(q string) ([]core.Message, error) {
	if q == "needle" {
		return s.run(123, 123), s.err
	}
	return nil, s.err
}

func withArchive(t *testing.T) (*app, *archive) {
	was := searchWait
	searchWait = 0
	t.Cleanup(func() { searchWait = was })
	a := newApp(t, 100, 30, allPlatforms...)
	s := &archive{LiveMessenger: a.m.plats[wa], last: 1000}
	a.m.plats[wa] = s
	c := core.Chat{ID: "long", Platform: wa, Name: "Long chat", UpdatedAt: s.msg(1000).Timestamp}
	_ = a.m.store.SaveChats([]core.Chat{c})
	a.m.chats = append(a.m.chats, c)
	return a, s
}

func (a *app) top() string { return a.m.open.msgs[0].ID }

func TestScrollingUpReadsTheWholeChat(t *testing.T) {
	a, s := withArchive(t)
	a.open(wa, "long")
	if s.asked != 0 {
		t.Fatal("asked before anyone scrolled")
	}
	a.wait("the first message", func() bool {
		a.keys("pgup")
		a.screen()
		return a.top() == "1"
	})
	if a.top() != "1" || len(a.m.open.msgs) != 1000 {
		t.Fatal(a.top(), len(a.m.open.msgs))
	}
	for range 200 {
		a.keys("pgup")
		a.screen()
	}
	a.mustShow("message number 1.")
	if s.asked > 12 {
		t.Fatal("asks again and again", s.asked)
	}
}

func TestReadingOnKeepsThePlace(t *testing.T) {
	a, _ := withArchive(t)
	a.open(wa, "long")
	a.screen()
	for a.top() == "901" {
		line := ""
		a.screen()
		for i := range a.m.open.msgs {
			if strings.Contains(a.screen(), a.m.open.msgs[i].Text) {
				line = a.m.open.msgs[i].Text
				break
			}
		}
		cmd := a.m.scroll(1)
		if a.m.open.reading {
			a.run(cmd)
			a.settle()
			a.mustShow(line)
		}
	}
}

func TestFailedOldMessagesCanBeTriedAgain(t *testing.T) {
	a, s := withArchive(t)
	a.open(wa, "long")
	s.err = errors.New("timeout")
	for i := 0; i < 40 && s.asked == 0; i++ {
		a.keys("pgup")
		a.screen()
	}
	a.mustShow("did not arrive")
	s.err = nil
	a.wait("the older messages", func() bool {
		a.keys("pgup")
		return a.top() != "901"
	})
}

func TestSearchReachesTheService(t *testing.T) {
	a, _ := withArchive(t)
	a.run(a.m.openSearch())
	a.type1("needle")
	a.mustShow("the needle", "Long chat")
	a.keys("enter")
	a.mustShow("the needle", "message number 124.")
	// 174 to 900 are not here, and that shows.
	for i := 0; i < 60 && !strings.Contains(a.screen(), "missing here"); i++ {
		a.m.scroll(-a.m.pageRows()) // down: nothing is fetched
	}
	a.mustShow("Messages are missing here")
	a.wait("the missing messages", func() bool {
		a.keys("pgup")
		a.screen()
		return len(a.m.open.holes) == 0
	})
}

func TestSearchFailureSaysWhatWasSearched(t *testing.T) {
	a, s := withArchive(t)
	s.err = errors.New("timeout")
	m := s.msg(5)
	m.Text = "the train leaves"
	_ = a.m.store.SaveMessages([]core.Message{m})
	a.run(a.m.openSearch())
	a.type1("train")
	a.mustShow("train leaves", "could not be searched")
}

// type1 types and lets every command finish.
func (a *app) type1(s string) {
	for _, r := range s {
		a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	a.settle()
}

func TestGoToTheQuotedMessage(t *testing.T) {
	a, s := withArchive(t)
	m := s.msg(1000)
	m.ID, m.Text, m.ReplyTo, m.Timestamp = "1001", "about that", &core.Quote{ID: "123"}, m.Timestamp.Add(time.Minute)
	_ = a.m.store.SaveMessages([]core.Message{m})
	a.open(wa, "long")
	a.pickMsg("about that")
	a.keys("enter")
	a.choosing("Go to the message")
	a.mustShow("the needle", "message number 124.")
	// It is known now, so the answer says what it is about.
	a.open(wa, "long")
	for i := range a.m.open.msgs {
		if q := a.m.open.msgs[i].ReplyTo; q != nil && (q.Sender != "Mia" || q.Text != "the needle") {
			t.Fatalf("%+v", q)
		}
	}
}

// A chat of a few lines cannot be scrolled, so it fetches more by itself.
func TestShortChatFetchesMoreByItself(t *testing.T) {
	a, s := withArchive(t)
	s.last = 1000
	short := &shortArchive{s}
	a.m.plats[wa] = short
	a.open(wa, "long")
	a.settle()
	if len(a.m.open.msgs) != 101 || s.asked != 1 {
		t.Fatal(len(a.m.open.msgs), s.asked)
	}
}

// shortArchive has one message at hand, like a phone after linking.
type shortArchive struct{ *archive }

func (s *shortArchive) Messages(string) ([]core.Message, error) { return s.run(s.last, s.last), nil }
