package telegram

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
)

// fakeServer answers raw API calls in place of Telegram.
type fakeServer struct {
	mu     sync.Mutex // files come in several parts at once
	calls  []bin.Encoder
	answer func(req bin.Encoder) (bin.Encoder, error)
}

func (f *fakeServer) Invoke(_ context.Context, in bin.Encoder, out bin.Decoder) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, in)
	var res bin.Encoder
	if f.answer != nil {
		var err error
		if res, err = f.answer(in); err != nil {
			return err
		}
	}
	if res == nil {
		switch in.(type) {
		case *tg.UploadSaveFilePartRequest, *tg.UploadSaveBigFilePartRequest, *tg.MessagesSetTypingRequest:
			res = &tg.BoolTrue{}
		case *tg.MessagesGetDialogsRequest:
			res = &tg.MessagesDialogs{}
		default:
			res = &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateMessageID{ID: 77, RandomID: 1}}}
		}
	}
	var b bin.Buffer
	if err := res.Encode(&b); err != nil {
		return err
	}
	return out.Decode(&b)
}

func online(t *testing.T, f *fakeServer) *Adapter {
	t.Helper()
	a := New(1, "hash", filepath.Join(t.TempDir(), "s.json"))
	a.ctx, a.cancel = context.WithCancel(context.Background())
	t.Cleanup(a.cancel)
	a.setAPI(tg.NewClient(f))
	a.self = &tg.User{ID: 1, FirstName: "Me"}
	a.authed, a.online = true, true
	a.dialogsLoaded = true
	users := []tg.UserClass{&tg.User{ID: 5, AccessHash: 9, FirstName: "Anna"}}
	chats := []tg.ChatClass{&tg.Channel{ID: 8, AccessHash: 3, Title: "Team", Megagroup: true}}
	a.buildIndex(users, chats)
	a.refreshPeers(users, chats)
	return a
}

func pngFile(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "holiday.bin")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func sentMedia(t *testing.T, f *fakeServer) *tg.MessagesSendMediaRequest {
	t.Helper()
	for _, c := range f.calls {
		if r, ok := c.(*tg.MessagesSendMediaRequest); ok {
			return r
		}
	}
	t.Fatalf("no media was sent; calls: %T", f.calls)
	return nil
}

func TestPhotoIsSentAsPhoto(t *testing.T) {
	f := &fakeServer{}
	a := online(t, f)
	m, err := a.Deliver(core.Outgoing{ChatID: "u5", Text: "look", ClientID: "c1", Attachment: pngFile(t), ReplyTo: "12"})
	if err != nil {
		t.Fatal(err)
	}
	r := sentMedia(t, f)
	if _, ok := r.Media.(*tg.InputMediaUploadedPhoto); !ok {
		t.Fatalf("phone would show %T, want a photo", r.Media)
	}
	if r.Message != "look" || r.RandomID != randomIDFromClientID("c1") {
		t.Fatalf("caption/random id lost: %q %d", r.Message, r.RandomID)
	}
	if rt, ok := r.ReplyTo.(*tg.InputReplyToMessage); !ok || rt.ReplyToMsgID != 12 {
		t.Fatalf("reply lost: %#v", r.ReplyTo)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].Kind != core.KindPhoto || !m.Out {
		t.Fatalf("local copy wrong: %+v", m)
	}
}

func TestTextFileKeepsNameAndType(t *testing.T) {
	f := &fakeServer{}
	a := online(t, f)
	p := filepath.Join(t.TempDir(), "c-notes.txt") // as the outbox stores it
	_ = os.WriteFile(p, []byte("hello"), 0o600)
	if _, err := a.Deliver(core.Outgoing{ChatID: "u5", ClientID: "c", Attachment: p}); err != nil {
		t.Fatal(err)
	}
	d, ok := sentMedia(t, f).Media.(*tg.InputMediaUploadedDocument)
	if !ok || !strings.HasPrefix(d.MimeType, "text/plain") {
		t.Fatalf("got %#v", d)
	}
	name := ""
	for _, at := range d.Attributes {
		if n, ok := at.(*tg.DocumentAttributeFilename); ok {
			name = n.FileName
		}
	}
	if name != "notes.txt" {
		t.Fatalf("name %q", name)
	}
}

func TestSendWaitsWhileOffline(t *testing.T) {
	a := online(t, &fakeServer{})
	a.online = false
	if _, err := a.Deliver(core.Outgoing{ChatID: "u5", Text: "x", ClientID: "c"}); !errors.Is(err, core.ErrOffline) {
		t.Fatalf("got %v", err)
	}
}

func TestRetriedDuplicateCountsAsSent(t *testing.T) {
	f := &fakeServer{answer: func(r bin.Encoder) (bin.Encoder, error) {
		if _, ok := r.(*tg.MessagesSendMessageRequest); ok {
			return nil, tgerr.New(500, "RANDOM_ID_DUPLICATE")
		}
		return nil, nil
	}}
	if _, err := online(t, f).Deliver(core.Outgoing{ChatID: "u5", Text: "x", ClientID: "c"}); err != nil {
		t.Fatal(err)
	}
}

// A queued message can be due before the chat list has loaded; that must
// not fail it for good.
func TestUnknownPeerLoadsChatsFirst(t *testing.T) {
	f := &fakeServer{answer: func(r bin.Encoder) (bin.Encoder, error) {
		if d, ok := r.(*tg.MessagesGetDialogsRequest); ok && d.FolderID == 0 {
			return &tg.MessagesDialogs{Users: []tg.UserClass{&tg.User{ID: 6, AccessHash: 4, FirstName: "Bo"}},
				Dialogs: []tg.DialogClass{&tg.Dialog{Peer: &tg.PeerUser{UserID: 6}, NotifySettings: tg.PeerNotifySettings{}}}}, nil
		}
		return nil, nil
	}}
	a := online(t, f)
	a.dialogsLoaded = false
	if _, err := a.Deliver(core.Outgoing{ChatID: "u6", Text: "x", ClientID: "c"}); err != nil {
		t.Fatal(err)
	}
}

func TestDialogFlags(t *testing.T) {
	var s tg.PeerNotifySettings
	s.SetMuteUntil(1<<31 - 1)
	d := &tg.Dialog{Pinned: true, UnreadMark: true, Peer: &tg.PeerChannel{ChannelID: 8}, NotifySettings: s, ReadOutboxMaxID: 4}
	d.SetFolderID(1)
	idx := newEntityIndex()
	idx.indexChats([]tg.ChatClass{&tg.Channel{ID: 8, Title: "News", Broadcast: true}})
	a := online(t, &fakeServer{})
	c, ok := a.chatFromDialog(d, nil, idx)
	if !ok || !c.Pinned || !c.Archived || !c.MarkedUnread || !c.ReadOnly || !c.Muted(time.Now()) {
		t.Fatalf("%+v", c)
	}
	if !c.UpdatedAt.IsZero() {
		t.Fatal("an empty dialog must not jump to the top as if it was active now")
	}
}

func recvEvent(t *testing.T, a *Adapter) core.Event {
	t.Helper()
	select {
	case ev := <-a.Events():
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
		return core.Event{}
	}
}

func TestLiveUpdatesBecomeEvents(t *testing.T) {
	a := online(t, &fakeServer{})
	push := func(u tg.UpdateClass) core.Event {
		t.Helper()
		if err := a.onUpdate(a.ctx, &tg.UpdateShort{Update: u}); err != nil {
			t.Fatal(err)
		}
		return recvEvent(t, a)
	}
	ev := push(&tg.UpdateReadHistoryOutbox{Peer: &tg.PeerUser{UserID: 5}, MaxID: 40})
	if ev.Kind != core.EventReceipt || ev.UpTo != "40" || ev.ChatID != "u5" || ev.Status != core.StatusRead {
		t.Fatalf("receipt: %+v", ev)
	}
	ev = push(&tg.UpdateDeleteMessages{Messages: []int{3}})
	if ev.Kind != core.EventDeleted || ev.MessageIDs[0] != "3" || ev.ChatID != "" {
		t.Fatalf("delete: %+v", ev)
	}
	ev = push(&tg.UpdateUserTyping{UserID: 5, Action: &tg.SendMessageTypingAction{}})
	if ev.Kind != core.EventTyping || !ev.On || ev.User.DisplayName != "Anna" {
		t.Fatalf("typing: %+v", ev)
	}
	ev = push(&tg.UpdateUserStatus{UserID: 5, Status: &tg.UserStatusOffline{WasOnline: 100}})
	if ev.Kind != core.EventPresence || ev.On || ev.At.Unix() != 100 {
		t.Fatalf("presence: %+v", ev)
	}
	if ev = push(&tg.UpdateUserStatus{UserID: 5, Status: &tg.UserStatusRecently{}}); ev.On || ev.Text != "last seen recently" {
		t.Fatalf("presence: %+v", ev)
	}
	ev = push(&tg.UpdateEditMessage{Message: &tg.Message{ID: 9, PeerID: &tg.PeerUser{UserID: 5}, Message: "new", EditDate: 5}})
	if ev.Kind != core.EventEdited || ev.Text != "new" {
		t.Fatalf("edit: %+v", ev)
	}
	r := tg.ReactionCount{Reaction: &tg.ReactionEmoji{Emoticon: "🔥"}, Count: 2}
	r.SetChosenOrder(0)
	ev = push(&tg.UpdateMessageReactions{Peer: &tg.PeerUser{UserID: 5}, MsgID: 9, Reactions: tg.MessageReactions{Results: []tg.ReactionCount{r}}})
	if ev.Kind != core.EventReaction || len(ev.Reactions) != 1 || !ev.Reactions[0].Mine || ev.Reactions[0].Count != 2 {
		t.Fatalf("reaction: %+v", ev)
	}
}

func TestOwnShortMessageIsFromMe(t *testing.T) {
	a := online(t, &fakeServer{})
	_ = a.onUpdate(a.ctx, &tg.UpdateShortMessage{Out: true, ID: 3, UserID: 5, Message: "hi"})
	m := <-a.Updates()
	if !m.Out || m.Sender.ID != "1" || m.ChatID != "u5" {
		t.Fatalf("%+v", m)
	}
}

// login drives the sign-in dialogue the way the UI does.
func TestLoginReasksAfterWrongCode(t *testing.T) {
	codes := 0
	f := &fakeServer{answer: func(r bin.Encoder) (bin.Encoder, error) {
		switch r := r.(type) {
		case *tg.AuthSendCodeRequest:
			if r.PhoneNumber == "+1" {
				return nil, tgerr.New(400, "PHONE_NUMBER_INVALID")
			}
			return &tg.AuthSentCode{Type: &tg.AuthSentCodeTypeApp{Length: 5}, PhoneCodeHash: "h"}, nil
		case *tg.AuthSignInRequest:
			if codes++; codes == 1 {
				return nil, tgerr.New(400, "PHONE_CODE_INVALID")
			}
			return &tg.AuthAuthorization{User: &tg.User{ID: 1, FirstName: "Me"}}, nil
		}
		return nil, nil
	}}
	a := online(t, f)
	answers := []string{"+1", "+15550100", "00000", "12345"}
	var seen []core.Prompt
	go func() {
		for _, ans := range answers {
			p := <-a.Prompts()
			seen = append(seen, p)
			p.Reply <- ans
		}
	}()
	if err := a.login(a.ctx, a.authClient()); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 4 || seen[1].Error == "" || seen[1].Kind != core.PromptPhone ||
		seen[3].Kind != core.PromptCode || seen[3].Error == "" {
		t.Fatalf("%+v", seen)
	}
}

func TestLoginStopsWhenUserLeaves(t *testing.T) {
	a := online(t, &fakeServer{})
	ctx, cancel := context.WithCancel(a.ctx)
	go func() { <-a.Prompts(); cancel() }()
	if err := a.login(ctx, a.authClient()); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestFloodWaitInPlainWords(t *testing.T) {
	if msg := plain(tgerr.New(420, "FLOOD_WAIT_95")).Error(); !strings.Contains(msg, "2 minutes") {
		t.Fatalf("flood wait text: %q", msg)
	}
}

func TestMarkChannelReadUsesReadHistory(t *testing.T) {
	f := &fakeServer{answer: func(bin.Encoder) (bin.Encoder, error) { return &tg.BoolTrue{}, nil }}
	if err := online(t, f).MarkChatRead("s8", "15"); err != nil {
		t.Fatal(err)
	}
	r, ok := f.calls[0].(*tg.ChannelsReadHistoryRequest)
	if !ok || r.MaxID != 15 {
		t.Fatalf("%#v", f.calls[0])
	}
}

func TestStickerIsSentAsSticker(t *testing.T) {
	const p = "../../internal/media/testdata/sticker.webp"
	f := &fakeServer{}
	if _, err := online(t, f).Deliver(core.Outgoing{ChatID: "u5", ClientID: "c", Attachment: p}); err != nil {
		t.Fatal(err)
	}
	d, ok := sentMedia(t, f).Media.(*tg.InputMediaUploadedDocument)
	if !ok || d.MimeType != "image/webp" {
		t.Fatalf("%+v", d)
	}
	sticker := false
	for _, at := range d.Attributes {
		_, is := at.(*tg.DocumentAttributeSticker)
		sticker = sticker || is
	}
	if !sticker {
		t.Fatal(d.Attributes)
	}
	// A sticker cannot carry text, so with text it is a photo.
	f = &fakeServer{}
	if _, err := online(t, f).Deliver(core.Outgoing{ChatID: "u5", ClientID: "c", Text: "look", Attachment: p}); err != nil {
		t.Fatal(err)
	}
	if _, ok := sentMedia(t, f).Media.(*tg.InputMediaUploadedPhoto); !ok {
		t.Fatal("not a photo")
	}
}

func TestGIFIsNamed(t *testing.T) {
	atts := attachments(&tg.MessageMediaDocument{Document: &tg.Document{MimeType: "video/mp4",
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAnimated{}, &tg.DocumentAttributeVideo{W: 10, H: 10}}}})
	if len(atts) != 1 || !atts[0].Animated || atts[0].Kind != core.KindVideo || atts[0].FileName != "gif.mp4" ||
		(core.Message{Attachments: atts}).Preview() != "GIF" {
		t.Fatalf("%+v", atts)
	}
}

func TestPollShowsItsAnswers(t *testing.T) {
	m := &tg.MessageMediaPoll{Poll: tg.Poll{Question: tg.TextWithEntities{Text: "Where?"}, Answers: []tg.PollAnswerClass{
		&tg.PollAnswer{Text: tg.TextWithEntities{Text: "Beach"}}, &tg.PollAnswer{Text: tg.TextWithEntities{Text: "Hills"}}}}}
	if s := otherMedia(m); s != "Poll: Where?\n  - Beach\n  - Hills" {
		t.Errorf("%q", s)
	}
}
