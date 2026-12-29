package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

// chatOf plays a chat with the messages 1 to last. Those in hidden are of a
// kind that ZetaChat does not show.
func chatOf(last int, hidden func(id int) bool) *fakeServer {
	return &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		r, ok := req.(*tg.MessagesGetHistoryRequest)
		if !ok {
			return nil, nil
		}
		from := last
		if r.OffsetID > 0 {
			from = r.OffsetID - 1
		}
		from -= r.AddOffset
		res := &tg.MessagesMessages{Users: []tg.UserClass{&tg.User{ID: 5, AccessHash: 55, FirstName: "Mia"}}}
		for id := from; id > 0 && id > from-r.Limit; id-- {
			if id > last {
				continue
			}
			var m tg.MessageClass = &tg.Message{ID: id, PeerID: &tg.PeerUser{UserID: 5}, Date: 1000 + id, Message: "x"}
			if hidden(id) {
				m = &tg.MessageEmpty{ID: id}
			}
			res.Messages = append(res.Messages, m)
		}
		return res, nil
	}}
}

func TestTelegramReadsOlderMessages(t *testing.T) {
	a := online(t, chatOf(450, func(id int) bool { return id > 100 && id <= 220 }))
	a.refreshPeers([]tg.UserClass{&tg.User{ID: 5, AccessHash: 55}}, nil)
	ctx := context.Background()
	ms, err := a.Messages("u5")
	if err != nil || len(ms) != 100 || ms[0].ID != "351" || ms[99].ID != "450" {
		t.Fatal(len(ms), err)
	}
	var start bool
	for _, want := range []struct {
		n     int
		first string
	}{{100, "251"}, {30, "221"}, {80, "21"}, {20, "1"}} {
		ms, start, err = a.Older(ctx, "u5", ms[0])
		if err != nil || start || len(ms) != want.n || ms[0].ID != want.first {
			t.Fatalf("%d %v %v, want %v", len(ms), start, err, want)
		}
	}
	if ms, start, err = a.Older(ctx, "u5", ms[0]); len(ms) != 0 || !start || err != nil {
		t.Fatal("the beginning is not noticed", len(ms), start, err)
	}
	ms, err = a.Around(ctx, "u5", "300")
	if err != nil || ms[0].ID != "250" || ms[len(ms)-1].ID != "349" {
		t.Fatal(len(ms), err)
	}
	if _, err = a.Around(ctx, "u5", "150"); !errors.Is(err, core.ErrGone) {
		t.Fatal(err)
	}
}

// An answer to something far back still says what it is about.
func TestQuotesFromOutsideThePage(t *testing.T) {
	mia := []tg.UserClass{&tg.User{ID: 5, AccessHash: 55, FirstName: "Mia"}}
	peer := &tg.PeerUser{UserID: 5}
	a := online(t, &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		switch r := req.(type) {
		case *tg.MessagesGetHistoryRequest:
			return &tg.MessagesMessages{Users: mia, Messages: []tg.MessageClass{
				&tg.Message{ID: 900, PeerID: peer, Message: "yes", ReplyTo: &tg.MessageReplyHeader{ReplyToMsgID: 3}}}}, nil
		case *tg.MessagesGetMessagesRequest:
			if len(r.ID) != 1 || r.ID[0].(*tg.InputMessageID).ID != 3 {
				t.Error("asked for", r.ID)
			}
			return &tg.MessagesMessages{Users: mia, Messages: []tg.MessageClass{&tg.Message{ID: 3, PeerID: peer, Message: "coming?"}}}, nil
		}
		return nil, nil
	}})
	a.refreshPeers(mia, nil)
	ms, err := a.Messages("u5")
	if err != nil || len(ms) != 1 || ms[0].ReplyTo.Sender != "Mia" || ms[0].ReplyTo.Text != "coming?" {
		t.Fatalf("%+v %v", ms, err)
	}
}
