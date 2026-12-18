// Package whatsapp implements core.LiveMessenger for WhatsApp via whatsmeow.
//
// Login pairs this device with your phone by QR code (WhatsApp → Linked
// devices → Link a device). The session is stored locally, so scanning is
// a one-time step. Chat history comes from the phone's history sync plus
// live messages; WhatsApp has no server-side history API.
package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	_ "modernc.org/sqlite"

	"github.com/SaiArnav/ZetaChat/core"
)

var (
	// ErrNotAuthorized is returned when an operation needs a paired session.
	ErrNotAuthorized = errors.New("whatsapp: not linked yet — scan the QR code")
)

const chatIDPrefix = "wa-"

// Adapter implements core.LiveMessenger for WhatsApp.
type Adapter struct {
	storePath string
	logOut    io.Writer // library logs go here (file), never stdout

	mu        sync.Mutex
	client    *whatsmeow.Client
	authed    bool
	paired    bool
	ready     chan struct{}
	runErr    error
	ctx       context.Context
	cancel    context.CancelFunc
	qrCodes   chan string
	updates   chan core.Message
	closed    bool
	qrSent    bool // a pairing code reached the UI (watchdog disarms)
	selfName  string
	selfJID   types.JID
	chats     map[string]core.Chat      // jid -> chat metadata
	messages  map[string][]core.Message // jid -> newest-first history
	pushNames map[types.JID]string      // sender jid -> display name
}

// New creates a WhatsApp adapter. The session database lives at storePath.
func New(storePath string) *Adapter {
	return &Adapter{
		storePath: storePath,
		ready:     make(chan struct{}),
		qrCodes:   make(chan string, 4),
		updates:   make(chan core.Message, 256),
		chats:     map[string]core.Chat{},
		messages:  map[string][]core.Message{},
		pushNames: map[types.JID]string{},
	}
}

// SetLogWriter routes whatsmeow's internal logging to w (a log file).
// Without it, library logs are discarded — they must never reach the
// terminal while the TUI is running.
func (a *Adapter) SetLogWriter(w io.Writer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logOut = w
}

// PlatformName reports the platform served by this adapter.
func (a *Adapter) PlatformName() core.Platform { return core.PlatformWhatsApp }

// QRCodes streams pairing codes until the device is linked.
func (a *Adapter) QRCodes() <-chan string { return a.qrCodes }

// Updates returns the channel receiving live messages.
func (a *Adapter) Updates() <-chan core.Message { return a.updates }

// Ready is closed once pairing + connecting finished (success or error).
func (a *Adapter) Ready() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}

// AuthErr returns the connection error, if any.
func (a *Adapter) AuthErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runErr
}

// SelfName returns a display name for the linked account.
func (a *Adapter) SelfName() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.selfName != "" {
		return a.selfName
	}
	return "linked device"
}

// Connect opens the WebSocket to WhatsApp in the background. If no session
// exists yet it starts the QR pairing flow and streams codes on QRCodes().
func (a *Adapter) Connect(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)
	go a.run()
}

// Reconnect tears down the current attempt and starts a fresh one
// (used by the pairing screen's retry key after a connect failure).
func (a *Adapter) Reconnect(ctx context.Context) {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	if a.client != nil {
		a.client.Disconnect()
		a.client = nil
	}
	a.ready = make(chan struct{})
	a.runErr = nil
	a.authed = false
	a.paired = false
	a.qrSent = false
	a.closed = false
	a.mu.Unlock()
	// Drain stale pairing codes so the UI doesn't show an expired QR.
	for {
		select {
		case <-a.qrCodes:
		default:
			a.Connect(ctx)
			return
		}
	}
}

// refreshWAVersion fetches the current WhatsApp Web version and adopts
// it if newer than the library default. A stale hardcoded version is
// what caused "Client outdated (405)" connect failures; fetching at
// startup makes the client self-healing between library updates.
// Best effort: any failure keeps the library default.
func refreshWAVersion(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	latest, err := whatsmeow.GetLatestVersion(ctx, http.DefaultClient)
	if err == nil && latest != nil && store.GetWAVersion().LessThan(*latest) {
		store.SetWAVersion(*latest)
	}
}

// connectWatchdog fails the attempt if nothing terminal happens and no
// pairing code was ever produced, so the UI never spins forever on
// "waiting for pairing code…". Once a QR code is shown the user may
// take as long as they like, so the watchdog disarms.
func (a *Adapter) connectWatchdog(ready chan struct{}) {
	select {
	case <-ready:
	case <-time.After(45 * time.Second):
		a.mu.Lock()
		qrSent := a.qrSent
		a.mu.Unlock()
		if !qrSent {
			a.markReady(errors.New("whatsapp: connection timed out — check your internet, then press r to retry"))
		}
	}
}

func (a *Adapter) run() {
	refreshWAVersion(a.ctx)
	a.mu.Lock()
	logOut, ready := a.logOut, a.ready
	a.mu.Unlock()
	go a.connectWatchdog(ready)
	container, err := sqlstore.New(context.Background(), "sqlite",
		"file:"+a.storePath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
		newFileLogger(logOut, "store", "ERROR"))
	if err != nil {
		a.markReady(fmt.Errorf("whatsapp store open: %w", err))
		return
	}
	device, err := container.GetFirstDevice(a.ctx)
	if err != nil {
		a.markReady(fmt.Errorf("whatsapp device load: %w", err))
		return
	}

	client := whatsmeow.NewClient(device, newFileLogger(logOut, "client", "WARN"))
	client.AddEventHandler(a.onEvent)

	a.mu.Lock()
	a.client = client
	unpaired := client.Store.ID == nil
	a.mu.Unlock()

	if unpaired {
		qrChan, err := client.GetQRChannel(a.ctx)
		if err != nil {
			a.markReady(fmt.Errorf("whatsapp qr channel: %w", err))
			return
		}
		if err := client.Connect(); err != nil {
			a.markReady(fmt.Errorf("whatsapp connect: %w", err))
			return
		}
		for evt := range qrChan {
			switch evt.Event {
			case "code":
				a.mu.Lock()
				a.qrSent = true
				a.mu.Unlock()
				select {
				case a.qrCodes <- evt.Code:
				case <-a.ctx.Done():
					a.markReady(nil)
					return
				}
			case "success":
				// pairing succeeded; onEvent(PairSuccess/Connected) finishes up
			case "timeout":
				a.markReady(errors.New("whatsapp: QR expired — press r to get a new code"))
				return
			case "error":
				if evt.Error != nil {
					a.markReady(fmt.Errorf("whatsapp pairing failed: %w — press r to retry", evt.Error))
					return
				}
			default:
			}
		}
		return
	}

	if err := client.Connect(); err != nil {
		a.markReady(fmt.Errorf("whatsapp connect: %w", err))
		return
	}
}

// isReady reports whether the terminal state was already reached.
func (a *Adapter) isReady() bool {
	a.mu.Lock()
	ready := a.ready
	a.mu.Unlock()
	select {
	case <-ready:
		return true
	default:
		return false
	}
}

func (a *Adapter) markConnected() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.paired && !a.authed {
		a.authed = true
		close(a.ready)
	}
}

func (a *Adapter) markReady(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	select {
	case <-a.ready:
		return // already closed
	default:
	}
	if err != nil {
		a.runErr = err
	}
	a.authed = true // terminal state reached either way
	close(a.ready)
}

// onEvent processes connection lifecycle and message events.
func (a *Adapter) onEvent(evt interface{}) {
	switch e := evt.(type) {

	case *events.PairSuccess:
		a.mu.Lock()
		a.paired = true
		a.selfJID = e.ID
		a.selfName = "linked: +" + e.ID.User
		a.mu.Unlock()
		a.markConnected()
		a.refreshChats()

	case events.Connected:
		a.mu.Lock()
		a.paired = true
		a.mu.Unlock()
		a.markConnected()
		a.refreshChats()

	case *events.LoggedOut:
		a.markReady(errors.New("whatsapp session logged out — press r to re-link"))

	case *events.ConnectFailure:
		// e.g. 405 client-outdated. whatsmeow will not recover on its
		// own before first connect, so surface it instead of spinning.
		if !a.isReady() {
			msg := e.Reason.String()
			if e.Reason == events.ConnectFailureClientOutdated {
				msg = "client version outdated (405) — update ZetaChat, then press r to retry"
			}
			a.markReady(fmt.Errorf("whatsapp connect failed: %s", msg))
		}

	case *events.StreamError:
		if !a.isReady() {
			a.markReady(fmt.Errorf("whatsapp stream error (%s) — press r to retry", e.Code))
		}

	case *events.HistorySync:
		a.absorbHistory(e)

	case *events.Message:
		msg := a.mapMessage(e.Info, e.Message)
		a.pushMessage(msg)
		a.rememberChat(msg)
		a.rememberPushName(e.Info.Sender, e.Info.PushName)
	}
}

// refreshChats pulls the joined group list into the chat map.
func (a *Adapter) refreshChats() {
	a.mu.Lock()
	client := a.client
	a.mu.Unlock()
	if client == nil {
		return
	}

	groups, err := client.GetJoinedGroups(a.ctx)
	if err != nil {
		return // best effort; DMs come from history/live events anyway
	}
	for _, g := range groups {
		name := g.Name
		if name == "" {
			name = "group-" + g.JID.User
		}
		a.mu.Lock()
		a.chats["wa-"+g.JID.String()] = core.Chat{
			ID:        "wa-" + g.JID.String(),
			Platform:  core.PlatformWhatsApp,
			Name:      name,
			IsGroup:   true,
			UpdatedAt: time.Now(),
		}
		a.mu.Unlock()
	}
}
