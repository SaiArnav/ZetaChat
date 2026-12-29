package whatsapp

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

func fakeUpload(got *whatsmeow.MediaType) uploadFunc {
	return func(data []byte, t whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		*got = t
		return whatsmeow.UploadResponse{URL: "u", DirectPath: "/d", MediaKey: []byte("k"),
			FileSHA256: []byte("s"), FileEncSHA256: []byte("e"), FileLength: uint64(len(data))}, nil
	}
}

// The reported bug: a photo sent by path arrived as a generic "File".
func TestPhotoIsSentAsImageMessage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sunset.png")
	f, _ := os.Create(p)
	png.Encode(f, image.NewRGBA(image.Rect(0, 0, 320, 200)))
	f.Close()
	var kind whatsmeow.MediaType
	msg, att, err := buildMedia(p, "look", nil, fakeUpload(&kind))
	if err != nil {
		t.Fatal(err)
	}
	im := msg.GetImageMessage()
	if im == nil || msg.GetDocumentMessage() != nil || kind != whatsmeow.MediaImage {
		t.Fatalf("not an image message: %v (upload type %q)", msg, kind)
	}
	if im.GetMimetype() != "image/jpeg" || im.GetWidth() != 320 || im.GetHeight() != 200 || len(im.GetJPEGThumbnail()) == 0 || im.GetCaption() != "look" {
		t.Fatalf("incomplete image message: %v", im)
	}
	if att.Kind != core.KindPhoto {
		t.Fatal(att.Kind)
	}
}

func TestDocumentKeepsNameAndType(t *testing.T) {
	p := filepath.Join(t.TempDir(), "report.pdf")
	os.WriteFile(p, []byte("%PDF-1.7"), 0o600)
	var kind whatsmeow.MediaType
	msg, _, err := buildMedia(p, "", nil, fakeUpload(&kind))
	if err != nil || msg.GetDocumentMessage().GetFileName() != "report.pdf" || msg.GetDocumentMessage().GetMimetype() != "application/pdf" || kind != whatsmeow.MediaDocument {
		t.Fatal(msg, kind, err)
	}
}

func TestVoiceNoteIsPTT(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.ogg")
	page := make([]byte, 27)
	copy(page, "OggS")
	os.WriteFile(p, append(page, []byte("OpusHead")...), 0o600)
	var kind whatsmeow.MediaType
	msg, _, err := buildMedia(p, "", nil, fakeUpload(&kind))
	if err != nil || !msg.GetAudioMessage().GetPTT() || kind != whatsmeow.MediaAudio {
		t.Fatal(msg, kind, err)
	}
}

func liveAdapter(t *testing.T) (*Adapter, types.JID) {
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := New(filepath.Join(dir, "wa.db"))
	a.cache, a.paired, a.names = st, true, fakeNameStore{}
	return a, jid("919876543210@s.whatsapp.net")
}

func live(a *Adapter, chat types.JID, id string, fromMe bool, m *waE2E.Message) {
	a.onEvent(&events.Message{Info: types.MessageInfo{ID: id, PushName: "Priya",
		MessageSource: types.MessageSource{Chat: chat, Sender: chat, IsFromMe: fromMe}}, Message: m})
}

func TestReactionEditRevokeReceipt(t *testing.T) {
	a, who := liveAdapter(t)
	chatID := chatIDPrefix + who.String()
	get := func(id string) core.Message {
		m, ok := a.cache.Message(core.PlatformWhatsApp, chatID, chatIDPrefix+id)
		if !ok {
			t.Fatalf("message %s missing", id)
		}
		return m
	}
	live(a, who, "A", false, &waE2E.Message{Conversation: proto.String("helo")})
	live(a, who, "M", true, &waE2E.Message{Conversation: proto.String("mine")})

	key := &waCommon.MessageKey{ID: proto.String("A"), RemoteJID: proto.String(who.String())}
	live(a, who, "B", false, &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Key: key, Text: proto.String("❤️")}})
	if m := get("A"); len(m.Reactions) != 1 || m.Reactions[0].Emoji != "❤️" {
		t.Fatalf("reaction: %+v", m)
	}
	live(a, who, "C", false, &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Key: key,
		Type:          waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(),
		EditedMessage: &waE2E.Message{Conversation: proto.String("hello")}}})
	if m := get("A"); m.Text != "hello" || !m.Edited {
		t.Fatalf("edit: %+v", m)
	}
	live(a, who, "D", false, &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Key: key, Type: waE2E.ProtocolMessage_REVOKE.Enum()}})
	if m := get("A"); !m.Deleted || m.Text != "" {
		t.Fatalf("revoke: %+v", m)
	}
	a.onEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: who, Sender: who}, MessageIDs: []string{"M"}, Type: types.ReceiptTypeRead})
	if m := get("M"); m.Status != core.StatusRead {
		t.Fatalf("receipt: %q", m.Status)
	}
	// Two chats' worth of protocol traffic must not create phantom messages.
	if ms, _ := a.Messages(chatID); len(ms) != 2 {
		t.Fatalf("got %d messages, want 2", len(ms))
	}
}

func TestUnreadCountsUpAndClears(t *testing.T) {
	a, who := liveAdapter(t)
	live(a, who, "A", false, &waE2E.Message{Conversation: proto.String("1")})
	live(a, who, "B", false, &waE2E.Message{Conversation: proto.String("2")})
	chats, _ := a.Chats()
	if chats[0].UnreadCount != 2 {
		t.Fatalf("unread = %d, want 2", chats[0].UnreadCount)
	}
	a.MarkChatRead(chats[0].ID, "")
	if chats, _ = a.Chats(); chats[0].UnreadCount != 0 {
		t.Fatal("unread not cleared")
	}
}

func TestLIDAndPhoneShareOneChat(t *testing.T) {
	a, pn := liveAdapter(t)
	lid := jid("55555@lid")
	live(a, pn, "A", false, &waE2E.Message{Conversation: proto.String("via phone")})
	a.onEvent(&events.Message{Info: types.MessageInfo{ID: "B", MessageSource: types.MessageSource{Chat: lid, Sender: lid, SenderAlt: pn}},
		Message: &waE2E.Message{Conversation: proto.String("via lid")}})
	if chats, _ := a.Chats(); len(chats) != 1 {
		t.Fatalf("one person shows as %d chats: %+v", len(chats), chats)
	}
}

func TestReplyMentionAndOtherContent(t *testing.T) {
	a, who := liveAdapter(t)
	a.selfJID = jid("111@s.whatsapp.net")
	live(a, who, "A", false, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("hey @111"),
		ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("Q"), Participant: proto.String(who.String()),
			QuotedMessage: &waE2E.Message{Conversation: proto.String("quoted")}, MentionedJID: []string{"111@s.whatsapp.net"}}}})
	m, _ := a.cache.Message(core.PlatformWhatsApp, chatIDPrefix+who.String(), chatIDPrefix+"A")
	if m.ReplyTo == nil || m.ReplyTo.Text != "quoted" || m.ReplyTo.ID != chatIDPrefix+"Q" || !m.MentionsMe {
		t.Fatalf("%+v %+v", m, m.ReplyTo)
	}
	if txt, _ := extractContent(&waE2E.Message{EphemeralMessage: &waE2E.FutureProofMessage{Message: &waE2E.Message{Conversation: proto.String("x")}}}); txt != "x" {
		t.Fatalf("disappearing message not unwrapped: %q", txt)
	}
	if txt, _ := extractContent(&waE2E.Message{LocationMessage: &waE2E.LocationMessage{Name: proto.String("Cafe")}}); txt == "" {
		t.Fatal("location message would vanish silently")
	}
}

// Launching unlinked must not start a pairing clock.
func TestUnlinkedConnectNeedsLinkWithoutQR(t *testing.T) {
	a := New(filepath.Join(t.TempDir(), "wa.db"))
	a.Connect(t.Context())
	t.Cleanup(func() { a.Close() })
	if err := a.Login(); err == nil {
		t.Fatal("unlinked adapter logged in")
	}
	if a.AuthErr() != core.ErrNeedsLink {
		t.Fatalf("AuthErr = %v", a.AuthErr())
	}
	select {
	case c := <-a.QRCodes():
		t.Fatalf("QR %q produced before the user chose WhatsApp", c)
	default:
	}
}

func TestStickerIsSentAsSticker(t *testing.T) {
	const p = "../../internal/media/testdata/sticker.webp"
	var kind whatsmeow.MediaType
	msg, att, err := buildMedia(p, "", nil, fakeUpload(&kind))
	if x := msg.GetStickerMessage(); err != nil || x.GetWidth() != 512 || x.GetMimetype() != "image/webp" || kind != whatsmeow.MediaImage || att.Kind != core.KindSticker {
		t.Fatal(msg, kind, err)
	}
	// A sticker cannot carry text, so with text it is a photo.
	if msg, _, err = buildMedia(p, "look", nil, fakeUpload(&kind)); err != nil || msg.GetImageMessage().GetCaption() != "look" {
		t.Fatal(msg, err)
	}
}

func TestGIFIsNamed(t *testing.T) {
	_, atts := extractContent(&waE2E.Message{VideoMessage: &waE2E.VideoMessage{GifPlayback: proto.Bool(true)}})
	if len(atts) != 1 || !atts[0].Animated || (core.Message{Attachments: atts}).Preview() != "GIF" {
		t.Fatal(atts)
	}
}
