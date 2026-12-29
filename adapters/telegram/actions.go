package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/telegram/message/unpack"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
)

func (p peerInfo) channel() *tg.InputChannel {
	return &tg.InputChannel{ChannelID: p.id, AccessHash: p.accessHash}
}

// call resolves a chat and runs one bounded request against it.
func (a *Adapter) call(chatID string, f func(ctx context.Context, raw *tg.Client, p peerInfo) error) error {
	raw, err := a.api()
	if err != nil {
		return err
	}
	p, err := a.peer(chatID)
	if err != nil {
		return err
	}
	ctx, cancel := a.short()
	defer cancel()
	return plain(f(ctx, raw, p))
}

func msgNo(id string) (int, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return 0, fmt.Errorf("this message has not reached Telegram yet")
	}
	return n, nil
}

func (a *Adapter) EditMessage(chatID, msgID, text string) error {
	id, err := msgNo(msgID)
	if err != nil {
		return err
	}
	return a.call(chatID, func(ctx context.Context, _ *tg.Client, p peerInfo) error {
		_, err := a.sender.To(p.inputPeer()).Edit(id).Text(ctx, text)
		if err == nil {
			a.emit(core.Event{Kind: core.EventEdited, ChatID: chatID, MessageIDs: []string{msgID}, Text: text})
		}
		return err
	})
}

func (a *Adapter) DeleteMessage(chatID, msgID string, forEveryone bool) error {
	id, err := msgNo(msgID)
	if err != nil {
		return err
	}
	return a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		var err error
		if p.kind == "channel" {
			if !forEveryone {
				return nil // Telegram has no "only for me" here; the app hides it locally
			}
			_, err = raw.ChannelsDeleteMessages(ctx, &tg.ChannelsDeleteMessagesRequest{Channel: p.channel(), ID: []int{id}})
		} else {
			_, err = raw.MessagesDeleteMessages(ctx, &tg.MessagesDeleteMessagesRequest{Revoke: forEveryone, ID: []int{id}})
		}
		if err == nil && forEveryone {
			a.emit(core.Event{Kind: core.EventDeleted, ChatID: chatID, MessageIDs: []string{msgID}})
		}
		return err
	})
}

func (a *Adapter) React(chatID, msgID, emoji string) error {
	id, err := msgNo(msgID)
	if err != nil {
		return err
	}
	return a.call(chatID, func(ctx context.Context, _ *tg.Client, p peerInfo) error {
		var r []tg.ReactionClass
		if emoji != "" {
			r = append(r, &tg.ReactionEmoji{Emoticon: strings.TrimSuffix(emoji, "\ufe0f")})
		}
		u, err := a.sender.To(p.inputPeer()).Reaction(ctx, id, r...)
		if err != nil {
			return err
		}
		return a.onUpdate(ctx, u) // the reply carries the new totals
	})
}

func (a *Adapter) ForwardMessage(from, msgID, to string) (core.Message, error) {
	id, err := msgNo(msgID)
	if err != nil {
		return core.Message{}, err
	}
	src, err := a.resolvePeer(from)
	if err != nil {
		return core.Message{}, err
	}
	var out core.Message
	err = a.call(to, func(ctx context.Context, _ *tg.Client, p peerInfo) error {
		m, err := unpack.MessageClass(a.sender.To(p.inputPeer()).ForwardIDs(src, id).Send(ctx))
		if err == nil {
			out, _ = a.mapMessage(m)
		}
		return err
	})
	return out, err
}

func (a *Adapter) SendTyping(chatID string, typing bool) error {
	return a.call(chatID, func(ctx context.Context, _ *tg.Client, p peerInfo) error {
		b := a.sender.To(p.inputPeer()).TypingAction()
		if typing {
			return b.Typing(ctx)
		}
		return b.Cancel(ctx)
	})
}

// SetActive tells Telegram whether the user is looking at the app.
func (a *Adapter) SetActive(on bool) {
	if raw, err := a.api(); err == nil {
		ctx, cancel := a.short()
		defer cancel()
		_, _ = raw.AccountUpdateStatus(ctx, !on)
	}
}

// WatchPresence reports a contact's state now; later changes arrive as updates.
func (a *Adapter) WatchPresence(chatID string) {
	if !strings.HasPrefix(chatID, "u") {
		return
	}
	_ = a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		us, err := raw.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUser{UserID: p.id, AccessHash: p.accessHash}})
		if err != nil {
			return err
		}
		a.refreshPeers(us, nil)
		a.mu.Lock()
		s, ok := a.seen[p.id]
		a.mu.Unlock()
		if ok {
			a.emit(core.Event{Kind: core.EventPresence, ChatID: chatID, On: s.online, At: s.last, Text: s.about})
		}
		return nil
	})
}

// MarkChatRead clears the unread counter on the server up to lastMsgID.
func (a *Adapter) MarkChatRead(chatID, lastMsgID string) error {
	maxID := 0 // everything
	if n, err := strconv.Atoi(lastMsgID); err == nil && n > 0 {
		maxID = n
	}
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		if p.kind == "channel" {
			_, err := raw.ChannelsReadHistory(ctx, &tg.ChannelsReadHistoryRequest{Channel: p.channel(), MaxID: maxID})
			return err
		}
		_, err := raw.MessagesReadHistory(ctx, &tg.MessagesReadHistoryRequest{Peer: p.inputPeer(), MaxID: maxID})
		return err
	})
	if err == nil {
		a.change(chatID, func(c *core.Chat) { c.UnreadCount = 0 })
	}
	return err
}

// change updates the remembered chat and tells the UI.
func (a *Adapter) change(chatID string, f func(*core.Chat)) {
	a.mu.Lock()
	c, ok := a.chats[chatID]
	if ok {
		f(&c)
		a.chats[chatID] = c
	}
	a.mu.Unlock()
	if ok {
		a.emit(core.Event{Kind: core.EventChat, ChatID: chatID, Chat: &c})
	} else {
		a.emit(core.Event{Kind: core.EventReload})
	}
}

func (a *Adapter) SetPinned(chatID string, on bool) error {
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		_, err := raw.MessagesToggleDialogPin(ctx, &tg.MessagesToggleDialogPinRequest{Pinned: on, Peer: &tg.InputDialogPeer{Peer: p.inputPeer()}})
		return err
	})
	if err == nil {
		a.change(chatID, func(c *core.Chat) { c.Pinned = on })
	}
	return err
}

func (a *Adapter) SetArchived(chatID string, on bool) error {
	folder := 0
	if on {
		folder = 1
	}
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		_, err := raw.FoldersEditPeerFolders(ctx, []tg.InputFolderPeer{{Peer: p.inputPeer(), FolderID: folder}})
		return err
	})
	if err == nil {
		a.change(chatID, func(c *core.Chat) {
			c.Archived = on
			c.Pinned = c.Pinned && !on
		})
	}
	return err
}

func (a *Adapter) SetMuted(chatID string, until time.Time) error {
	var s tg.InputPeerNotifySettings
	switch {
	case until.IsZero():
		s.SetMuteUntil(0)
	case !until.Before(core.MuteForever):
		s.SetMuteUntil(1<<31 - 1)
	default:
		s.SetMuteUntil(int(until.Unix()))
	}
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		_, err := raw.AccountUpdateNotifySettings(ctx, &tg.AccountUpdateNotifySettingsRequest{
			Peer: &tg.InputNotifyPeer{Peer: p.inputPeer()}, Settings: s})
		return err
	})
	if err == nil {
		a.change(chatID, func(c *core.Chat) { c.MutedUntil = until })
	}
	return err
}

func (a *Adapter) SetUnread(chatID string, on bool) error {
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		_, err := raw.MessagesMarkDialogUnread(ctx, &tg.MessagesMarkDialogUnreadRequest{Unread: on, Peer: &tg.InputDialogPeer{Peer: p.inputPeer()}})
		return err
	})
	if err == nil {
		a.change(chatID, func(c *core.Chat) { c.MarkedUnread = on })
	}
	return err
}

// ClearHistory empties the chat for this account only.
func (a *Adapter) ClearHistory(chatID string) error {
	return a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		if p.kind == "channel" {
			_, err := raw.ChannelsDeleteHistory(ctx, &tg.ChannelsDeleteHistoryRequest{Channel: p.channel()})
			return err
		}
		for { // the server deletes in batches
			res, err := raw.MessagesDeleteHistory(ctx, &tg.MessagesDeleteHistoryRequest{JustClear: true, Peer: p.inputPeer()})
			if err != nil || res.Offset == 0 {
				return err
			}
		}
	})
}

func (a *Adapter) Group(chatID string) (core.GroupInfo, error) {
	var g core.GroupInfo
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		g.Name = p.title
		self := a.Self()
		add := func(userID int64, admin, owner bool) {
			u, _ := a.senderName(&tg.PeerUser{UserID: userID})
			g.Members = append(g.Members, core.Member{User: u, Admin: admin || owner, Owner: owner, Self: self != nil && self.ID == userID})
		}
		invite := func(e tg.ExportedChatInviteClass) {
			if x, ok := e.(*tg.ChatInviteExported); ok {
				g.InviteLink = x.Link
			}
		}
		switch p.kind {
		case "chat":
			full, err := raw.MessagesGetFullChat(ctx, p.id)
			if err != nil {
				return err
			}
			a.buildIndex(full.Users, full.Chats)
			a.refreshPeers(full.Users, full.Chats)
			f, ok := full.FullChat.(*tg.ChatFull)
			if !ok {
				return nil
			}
			g.Description = f.About
			invite(f.ExportedInvite)
			if ps, ok := f.Participants.(*tg.ChatParticipants); ok {
				for _, m := range ps.Participants {
					_, admin := m.(*tg.ChatParticipantAdmin)
					_, owner := m.(*tg.ChatParticipantCreator)
					add(m.GetUserID(), admin, owner)
				}
			}
			g.Total = len(g.Members)
		case "channel":
			full, err := raw.ChannelsGetFullChannel(ctx, p.channel())
			if err != nil {
				return err
			}
			a.buildIndex(full.Users, full.Chats)
			if f, ok := full.FullChat.(*tg.ChannelFull); ok {
				g.Description, g.Total = f.About, f.ParticipantsCount
				invite(f.ExportedInvite)
				if !f.CanViewParticipants {
					return nil
				}
			}
			res, err := raw.ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{
				Channel: p.channel(), Filter: &tg.ChannelParticipantsRecent{}, Limit: 200})
			if tgerr.Is(err, "CHAT_ADMIN_REQUIRED") {
				return nil // members are hidden; the rest is still useful
			}
			if err != nil {
				return err
			}
			if ps, ok := res.(*tg.ChannelsChannelParticipants); ok {
				a.buildIndex(ps.Users, ps.Chats)
				a.refreshPeers(ps.Users, ps.Chats)
				for _, m := range ps.Participants {
					switch m := m.(type) {
					case *tg.ChannelParticipantCreator:
						add(m.UserID, true, true)
					case *tg.ChannelParticipantAdmin:
						add(m.UserID, true, false)
					case *tg.ChannelParticipantSelf:
						add(m.UserID, false, false)
					case *tg.ChannelParticipant:
						add(m.UserID, false, false)
					}
				}
			}
			g.Total = max(g.Total, len(g.Members))
		default:
			return core.ErrUnsupported
		}
		return nil
	})
	return g, err
}

func (a *Adapter) LeaveGroup(chatID string) error {
	err := a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		if p.kind == "channel" {
			_, err := raw.ChannelsLeaveChannel(ctx, p.channel())
			return err
		}
		_, err := raw.MessagesDeleteChatUser(ctx, &tg.MessagesDeleteChatUserRequest{ChatID: p.id, UserID: &tg.InputUserSelf{}})
		return err
	})
	if err == nil {
		a.change(chatID, func(c *core.Chat) { c.Left = true })
	}
	return err
}

// JoinGroup accepts t.me links and @names.
func (a *Adapter) JoinGroup(link string) error {
	raw, err := a.api()
	if err != nil {
		return err
	}
	ctx, cancel := a.short()
	defer cancel()
	ref := strings.TrimSpace(link)
	for _, p := range []string{"https://", "http://", "t.me/", "telegram.me/", "@"} {
		ref = strings.TrimPrefix(ref, p)
	}
	ref = strings.TrimRight(ref, "/")
	hash, private := strings.CutPrefix(ref, "+")
	if !private {
		hash, private = strings.CutPrefix(ref, "joinchat/")
	}
	if private {
		_, err = raw.MessagesImportChatInvite(ctx, hash)
	} else {
		var peer tg.InputPeerClass
		if peer, err = a.resolveUsername(ctx, ref); err != nil {
			return err
		}
		ch, ok := peer.(*tg.InputPeerChannel)
		if !ok {
			return fmt.Errorf("@%s is a person, not a group", ref)
		}
		_, err = raw.ChannelsJoinChannel(ctx, &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash})
	}
	if err != nil {
		return plain(err)
	}
	a.emit(core.Event{Kind: core.EventReload})
	return nil
}
