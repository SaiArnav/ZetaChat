package telegram

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

// onUpdate receives everything Telegram pushes: new messages go to Updates,
// all other changes become events.
func (a *Adapter) onUpdate(_ context.Context, u tg.UpdatesClass) error {
	switch u := u.(type) {
	case *tg.UpdateShortMessage:
		m := &tg.Message{Out: u.Out, ID: u.ID, PeerID: &tg.PeerUser{UserID: u.UserID}, Date: u.Date,
			Message: u.Message, Mentioned: u.Mentioned, ReplyTo: u.ReplyTo, Entities: u.Entities, TTLPeriod: u.TTLPeriod}
		if f, ok := u.GetFwdFrom(); ok {
			m.SetFwdFrom(f)
		}
		a.push(m)
	case *tg.UpdateShortChatMessage:
		m := &tg.Message{Out: u.Out, ID: u.ID, PeerID: &tg.PeerChat{ChatID: u.ChatID}, FromID: &tg.PeerUser{UserID: u.FromID},
			Date: u.Date, Message: u.Message, Mentioned: u.Mentioned, ReplyTo: u.ReplyTo, Entities: u.Entities, TTLPeriod: u.TTLPeriod}
		if f, ok := u.GetFwdFrom(); ok {
			m.SetFwdFrom(f)
		}
		a.push(m)
	case *tg.UpdateShort:
		a.one(u.Update)
	case *tg.UpdatesTooLong:
		a.emit(core.Event{Kind: core.EventReload}) // too much happened; read the list again
	case *tg.Updates:
		a.buildIndex(u.Users, u.Chats)
		a.refreshPeers(u.Users, u.Chats)
		for _, x := range u.Updates {
			a.one(x)
		}
	case *tg.UpdatesCombined:
		a.buildIndex(u.Users, u.Chats)
		a.refreshPeers(u.Users, u.Chats)
		for _, x := range u.Updates {
			a.one(x)
		}
	}
	return nil
}

func ids(ns []int) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = strconv.Itoa(n)
	}
	return out
}

func (a *Adapter) one(u tg.UpdateClass) {
	switch u := u.(type) {
	case *tg.UpdateNewMessage:
		a.push(u.Message)
	case *tg.UpdateNewChannelMessage:
		a.push(u.Message)
	case *tg.UpdateEditMessage:
		a.edited(u.Message)
	case *tg.UpdateEditChannelMessage:
		a.edited(u.Message)
	case *tg.UpdateDeleteMessages:
		a.emit(core.Event{Kind: core.EventDeleted, MessageIDs: ids(u.Messages)})
	case *tg.UpdateDeleteChannelMessages:
		a.emit(core.Event{Kind: core.EventDeleted, ChatID: "s" + fmt.Sprint(u.ChannelID), MessageIDs: ids(u.Messages)})
	case *tg.UpdateReadHistoryOutbox:
		a.readBy(chatIDFor(u.Peer), u.MaxID)
	case *tg.UpdateReadChannelOutbox:
		a.readBy("s"+fmt.Sprint(u.ChannelID), u.MaxID)
	case *tg.UpdateReadHistoryInbox:
		a.change(chatIDFor(u.Peer), func(c *core.Chat) { c.UnreadCount, c.MarkedUnread = u.StillUnreadCount, false })
	case *tg.UpdateReadChannelInbox:
		a.change("s"+fmt.Sprint(u.ChannelID), func(c *core.Chat) { c.UnreadCount, c.MarkedUnread = u.StillUnreadCount, false })
	case *tg.UpdateMessageReactions:
		r := reactions(u.Reactions)
		if r == nil {
			r = []core.Reaction{}
		}
		a.emit(core.Event{Kind: core.EventReaction, ChatID: chatIDFor(u.Peer), MessageIDs: []string{strconv.Itoa(u.MsgID)}, Reactions: r})
	case *tg.UpdateUserStatus:
		a.mu.Lock()
		a.setStatusLocked(u.UserID, u.Status)
		s, ok := a.seen[u.UserID]
		a.mu.Unlock()
		if ok {
			a.emit(core.Event{Kind: core.EventPresence, ChatID: "u" + fmt.Sprint(u.UserID), On: s.online, At: s.last, Text: s.about})
		}
	case *tg.UpdateUserTyping:
		a.typing("u"+fmt.Sprint(u.UserID), &tg.PeerUser{UserID: u.UserID}, u.Action)
	case *tg.UpdateChatUserTyping:
		a.typing("g"+fmt.Sprint(u.ChatID), u.FromID, u.Action)
	case *tg.UpdateChannelUserTyping:
		a.typing("s"+fmt.Sprint(u.ChannelID), u.FromID, u.Action)
	case *tg.UpdateDialogPinned:
		if p, ok := u.Peer.(*tg.DialogPeer); ok {
			a.change(chatIDFor(p.Peer), func(c *core.Chat) { c.Pinned = u.Pinned })
		}
	case *tg.UpdateDialogUnreadMark:
		if p, ok := u.Peer.(*tg.DialogPeer); ok {
			a.change(chatIDFor(p.Peer), func(c *core.Chat) { c.MarkedUnread = u.Unread })
		}
	case *tg.UpdateNotifySettings:
		if p, ok := u.Peer.(*tg.NotifyPeer); ok {
			a.change(chatIDFor(p.Peer), func(c *core.Chat) { c.MutedUntil = muteTime(u.NotifySettings) })
		}
	case *tg.UpdateDialogFilters, *tg.UpdateDialogFilter:
		a.emit(core.Event{Kind: core.EventReload})
	case *tg.UpdateFolderPeers:
		for _, p := range u.FolderPeers {
			a.change(chatIDFor(p.Peer), func(c *core.Chat) { c.Archived = p.FolderID == 1 })
		}
	case *tg.UpdateChannel, *tg.UpdateChat:
		a.emit(core.Event{Kind: core.EventReload}) // joined, left, renamed or removed
	}
}

func (a *Adapter) edited(cls tg.MessageClass) {
	m, ok := a.mapMessage(cls)
	if !ok {
		return
	}
	if !m.Edited { // reactions and link previews arrive as "edits" too
		r := m.Reactions
		if r == nil {
			r = []core.Reaction{}
		}
		a.emit(core.Event{Kind: core.EventReaction, ChatID: m.ChatID, MessageIDs: []string{m.ID}, Reactions: r})
		return
	}
	a.emit(core.Event{Kind: core.EventEdited, ChatID: m.ChatID, MessageIDs: []string{m.ID}, Text: m.Text})
}

func (a *Adapter) readBy(chatID string, maxID int) {
	a.mu.Lock()
	a.readOut[chatID] = max(a.readOut[chatID], maxID)
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventReceipt, ChatID: chatID, UpTo: strconv.Itoa(maxID), Status: core.StatusRead})
}

func (a *Adapter) typing(chatID string, who tg.PeerClass, act tg.SendMessageActionClass) {
	_, stop := act.(*tg.SendMessageCancelAction)
	u, _ := a.senderName(who)
	a.emit(core.Event{Kind: core.EventTyping, ChatID: chatID, User: u, On: !stop})
}

func (a *Adapter) setStatusLocked(userID int64, s tg.UserStatusClass) {
	switch s := s.(type) {
	case *tg.UserStatusOnline:
		a.seen[userID] = presence{online: true}
	case *tg.UserStatusOffline:
		a.seen[userID] = presence{last: time.Unix(int64(s.WasOnline), 0)}
	// The person's privacy settings hide the time itself.
	case *tg.UserStatusRecently:
		a.seen[userID] = presence{about: "last seen recently"}
	case *tg.UserStatusLastWeek:
		a.seen[userID] = presence{about: "last seen within a week"}
	case *tg.UserStatusLastMonth:
		a.seen[userID] = presence{about: "last seen within a month"}
	}
}

func (a *Adapter) push(cls tg.MessageClass) {
	m, ok := a.mapMessage(cls)
	if !ok {
		return
	}
	a.mu.Lock()
	if c, known := a.chats[m.ChatID]; known {
		if !m.Out {
			c.UnreadCount++
		}
		c.UpdatedAt, c.LastMessage = m.Timestamp, &m
		a.chats[m.ChatID] = c
	}
	a.mu.Unlock()
	select {
	case a.updates <- m:
	default: // UI far behind; it re-reads history when the chat opens
	}
}
