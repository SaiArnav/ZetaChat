package whatsapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestOlderMessagesComeFromThePhone(t *testing.T) {
	a, dm := liveAdapter(t)
	id := a.chatID(dm, types.JID{})
	const t0 = int64(1700000000)
	before := core.Message{ID: chatIDPrefix + "M9", Platform: a.plat, ChatID: id, Timestamp: time.Unix(t0+900, 0), Sender: core.User{ID: dm.String()}}
	var asked *types.MessageInfo
	reply := func(end waHistorySync.Conversation_EndOfHistoryTransferType, ms ...*waHistorySync.HistorySyncMsg) func(context.Context, *types.MessageInfo) error {
		return func(_ context.Context, i *types.MessageInfo) error {
			asked = i
			go a.absorbHistory(&events.HistorySync{Data: &waHistorySync.HistorySync{
				SyncType: waHistorySync.HistorySync_ON_DEMAND.Enum(),
				Conversations: []*waHistorySync.Conversation{{ID: proto.String(dm.String()), Messages: ms,
					EndOfHistoryTransferType: end.Enum()}}}})
			return nil
		}
	}
	a.askHistory = reply(waHistorySync.Conversation_COMPLETE_ON_DEMAND_SYNC_BUT_MORE_MSG_REMAIN_ON_PRIMARY,
		histMsg("M8", "", false, t0+800, "newer", "p"), histMsg("M7", "", true, t0+700, "older", ""))
	ms, start, err := a.Older(context.Background(), id, before)
	if err != nil || start || len(ms) != 2 || ms[0].Text != "older" || ms[1].Text != "newer" {
		t.Fatalf("%+v %v %v", ms, start, err)
	}
	if asked.ID != "M9" || asked.Chat != dm || asked.Timestamp.Unix() != t0+900 {
		t.Fatalf("%+v", asked)
	}
	if _, ok := a.cache.Message(a.plat, id, chatIDPrefix+"M7"); !ok {
		t.Fatal("not stored")
	}
	a.askHistory = reply(waHistorySync.Conversation_COMPLETE_AND_NO_MORE_MESSAGE_REMAIN_ON_PRIMARY, histMsg("M6", "", false, t0+600, "first", "p"))
	if ms, start, err = a.Older(context.Background(), id, ms[0]); err != nil || !start || len(ms) != 1 {
		t.Fatal(ms, start, err)
	}
	// A phone that is switched off must not leave anyone waiting.
	was := olderWait
	olderWait = 20 * time.Millisecond
	defer func() { olderWait = was }()
	a.askHistory = func(context.Context, *types.MessageInfo) error { return nil }
	if _, _, err = a.Older(context.Background(), id, before); !errors.Is(err, errPhoneAsleep) || len(a.older) != 0 {
		t.Fatal(err, a.older)
	}
}

func TestDisappearingChatsStayThatWay(t *testing.T) {
	a, dm := liveAdapter(t)
	id := a.chatID(dm, types.JID{})
	if a.withTimer(id, nil) != nil {
		t.Fatal("a timer in an ordinary chat")
	}
	src := types.MessageSource{Chat: dm, Sender: dm}
	a.onMessage(&events.Message{Info: types.MessageInfo{MessageSource: src, ID: "A", Timestamp: time.Now()},
		Message: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("x"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(86400)}}}})
	if n := a.withTimer(id, nil).GetExpiration(); n != 86400 {
		t.Fatal(n)
	}
	a.onMessage(&events.Message{Info: types.MessageInfo{MessageSource: src, ID: "B", Timestamp: time.Now()},
		Message: &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_EPHEMERAL_SETTING.Enum(), EphemeralExpiration: proto.Uint32(0)}}})
	if a.withTimer(id, nil) != nil {
		t.Fatal("still disappearing after it was switched off")
	}
	g := jid("120363000000000000@g.us")
	a.onEvent(&events.GroupInfo{JID: g, Ephemeral: &types.GroupEphemeral{IsEphemeral: true, DisappearingTimer: 604800}})
	if n := a.withTimer(a.chatID(g, types.JID{}), &waE2E.ContextInfo{}).GetExpiration(); n != 604800 {
		t.Fatal(n)
	}
}

func TestViewOnceAndExpiry(t *testing.T) {
	img := func() *waE2E.Message {
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Mimetype: proto.String("image/jpeg")}}
	}
	if _, as := extractContent(img()); len(as) != 1 || as[0].Once || as[0].Ref == "" {
		t.Fatalf("%+v", as)
	}
	flagged := img()
	flagged.ImageMessage.ViewOnce = proto.Bool(true)
	for i, m := range []*waE2E.Message{flagged, {ViewOnceMessage: &waE2E.FutureProofMessage{Message: img()}}, {ViewOnceMessageV2: &waE2E.FutureProofMessage{Message: img()}}} {
		if _, as := extractContent(m); len(as) != 1 || !as[0].Once || as[0].Ref != "" {
			t.Fatalf("%d: %+v", i, as)
		}
	}
	a := &Adapter{}
	m := core.Message{Timestamp: time.Unix(1000, 0)}
	a.addContext(&m, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("x"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(60)}}})
	if !m.Expires.Equal(time.Unix(1060, 0)) {
		t.Fatalf("%v", m.Expires)
	}
}
