package local

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

var (
	errNoNetwork = errors.New("not connected to any Wi-Fi or hotspot")
	errPortTaken = errors.New("cannot look for people nearby. Is ZetaChat already open in another window?")
)

func (a *Adapter) Events() <-chan core.Event { return a.events }

func (a *Adapter) emit(ev core.Event) {
	ev.Platform = core.PlatformLocal
	select {
	case a.events <- ev:
	default: // UI far behind; the cache has the change
	}
}

// report tells the UI whether people can be found right now.
func (a *Adapter) report() {
	a.mu.Lock()
	ev := core.Event{Kind: core.EventConn, On: true}
	if !a.opts.DisableDisc {
		switch {
		case a.ifaceKey == "":
			ev.On, ev.Err = false, errNoNetwork
		case a.udpConn == nil:
			ev.On, ev.Err = false, errPortTaken
		}
	}
	state := "ok"
	if ev.Err != nil {
		state = ev.Err.Error()
	}
	same := state == a.discErr
	a.discErr = state
	a.mu.Unlock()
	if !same {
		a.emit(ev)
	}
}

// Reconnect restarts the listener and discovery after a failure.
func (a *Adapter) Reconnect(ctx context.Context) {
	_ = a.Close()
	a.mu.Lock()
	a.closed, a.runErr, a.discErr = false, nil, ""
	a.tcpLn, a.udpConn = nil, nil
	a.ready = make(chan struct{})
	a.mu.Unlock()
	a.Connect(ctx)
}

func (a *Adapter) find(chatID, msgID string) (core.Message, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, m := range a.messages[chatID] {
		if m.ID == msgID {
			return m, true
		}
	}
	return core.Message{}, false
}

// apply folds a change into memory and cache, then shows it.
func (a *Adapter) apply(ev core.Event) {
	ev.Platform = core.PlatformLocal
	a.mu.Lock()
	for i := range a.messages[ev.ChatID] {
		ev.Apply(&a.messages[ev.ChatID][i])
	}
	a.mu.Unlock()
	if a.store != nil {
		_ = a.store.ApplyEvent(ev)
	}
	a.emit(ev)
}

// tell sends an event to everyone in the chat. Events are best effort:
// whoever is away misses them.
func (a *Adapter) tell(chatID string, wm wireMsg) error {
	ps, err := a.targets(chatID)
	if err != nil {
		return err
	}
	wm.Type, wm.Room = "event", chatID == RoomChatID
	for _, p := range ps {
		if e := a.deliver(p, wm, nil, nil, 5*time.Second); e != nil {
			err = e
		}
	}
	return err
}

func (a *Adapter) receiveEvent(wm wireMsg) {
	chatID := chatPrefix + wm.FromID
	if wm.Room {
		chatID = RoomChatID
	}
	from := core.User{ID: wm.FromID, Platform: core.PlatformLocal, DisplayName: wm.FromName}
	ev := core.Event{ChatID: chatID, User: from}
	if wm.Kind == "typing" {
		ev.Kind, ev.On = core.EventTyping, wm.On
		a.emit(ev)
		return
	}
	if wm.Kind == "accept" {
		a.accepted(wm)
		return
	}
	if wm.Kind == "read" {
		if wm.Room { // one reader out of many is not "read"
			return
		}
		a.mu.Lock()
		for _, m := range a.messages[chatID] {
			if m.Out && m.Status != core.StatusRead {
				ev.MessageIDs = append(ev.MessageIDs, m.ID)
			}
		}
		a.mu.Unlock()
		if len(ev.MessageIDs) > 0 {
			ev.Kind, ev.Status = core.EventReceipt, core.StatusRead
			a.apply(ev)
		}
		return
	}
	if m, ok := a.find(chatID, wm.ID+"~"+wm.FromID); ok && m.Sender.ID == wm.FromID && wm.Kind != "react" {
		wm.ID = m.ID
	}
	m, ok := a.find(chatID, wm.ID)
	if !ok {
		return
	}
	ev.MessageIDs = []string{wm.ID}
	author := !m.Out && m.Sender.ID == wm.FromID
	switch {
	case wm.Kind == "react" && len(wm.Text) <= 64:
		ev.Kind, ev.Emoji = core.EventReaction, wm.Text
	case wm.Kind == "edit" && author && len(wm.Text) <= maxText:
		ev.Kind, ev.Text = core.EventEdited, wm.Text
	case wm.Kind == "delete" && author:
		ev.Kind = core.EventDeleted
	default:
		return
	}
	a.apply(ev)
}

func (a *Adapter) SendTyping(chatID string, typing bool) error {
	return a.tell(chatID, wireMsg{Kind: "typing", On: typing})
}

func (a *Adapter) React(chatID, msgID, emoji string) error {
	if err := a.tell(chatID, wireMsg{Kind: "react", ID: msgID, Text: emoji}); err != nil {
		return err
	}
	a.apply(core.Event{Kind: core.EventReaction, ChatID: chatID, MessageIDs: []string{msgID}, Emoji: emoji, Mine: true,
		User: core.User{ID: a.id, Platform: core.PlatformLocal}})
	return nil
}

func (a *Adapter) own(chatID, msgID string) error {
	if m, ok := a.find(chatID, msgID); !ok || !m.Out {
		return errors.New("you can only change your own messages")
	}
	return nil
}

func (a *Adapter) EditMessage(chatID, msgID, text string) error {
	if err := a.own(chatID, msgID); err != nil {
		return err
	}
	if err := a.tell(chatID, wireMsg{Kind: "edit", ID: msgID, Text: text}); err != nil {
		return err
	}
	a.apply(core.Event{Kind: core.EventEdited, ChatID: chatID, MessageIDs: []string{msgID}, Text: text})
	return nil
}

func (a *Adapter) DeleteMessage(chatID, msgID string, forEveryone bool) error {
	if forEveryone {
		if err := a.own(chatID, msgID); err != nil {
			return err
		}
		if err := a.tell(chatID, wireMsg{Kind: "delete", ID: msgID}); err != nil {
			return err
		}
		a.apply(core.Event{Kind: core.EventDeleted, ChatID: chatID, MessageIDs: []string{msgID}})
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	msgs := a.messages[chatID]
	for i := range msgs {
		if msgs[i].ID == msgID {
			a.messages[chatID] = append(msgs[:i:i], msgs[i+1:]...)
			break
		}
	}
	if a.store != nil {
		return a.store.HideMessage(core.PlatformLocal, chatID, msgID)
	}
	return nil
}

// MarkChatRead clears the counter and tells a direct chat's peer.
func (a *Adapter) MarkChatRead(chatID, _ string) error {
	a.mu.Lock()
	had := a.chats[chatID].UnreadCount > 0
	a.mu.Unlock()
	a.change(chatID, func(c *core.Chat) { c.UnreadCount, c.MarkedUnread = 0, false })
	if had && chatID != RoomChatID && !a.noReceipts.Load() {
		_ = a.tell(chatID, wireMsg{Kind: "read"}) // they may have left; nothing to retry
	}
	return nil
}

// SetReadReceipts turns "read" ticks for the other side on or off.
func (a *Adapter) SetReadReceipts(on bool) { a.noReceipts.Store(!on) }

func (a *Adapter) change(chatID string, f func(*core.Chat)) {
	a.mu.Lock()
	c, ok := a.chats[chatID]
	if ok {
		f(&c)
		a.chats[chatID] = c
	}
	a.mu.Unlock()
	if !ok {
		return
	}
	if a.store != nil {
		_ = a.store.SaveChats([]core.Chat{c})
	}
	a.emit(core.Event{Kind: core.EventChat, ChatID: chatID, Chat: &c})
}

func (a *Adapter) SetPinned(chatID string, on bool) error {
	a.change(chatID, func(c *core.Chat) { c.Pinned = on })
	return nil
}

func (a *Adapter) SetArchived(chatID string, on bool) error {
	a.change(chatID, func(c *core.Chat) { c.Archived = on })
	return nil
}

func (a *Adapter) SetMuted(chatID string, until time.Time) error {
	a.change(chatID, func(c *core.Chat) { c.MutedUntil = until })
	return nil
}

func (a *Adapter) SetUnread(chatID string, on bool) error {
	a.change(chatID, func(c *core.Chat) { c.MarkedUnread = on })
	return nil
}

func (a *Adapter) ClearHistory(chatID string) error {
	a.mu.Lock()
	delete(a.messages, chatID)
	a.mu.Unlock()
	if a.store != nil {
		return a.store.ClearChat(core.PlatformLocal, chatID, time.Now())
	}
	return nil
}

// Group lists who is in the shared room right now.
func (a *Adapter) Group(chatID string) (core.GroupInfo, error) {
	if chatID != RoomChatID {
		return core.GroupInfo{}, core.ErrUnsupported
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	g := core.GroupInfo{Name: "Local room", Description: "Everyone using ZetaChat on this Wi-Fi or hotspot",
		Members: []core.Member{{User: core.User{ID: a.id, Platform: core.PlatformLocal, DisplayName: a.name}, Self: true}}}
	for _, p := range a.peers {
		g.Members = append(g.Members, core.Member{User: core.User{ID: p.ID, Platform: core.PlatformLocal, DisplayName: p.Name}})
	}
	sort.Slice(g.Members, func(i, j int) bool {
		x, y := g.Members[i], g.Members[j]
		if x.Self != y.Self {
			return x.Self
		}
		return strings.ToLower(x.DisplayName) < strings.ToLower(y.DisplayName)
	})
	g.Total = len(g.Members)
	return g, nil
}

func (a *Adapter) LeaveGroup(string) error { return core.ErrUnsupported }
func (a *Adapter) JoinGroup(string) error  { return core.ErrUnsupported }

// Chat returns one chat as it is now; its unread count is the true one.
func (a *Adapter) Chat(id string) (core.Chat, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats[id]
	return c, ok
}
