package telegram

import (
	"context"
	"strconv"

	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

const pageSize = 100 // what Telegram gives at once

// history reads one page of a chat, oldest first. oldest is the first
// one's number, also when ZetaChat does not show it; 0: the page is empty.
func (a *Adapter) history(ctx context.Context, chatID string, offset, add int) (out []core.Message, oldest int, err error) {
	raw, err := a.api()
	if err != nil {
		return nil, 0, err
	}
	peer, err := a.resolvePeerOrUsername(chatID)
	if err != nil {
		return nil, 0, err
	}
	hist, err := raw.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: peer, OffsetID: offset, AddOffset: add, Limit: pageSize})
	if err != nil {
		return nil, 0, plain(err)
	}
	messages, users, chats := mapSearchResults(hist)
	a.buildIndex(users, chats)
	a.refreshPeers(users, chats)
	if n := len(messages); n > 0 {
		oldest = messages[n-1].GetID()
	}
	out = a.mapPage(messages)
	a.fillQuotes(ctx, raw, chatID, out)
	return out, oldest, nil
}

// mapPage turns messages, newest first as Telegram sends them, around and
// fills in what answers quote.
func (a *Adapter) mapPage(messages []tg.MessageClass) []core.Message {
	byID := map[string]core.Message{}
	out := make([]core.Message, 0, len(messages))
	for i := len(messages) - 1; i >= 0; i-- {
		m, ok := a.mapMessage(messages[i])
		if !ok {
			continue
		}
		byID[m.ID] = m
		if m.ReplyTo != nil {
			quote(m.ReplyTo, byID)
		}
		out = append(out, m)
	}
	return out
}

// Messages returns the newest messages of a chat, oldest first.
func (a *Adapter) Messages(chatID string) ([]core.Message, error) {
	ctx, cancel := a.short()
	defer cancel()
	ms, _, err := a.history(ctx, chatID, 0, 0)
	return ms, err
}

func (a *Adapter) Older(ctx context.Context, chatID string, before core.Message) ([]core.Message, bool, error) {
	id, err := msgNo(before.ID)
	if err != nil {
		return nil, false, err
	}
	for {
		ms, oldest, err := a.history(ctx, chatID, id, 0)
		if err != nil || len(ms) > 0 || oldest == 0 {
			return ms, oldest == 0, err
		}
		id = oldest // a whole page of things that are not shown
	}
}

func (a *Adapter) Around(ctx context.Context, chatID, msgID string) ([]core.Message, error) {
	id, err := msgNo(msgID)
	if err != nil {
		return nil, err
	}
	ms, _, err := a.history(ctx, chatID, id, -pageSize/2)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		if m.ID == strconv.Itoa(id) {
			return ms, nil
		}
	}
	return nil, core.ErrGone
}

// fillQuotes reads the messages that a page answers to and does not hold.
// Without them the answers still show, only not what they are about.
func (a *Adapter) fillQuotes(ctx context.Context, raw *tg.Client, chatID string, page []core.Message) {
	var ids []tg.InputMessageClass
	for _, m := range page {
		if m.ReplyTo != nil && m.ReplyTo.Sender == "" {
			if id, err := msgNo(m.ReplyTo.ID); err == nil {
				ids = append(ids, &tg.InputMessageID{ID: id})
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	res, err := a.getMessages(ctx, raw, chatID, ids)
	if err != nil {
		return
	}
	messages, users, chats := mapSearchResults(res)
	a.buildIndex(users, chats)
	a.refreshPeers(users, chats)
	byID := map[string]core.Message{}
	for _, cls := range messages {
		if m, ok := a.mapMessage(cls); ok {
			byID[m.ID] = m
		}
	}
	for i := range page {
		if q := page[i].ReplyTo; q != nil && q.Sender == "" {
			quote(q, byID)
		}
	}
}

// quote fills in who said what, if the message is there.
func quote(q *core.Quote, byID map[string]core.Message) {
	if m, ok := byID[q.ID]; ok {
		if q.Sender = m.Sender.DisplayName; q.Text == "" {
			q.Text = m.Preview()
		}
	}
}
