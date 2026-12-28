package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

// otherMedia names what a terminal cannot show, so it never vanishes.
func otherMedia(m tg.MessageMediaClass) string {
	switch m := m.(type) {
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive:
		return "Location"
	case *tg.MessageMediaVenue:
		return "Location: " + m.Title
	case *tg.MessageMediaPoll:
		return "Poll: " + m.Poll.Question.Text
	case *tg.MessageMediaContact:
		return "Contact: " + strings.TrimSpace(m.FirstName+" "+m.LastName) + " " + m.PhoneNumber
	case *tg.MessageMediaDice:
		return m.Emoticon
	case *tg.MessageMediaStory:
		return "Story"
	case nil:
		return ""
	}
	return "Unsupported message. Open it on your phone"
}

func (a *Adapter) serviceText(m *tg.MessageService) string {
	switch act := m.Action.(type) {
	case *tg.MessageActionChatCreate:
		return "created the group"
	case *tg.MessageActionChannelCreate:
		return "created " + act.Title
	case *tg.MessageActionChatEditTitle:
		return "renamed the group to " + act.Title
	case *tg.MessageActionChatEditPhoto:
		return "changed the group photo"
	case *tg.MessageActionChatAddUser:
		var names []string
		for _, id := range act.Users {
			u, _ := a.senderName(&tg.PeerUser{UserID: id})
			names = append(names, u.DisplayName)
		}
		return "added " + strings.Join(names, ", ")
	case *tg.MessageActionChatJoinedByLink, *tg.MessageActionChatJoinedByRequest:
		return "joined the group"
	case *tg.MessageActionChatDeleteUser:
		u, _ := a.senderName(&tg.PeerUser{UserID: act.UserID})
		return "removed " + u.DisplayName
	case *tg.MessageActionPinMessage:
		return "pinned a message"
	case *tg.MessageActionPhoneCall:
		return "Phone call"
	case *tg.MessageActionContactSignUp:
		return "joined Telegram"
	}
	return ""
}

// mapMessage converts a tg.MessageClass to core.Message.
func (a *Adapter) mapMessage(cls tg.MessageClass) (core.Message, bool) {
	if s, ok := cls.(*tg.MessageService); ok {
		text := a.serviceText(s)
		chatID := chatIDFor(s.PeerID)
		if text == "" || chatID == "" {
			return core.Message{}, false
		}
		return core.Message{ID: strconv.Itoa(s.ID), Platform: a.plat, ChatID: chatID, Text: text, Out: s.Out,
			Sender: a.from(s.PeerID, s.FromID, s.Out), Timestamp: time.Unix(int64(s.Date), 0), Status: core.StatusSent}, true
	}
	tm, ok := cls.(*tg.Message)
	if !ok {
		return core.Message{}, false
	}
	chatID := chatIDFor(tm.PeerID)
	if chatID == "" {
		return core.Message{}, false
	}
	m := core.Message{
		ID: strconv.Itoa(tm.ID), Platform: a.plat, ChatID: chatID,
		Sender: a.from(tm.PeerID, tm.FromID, tm.Out), Text: tm.Message,
		Timestamp: time.Unix(int64(tm.Date), 0), Out: tm.Out,
		Attachments: attachments(tm.Media), Status: core.StatusSent,
		Edited: tm.EditDate != 0 && !tm.EditHide, MentionsMe: tm.Mentioned,
		Reactions: reactions(tm.Reactions),
	}
	if m.Text == "" && len(m.Attachments) == 0 {
		m.Text = otherMedia(tm.Media)
	}
	if _, ok := tm.GetFwdFrom(); ok {
		m.Forwarded = true
	}
	if h, ok := tm.ReplyTo.(*tg.MessageReplyHeader); ok && h.ReplyToMsgID != 0 {
		m.ReplyTo = &core.Quote{ID: strconv.Itoa(h.ReplyToMsgID), Text: h.QuoteText}
	}
	units := utf16.Encode([]rune(tm.Message))
	for _, e := range tm.Entities {
		if n, ok := e.(*tg.MessageEntityMentionName); ok && n.Offset >= 0 && n.Length > 0 && n.Offset+n.Length <= len(units) {
			m.Mentions = append(m.Mentions, core.Mention{ID: fmt.Sprint(n.UserID),
				Name: strings.TrimPrefix(string(utf16.Decode(units[n.Offset:n.Offset+n.Length])), "@")})
		}
	}
	a.mu.Lock()
	if m.Out && tm.ID <= a.readOut[chatID] {
		m.Status = core.StatusRead
	}
	a.mu.Unlock()
	return m, true
}

func (a *Adapter) from(peer, from tg.PeerClass, out bool) core.User {
	if from == nil {
		from = peer
		if self := a.Self(); out && self != nil {
			if _, channel := peer.(*tg.PeerChannel); !channel {
				from = &tg.PeerUser{UserID: self.ID}
			}
		}
	}
	u, _ := a.senderName(from)
	return u
}

func reactions(r tg.MessageReactions) []core.Reaction {
	var out []core.Reaction
	for _, c := range r.Results {
		emoji := "✨" // custom emoji have no text form
		switch e := c.Reaction.(type) {
		case *tg.ReactionEmoji:
			emoji = e.Emoticon
		case *tg.ReactionPaid:
			emoji = "⭐"
		}
		_, mine := c.GetChosenOrder()
		out = append(out, core.Reaction{Emoji: emoji, Count: c.Count, Mine: mine})
	}
	return out
}

func attachments(m tg.MessageMediaClass) []core.Attachment {
	switch m := m.(type) {
	case *tg.MessageMediaPhoto:
		at := core.Attachment{FileName: "photo.jpg", MimeType: "image/jpeg", Kind: core.KindPhoto}
		if p, ok := m.Photo.(*tg.Photo); ok {
			_, at.Width, at.Height, at.SizeBytes = largest(p.Sizes)
		}
		return []core.Attachment{at}
	case *tg.MessageMediaDocument:
		d, ok := m.Document.(*tg.Document)
		if !ok {
			return []core.Attachment{{FileName: "expired file", Kind: core.KindFile}}
		}
		at := core.Attachment{MimeType: d.MimeType, SizeBytes: d.Size, Kind: core.KindFile}
		for _, attr := range d.Attributes {
			switch v := attr.(type) {
			case *tg.DocumentAttributeFilename:
				at.FileName = v.FileName
			case *tg.DocumentAttributeVideo:
				if at.Kind == core.KindFile {
					at.Kind = core.KindVideo
				}
				at.Width, at.Height, at.Seconds = v.W, v.H, int(v.Duration+0.5)
			case *tg.DocumentAttributeAudio:
				at.Kind, at.Seconds = core.KindAudio, v.Duration
				if v.Voice {
					at.Kind = core.KindVoice
				}
			case *tg.DocumentAttributeSticker:
				at.Kind = core.KindSticker
			case *tg.DocumentAttributeImageSize:
				at.Width, at.Height = v.W, v.H
				if at.Kind == core.KindFile && strings.HasPrefix(d.MimeType, "image/") {
					at.Kind = core.KindPhoto
				}
			}
		}
		if at.FileName == "" {
			at.FileName = string(at.Kind) + ext(d.MimeType)
		}
		return []core.Attachment{at}
	}
	return nil
}

func ext(mimeType string) string {
	base, _, _ := strings.Cut(mimeType, ";")
	switch base {
	case "audio/ogg":
		return ".ogg"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "video/mp4":
		return ".mp4"
	case "image/webp":
		return ".webp"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "application/pdf":
		return ".pdf"
	}
	return ""
}

// largest picks the best stored size of a photo.
func largest(sizes []tg.PhotoSizeClass) (typ string, w, h int, bytes int64) {
	for _, s := range sizes {
		var t string
		var sw, sh, sb int
		switch s := s.(type) {
		case *tg.PhotoSize:
			t, sw, sh, sb = s.Type, s.W, s.H, s.Size
		case *tg.PhotoSizeProgressive:
			t, sw, sh = s.Type, s.W, s.H
			for _, n := range s.Sizes {
				sb = max(sb, n)
			}
		}
		if sw*sh > w*h {
			typ, w, h, bytes = t, sw, sh, int64(sb)
		}
	}
	return
}

func muteTime(s tg.PeerNotifySettings) time.Time {
	t, ok := s.GetMuteUntil()
	switch {
	case !ok || t == 0:
		return time.Time{}
	case t >= 1<<31-1:
		return core.MuteForever
	}
	return time.Unix(int64(t), 0)
}

// chatFromDialog maps a dialog + top message to core.Chat.
func (a *Adapter) chatFromDialog(d *tg.Dialog, msgs []tg.MessageClass, idx entityIndex) (core.Chat, bool) {
	id := chatIDFor(d.Peer)
	if id == "" {
		return core.Chat{}, false
	}
	folder, _ := d.GetFolderID()
	c := core.Chat{ID: id, Platform: a.plat, Name: id, UnreadCount: d.UnreadCount, Pinned: d.Pinned,
		Archived: folder == 1, MarkedUnread: d.UnreadMark, MutedUntil: muteTime(d.NotifySettings)}
	switch p := d.Peer.(type) {
	case *tg.PeerUser:
		if u, ok := idx.users[p.UserID]; ok {
			c.Name = userName(u)
			if u.Self {
				c.Name = "Saved Messages"
			}
			if u.Phone != "" {
				c.Phone = "+" + u.Phone
			}
		}
	case *tg.PeerChat:
		c.IsGroup = true
		if g, ok := idx.basicG[p.ChatID]; ok {
			if g.MigratedTo != nil {
				return core.Chat{}, false // continues as a supergroup with its own dialog
			}
			c.Name, c.Left = g.Title, g.Left || g.Deactivated
		}
	case *tg.PeerChannel:
		if ch, ok := idx.channels[p.ChannelID]; ok {
			c.Name, c.IsGroup, c.Left = ch.Title, !ch.Broadcast, ch.Left
			c.ReadOnly = ch.Broadcast && !ch.Creator && !ch.AdminRights.PostMessages
		}
	}
	a.mu.Lock()
	a.readOut[id] = max(a.readOut[id], d.ReadOutboxMaxID)
	a.mu.Unlock()
	for _, cls := range msgs {
		if cls.GetID() != d.TopMessage {
			continue
		}
		if m, ok := a.mapMessage(cls); ok && m.ChatID == id {
			c.LastMessage, c.UpdatedAt = &m, m.Timestamp
			break
		}
	}
	return c, true
}

// Chats returns the user's dialogs, most recent first. It reads up to 500
// open chats and 100 archived ones.
func (a *Adapter) Chats() ([]core.Chat, error) {
	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.short()
	defer cancel()
	seen := map[string]bool{}
	var chats []core.Chat
	for folder, pages := range []int{5, 1} {
		req := &tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: 100}
		req.SetFolderID(folder)
		for page := 0; page < pages; page++ {
			got, more, err := a.dialogPage(ctx, raw, req)
			if err != nil {
				if len(chats) > 0 { // a partial list beats none
					break
				}
				return nil, plain(err)
			}
			for _, c := range got {
				if !seen[c.ID] {
					seen[c.ID] = true
					chats = append(chats, c)
				}
			}
			if !more {
				break
			}
		}
	}
	a.mu.Lock()
	a.dialogsLoaded = true
	for _, c := range chats {
		a.chats[c.ID] = c
	}
	a.mu.Unlock()
	sortChats(chats)
	return chats, nil
}

// dialogPage fetches one page and moves req to the next one.
func (a *Adapter) dialogPage(ctx context.Context, raw *tg.Client, req *tg.MessagesGetDialogsRequest) ([]core.Chat, bool, error) {
	res, err := raw.MessagesGetDialogs(ctx, req)
	if err != nil {
		return nil, false, err
	}
	d, ok := res.AsModified()
	if !ok {
		return nil, false, nil
	}
	users, ents, msgs := d.GetUsers(), d.GetChats(), d.GetMessages()
	a.buildIndex(users, ents)
	a.refreshPeers(users, ents)
	idx := newEntityIndex()
	idx.indexUsers(users)
	idx.indexChats(ents)
	var out []core.Chat
	var last *tg.Dialog
	for _, cls := range d.GetDialogs() {
		dlg, ok := cls.(*tg.Dialog)
		if !ok {
			continue
		}
		last = dlg
		if c, ok := a.chatFromDialog(dlg, msgs, idx); ok {
			out = append(out, c)
		}
	}
	slice, more := res.(*tg.MessagesDialogsSlice)
	if !more || last == nil || len(slice.Dialogs) < req.Limit {
		return out, false, nil
	}
	a.mu.Lock()
	peer := a.peers[chatIDFor(last.Peer)]
	a.mu.Unlock()
	req.ExcludePinned = true
	req.OffsetID, req.OffsetPeer = last.TopMessage, peer.inputPeer()
	for _, m := range msgs {
		if m.GetID() != last.TopMessage {
			continue
		}
		switch m := m.(type) {
		case *tg.Message:
			req.OffsetDate = m.Date
		case *tg.MessageService:
			req.OffsetDate = m.Date
		}
	}
	return out, req.OffsetDate != 0, nil
}

// Messages returns recent history for a chat, oldest first.
func (a *Adapter) Messages(chatID string) ([]core.Message, error) {
	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	peer, err := a.resolvePeerOrUsername(chatID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.short()
	defer cancel()
	hist, err := raw.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: peer, Limit: 100})
	if err != nil {
		return nil, plain(err)
	}
	messages, users, chats := mapSearchResults(hist)
	a.buildIndex(users, chats)
	a.refreshPeers(users, chats)
	byID := map[string]core.Message{}
	out := make([]core.Message, 0, len(messages))
	for i := len(messages) - 1; i >= 0; i-- { // history is newest first
		if m, ok := a.mapMessage(messages[i]); ok {
			byID[m.ID] = m
			if m.ReplyTo != nil {
				if q, ok := byID[m.ReplyTo.ID]; ok {
					m.ReplyTo.Sender = q.Sender.DisplayName
					if m.ReplyTo.Text == "" {
						m.ReplyTo.Text = q.Preview()
					}
				}
			}
			out = append(out, m)
		}
	}
	return out, nil
}
