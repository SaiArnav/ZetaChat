package telegram

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/telegram/message/styling"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

const (
	maxUpload = 2000 << 20 // Telegram's limit for ordinary accounts
	maxPhoto  = 10 << 20
)

// resolvePeer looks up the input peer for a core chatID. A chat this session
// has not met yet may only mean that the chat list has not been read.
func (a *Adapter) resolvePeer(chatID string) (tg.InputPeerClass, error) {
	p, err := a.peer(chatID)
	if err != nil {
		return nil, err
	}
	return p.inputPeer(), nil
}

func (a *Adapter) peer(chatID string) (peerInfo, error) {
	a.mu.Lock()
	p, ok := a.peers[chatID]
	loaded := a.dialogsLoaded
	a.mu.Unlock()
	if !ok && !loaded {
		if _, err := a.Chats(); err != nil {
			return p, err
		}
		a.mu.Lock()
		p, ok = a.peers[chatID]
		a.mu.Unlock()
	}
	if !ok {
		return p, ErrChatNotFound
	}
	return p, nil
}

// SendMessage sends a text message to a chat.
func (a *Adapter) SendMessage(chatID string, text string) error {
	_, err := a.Deliver(core.Outgoing{ChatID: chatID, Text: text, ClientID: fmt.Sprint(time.Now().UnixNano())})
	return err
}

// Deliver sends with a random_id derived from the outbox ID, so a retry of
// the same queued message is dropped by Telegram instead of doubled.
func (a *Adapter) Deliver(o core.Outgoing) (core.Message, error) {
	if err := core.GateSend(o.ChatID, o.Text); err != nil {
		return core.Message{}, err
	}
	raw, err := a.api()
	if err != nil {
		return core.Message{}, err
	}
	peer, err := a.resolvePeerOrUsername(o.ChatID)
	if err != nil {
		return core.Message{}, err
	}
	limit := time.Minute
	if o.Attachment != "" {
		limit = time.Hour
	}
	a.mu.Lock()
	ctx, cancel := context.WithTimeout(a.ctx, limit)
	sender := a.sender
	a.mu.Unlock()
	defer cancel()

	b := &sender.To(peer).Builder
	b = b.RandomID(randomIDFromClientID(o.ClientID))
	m := core.Message{Platform: a.plat, ChatID: o.ChatID, Text: o.Text, Out: true, ClientID: o.ClientID,
		Timestamp: time.Now(), Status: core.StatusSent, Mentions: o.Mentions}
	if self := a.Self(); self != nil {
		m.Sender = core.User{ID: fmt.Sprint(self.ID), Platform: a.plat, DisplayName: userName(self)}
	}
	if id, err := strconv.Atoi(o.ReplyTo); err == nil && id > 0 {
		b = b.Reply(id)
		m.ReplyTo = &core.Quote{ID: o.ReplyTo}
	}
	var res tg.UpdatesClass
	if o.Attachment != "" {
		opt, att, err := buildMedia(ctx, raw, o.Attachment, o.FileName(), o.Progress, a.styled(o.Text, o.Mentions))
		if err != nil {
			return core.Message{}, plain(err)
		}
		m.Attachments = []core.Attachment{att}
		res, err = b.Media(ctx, opt)
		if err != nil {
			return a.sendResult(m, err)
		}
	} else if res, err = b.StyledText(ctx, a.styled(o.Text, o.Mentions)...); err != nil {
		return a.sendResult(m, err)
	}
	if id := sentID(res); id != 0 {
		m.ID = strconv.Itoa(id)
	}
	return m, nil
}

// sentID finds the server's number for a message just sent. Zero is not an
// error: the server accepted the message either way.
func sentID(u tg.UpdatesClass) int {
	var list []tg.UpdateClass
	switch u := u.(type) {
	case *tg.UpdateShortSentMessage:
		return u.ID
	case *tg.Updates:
		list = u.Updates
	case *tg.UpdatesCombined:
		list = u.Updates
	}
	for _, x := range list {
		switch x := x.(type) {
		case *tg.UpdateMessageID:
			return x.ID
		case *tg.UpdateNewMessage:
			return x.Message.GetID()
		case *tg.UpdateNewChannelMessage:
			return x.Message.GetID()
		}
	}
	return 0
}

func (a *Adapter) sendResult(m core.Message, err error) (core.Message, error) {
	if tgerr.Is(err, "RANDOM_ID_DUPLICATE") {
		return m, nil // an earlier attempt got through; history brings its ID
	}
	return core.Message{}, plain(err)
}

// styled turns "@Name" of chosen members into real mentions. "@username"
// needs no help; Telegram links it itself.
func (a *Adapter) styled(text string, mentions []core.Mention) []message.StyledTextOption {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var out []message.StyledTextOption
	for text != "" {
		at, hit := len(text), core.Mention{}
		for _, m := range mentions {
			if i := strings.Index(text, "@"+m.Name); m.Name != "" && i >= 0 && (i < at || i == at && len(m.Name) > len(hit.Name)) {
				at, hit = i, m
			}
		}
		if at > 0 {
			out = append(out, styling.Plain(text[:at]))
		}
		if hit.Name == "" {
			break
		}
		a.mu.Lock()
		p := a.peers["u"+hit.ID]
		a.mu.Unlock()
		name := "@" + hit.Name
		if p.id != 0 {
			out = append(out, styling.MentionName(name, &tg.InputUser{UserID: p.id, AccessHash: p.accessHash}))
		} else {
			out = append(out, styling.Plain(name))
		}
		text = text[at+len(name):]
	}
	return out
}

// buildMedia uploads a file and picks the message type the receiving app
// shows inline: photo, video, music, voice note, GIF, or plain file.
func buildMedia(ctx context.Context, raw *tg.Client, path, name string, tell progress, caption []message.StyledTextOption) (message.MediaOption, core.Attachment, error) {
	in, err := media.Inspect(path)
	if err != nil {
		return nil, core.Attachment{}, err
	}
	att := core.Attachment{FileName: name, MimeType: in.Mime, SizeBytes: in.Size, URL: path,
		Kind: in.Kind, Width: in.Width, Height: in.Height, Seconds: int(in.Duration.Seconds() + 0.5)}
	if in.Size > maxUpload {
		return nil, att, fmt.Errorf("unsupported: file is larger than %d MB", maxUpload>>20)
	}
	up := uploader.NewUploader(raw).WithPartSize(uploader.MaximumPartSize).WithProgress(tell)
	if in.Kind == core.KindSticker && (len(caption) > 0 || in.Animated) {
		// Telegram's stickers have no text, and move in a format of their own.
		if in.Kind, att.Kind = core.KindPhoto, core.KindPhoto; in.Animated {
			in.Kind, in.Animated = core.KindFile, false
		}
	}
	photo := in.Kind == core.KindPhoto && !in.Animated && in.Size <= maxPhoto &&
		in.Width+in.Height <= 10000 && in.Width <= 20*in.Height && in.Height <= 20*in.Width
	if photo {
		var f tg.InputFileClass
		if in.Mime == "image/jpeg" || in.Mime == "image/png" {
			f, err = up.FromPath(ctx, path)
		} else {
			var data []byte
			if data, _, _, err = media.JPEG(path, 4096); err == nil {
				f, err = up.FromBytes(ctx, "photo.jpg", data)
			}
		}
		if err != nil {
			return nil, att, err
		}
		return message.UploadedPhoto(f, caption...), att, nil
	}
	f, err := up.FromPath(ctx, path)
	if err != nil {
		return nil, att, err
	}
	doc := message.UploadedDocument(f, caption...).Filename(name).MIME(in.Mime)
	switch {
	case in.Kind == core.KindSticker:
		return doc.Attributes(&tg.DocumentAttributeImageSize{W: in.Width, H: in.Height}).UploadedSticker(), att, nil
	case in.Animated:
		return doc.Attributes(&tg.DocumentAttributeAnimated{}), att, nil
	case in.Kind == core.KindVideo:
		if thumb := media.VideoThumb(path); thumb != nil {
			if t, err := up.FromBytes(ctx, "thumb.jpg", thumb); err == nil {
				doc = doc.Thumb(t)
			}
		}
		if in.Mime != "video/mp4" {
			break // Telegram only plays mp4 inline
		}
		return doc.Video().Duration(in.Duration).Resolution(in.Width, in.Height).SupportsStreaming(), att, nil
	case in.Kind == core.KindVoice:
		return doc.Voice().Duration(in.Duration), att, nil
	case in.Kind == core.KindAudio:
		return doc.Audio().Duration(in.Duration), att, nil
	}
	att.Kind = core.KindFile
	return doc.ForceFile(true), att, nil
}

func randomIDFromClientID(clientID string) int64 {
	sum := sha256.Sum256([]byte("zetachat:" + clientID))
	id := int64(binary.BigEndian.Uint64(sum[:8]) & 0x7fffffffffffffff)
	if id == 0 {
		id = 1
	}
	return id
}

// getMessages reads single messages; groups count theirs on their own.
func (a *Adapter) getMessages(ctx context.Context, raw *tg.Client, chatID string, ids []tg.InputMessageClass) (tg.MessagesMessagesClass, error) {
	if !strings.HasPrefix(chatID, "s") {
		return raw.MessagesGetMessages(ctx, ids)
	}
	p, err := a.peer(chatID)
	if err != nil {
		return nil, err
	}
	return raw.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{Channel: p.channel(), ID: ids})
}

// fetch reads one message again; file references in cached ones expire.
func (a *Adapter) fetch(ctx context.Context, raw *tg.Client, chatID, msgID string) (*tg.Message, error) {
	id, err := strconv.Atoi(msgID)
	if err != nil {
		return nil, fmt.Errorf("unknown message %q", msgID)
	}
	ids := []tg.InputMessageClass{&tg.InputMessageID{ID: id}}
	res, err := a.getMessages(ctx, raw, chatID, ids)
	if err != nil {
		return nil, plain(err)
	}
	msgs, _, _ := mapSearchResults(res)
	for _, m := range msgs {
		if m, ok := m.(*tg.Message); ok && m.ID == id {
			return m, nil
		}
	}
	return nil, fmt.Errorf("the message no longer exists on Telegram")
}

// Download saves an attachment to path. References to files expire, so the
// message is read again first, and once more if that was too late.
func (a *Adapter) Download(ctx context.Context, m core.Message, _ core.Attachment, path string) error {
	err := a.get(ctx, m, path, func(md tg.MessageMediaClass) file {
		switch md := md.(type) {
		case *tg.MessageMediaPhoto:
			if p, ok := md.Photo.(*tg.Photo); ok {
				typ, _, _, n := largest(p.Sizes)
				return photoAt(p, typ, n)
			}
		case *tg.MessageMediaDocument:
			if d, ok := md.Document.(*tg.Document); ok {
				return documentAt(d, "")
			}
		}
		return file{}
	})
	return err
}

// autoMax is the largest file fetched just to be seen in a chat.
const autoMax = 5 << 20

// Preview gets the smaller size that Telegram keeps of photos and videos.
func (a *Adapter) Preview(ctx context.Context, m core.Message, _ core.Attachment, path string) (core.PreviewKind, error) {
	kind := core.PreviewGood
	err := a.get(ctx, m, path, func(md tg.MessageMediaClass) file {
		switch md := md.(type) {
		case *tg.MessageMediaPhoto:
			if p, ok := md.Photo.(*tg.Photo); ok {
				return photoAt(p, smallSize(p.Sizes), 0)
			}
		case *tg.MessageMediaDocument:
			d, ok := md.Document.(*tg.Document)
			if !ok {
				return file{}
			}
			moving := d.MimeType == "application/x-tgsticker" || d.MimeType == "video/webm" && media.CanVideo()
			if (d.MimeType == "image/webp" || moving) && d.Size <= autoMax { // stickers
				kind = core.PreviewFile
				return documentAt(d, "")
			}
			if typ := smallSize(d.Thumbs); typ != "" {
				return documentAt(d, typ)
			}
			if strings.HasPrefix(d.MimeType, "image/") && d.Size <= autoMax {
				kind = core.PreviewFile
				return documentAt(d, "")
			}
		}
		return file{}
	})
	return kind, err
}

// smallSize is the smallest size that still looks sharp in a chat.
func smallSize(sizes []tg.PhotoSizeClass) string {
	typ, best := "", 0
	for _, s := range sizes {
		t, w, h, _ := largest([]tg.PhotoSizeClass{s})
		n := max(w, h)
		if t != "" && (best == 0 || best < 600 && n > best || n >= 600 && n < best) {
			typ, best = t, n
		}
	}
	return typ
}

func photoAt(p *tg.Photo, size string, bytes int64) file {
	return file{dc: p.DCID, size: bytes, at: &tg.InputPhotoFileLocation{ID: p.ID, AccessHash: p.AccessHash, FileReference: p.FileReference, ThumbSize: size}}
}

func documentAt(d *tg.Document, size string) file {
	n := d.Size
	if size != "" {
		n = 0
	}
	return file{dc: d.DCID, size: n, at: &tg.InputDocumentFileLocation{ID: d.ID, AccessHash: d.AccessHash, FileReference: d.FileReference, ThumbSize: size}}
}

// file is one stored file: where it is and how big, 0 = not known.
type file struct {
	at   tg.InputFileLocationClass
	dc   int
	size int64
}

// patient asks for the parts of a file. The library asks again for ever when no
// answer comes, and sleeps as long as Telegram tells it to; here both end, so
// that the user hears what is going on.
type patient struct {
	*tg.Client
	threads int32
	silent  atomic.Int32 // questions without an answer since the last one
}

// errSilent: again and again nothing came.
var errSilent = errors.New("Telegram does not answer when asked for this file")

func (p *patient) UploadGetFile(ctx context.Context, r *tg.UploadGetFileRequest) (tg.UploadFileClass, error) {
	one, stop := context.WithTimeout(ctx, 25*time.Second)
	defer stop()
	f, err := p.Client.UploadGetFile(one, r)
	if d, ok := tgerr.AsFloodWait(err); ok && d > 20*time.Second {
		return nil, plainErr{"Telegram asks to wait " + wait(d) + " before it gives more files", errors.New(err.Error())}
	}
	if err == nil {
		p.silent.Store(0)
	} else if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) && p.silent.Add(1) >= 2*p.threads {
		return nil, errSilent
	}
	return f, err
}

const partSize = 512 << 10 // what the downloader asks for at once

// get downloads the file that pick chooses from the message. An old reference
// is read again once, and a connection that fails is replaced once.
func (a *Adapter) get(ctx context.Context, m core.Message, path string, pick func(tg.MessageMediaClass) file) error {
	raw, err := a.api()
	if err != nil {
		return err
	}
	from, again, other := raw, false, false
	for {
		msg, err := a.fetch(ctx, raw, m.ChatID, m.ID)
		if err != nil {
			return plain(err)
		}
		f := pick(msg.Media)
		if f.at == nil {
			return plainErr{"Telegram no longer has this file", nil}
		}
		threads := 1
		if f.size > 2*partSize {
			threads = 4
		}
		_, err = downloader.NewDownloader().Download(&patient{Client: from, threads: int32(threads)}, f.at).WithThreads(threads).ToPath(ctx, path)
		if err == nil {
			if st, err := os.Stat(path); err == nil && st.Size() == 0 {
				return plainErr{"Telegram sent an empty file", nil}
			}
			return nil
		}
		e, coded := tgerr.As(err)
		var told plainErr      // to wait
		var disk *os.PathError // nothing that Telegram can help with
		switch {
		case ctx.Err() != nil || errors.As(err, &told) || errors.As(err, &disk):
		case coded && strings.HasPrefix(e.Type, "FILE_REFERENCE"):
			if !again {
				again = true
				continue
			}
			return plainErr{"Telegram did not give access to this file. Open the chat again, then try once more", err}
		case !other && a.fresh != nil && f.dc != 0 && (!coded || e.Code == 401 || e.Code >= 500):
			// Files live in other data centres; the connection there is one the
			// library keeps for good, also when it no longer works.
			log.Printf("telegram: file from data centre %d: %v; trying a new connection", f.dc, err)
			c, done, ferr := a.fresh(ctx, f.dc)
			if ferr != nil {
				return plain(ferr)
			}
			defer done()
			from, other = c, true
			continue
		}
		return plain(err)
	}
}

// progress passes the uploader's steps on.
type progress func(done, total int64)

func (p progress) Chunk(_ context.Context, s uploader.ProgressState) error {
	if p != nil {
		p(s.Uploaded, s.Total)
	}
	return nil
}
