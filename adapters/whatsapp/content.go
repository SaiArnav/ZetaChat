package whatsapp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// maxUpload is WhatsApp's document limit is 2 GB, but whatsmeow encrypts in
// memory; anything larger than this belongs in a different tool.
const maxUpload = 256 << 20

type uploadFunc func(data []byte, t whatsmeow.MediaType) (whatsmeow.UploadResponse, error)

// buildMedia uploads a file and wraps it in the message type the phone
// expects: photos, videos and audio play inline, everything else (and
// anything WhatsApp's phone apps cannot play) is a document.
func buildMedia(path, caption string, ci *waE2E.ContextInfo, upload uploadFunc) (*waE2E.Message, core.Attachment, error) {
	in, err := media.Inspect(path)
	if err != nil {
		return nil, core.Attachment{}, err
	}
	if in.Size > maxUpload {
		return nil, core.Attachment{}, fmt.Errorf("unsupported: file is larger than %d MB", maxUpload>>20)
	}
	att := core.Attachment{FileName: in.Name, MimeType: in.Mime, SizeBytes: in.Size, URL: path,
		Kind: in.Kind, Width: in.Width, Height: in.Height, Seconds: int(in.Duration.Seconds() + 0.5)}
	switch {
	case in.Kind == core.KindPhoto && in.Animated,
		in.Kind == core.KindVideo && in.Mime != "video/mp4" && in.Mime != "video/3gpp",
		in.Kind == core.KindAudio && in.Mime == "audio/ogg", // Vorbis
		in.Kind == core.KindAudio && strings.Contains(in.Mime, "wav"):
		att.Kind = core.KindFile
	}
	if in.Kind == core.KindSticker && caption != "" {
		if att.Kind = core.KindPhoto; in.Animated { // stickers have no text
			att.Kind = core.KindFile
		}
	}
	send := func(t whatsmeow.MediaType, data []byte) (whatsmeow.UploadResponse, error) {
		if data == nil {
			if data, err = os.ReadFile(path); err != nil {
				return whatsmeow.UploadResponse{}, err
			}
		}
		up, err := upload(data, t)
		if err != nil {
			return up, fmt.Errorf("upload: %w", err)
		}
		return up, nil
	}
	secs := uint32(att.Seconds)
	switch att.Kind {
	case core.KindSticker:
		up, err := send(whatsmeow.MediaImage, nil)
		if err != nil {
			return nil, att, err
		}
		return &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256,
			FileSHA256: up.FileSHA256, FileLength: &up.FileLength, Mimetype: &in.Mime,
			Width: proto.Uint32(uint32(in.Width)), Height: proto.Uint32(uint32(in.Height)),
			IsAnimated: &in.Animated, ContextInfo: ci}}, att, nil
	case core.KindPhoto:
		// No hidden data, such as the place: WhatsApp cannot remove it later.
		data, w, h, err := media.CleanJPEG(path)
		if err != nil {
			if data, w, h, err = media.JPEG(path, 4096); err != nil {
				return nil, att, err
			}
		}
		up, err := send(whatsmeow.MediaImage, data)
		if err != nil {
			return nil, att, err
		}
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256,
			FileSHA256: up.FileSHA256, FileLength: &up.FileLength, Mimetype: proto.String("image/jpeg"),
			Width: proto.Uint32(uint32(w)), Height: proto.Uint32(uint32(h)), JPEGThumbnail: in.Thumb,
			Caption: optional(caption), ContextInfo: ci}}, att, nil
	case core.KindVideo:
		up, err := send(whatsmeow.MediaVideo, nil)
		if err != nil {
			return nil, att, err
		}
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256,
			FileSHA256: up.FileSHA256, FileLength: &up.FileLength, Mimetype: &in.Mime, Seconds: &secs,
			Width: proto.Uint32(uint32(in.Width)), Height: proto.Uint32(uint32(in.Height)),
			JPEGThumbnail: media.VideoThumb(path), Caption: optional(caption), ContextInfo: ci}}, att, nil
	case core.KindAudio, core.KindVoice:
		up, err := send(whatsmeow.MediaAudio, nil)
		if err != nil {
			return nil, att, err
		}
		// Audio has no caption field; Deliver sends the text separately.
		return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256,
			FileSHA256: up.FileSHA256, FileLength: &up.FileLength, Mimetype: &in.Mime, Seconds: &secs,
			PTT: proto.Bool(att.Kind == core.KindVoice), ContextInfo: ci}}, att, nil
	}
	up, err := send(whatsmeow.MediaDocument, nil)
	if err != nil {
		return nil, att, err
	}
	return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256,
		FileSHA256: up.FileSHA256, FileLength: &up.FileLength, Mimetype: &in.Mime,
		FileName: proto.String(filepath.Base(path)), Title: proto.String(filepath.Base(path)),
		Caption: optional(caption), ContextInfo: ci}}, att, nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// unwrap removes the envelopes around disappearing, view-once, captioned
// and edited messages. Live events come unwrapped; history does not.
func unwrap(m *waE2E.Message) *waE2E.Message {
	for i := 0; i < 5 && m != nil; i++ {
		var inner *waE2E.Message
		for _, f := range []*waE2E.FutureProofMessage{m.GetEphemeralMessage(), m.GetViewOnceMessage(), m.GetViewOnceMessageV2(),
			m.GetViewOnceMessageV2Extension(), m.GetLottieStickerMessage(), m.GetGroupMentionedMessage(), m.GetPollCreationMessageV4(), m.GetDocumentWithCaptionMessage(), m.GetEditedMessage()} {
			if f.GetMessage() != nil {
				inner = f.GetMessage()
			}
		}
		if d := m.GetDeviceSentMessage().GetMessage(); d != nil {
			inner = d
		}
		if inner == nil {
			return m
		}
		m = inner
	}
	return m
}

// extractContent returns display text (or caption) and attachments. Empty
// results mean protocol traffic with nothing to show.
func extractContent(m *waE2E.Message) (string, []core.Attachment) {
	text, atts := contentOf(m)
	if in := unwrap(m); m.GetViewOnceMessage() != nil || m.GetViewOnceMessageV2() != nil || m.GetViewOnceMessageV2Extension() != nil ||
		in.GetImageMessage().GetViewOnce() || in.GetVideoMessage().GetViewOnce() || in.GetAudioMessage().GetViewOnce() {
		for i := range atts {
			atts[i].Once, atts[i].Ref = true, "" // it stays where it can be opened once
		}
	}
	return text, atts
}

func contentOf(m *waE2E.Message) (string, []core.Attachment) {
	m = unwrap(m)
	if m == nil {
		return "", nil
	}
	ref := func(part *waE2E.Message) string {
		b, _ := proto.Marshal(part)
		return base64.StdEncoding.EncodeToString(b)
	}
	one := func(a core.Attachment) []core.Attachment { return []core.Attachment{a} }
	switch {
	case m.GetConversation() != "":
		return m.GetConversation(), nil
	case m.GetExtendedTextMessage().GetText() != "":
		return m.GetExtendedTextMessage().GetText(), nil
	case m.GetImageMessage() != nil:
		x := m.GetImageMessage()
		return x.GetCaption(), one(core.Attachment{FileName: "photo.jpg", Kind: core.KindPhoto, MimeType: x.GetMimetype(),
			SizeBytes: int64(x.GetFileLength()), Width: int(x.GetWidth()), Height: int(x.GetHeight()),
			Ref: ref(&waE2E.Message{ImageMessage: x})})
	case m.GetVideoMessage() != nil:
		x := m.GetVideoMessage()
		return x.GetCaption(), one(core.Attachment{FileName: "video.mp4", Kind: core.KindVideo, MimeType: x.GetMimetype(),
			SizeBytes: int64(x.GetFileLength()), Width: int(x.GetWidth()), Height: int(x.GetHeight()), Seconds: int(x.GetSeconds()),
			Animated: x.GetGifPlayback(),
			Ref:      ref(&waE2E.Message{VideoMessage: x})})
	case m.GetPtvMessage() != nil:
		x := m.GetPtvMessage()
		return "", one(core.Attachment{FileName: "video-note.mp4", Kind: core.KindVideo, MimeType: x.GetMimetype(),
			SizeBytes: int64(x.GetFileLength()), Seconds: int(x.GetSeconds()), Ref: ref(&waE2E.Message{VideoMessage: x})})
	case m.GetAudioMessage() != nil:
		x := m.GetAudioMessage()
		a := core.Attachment{FileName: "audio" + audioExt(x.GetMimetype()), Kind: core.KindAudio, MimeType: x.GetMimetype(),
			SizeBytes: int64(x.GetFileLength()), Seconds: int(x.GetSeconds()), Ref: ref(&waE2E.Message{AudioMessage: x})}
		if x.GetPTT() {
			a.Kind, a.FileName = core.KindVoice, "voice.ogg"
		}
		return "", one(a)
	case m.GetStickerMessage() != nil:
		x := m.GetStickerMessage()
		return "", one(core.Attachment{FileName: "sticker.webp", Kind: core.KindSticker, MimeType: x.GetMimetype(),
			SizeBytes: int64(x.GetFileLength()), Ref: ref(&waE2E.Message{StickerMessage: x})})
	case m.GetDocumentMessage() != nil:
		x := m.GetDocumentMessage()
		name := x.GetFileName()
		if name == "" {
			name = "document"
		}
		caption := x.GetCaption()
		if caption == name {
			caption = ""
		}
		return caption, one(core.Attachment{FileName: name, Kind: core.KindFile, MimeType: x.GetMimetype(),
			SizeBytes: int64(x.GetFileLength()), Ref: ref(&waE2E.Message{DocumentMessage: x})})
	case m.GetLocationMessage() != nil:
		x := m.GetLocationMessage()
		return strings.TrimSpace(fmt.Sprintf("Location: %s https://maps.google.com/?q=%.5f,%.5f", x.GetName(), x.GetDegreesLatitude(), x.GetDegreesLongitude())), nil
	case m.GetLiveLocationMessage() != nil:
		return "Live location (open it on your phone)", nil
	case m.GetContactMessage() != nil:
		return "Contact: " + m.GetContactMessage().GetDisplayName(), nil
	case m.GetContactsArrayMessage() != nil:
		return "Contacts: " + m.GetContactsArrayMessage().GetDisplayName(), nil
	case pollOf(m) != nil:
		p := pollOf(m)
		s := "Poll: " + p.GetName()
		for _, o := range p.GetOptions() {
			s += "\n  - " + o.GetOptionName()
		}
		return s, nil
	case m.GetGroupInviteMessage() != nil:
		return "Group invite: " + m.GetGroupInviteMessage().GetGroupName(), nil
	case m.GetEventMessage() != nil:
		return "Event: " + m.GetEventMessage().GetName(), nil
	case m.GetTemplateMessage() != nil, m.GetInteractiveMessage() != nil, m.GetButtonsMessage() != nil, m.GetListMessage() != nil:
		return "Business message (open it on your phone)", nil
	}
	return "", nil
}

func pollOf(m *waE2E.Message) *waE2E.PollCreationMessage {
	for _, p := range []*waE2E.PollCreationMessage{m.GetPollCreationMessage(), m.GetPollCreationMessageV2(), m.GetPollCreationMessageV3(), m.GetPollCreationMessageV5(), m.GetPollCreationMessageV6()} {
		if p != nil {
			return p
		}
	}
	return nil
}

func audioExt(mime string) string {
	switch {
	case strings.Contains(mime, "ogg"):
		return ".ogg"
	case strings.Contains(mime, "mp4"):
		return ".m4a"
	}
	return ".mp3"
}

func contextOf(m *waE2E.Message) *waE2E.ContextInfo {
	for _, x := range []interface{ GetContextInfo() *waE2E.ContextInfo }{
		m.GetExtendedTextMessage(), m.GetImageMessage(), m.GetVideoMessage(), m.GetAudioMessage(),
		m.GetDocumentMessage(), m.GetStickerMessage(), m.GetLocationMessage(), m.GetContactMessage(),
	} {
		if ci := x.GetContextInfo(); ci != nil {
			return ci
		}
	}
	return nil
}

// addContext fills in quote, mentions and the forwarded mark.
func (a *Adapter) addContext(m *core.Message, content *waE2E.Message) {
	ci := contextOf(unwrap(content))
	if ci == nil {
		return
	}
	m.Forwarded = ci.GetIsForwarded()
	if n := ci.GetExpiration(); n > 0 && !m.Timestamp.IsZero() {
		m.Expires = m.Timestamp.Add(time.Duration(n) * time.Second)
	}
	if ci.GetStanzaID() != "" {
		text, atts := extractContent(ci.GetQuotedMessage())
		q := &core.Quote{ID: chatIDPrefix + ci.GetStanzaID(), Text: (core.Message{Text: text, Attachments: atts}).Preview()}
		if j, err := parseJID(ci.GetParticipant()); err == nil {
			if a.isSelf(j) {
				q.Sender = "You"
			} else {
				q.Sender = a.resolveIdentity(j, types.JID{}, "").name
			}
		}
		m.ReplyTo = q
	}
	for _, raw := range ci.GetMentionedJID() {
		j, err := parseJID(raw)
		if err != nil {
			continue
		}
		name := a.resolveIdentity(j, types.JID{}, "").name
		if a.isSelf(j) {
			m.MentionsMe = true
			name = a.SelfName()
		}
		m.Text = strings.ReplaceAll(m.Text, "@"+j.User, "@"+name)
		m.Mentions = append(m.Mentions, core.Mention{ID: j.ToNonAD().String(), Name: name})
	}
}

func historyStatus(s waWeb.WebMessageInfo_Status) core.MessageStatus {
	switch s {
	case waWeb.WebMessageInfo_READ, waWeb.WebMessageInfo_PLAYED:
		return core.StatusRead
	case waWeb.WebMessageInfo_DELIVERY_ACK:
		return core.StatusDelivered
	}
	return core.StatusSent
}

// Deliver sends one outbox message. The client ID is the WhatsApp message
// ID, so a retry after a crash is recognised as the same message.
func (a *Adapter) Deliver(o core.Outgoing) (core.Message, error) {
	if err := core.GateSend(o.ChatID, o.Text); err != nil {
		return core.Message{}, err
	}
	client, err := a.online()
	if err != nil {
		return core.Message{}, err
	}
	if strings.TrimSpace(o.Text) == "" && o.Attachment == "" {
		return core.Message{}, errors.New("empty message")
	}
	jid, err := parseJID(strings.TrimPrefix(o.ChatID, chatIDPrefix))
	if err != nil {
		return core.Message{}, err
	}
	out := core.Message{Platform: a.plat, ChatID: o.ChatID, Text: o.Text, Out: true, ClientID: o.ClientID,
		Status: core.StatusSent, Sender: a.selfUser(), Mentions: o.Mentions}
	ci, wireText := a.outgoingContext(o, &out)
	ci = a.withTimer(o.ChatID, ci)
	msg := &waE2E.Message{Conversation: proto.String(wireText)}
	if ci != nil {
		msg = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(wireText), ContextInfo: ci}}
	}
	if o.Attachment != "" {
		m, att, err := buildMedia(o.Attachment, wireText, ci, func(b []byte, t whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
			return client.Upload(a.context(), b, t)
		})
		if err != nil {
			return core.Message{}, offline(err)
		}
		if m.GetAudioMessage() != nil && wireText != "" {
			// Same client ID with a suffix keeps the retry idempotent.
			if _, err := client.SendMessage(a.context(), jid, msg, whatsmeow.SendRequestExtra{ID: types.MessageID(o.ClientID + "T")}); err != nil {
				return core.Message{}, offline(err)
			}
		}
		msg = m
		att.Ref = refOf(m)
		att.URL = o.Attachment // the outbox moves it to the media folder and says so
		att.FileName = o.FileName()
		if d := m.GetDocumentMessage(); d != nil {
			d.FileName, d.Title = &att.FileName, &att.FileName
			att.Ref = refOf(m)
		}
		out.Attachments = []core.Attachment{att}
	}
	return a.send(client, jid, msg, o.ClientID, out)
}

func (a *Adapter) send(client *whatsmeow.Client, jid types.JID, msg *waE2E.Message, id string, out core.Message) (core.Message, error) {
	var extra []whatsmeow.SendRequestExtra
	if id != "" {
		extra = append(extra, whatsmeow.SendRequestExtra{ID: types.MessageID(id)})
	}
	resp, err := client.SendMessage(a.context(), jid, msg, extra...)
	if err != nil {
		return core.Message{}, offline(fmt.Errorf("WhatsApp: %w", err))
	}
	out.ID = chatIDPrefix + string(resp.ID)
	out.Timestamp = resp.Timestamp.UTC()
	if resp.Timestamp.IsZero() {
		out.Timestamp = time.Now().UTC()
	}
	if n := a.timer(out.ChatID); n > 0 {
		out.Expires = out.Timestamp.Add(time.Duration(n) * time.Second)
	}
	a.ingestMessage(out, types.MessageInfo{MessageSource: types.MessageSource{
		Chat: jid.ToNonAD(), IsFromMe: true, IsGroup: jid.Server == types.GroupServer}})
	return out, nil
}

// SendMessage delivers a text message immediately (no outbox).
func (a *Adapter) SendMessage(chatID, text string) error {
	_, err := a.Deliver(core.Outgoing{ChatID: chatID, Text: text})
	return err
}

func refOf(m *waE2E.Message) string {
	_, atts := extractContent(m)
	if len(atts) == 0 {
		return ""
	}
	return atts[0].Ref
}

// outgoingContext builds quote and mention metadata. WhatsApp wants "@number"
// in the text; people type "@Name".
func (a *Adapter) outgoingContext(o core.Outgoing, out *core.Message) (*waE2E.ContextInfo, string) {
	text := o.Text
	var ci *waE2E.ContextInfo
	need := func() *waE2E.ContextInfo {
		if ci == nil {
			ci = &waE2E.ContextInfo{}
		}
		return ci
	}
	for _, m := range o.Mentions {
		j, err := parseJID(m.ID)
		if err != nil || !strings.Contains(text, "@"+m.Name) {
			continue
		}
		text = strings.ReplaceAll(text, "@"+m.Name, "@"+j.User)
		need().MentionedJID = append(need().MentionedJID, j.String())
	}
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if o.ReplyTo != "" && cache != nil {
		if q, ok := cache.Message(a.plat, o.ChatID, o.ReplyTo); ok {
			sender := q.Sender.ID
			if q.Out {
				sender = a.selfUser().ID
			} else if sender == "" {
				sender = strings.TrimPrefix(o.ChatID, chatIDPrefix)
			}
			c := need()
			c.StanzaID = proto.String(strings.TrimPrefix(q.ID, chatIDPrefix))
			c.Participant = proto.String(sender)
			c.QuotedMessage = &waE2E.Message{Conversation: proto.String(q.Preview())}
			name := q.Sender.DisplayName
			if q.Out {
				name = "You"
			}
			out.ReplyTo = &core.Quote{ID: q.ID, Sender: name, Text: q.Preview()}
		}
	}
	return ci, text
}

// Download fetches and decrypts an attachment.
func (a *Adapter) Download(ctx context.Context, q core.Message, att core.Attachment, path string) error {
	m, err := refMessage(att)
	if err != nil {
		return err
	}
	client, err := a.online()
	if err != nil {
		return err
	}
	return a.download(ctx, client, q, m, path)
}

func refMessage(att core.Attachment) (*waE2E.Message, error) {
	raw, err := base64.StdEncoding.DecodeString(att.Ref)
	if err != nil || len(raw) == 0 {
		return nil, errors.New("this file was received before ZetaChat could download files. Open it on your phone")
	}
	var m waE2E.Message
	if err := proto.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("attachment reference: %w", err)
	}
	return &m, nil
}

// autoMax is the largest file fetched just to be seen in a chat.
const autoMax = 5 << 20

// unknownMax is for files whose sender did not say how large they are.
const unknownMax = 100 << 20

// Preview gets photos and stickers whole, as the phone does. Videos come with
// a small picture inside their message, and so do photos that are gone.
func (a *Adapter) Preview(ctx context.Context, _ core.Message, att core.Attachment, path string) (core.PreviewKind, error) {
	m, err := refMessage(att)
	if err != nil {
		return 0, err
	}
	client, err := a.online()
	if err != nil {
		return a.preview(ctx, nil, m, path)
	}
	return a.preview(ctx, client, m, path)
}

func (a *Adapter) preview(ctx context.Context, client mediaClient, m *waE2E.Message, path string) (core.PreviewKind, error) {
	inside, kind := m.GetImageMessage().GetJPEGThumbnail(), core.PreviewPoor
	switch {
	case m.VideoMessage != nil:
		inside, kind = m.VideoMessage.GetJPEGThumbnail(), core.PreviewGood
	case client == nil || m.GetImageMessage().GetFileLength() > autoMax || m.GetStickerMessage().GetFileLength() > autoMax:
	default:
		f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
		if err != nil {
			return 0, err
		}
		err = errors.Join(client.DownloadToFile(ctx, downloadable(m), media.NewCapped(f, autoMax+1<<10)), f.Close())
		if err == nil {
			return core.PreviewFile, nil
		}
		if len(inside) == 0 {
			return 0, offline(err)
		}
	}
	if len(inside) == 0 {
		return 0, core.ErrOffline
	}
	return kind, os.WriteFile(path, inside, 0o600)
}

// mediaClient is the part of whatsmeow that downloads need.
type mediaClient interface {
	DownloadToFile(ctx context.Context, msg whatsmeow.DownloadableMessage, file whatsmeow.File) error
	SendMediaRetryReceipt(ctx context.Context, message *types.MessageInfo, mediaKey []byte) error
}

// phoneWait is how long a phone gets to upload a file again.
var phoneWait = 45 * time.Second

func downloadable(m *waE2E.Message) whatsmeow.DownloadableMessage {
	switch {
	case m.ImageMessage != nil:
		return m.ImageMessage
	case m.VideoMessage != nil:
		return m.VideoMessage
	case m.AudioMessage != nil:
		return m.AudioMessage
	case m.DocumentMessage != nil:
		return m.DocumentMessage
	case m.StickerMessage != nil:
		return m.StickerMessage
	}
	return nil
}

// download gets a file. WhatsApp's servers keep files for some weeks; after
// that the user's own phone is asked to upload it once more.
func (a *Adapter) download(ctx context.Context, client mediaClient, q core.Message, m *waE2E.Message, path string) error {
	dm := downloadable(m)
	if dm == nil {
		return errors.New("this kind of file cannot be downloaded")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	most := int64(unknownMax)
	if l, ok := dm.(interface{ GetFileLength() uint64 }); ok && l.GetFileLength() > 0 && l.GetFileLength() < 1<<40 {
		most = int64(l.GetFileLength()) + 1<<20
	}
	to := media.NewCapped(f, most)
	err = client.DownloadToFile(ctx, dm, to)
	var gone whatsmeow.DownloadHTTPError
	if !errors.As(err, &gone) || gone.StatusCode != 403 && gone.StatusCode != 404 && gone.StatusCode != 410 {
		return offline(err)
	}
	fresh, err := a.askPhone(ctx, client, q, dm.GetMediaKey())
	if err != nil {
		return err
	}
	r := dm.(proto.Message).ProtoReflect()
	r.Set(r.Descriptor().Fields().ByName("directPath"), protoreflect.ValueOfString(fresh))
	if _, err := to.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := to.Truncate(0); err != nil {
		return err
	}
	if err := client.DownloadToFile(ctx, dm, to); err != nil {
		return fmt.Errorf("your phone sent the file again, but it did not arrive: %w", offline(err))
	}
	return nil
}

// askPhone returns the new place of a file.
func (a *Adapter) askPhone(ctx context.Context, client mediaClient, q core.Message, key []byte) (string, error) {
	chat, err := parseJID(strings.TrimPrefix(q.ChatID, chatIDPrefix))
	if err != nil {
		return "", err
	}
	id := strings.TrimPrefix(q.ID, chatIDPrefix)
	info := &types.MessageInfo{ID: types.MessageID(id), MessageSource: types.MessageSource{Chat: chat, IsFromMe: q.Out, IsGroup: chat.Server == types.GroupServer}}
	info.Sender, _ = parseJID(q.Sender.ID)
	answer := make(chan *events.MediaRetry, 1)
	a.mu.Lock()
	if a.retries == nil {
		a.retries = map[string]chan *events.MediaRetry{}
	}
	a.retries[id] = answer
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.retries, id)
		a.mu.Unlock()
	}()
	if err := client.SendMediaRetryReceipt(ctx, info, key); err != nil {
		return "", offline(err)
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(phoneWait):
		return "", errors.New("WhatsApp no longer stores this file and your phone did not answer. Open WhatsApp on the phone")
	case e := <-answer:
		n, err := whatsmeow.DecryptMediaRetryNotification(e, key)
		if errors.Is(err, whatsmeow.ErrMediaNotAvailableOnPhone) || err == nil && n.GetResult() == waMmsRetry.MediaRetryNotification_NOT_FOUND {
			return "", errors.New("WhatsApp and your phone no longer have this file")
		}
		if err != nil {
			return "", fmt.Errorf("your phone could not send the file again: %w", err)
		}
		if n.GetResult() != waMmsRetry.MediaRetryNotification_SUCCESS || n.GetDirectPath() == "" {
			return "", errors.New("your phone could not send the file again")
		}
		return n.GetDirectPath(), nil
	}
}

// online returns the client, or core.ErrOffline when sending cannot work.
func (a *Adapter) online() (*whatsmeow.Client, error) {
	a.mu.Lock()
	client, paired := a.client, a.paired
	a.mu.Unlock()
	if !paired || client == nil || !client.IsConnected() || !client.IsLoggedIn() {
		return nil, fmt.Errorf("WhatsApp is not connected: %w", core.ErrOffline)
	}
	return client, nil
}

// offline marks connection problems so the outbox waits instead of giving up.
func offline(err error) error {
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %w", core.ErrOffline, err)
	}
	return err
}
