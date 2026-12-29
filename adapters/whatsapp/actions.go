package whatsapp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
)

// chatID gives one person one chat: WhatsApp addresses the same contact by
// phone number or by hidden ID (LID), and the phone number wins if known.
func (a *Adapter) chatID(jid, alt types.JID) string {
	jid, alt = jid.ToNonAD(), alt.ToNonAD()
	if jid.Server == types.HiddenUserServer {
		if alt.Server == types.DefaultUserServer {
			jid = alt
		} else if a.resolveIdentity(jid, alt, "").phone != "" {
			a.mu.Lock()
			if pn := a.lidPN[jid]; !pn.IsEmpty() {
				jid = pn
			}
			a.mu.Unlock()
		}
	}
	return chatIDPrefix + jid.String()
}

func (a *Adapter) isSelf(j types.JID) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.isSelfLocked(j)
}

func (a *Adapter) isSelfLocked(j types.JID) bool {
	if j.IsEmpty() {
		return false
	}
	if j.User == a.selfJID.User && !a.selfJID.IsEmpty() {
		return true
	}
	return a.client != nil && a.client.Store != nil && j.User == a.client.Store.LID.User && j.Server == types.HiddenUserServer
}

func (a *Adapter) adminLocked(ps []types.GroupParticipant) bool {
	for _, p := range ps {
		if (p.IsAdmin || p.IsSuperAdmin) && (a.isSelfLocked(p.JID) || a.isSelfLocked(p.PhoneNumber)) {
			return true
		}
	}
	return false
}

func (a *Adapter) onMessage(e *events.Message) {
	info := e.Info
	if info.Chat.Server == types.BroadcastServer {
		return // status updates are not a conversation
	}
	a.rememberPushName(info.Sender, info.PushName)
	if !info.SenderAlt.IsEmpty() {
		a.rememberPushName(info.SenderAlt, info.PushName)
		a.rememberLIDMapping(info.Sender, info.SenderAlt)
	}
	alt := info.SenderAlt
	if info.IsFromMe {
		alt = info.RecipientAlt
		if !alt.IsEmpty() {
			a.rememberLIDMapping(info.Chat, alt)
		}
	}
	if info.IsGroup || info.Chat.Server == types.GroupServer {
		alt = types.JID{}
	}
	chatID := a.chatID(info.Chat, alt)
	content := unwrap(e.Message)
	user := core.User{ID: info.Sender.ToNonAD().String(), DisplayName: info.PushName}

	if r := content.GetReactionMessage(); r != nil {
		a.apply(core.Event{Kind: core.EventReaction, ChatID: chatID, MessageIDs: []string{chatIDPrefix + r.GetKey().GetID()},
			Emoji: r.GetText(), User: user, Mine: info.IsFromMe})
		return
	}
	if p := content.GetProtocolMessage(); p != nil {
		ids := []string{chatIDPrefix + p.GetKey().GetID()}
		switch p.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			a.apply(core.Event{Kind: core.EventDeleted, ChatID: chatID, MessageIDs: ids})
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			text, _ := extractContent(p.GetEditedMessage())
			a.apply(core.Event{Kind: core.EventEdited, ChatID: chatID, MessageIDs: ids, Text: text})
		case waE2E.ProtocolMessage_EPHEMERAL_SETTING:
			a.setTimer(chatID, p.GetEphemeralExpiration())
		}
		return
	}
	text, atts := extractContent(content)
	if text == "" && len(atts) == 0 {
		return
	}
	msg := core.Message{ID: chatIDPrefix + info.ID, Platform: a.plat, ChatID: chatID, Text: text, Attachments: atts,
		Timestamp: info.Timestamp.UTC(), Status: core.StatusSent, Out: info.IsFromMe}
	if info.IsFromMe {
		msg.Sender = a.selfUser()
	} else {
		idn := a.resolveIdentity(info.Sender, info.SenderAlt, info.PushName)
		msg.Sender = core.User{ID: info.Sender.ToNonAD().String(), Platform: a.plat, DisplayName: idn.name, Handle: idn.phone}
	}
	a.addContext(&msg, content)
	if n := contextOf(content).GetExpiration(); n > 0 {
		a.setTimer(chatID, n)
	}
	a.ingestMessage(msg, info)
	select {
	case a.updates <- msg:
	default: // UI far behind; the cache has it
	}
}

// apply folds an event into memory and cache, then tells the UI.
func (a *Adapter) apply(ev core.Event) {
	ev.Platform = a.plat
	a.mu.Lock()
	msgs := a.messages[strings.TrimPrefix(ev.ChatID, chatIDPrefix)]
	for i := range msgs {
		ev.Apply(&msgs[i])
	}
	cache := a.cache
	a.mu.Unlock()
	if cache != nil {
		if err := cache.ApplyEvent(ev); err != nil {
			a.logf("whatsapp cache event: %v", err)
		}
	}
	a.emit(ev)
}

func (a *Adapter) onReceipt(e *events.Receipt) {
	chatID := a.chatID(e.Chat, e.SenderAlt)
	var st core.MessageStatus
	switch e.Type {
	case types.ReceiptTypeDelivered:
		st = core.StatusDelivered
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		st = core.StatusRead
	case types.ReceiptTypeReadSelf:
	default:
		return
	}
	if e.IsFromMe || e.Type == types.ReceiptTypeReadSelf { // read on the phone
		if st != core.StatusDelivered {
			a.updateChat(e.Chat, func(c *core.Chat) { c.UnreadCount, c.MarkedUnread = 0, false })
		}
		return
	}
	if e.IsGroup || e.Chat.Server == types.GroupServer {
		// One member reading it is not "read by the group".
		st = core.StatusDelivered
	}
	ids := make([]string, len(e.MessageIDs))
	for i, id := range e.MessageIDs {
		ids[i] = chatIDPrefix + string(id)
	}
	a.apply(core.Event{Kind: core.EventReceipt, ChatID: chatID, MessageIDs: ids, Status: st})
}

// updateChat changes a known chat's flags, stores them and tells the UI.
func (a *Adapter) updateChat(jid types.JID, change func(*core.Chat)) {
	a.updateChatID(a.chatID(jid, types.JID{}), change)
}

func (a *Adapter) updateChatID(id string, change func(*core.Chat)) {
	a.mu.Lock()
	c, ok := a.chats[id]
	if !ok {
		a.mu.Unlock()
		return
	}
	change(&c)
	a.chats[id] = c
	a.mu.Unlock()
	a.persistChats([]core.Chat{c})
	a.emit(core.Event{Kind: core.EventChat, ChatID: id, Chat: &c})
}

func muteTime(muted bool, end int64) time.Time {
	switch {
	case !muted:
		return time.Time{}
	case end <= 0:
		return core.MuteForever
	case end > 1<<40: // milliseconds
		return time.UnixMilli(end).UTC()
	}
	return time.Unix(end, 0).UTC()
}

func (a *Adapter) hide(chatID, msgID string) {
	a.mu.Lock()
	key := strings.TrimPrefix(chatID, chatIDPrefix)
	msgs := a.messages[key]
	for i := range msgs {
		if msgs[i].ID == msgID {
			a.messages[key] = append(append([]core.Message(nil), msgs[:i]...), msgs[i+1:]...)
			break
		}
	}
	cache := a.cache
	a.mu.Unlock()
	if cache != nil {
		_ = cache.HideMessage(a.plat, chatID, msgID)
	}
	a.emit(core.Event{Kind: core.EventReload, ChatID: chatID})
}

func (a *Adapter) clear(chatID string, t time.Time) {
	a.mu.Lock()
	delete(a.messages, strings.TrimPrefix(chatID, chatIDPrefix))
	cache := a.cache
	a.mu.Unlock()
	a.updateChatID(chatID, func(c *core.Chat) { c.LastMessage, c.UnreadCount = nil, 0 })
	if cache != nil {
		_ = cache.ClearChat(a.plat, chatID, t)
	}
	a.emit(core.Event{Kind: core.EventReload, ChatID: chatID})
}

// lookup resolves a message for an action on it.
func (a *Adapter) lookup(chatID, msgID string) (jid, sender types.JID, id types.MessageID, m core.Message, err error) {
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if jid, err = parseJID(strings.TrimPrefix(chatID, chatIDPrefix)); err != nil {
		return
	}
	ok := false
	if cache != nil {
		m, ok = cache.Message(a.plat, chatID, msgID)
	}
	if !ok {
		err = errors.New("message is not in the local history")
		return
	}
	id = types.MessageID(strings.TrimPrefix(msgID, chatIDPrefix))
	sender, _ = parseJID(m.Sender.ID)
	if m.Out {
		sender = types.JID{} // whatsmeow: empty sender means "mine"
	}
	return
}

func (a *Adapter) React(chatID, msgID, emoji string) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	jid, sender, id, _, err := a.lookup(chatID, msgID)
	if err != nil {
		return err
	}
	if _, err := client.SendMessage(a.context(), jid, client.BuildReaction(jid, sender, id, emoji)); err != nil {
		return err
	}
	a.apply(core.Event{Kind: core.EventReaction, ChatID: chatID, MessageIDs: []string{msgID}, Emoji: emoji,
		User: core.User{ID: a.selfUser().ID}, Mine: true})
	return nil
}

func (a *Adapter) EditMessage(chatID, msgID, text string) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	jid, _, id, m, err := a.lookup(chatID, msgID)
	if err != nil {
		return err
	}
	if !m.Out || len(m.Attachments) > 0 {
		return errors.New("only your own text messages can be edited")
	}
	if time.Since(m.Timestamp) > 15*time.Minute {
		return errors.New("WhatsApp only allows edits within 15 minutes")
	}
	if _, err := client.SendMessage(a.context(), jid, client.BuildEdit(jid, id, &waE2E.Message{Conversation: proto.String(text)})); err != nil {
		return err
	}
	a.apply(core.Event{Kind: core.EventEdited, ChatID: chatID, MessageIDs: []string{msgID}, Text: text})
	return nil
}

func (a *Adapter) DeleteMessage(chatID, msgID string, forEveryone bool) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	jid, sender, id, m, err := a.lookup(chatID, msgID)
	if err != nil {
		return err
	}
	if forEveryone {
		if !m.Out && jid.Server != types.GroupServer {
			return errors.New("you can only delete your own messages for everyone")
		}
		if _, err := client.SendMessage(a.context(), jid, client.BuildRevoke(jid, sender, id)); err != nil {
			return err
		}
		a.apply(core.Event{Kind: core.EventDeleted, ChatID: chatID, MessageIDs: []string{msgID}})
		return nil
	}
	fromMe, who := "0", "0"
	if m.Out {
		fromMe = "1"
	} else if jid.Server == types.GroupServer {
		who = sender.String()
	}
	if err := client.SendAppState(a.context(), deleteForMePatch(jid, id, fromMe, who, m.Timestamp)); err != nil {
		return err
	}
	a.hide(chatID, msgID)
	return nil
}

func (a *Adapter) ForwardMessage(from, msgID, to string) (core.Message, error) {
	client, err := a.online()
	if err != nil {
		return core.Message{}, err
	}
	_, _, _, m, err := a.lookup(from, msgID)
	if err != nil {
		return core.Message{}, err
	}
	jid, err := parseJID(strings.TrimPrefix(to, chatIDPrefix))
	if err != nil {
		return core.Message{}, err
	}
	ci := &waE2E.ContextInfo{IsForwarded: proto.Bool(true), ForwardingScore: proto.Uint32(1)}
	ci = a.withTimer(to, ci)
	msg := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &m.Text, ContextInfo: ci}}
	if len(m.Attachments) > 0 {
		raw, _ := base64.StdEncoding.DecodeString(m.Attachments[0].Ref)
		msg = &waE2E.Message{}
		if len(raw) == 0 || proto.Unmarshal(raw, msg) != nil {
			return core.Message{}, errors.New("this file can only be forwarded from your phone")
		}
		switch {
		case msg.ImageMessage != nil:
			msg.ImageMessage.ContextInfo = ci
		case msg.VideoMessage != nil:
			msg.VideoMessage.ContextInfo = ci
		case msg.AudioMessage != nil:
			msg.AudioMessage.ContextInfo = ci
		case msg.DocumentMessage != nil:
			msg.DocumentMessage.ContextInfo = ci
		case msg.StickerMessage != nil:
			msg.StickerMessage.ContextInfo = ci
		}
	}
	return a.send(client, jid, msg, "", core.Message{Platform: a.plat, ChatID: to, Text: m.Text, Attachments: m.Attachments,
		Out: true, Forwarded: true, Status: core.StatusSent, Sender: a.selfUser()})
}

func (a *Adapter) SendTyping(chatID string, typing bool) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return err
	}
	state := types.ChatPresencePaused
	if typing {
		state = types.ChatPresenceComposing
	}
	return client.SendChatPresence(a.context(), jid, state, types.ChatPresenceMediaText)
}

// SetActive reports whether the user is at the terminal. While a linked
// device says "available", the phone stays silent, so this must follow
// focus rather than being sent once.
func (a *Adapter) SetActive(on bool) {
	client, err := a.online()
	if err != nil {
		return
	}
	state := types.PresenceUnavailable
	if on {
		state = types.PresenceAvailable
	}
	_ = client.SendPresence(a.context(), state)
}

func (a *Adapter) WatchPresence(chatID string) {
	client, err := a.online()
	jid, perr := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil || perr != nil || jid.Server == types.GroupServer {
		return
	}
	_ = client.SubscribePresence(a.context(), jid)
}

// MarkChatRead clears the unread count here, on the phone and (unless read
// receipts are off) for the sender.
func (a *Adapter) MarkChatRead(chatID, _ string) error {
	a.mu.Lock()
	c, cache, quiet := a.chats[chatID], a.cache, a.quiet
	a.mu.Unlock()
	if c.UnreadCount == 0 && !c.MarkedUnread {
		return nil
	}
	a.updateChatID(chatID, func(c *core.Chat) { c.UnreadCount, c.MarkedUnread = 0, false })
	client, err := a.online()
	if err != nil || cache == nil {
		return err
	}
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return err
	}
	recent, err := cache.RecentMessages(a.plat, chatID, c.UnreadCount*2+20)
	if err != nil {
		return err
	}
	bySender := map[string][]types.MessageID{}
	left := c.UnreadCount
	for i := len(recent) - 1; i >= 0 && left > 0; i-- {
		if m := recent[i]; !m.Out {
			bySender[m.Sender.ID] = append(bySender[m.Sender.ID], types.MessageID(strings.TrimPrefix(m.ID, chatIDPrefix)))
			left--
		}
	}
	kind := types.ReceiptTypeRead
	if quiet {
		kind = types.ReceiptTypeReadSelf
	}
	for s, ids := range bySender {
		sender, _ := parseJID(s)
		if err := client.MarkRead(a.context(), ids, time.Now(), jid, sender, kind); err != nil {
			return err
		}
	}
	return nil
}

// lastKey identifies the newest message; WhatsApp wants it with archive,
// read and delete patches so the phone can tell what they refer to.
func (a *Adapter) lastKey(chatID string, jid types.JID) (time.Time, *waCommon.MessageKey) {
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if cache == nil {
		return time.Time{}, nil
	}
	ms, err := cache.RecentMessages(a.plat, chatID, 1)
	if err != nil || len(ms) == 0 {
		return time.Time{}, nil
	}
	k := &waCommon.MessageKey{RemoteJID: proto.String(jid.String()), FromMe: proto.Bool(ms[0].Out),
		ID: proto.String(strings.TrimPrefix(ms[0].ID, chatIDPrefix))}
	if jid.Server == types.GroupServer && !ms[0].Out {
		k.Participant = proto.String(ms[0].Sender.ID)
	}
	return ms[0].Timestamp, k
}

func (a *Adapter) patch(chatID string, build func(types.JID) appstate.PatchInfo, change func(*core.Chat)) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return err
	}
	if err := client.SendAppState(a.context(), build(jid)); err != nil {
		return fmt.Errorf("WhatsApp did not accept the change: %w", err)
	}
	a.updateChatID(chatID, change)
	return nil
}

func (a *Adapter) SetPinned(chatID string, on bool) error {
	return a.patch(chatID, func(j types.JID) appstate.PatchInfo { return appstate.BuildPin(j, on) },
		func(c *core.Chat) { c.Pinned = on })
}

func (a *Adapter) SetArchived(chatID string, on bool) error {
	return a.patch(chatID, func(j types.JID) appstate.PatchInfo {
		t, k := a.lastKey(chatID, j)
		return appstate.BuildArchive(j, on, t, k)
	}, func(c *core.Chat) {
		c.Archived = on
		if on {
			c.Pinned = false
		}
	})
}

func (a *Adapter) SetMuted(chatID string, until time.Time) error {
	on := until.After(time.Now())
	return a.patch(chatID, func(j types.JID) appstate.PatchInfo {
		if !on || until.Equal(core.MuteForever) {
			return appstate.BuildMute(j, on, 0)
		}
		return appstate.BuildMute(j, true, time.Until(until))
	}, func(c *core.Chat) {
		c.MutedUntil = time.Time{}
		if on {
			c.MutedUntil = until
		}
	})
}

func (a *Adapter) SetUnread(chatID string, on bool) error {
	return a.patch(chatID, func(j types.JID) appstate.PatchInfo {
		t, k := a.lastKey(chatID, j)
		return appstate.BuildMarkChatAsRead(j, !on, t, k)
	}, func(c *core.Chat) {
		c.MarkedUnread = on
		if !on {
			c.UnreadCount = 0
		}
	})
}

// ClearHistory empties the chat here. whatsmeow has no "clear chat" patch,
// only "delete chat", so the phone keeps its copy; the UI says so.
func (a *Adapter) ClearHistory(chatID string) error {
	a.clear(chatID, time.Now())
	return nil
}

func (a *Adapter) Group(chatID string) (core.GroupInfo, error) {
	client, err := a.online()
	if err != nil {
		return core.GroupInfo{}, err
	}
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return core.GroupInfo{}, err
	}
	ctx, cancel := context.WithTimeout(a.context(), 20*time.Second)
	defer cancel()
	g, err := client.GetGroupInfo(ctx, jid)
	if err != nil {
		return core.GroupInfo{}, err
	}
	out := core.GroupInfo{Name: g.Name, Description: g.Topic, Total: len(g.Participants)}
	for _, p := range g.Participants {
		idn := a.resolveIdentity(p.JID, p.PhoneNumber, p.DisplayName)
		m := core.Member{User: core.User{ID: p.JID.ToNonAD().String(), Platform: a.plat, DisplayName: idn.name, Handle: idn.phone},
			Admin: p.IsAdmin || p.IsSuperAdmin, Owner: p.IsSuperAdmin, Self: a.isSelf(p.JID) || a.isSelf(p.PhoneNumber)}
		out.Members = append(out.Members, m)
	}
	return out, nil
}

func (a *Adapter) LeaveGroup(chatID string) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return err
	}
	if err := client.LeaveGroup(a.context(), jid); err != nil {
		return err
	}
	a.updateChatID(chatID, func(c *core.Chat) { c.Left = true })
	return nil
}

func (a *Adapter) JoinGroup(link string) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	if !strings.Contains(link, "chat.whatsapp.com/") {
		return errors.New("that is not a WhatsApp invite link (https://chat.whatsapp.com/…)")
	}
	if _, err := client.JoinGroupWithLink(a.context(), link); err != nil {
		return err
	}
	go a.refreshChats()
	return nil
}

// deleteForMePatch follows the layout whatsmeow decodes for incoming
// "delete for me" patches; the library has no builder for it.
func deleteForMePatch(jid types.JID, id types.MessageID, fromMe, sender string, ts time.Time) appstate.PatchInfo {
	return appstate.PatchInfo{Type: appstate.WAPatchRegularHigh, Mutations: []appstate.MutationInfo{{
		Index:   []string{appstate.IndexDeleteMessageForMe, jid.String(), string(id), fromMe, sender},
		Version: 3,
		Value: &waSyncAction.SyncActionValue{DeleteMessageForMeAction: &waSyncAction.DeleteMessageForMeAction{
			DeleteMedia: proto.Bool(false), MessageTimestamp: proto.Int64(ts.Unix())}},
	}}}
}
