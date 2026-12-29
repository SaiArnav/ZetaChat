package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
)

// WhatsApp keeps no messages on its servers. What this computer does not have
// is on the phone, and the phone answers in its own time.
var (
	olderWait      = 30 * time.Second
	errPhoneAsleep = errors.New("your phone did not answer. Open WhatsApp on it and try again")
)

type olderPage struct {
	messages []core.Message
	start    bool
}

// Older asks the phone for the messages before one.
func (a *Adapter) Older(ctx context.Context, chatID string, before core.Message) ([]core.Message, bool, error) {
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return nil, false, err
	}
	sender := jid
	if s, err := parseJID(before.Sender.ID); err == nil && !s.IsEmpty() {
		sender = s
	}
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{Chat: jid.ToNonAD(), Sender: sender.ToNonAD(), IsFromMe: before.Out, IsGroup: jid.Server == types.GroupServer},
		ID:            types.MessageID(strings.TrimPrefix(before.ID, chatIDPrefix)),
		Timestamp:     before.Timestamp,
	}
	answer := make(chan olderPage, 1)
	a.mu.Lock()
	ask := a.askHistory
	a.older[chatID] = answer
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		if a.older[chatID] == answer {
			delete(a.older, chatID)
		}
		a.mu.Unlock()
	}()
	if err := ask(ctx, info); err != nil {
		return nil, false, offline(err)
	}
	wait := time.NewTimer(olderWait)
	defer wait.Stop()
	select {
	case p := <-answer:
		return p.messages, p.start || len(p.messages) == 0, nil
	case <-wait.C:
		return nil, false, errPhoneAsleep
	case <-ctx.Done():
		return nil, false, errPhoneAsleep
	}
}

func (a *Adapter) requestHistory(ctx context.Context, before *types.MessageInfo) error {
	client, err := a.online()
	if err != nil {
		return err
	}
	_, err = client.SendPeerMessage(ctx, client.BuildHistorySyncRequest(before, 50))
	return err
}

// answerOlder hands the phone's answer to Older.
func (a *Adapter) answerOlder(e *events.HistorySync, conv *waHistorySync.Conversation, chatID string, messages []core.Message) {
	if e.Data.GetSyncType() != waHistorySync.HistorySync_ON_DEMAND {
		return
	}
	a.mu.Lock()
	c := a.older[chatID]
	a.mu.Unlock()
	if c == nil {
		return
	}
	start := false
	if conv.EndOfHistoryTransferType != nil {
		switch conv.GetEndOfHistoryTransferType() {
		case waHistorySync.Conversation_COMPLETE_AND_NO_MORE_MESSAGE_REMAIN_ON_PRIMARY,
			waHistorySync.Conversation_COMPLETE_ON_DEMAND_SYNC_WITH_MORE_MSG_ON_PRIMARY_BUT_NO_ACCESS:
			start = true
		}
	}
	select {
	case c <- olderPage{messages, start}:
	default: // answered twice
	}
}

func timerKey(chatID string) string { return "wa-timer:" + chatID }

// setTimer remembers after how many seconds a chat's messages disappear.
func (a *Adapter) setTimer(chatID string, seconds uint32) {
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if cache != nil && a.timer(chatID) != seconds {
		_ = cache.SetState(timerKey(chatID), fmt.Sprint(seconds))
	}
}

func (a *Adapter) timer(chatID string) uint32 {
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if cache == nil {
		return 0
	}
	n, _ := strconv.ParseUint(cache.State(timerKey(chatID)), 10, 32)
	return uint32(n)
}

// withTimer makes a message disappear like the others in its chat. Without
// this it would stay on every phone.
func (a *Adapter) withTimer(chatID string, ci *waE2E.ContextInfo) *waE2E.ContextInfo {
	n := a.timer(chatID)
	if n == 0 {
		return ci
	}
	if ci == nil {
		ci = &waE2E.ContextInfo{}
	}
	ci.Expiration = proto.Uint32(n)
	return ci
}
