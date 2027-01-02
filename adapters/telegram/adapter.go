package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/gotd/log"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/vault"
	"github.com/SaiArnav/ZetaChat/storage"
)

var (
	// ErrChatNotFound is returned when a chatID cannot be resolved to a peer.
	ErrChatNotFound = errors.New("telegram: chat not found, refresh chats first")
)

// Adapter implements core.Messenger for Telegram over MTProto (gotd/td).
type Adapter struct {
	appID       int
	appHash     string
	sessionPath string
	plat        core.Platform

	mu     sync.Mutex
	client *telegram.Client
	raw    *tg.Client
	// fresh makes a new connection to a data centre, nil = there is no other.
	fresh  func(ctx context.Context, dc int) (*tg.Client, func(), error)
	sender *message.Sender
	self   *tg.User
	authed bool
	online bool // the connection is up right now
	ready  chan struct{}
	runErr error
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{} // closed when the client of the current Connect has stopped

	link       chan struct{} // StartLink -> run
	linkCancel context.CancelFunc
	linkCtx    context.Context

	peers         map[string]peerInfo // core chatID -> telegram peer
	ads           map[string]adEntry
	users         map[int64]string // userID -> display name
	basicG        map[int64]string // chatID -> title (basic groups)
	channels      map[int64]string // channelID -> title
	chats         map[string]core.Chat
	readOut       map[string]int // chatID -> last own message the other side has read
	seen          map[int64]presence
	dialogsLoaded bool

	updates chan core.Message
	events  chan core.Event
	prompts chan core.Prompt
}

type presence struct {
	online bool
	last   time.Time
	about  string // where only that is known
}

// peerInfo is the resolved information needed to build an InputPeer.
type peerInfo struct {
	kind                    string // "user" | "chat" | "channel"
	id                      int64
	accessHash              int64
	title                   string
	username                string
	photo                   int64 // 0: none
	contact, bot, broadcast bool
}

func (p peerInfo) inputPeer() tg.InputPeerClass {
	switch p.kind {
	case "user":
		return &tg.InputPeerUser{UserID: p.id, AccessHash: p.accessHash}
	case "chat":
		return &tg.InputPeerChat{ChatID: p.id}
	default:
		return &tg.InputPeerChannel{ChannelID: p.id, AccessHash: p.accessHash}
	}
}

// New creates a Telegram adapter.
func New(appID int, appHash, sessionPath string) *Adapter {
	return &Adapter{
		appID: appID, appHash: appHash, sessionPath: sessionPath,
		plat:     core.PlatformTelegram,
		peers:    make(map[string]peerInfo),
		users:    make(map[int64]string),
		basicG:   make(map[int64]string),
		channels: make(map[int64]string),
		chats:    make(map[string]core.Chat),
		readOut:  make(map[string]int),
		seen:     make(map[int64]presence),
		ready:    make(chan struct{}),
		link:     make(chan struct{}, 1),
		updates:  make(chan core.Message, 512),
		events:   make(chan core.Event, 512),
		prompts:  make(chan core.Prompt),
	}
}

// SetAccount makes this adapter serve a further account of the platform.
func (a *Adapter) SetAccount(p core.Platform) { a.plat = p }

// PlatformName reports the platform served by this adapter.
func (a *Adapter) PlatformName() core.Platform { return a.plat }

func (a *Adapter) setAPI(raw *tg.Client) {
	a.raw = raw
	a.sender = message.NewSender(raw)
}

// retryAfter is the pause after a connection that could not be made.
var retryAfter = 20 * time.Second

// Connect starts the MTProto client in the background. Without a session it
// reports core.ErrNeedsLink and waits for StartLink; login codes expire, so
// nothing is requested before the user asks for it.
func (a *Adapter) Connect(ctx context.Context) {
	a.mu.Lock()
	a.ctx, a.cancel = context.WithCancel(ctx)
	ctx = a.ctx
	done := make(chan struct{})
	a.done = done
	a.mu.Unlock()
	go func() {
		defer close(done)
		for {
			err := a.run(ctx)
			if err == nil || ctx.Err() != nil {
				return
			}
			a.markFailed(plain(err))
			if _, refused := tgerr.As(err); refused {
				return // asking again would not change the answer
			}
			select { // no internet: keep trying
			case <-ctx.Done():
				return
			case <-time.After(retryAfter):
			case <-a.link: // the user is waiting for it
				a.link <- struct{}{}
			}
		}
	}()
}

func (a *Adapter) run(ctx context.Context) error {
	if err := storage.PrivateFile(a.sessionPath); err != nil {
		return fmt.Errorf("Telegram session file: %w", err)
	}
	if b, err := vault.Read(a.sessionPath); err == nil && len(b) == 0 {
		_ = os.Remove(a.sessionPath) // gotd treats an empty file as a corrupt session
	} else if vault.Lost(err) || err == nil && !json.Valid(b) { // it can only be linked again
		if _, err := storage.PutAside(a.sessionPath); err != nil {
			return fmt.Errorf("Telegram session file: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("Telegram session file: %w", err)
	}
	client := telegram.NewClient(a.appID, a.appHash, telegram.Options{
		// Explicit nop: library logs must never reach the TUI terminal.
		Logger:            log.Nop,
		SessionStorage:    &sessionFile{path: a.sessionPath},
		UpdateHandler:     telegram.UpdateHandlerFunc(a.onUpdate),
		OnConnectionState: func(s telegram.ConnectionState) { a.connState(ctx, s) },
	})
	a.mu.Lock()
	a.client = client
	a.setAPI(client.API())
	a.fresh = func(ctx context.Context, dc int) (*tg.Client, func(), error) {
		c, err := client.DC(ctx, dc, 1)
		if err != nil {
			return nil, nil, err
		}
		return tg.NewClient(c), func() { _ = c.Close() }, nil
	}
	a.mu.Unlock()

	return client.Run(ctx, func(ctx context.Context) error {
		for {
			status, err := client.Auth().Status(ctx)
			if err != nil {
				return err
			}
			if status.Authorized {
				a.markConnected(status.User)
				<-ctx.Done()
				return ctx.Err()
			}
			a.markFailed(core.ErrNeedsLink)
			select {
			case <-a.link:
			case <-ctx.Done():
				return ctx.Err()
			}
			a.mu.Lock()
			linkCtx := a.linkCtx
			a.mu.Unlock()
			// The dialogue ends with the screen, the connection with the app.
			lctx, cancel := context.WithCancel(ctx)
			stop := context.AfterFunc(linkCtx, cancel)
			err = a.login(lctx, client.Auth())
			stop()
			cancel()
			if err != nil && linkCtx.Err() == nil {
				a.markFailed(plain(err))
			}
		}
	})
}

func (a *Adapter) connState(ctx context.Context, s telegram.ConnectionState) {
	if ctx.Err() != nil {
		return
	}
	a.mu.Lock()
	was := a.online
	a.online = s == telegram.ConnectionStateReady
	changed := a.authed && was != a.online
	now := a.online
	a.mu.Unlock()
	if changed {
		a.emit(core.Event{Kind: core.EventConn, On: now})
	}
}

func (a *Adapter) markConnected(self *tg.User) {
	a.mu.Lock()
	a.self, a.authed, a.online, a.runErr = self, true, true, nil
	closeOnce(a.ready)
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventConn, On: true})
}

func (a *Adapter) markFailed(err error) {
	a.mu.Lock()
	a.runErr, a.authed = err, false
	closeOnce(a.ready)
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventConn, Err: err})
}

func closeOnce(c chan struct{}) {
	select {
	case <-c:
	default:
		close(c)
	}
}

func (a *Adapter) emit(ev core.Event) {
	ev.Platform = a.plat
	select {
	case a.events <- ev:
	default: // UI far behind; it re-reads on the next refresh
	}
}

func (a *Adapter) Events() <-chan core.Event { return a.events }

func (a *Adapter) Prompts() <-chan core.Prompt { return a.prompts }

// StartLink opens the sign-in dialogue: phone, code and, if set, password.
func (a *Adapter) StartLink(ctx context.Context) {
	a.mu.Lock()
	if a.linkCancel != nil {
		a.linkCancel()
	}
	a.linkCtx, a.linkCancel = context.WithCancel(ctx)
	a.ready = make(chan struct{})
	a.runErr = nil
	stopped := a.done == nil
	if !stopped {
		select {
		case <-a.done:
			stopped = true
		default:
		}
	}
	select {
	case a.link <- struct{}{}:
	default:
	}
	a.mu.Unlock()
	if stopped { // the last connection attempt failed for good
		a.Connect(ctx)
	}
}

func (a *Adapter) StopLink() {
	a.mu.Lock()
	cancel := a.linkCancel
	a.linkCancel = nil
	select { // not picked up yet
	case <-a.link:
	default:
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Reconnect drops the current connection and starts over.
func (a *Adapter) Reconnect(ctx context.Context) {
	a.mu.Lock()
	cancel, done := a.cancel, a.done
	a.ready = make(chan struct{})
	a.runErr, a.online = nil, false
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
	a.Connect(ctx)
}

// api returns the raw client, or why it cannot be used right now.
func (a *Adapter) api() (*tg.Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.runErr != nil && errors.Is(a.runErr, core.ErrNeedsLink):
		return nil, fmt.Errorf("%w: Telegram is not linked", core.ErrOffline)
	case !a.authed || !a.online:
		return nil, fmt.Errorf("%w: Telegram is not connected", core.ErrOffline)
	}
	return a.raw, nil
}

// short bounds calls that answer at once; without it a dropped connection
// would block the caller until it comes back.
func (a *Adapter) short() (context.Context, context.CancelFunc) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return context.WithTimeout(a.ctx, 30*time.Second)
}

// Ready returns a channel closed when the adapter is connected+authed.
func (a *Adapter) Ready() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}

// AuthErr returns the connection/auth error, if any.
func (a *Adapter) AuthErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runErr
}

// Self returns the authenticated user (or nil before auth).
func (a *Adapter) Self() *tg.User {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.self
}

// SelfName returns a display name for the authenticated user.
func (a *Adapter) SelfName() string {
	if u := a.Self(); u != nil {
		return userName(u)
	}
	return ""
}

// Updates returns the channel receiving live messages.
func (a *Adapter) Updates() <-chan core.Message {
	return a.updates
}

// Close disconnects from Telegram.
func (a *Adapter) Close() error {
	a.mu.Lock()
	cancel, done := a.cancel, a.done
	a.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}

// Login waits until the session is ready.
func (a *Adapter) Login() error {
	select {
	case <-a.ctx.Done():
		return a.ctx.Err()
	case <-a.Ready():
	}
	return a.AuthErr()
}

// Logout ends the session on the server and forgets it here.
func (a *Adapter) Logout() error {
	raw, err := a.api()
	if err != nil {
		return err
	}
	ctx, cancel := a.short()
	defer cancel()
	if _, err := raw.AuthLogOut(ctx); err != nil {
		return plain(err)
	}
	_ = a.Close()
	a.mu.Lock()
	a.authed, a.self, a.dialogsLoaded = false, nil, false
	a.chats, a.peers = map[string]core.Chat{}, map[string]peerInfo{}
	a.mu.Unlock()
	return os.Remove(a.sessionPath)
}

// Chat returns one chat as it is now; its unread count is the true one.
func (a *Adapter) Chat(id string) (core.Chat, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats[id]
	return c, ok
}
