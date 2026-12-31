package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// BenchmarkBig is a drawn frame, a key and a new message with 3000 chats and
// 5000 messages in the open one.
func BenchmarkBig(b *testing.B) {
	a := newApp(&testing.T{}, 120, 35, allPlatforms...)
	var cs []core.Chat
	for i := range 3000 {
		cs = append(cs, core.Chat{ID: fmt.Sprint("c", i), Platform: wa, Name: fmt.Sprint("Someone ", i), UpdatedAt: a.clock.Add(-time.Duration(i) * time.Hour)})
	}
	if err := a.m.store.SaveChats(cs); err != nil {
		b.Fatal(err)
	}
	var ms []core.Message
	for i := range 5000 {
		ms = append(ms, core.Message{ID: fmt.Sprint("m", i), Platform: wa, ChatID: "c0", Text: "some words that are long enough to be broken at the end of a line, at least once in a while", Timestamp: a.clock.Add(-time.Duration(i) * time.Minute)})
	}
	if err := a.m.store.SaveMessages(ms); err != nil {
		b.Fatal(err)
	}
	a.m.putChats(cs...)
	a.m.openChat(chatKey{Platform: wa, ChatID: "c0"})
	b.Run("draw", func(b *testing.B) {
		for b.Loop() {
			_ = a.m.View()
		}
	})
	b.Run("key", func(b *testing.B) {
		for b.Loop() {
			a.m.edit.set("")
			a.typeText("x")
		}
	})
	n := 0
	b.Run("arrives", func(b *testing.B) {
		for b.Loop() {
			n++
			m := core.Message{ID: fmt.Sprint("n", n), Platform: wa, ChatID: fmt.Sprint("c", 1+n%50), Sender: core.User{ID: "x", DisplayName: "X"}, Text: "new", Timestamp: a.clock.Add(time.Duration(n) * time.Millisecond)}
			a.m.Update(incomingMsg{wa, m, &core.Chat{ID: m.ChatID, Platform: wa, Name: "Someone " + m.ChatID[1:], UpdatedAt: m.Timestamp}})
			_ = a.m.View()
		}
	})
	b.Run("scroll", func(b *testing.B) {
		for b.Loop() {
			a.keys("pgup")
			_ = a.m.View()
		}
	})
}
