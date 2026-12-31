package telegram

import (
	"context"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func TestSponsoredMessagesOfAChannel(t *testing.T) {
	asked, seen, opened := 0, "", ""
	f := &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		switch r := req.(type) {
		case *tg.MessagesGetSponsoredMessagesRequest:
			asked++
			return &tg.MessagesSponsoredMessages{Messages: []tg.SponsoredMessage{{RandomID: []byte{1, 255}, URL: "https://t.me/x", Title: "T", Message: "M", ButtonText: "B", Recommended: true, SponsorInfo: "S"}}}, nil
		case *tg.MessagesViewSponsoredMessageRequest:
			seen = string(r.RandomID)
			return &tg.BoolTrue{}, nil
		case *tg.MessagesClickSponsoredMessageRequest:
			opened = string(r.RandomID)
			return &tg.BoolTrue{}, nil
		}
		return nil, nil
	}}
	a := online(t, f)
	a.refreshPeers([]tg.UserClass{&tg.User{ID: 5, AccessHash: 55}, &tg.User{ID: 6, AccessHash: 66, Bot: true}},
		[]tg.ChatClass{&tg.Channel{ID: 7, AccessHash: 1, Broadcast: true, Photo: &tg.ChatPhotoEmpty{}}, &tg.Channel{ID: 8, AccessHash: 1, Megagroup: true, Photo: &tg.ChatPhotoEmpty{}}})
	for _, id := range []string{"u5", "s8"} {
		if ad, err := a.Ad(context.Background(), id); ad != nil || err != nil || asked > 0 {
			t.Fatalf("%s: %v %v", id, ad, err)
		}
	}
	for i := 0; i < 3; i++ {
		ad, err := a.Ad(context.Background(), "s7")
		if err != nil || ad == nil || ad.Title != "T" || ad.Text != "M" || ad.Button != "B" || !ad.Recommended || ad.Sponsor != "S" {
			t.Fatalf("%+v %v", ad, err)
		}
		if err := a.AdSeen("s7", ad.ID); err != nil || seen != "\x01\xff" {
			t.Fatalf("%q %v", seen, err)
		}
		if err := a.AdOpened("s7", ad.ID); err != nil || opened != "\x01\xff" {
			t.Fatalf("%q %v", opened, err)
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times within five minutes", asked)
	}
	if ad, err := a.Ad(context.Background(), "u6"); err != nil || ad == nil {
		t.Fatalf("bot: %v %v", ad, err)
	}
}

func TestSelfDestructingMedia(t *testing.T) {
	p := &tg.MessageMediaPhoto{Photo: &tg.Photo{Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{Type: "x", W: 10, H: 10, Size: 5}}}}
	if attachments(p)[0].Once {
		t.Fatal("an ordinary photo")
	}
	p.SetTTLSeconds(10)
	if !attachments(p)[0].Once {
		t.Fatal("can be saved")
	}
	a := online(t, &fakeServer{})
	m := &tg.Message{ID: 1, PeerID: &tg.PeerUser{UserID: 5}, Message: "x", Date: 1000}
	m.SetTTLPeriod(60)
	if got, ok := a.mapMessage(m); !ok || !got.Expires.Equal(time.Unix(1060, 0)) {
		t.Fatalf("%+v", got)
	}
}

// Telegram sends plain texts in a short form; what it says must not get lost.
func TestShortMessagesKeepTheirMarks(t *testing.T) {
	a := online(t, &fakeServer{})
	one := &tg.UpdateShortMessage{ID: 1, UserID: 5, Message: "x", Date: 1000}
	one.SetTTLPeriod(60)
	one.SetFwdFrom(tg.MessageFwdHeader{Date: 1})
	many := &tg.UpdateShortChatMessage{ID: 2, FromID: 5, ChatID: 7, Message: "x", Date: 1000}
	many.SetTTLPeriod(60)
	many.SetFwdFrom(tg.MessageFwdHeader{Date: 1})
	for _, u := range []tg.UpdatesClass{one, many} {
		_ = a.onUpdate(context.Background(), u)
		select {
		case m := <-a.Updates():
			if !m.Forwarded || !m.Expires.Equal(time.Unix(1060, 0)) {
				t.Errorf("%T: %+v", u, m)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%T: nothing came", u)
		}
	}
}
