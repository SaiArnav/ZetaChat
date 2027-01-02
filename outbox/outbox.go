// Package outbox delivers queued messages from the SQLite outbox.
//
// The TUI/CLI enqueue first and render immediately; this worker is the
// only path that talks to platform adapters for queued sends. Delivery
// is strict FIFO per chat, one in-flight send per platform, with
// exponential backoff on transient errors and a permanent-failed state
// for errors retrying cannot fix.
package outbox

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

// MaxAttempts is how many transient failures before an item is failed.
const MaxAttempts = 8

// Sender delivers one item. Implementations wrap a platform adapter.
type Sender func(ctx context.Context, it storage.OutboxItem) error

// Result reports one delivery outcome for UI reconciliation.
type Result struct {
	Item storage.OutboxItem
	Err  error
	// Permanent is true when the item landed in the failed state.
	Permanent bool
}

// Worker processes due outbox items. Safe for concurrent Process calls:
// a mutex serializes runs, and ClaimOutbox guards each row.
type Worker struct {
	Store  *storage.Store
	Send   map[core.Platform]Sender
	Now    func() time.Time
	Jitter func() float64 // [0,1); nil = rand

	mu sync.Mutex
}

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Backoff returns the retry delay after the given attempt count
// (1-based): 2s, 5s, 15s, 60s, then doubling capped at 5m, ±25% jitter.
func (w *Worker) Backoff(attempts int) time.Duration {
	steps := []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 60 * time.Second}
	var d time.Duration
	if attempts <= len(steps) {
		d = steps[max(0, attempts-1)]
	} else {
		d = 60 * time.Second << (attempts - len(steps))
		if d > 5*time.Minute || d <= 0 {
			d = 5 * time.Minute
		}
	}
	j := 0.5
	if w.Jitter != nil {
		j = w.Jitter()
	} else {
		j = rand.Float64()
	}
	return time.Duration(float64(d) * (0.75 + 0.5*j))
}

// IsPermanent classifies errors retrying cannot fix.
func IsPermanent(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, core.ErrSendDenied) || errors.Is(err, core.ErrUnsupported) || errors.Is(err, os.ErrNotExist) {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, marker := range []string{
		"chat not found", "user not found", "blocked", "empty message",
		"unsupported", "bad jid", "peer_id_invalid", "user_is_blocked",
		"chat_write_forbidden", "not a member", "banned", "does not want this file",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// Process delivers every due item once. Platforms run in parallel;
// within a platform, chats are independent but each chat is FIFO: the
// first failure stops that chat's queue (later messages must not
// overtake it) while other chats continue.
func (w *Worker) Process(ctx context.Context) []Result {
	if w == nil || w.Store == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	due, err := w.Store.DueOutbox(w.now())
	if err != nil {
		return []Result{{Err: err}}
	}
	byPlatform := map[core.Platform][]storage.OutboxItem{}
	for _, it := range due {
		byPlatform[it.Platform] = append(byPlatform[it.Platform], it)
	}

	var mu sync.Mutex
	var results []Result
	var wg sync.WaitGroup
	for plat, items := range byPlatform {
		send := w.Send[plat]
		if send == nil {
			continue // platform not connected/configured; stays queued
		}
		wg.Add(1)
		go func(items []storage.OutboxItem, send Sender) {
			defer wg.Done()
			blocked := map[string]bool{} // chatID stopped by a failure
			for _, it := range items {
				if ctx.Err() != nil {
					return
				}
				if blocked[it.ChatID] {
					continue
				}
				claimed, err := w.Store.ClaimOutbox(it.ID)
				if err != nil || !claimed {
					continue
				}
				sendErr := send(ctx, it)
				res := Result{Item: it, Err: sendErr}
				switch {
				case sendErr == nil:
					_ = w.Store.CompleteOutbox(it)
				case errors.Is(sendErr, core.ErrOffline):
					// Not an attempt. WakeOutbox makes it due on reconnect;
					// the retry time is only a safety net.
					_ = w.Store.DeferOutbox(it.ID, w.now().Add(time.Minute), sendErr)
					blocked[it.ChatID] = true
				default:
					attempts := it.Attempts + 1
					permanent := IsPermanent(sendErr) || attempts >= MaxAttempts
					res.Permanent = permanent
					_ = w.Store.FailOutbox(it.ID, attempts,
						w.now().Add(w.Backoff(attempts)), permanent, sendErr)
					blocked[it.ChatID] = true
				}
				mu.Lock()
				results = append(results, res)
				mu.Unlock()
			}
		}(items, send)
	}
	wg.Wait()
	return results
}

// AdapterSender builds a Sender from a platform adapter. sent, when given,
// receives the delivered message with its real platform ID.
func AdapterSender(a core.LiveMessenger, sent ...func(core.Message)) Sender {
	return ProgressSender(a, nil, sent...)
}

// ProgressSender also tells how much of an item's attachment is sent.
func ProgressSender(a core.LiveMessenger, progress func(id string, done, total int64), sent ...func(core.Message)) Sender {
	return func(ctx context.Context, it storage.OutboxItem) error {
		if d, ok := a.(core.Deliverer); ok {
			o := core.Outgoing{ChatID: it.ChatID, Text: it.Text, ClientID: it.ID,
				Attachment: it.Attachment, ReplyTo: it.ReplyTo, Mentions: it.Mentions}
			if progress != nil && it.Attachment != "" {
				o.Progress = func(done, total int64) { progress(it.ID, done, total) }
			}
			m, err := d.Deliver(o)
			if err == nil {
				m.ClientID = it.ID
				for _, f := range sent {
					f(m)
				}
			}
			return err
		}
		if it.Attachment != "" {
			return errors.New("unsupported: adapter cannot send attachments")
		}
		return a.SendMessage(it.ChatID, it.Text)
	}
}
