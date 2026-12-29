package telegram

import (
	"context"
	"strings"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func TestOnlyReactionsThatTelegramTakes(t *testing.T) {
	chat := func(r tg.ChatReactionsClass) *tg.MessagesChatFull {
		f := &tg.ChatFull{ID: 7, Participants: &tg.ChatParticipants{}, NotifySettings: tg.PeerNotifySettings{}}
		if r != nil {
			f.SetAvailableReactions(r)
		}
		return &tg.MessagesChatFull{FullChat: f}
	}
	var rule tg.ChatReactionsClass
	doc := &tg.DocumentEmpty{}
	re := func(e string, off, premium bool) tg.AvailableReaction {
		return tg.AvailableReaction{Reaction: e, Title: e, Inactive: off, Premium: premium, StaticIcon: doc, AppearAnimation: doc, SelectAnimation: doc, ActivateAnimation: doc, EffectAnimation: doc}
	}
	f := &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		switch req.(type) {
		case *tg.MessagesGetAvailableReactionsRequest:
			return &tg.MessagesAvailableReactions{Reactions: []tg.AvailableReaction{re("👍", false, false), re("❤", false, false), re("💩", true, false), re("🍓", false, true)}}, nil
		case *tg.MessagesGetFullChatRequest:
			return chat(rule), nil
		}
		return nil, nil
	}}
	a := online(t, f)
	a.refreshPeers([]tg.UserClass{&tg.User{ID: 5, AccessHash: 55}}, []tg.ChatClass{&tg.Chat{ID: 7, Photo: &tg.ChatPhotoEmpty{}}})
	check := func(id, want, note string) {
		t.Helper()
		got, why, err := a.Reactions(context.Background(), id)
		if err != nil || got == nil || strings.Join(got, "") != want || !strings.Contains(why, note) {
			t.Fatalf("%q %q %v", got, why, err)
		}
	}
	check("u5", "👍❤", "Premium")
	rule = &tg.ChatReactionsAll{}
	check("g7", "👍❤", "Telegram takes")
	rule = &tg.ChatReactionsSome{Reactions: []tg.ReactionClass{&tg.ReactionEmoji{Emoticon: "🔥"}, &tg.ReactionCustomEmoji{DocumentID: 1}}}
	check("g7", "🔥", "This chat takes only")
	rule = nil
	check("g7", "", "switched off")
	a.self.Premium = true
	check("u5", "👍❤🍓", "Telegram takes")
}
