// Package whatsapp implements core.LiveMessenger for WhatsApp via whatsmeow.
//
// Login pairs this device with your phone by QR code (WhatsApp → Linked
// devices → Link a device). The session is stored locally, so scanning is
// a one-time step. Pairing requests a full history sync from the phone;
// chats and messages are persisted to the local SQLite cache (cache.db
// next to the session DB) so history survives restarts. WhatsApp has no
// server-side history API — older messages beyond the initial sync are
// fetched on demand from the phone when a chat is opened.
//
// Display names resolve saved-contact name → push name → +number, with
// LID addresses mapped back to phone numbers where WhatsApp provides
// the mapping.
package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	_ "modernc.org/sqlite"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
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

	mu         sync.Mutex
	client     *whatsmeow.Client
	authed     bool
	paired     bool
	ready      chan struct{}
	runErr     error
	ctx        context.Context
	cancel     context.CancelFunc
	qrCodes    chan string
	updates    chan core.Message
	closed     bool
	qrSent     bool // a pairing code reached the UI (watchdog disarms)
	selfName   string
	selfJID    types.JID
	chats      map[string]core.Chat      // chatID -> chat metadata
	messages   map[string][]core.Message // jid -> chronological history (bounded window; DB holds all)
	pushNames  map[types.JID]string      // sender jid -> push name seen live/in history
	savedNames map[types.JID]string      // jid -> saved contact name from history/contact events
	lidPN      map[types.JID]types.JID   // LID -> phone JID mappings seen in history/contact events

	// names resolves contacts/LIDs against the whatsmeow store.
	// Set when the client is created; tests inject a fake.
	names nameStore
	// cache persists chats+messages (cache.db beside the session DB,
	// the same file the TUI store uses). Nil until run() opens it or
	// a test injects one; persistence is best-effort without it.
	cache      *storage.Store
	cacheOwned bool
	// historyReq remembers the oldest message ID we already asked
	// the phone for older history before, per chat, so opening a
	// chat repeatedly doesn't spam on-demand requests.
	historyReq map[string]string
	// groupFetch throttles async group-name lookups per chat.
	groupFetch map[string]bool
	// nameRefreshTimer debounces bulk chat-name re-resolution.
	nameRefreshTimer *time.Timer
}

// New creates a WhatsApp adapter. The session database lives at storePath;
// the chat/message cache is cache.db in the same directory.
func New(storePath string) *Adapter {
	return &Adapter{
		storePath:  storePath,
		ready:      make(chan struct{}),
		qrCodes:    make(chan string, 4),
		updates:    make(chan core.Message, 256),
		chats:      map[string]core.Chat{},
		messages:   map[string][]core.Message{},
		pushNames:  map[types.JID]string{},
		savedNames: map[types.JID]string{},
		lidPN:      map[types.JID]types.JID{},
		historyReq: map[string]string{},
		groupFetch: map[string]bool{},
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

// requestFullHistorySync asks the phone for a full history sync at
// pairing time. whatsmeow's default DeviceProps has RequireFullSync
// off, which yields only a recent slice; turning it on (and clearing
// the day/size caps, signalling on-demand support) makes the phone
// send its full chat history in the initial sync. This only takes
// effect when pairing a new linked device — an already-linked
// session must be unlinked and re-scanned once to get the fuller
// history (see README).
func requestFullHistorySync() {
	props := store.DeviceProps
	yes := true
	props.RequireFullSync = &yes
	if props.HistorySyncConfig != nil {
		cfg := props.HistorySyncConfig
		cfg.FullSyncDaysLimit = nil
		cfg.FullSyncSizeMbLimit = nil
		cfg.RecentSyncDaysLimit = nil
		cfg.InitialSyncMaxMessagesPerChat = nil
		cfg.OnDemandReady = &yes
		cfg.CompleteOnDemandReady = &yes
	}
}

// openCache opens the shared cache.db beside the session DB so
// WhatsApp chats/messages persist across restarts. Best effort: on
// failure the adapter still works from memory for this run.
func (a *Adapter) openCache() {
	a.mu.Lock()
	if a.cache != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	path := filepath.Join(filepath.Dir(a.storePath), "cache.db")
	st, err := storage.Open(path)
	if err != nil {
		a.logf("whatsapp cache open %s: %v (history will not persist this run)", path, err)
		return
	}
	a.mu.Lock()
	if a.cache == nil {
		a.cache = st
		a.cacheOwned = true
		st = nil
	}
	a.mu.Unlock()
	if st != nil {
		st.Close()
	}
}

// loadCached reloads persisted WhatsApp chats into memory on start.
// Messages stay in SQLite and are read back by Messages()/Search(),
// so startup doesn't pull the whole history into RAM. Cached entries
// never overwrite fresher in-memory ones.
func (a *Adapter) loadCached() {
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if cache == nil {
		return
	}
	chats, err := cache.CachedChatsFor(core.PlatformWhatsApp)
	if err != nil {
		a.logf("whatsapp cache load: %v", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range chats {
		if _, ok := a.chats[c.ID]; !ok {
			a.chats[c.ID] = c
		}
	}
}

func (a *Adapter) logf(format string, args ...interface{}) {
	a.mu.Lock()
	w := a.logOut
	a.mu.Unlock()
	if w != nil {
		fmt.Fprintf(w, format+"\n", args...)
	}
}

// context returns a usable context for store lookups even before
// Connect (tests) or after cancellation.
func (a *Adapter) context() context.Context {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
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
	requestFullHistorySync()
	a.openCache()
	a.loadCached()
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
	a.names = clientNameStore{dev: client.Store}
	if client.Store.ID != nil {
		a.selfJID = client.Store.ID.ToNonAD()
		if a.selfName == "" {
			a.selfName = "linked: +" + a.selfJID.User
		}
	}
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

// onEvent processes connection lifecycle, message and name events.
func (a *Adapter) onEvent(evt interface{}) {
	switch e := evt.(type) {

	case *events.PairSuccess:
		a.mu.Lock()
		a.paired = true
		a.selfJID = e.ID.ToNonAD()
		a.selfName = "linked: +" + e.ID.User
		a.mu.Unlock()
		a.markConnected()
		go a.refreshChats()

	case events.Connected:
		a.mu.Lock()
		a.paired = true
		a.mu.Unlock()
		a.markConnected()
		go a.refreshChats()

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
		a.rememberPushName(e.Info.Sender, e.Info.PushName)
		if !e.Info.SenderAlt.IsEmpty() {
			a.rememberPushName(e.Info.SenderAlt, e.Info.PushName)
			a.rememberLIDMapping(e.Info.Sender, e.Info.SenderAlt)
		}
		if !e.Info.RecipientAlt.IsEmpty() {
			a.rememberLIDMapping(e.Info.Chat, e.Info.RecipientAlt)
		}
		msg := a.mapMessage(e.Info, e.Message)
		if msg.Text == "" && len(msg.Attachments) == 0 {
			return // protocol/reaction/etc. with nothing to show
		}
		a.ingestMessage(msg, e.Info)
		// Relay to the TUI; without this live WhatsApp messages
		// never appeared until the chat list was reloaded.
		select {
		case a.updates <- msg:
		default: // UI far behind; history is persisted regardless
		}

	case *events.Contact:
		// Saved-contact name added/changed/removed on the phone.
		// whatsmeow has already written it to Store.Contacts.
		a.rememberContactEvent(e)
		go a.refreshChatName(e.JID)

	case *events.PushName:
		a.rememberPushName(e.JID, e.NewPushName)
		if !e.JIDAlt.IsEmpty() {
			a.rememberPushName(e.JIDAlt, e.NewPushName)
			a.rememberLIDMapping(e.JID, e.JIDAlt)
		}
		go a.refreshChatName(e.JID)

	case *events.BusinessName:
		go a.refreshChatName(e.JID)

	case *events.AppStateSyncComplete:
		// Contact names may have just landed in bulk; re-resolve
		// every DM name against the store (debounced: this fires
		// once per app-state patch).
		a.scheduleRefreshAllChatNames()

	case *events.GroupInfo:
		if e.Name != nil && e.Name.Name != "" {
			a.setGroupName(e.JID, e.Name.Name)
		}

	case *events.JoinedGroup:
		if e.Name != "" {
			a.setGroupName(e.JID, e.Name)
		}
	}
}

// rememberContactEvent records a saved name (or its removal) and any
// LID<->phone mapping the contact action carries, so name resolution
// works even before/without a Store.Contacts hit.
func (a *Adapter) rememberContactEvent(e *events.Contact) {
	a.mu.Lock()
	defer a.mu.Unlock()
	jid := e.JID.ToNonAD()
	if e.Action == nil {
		delete(a.savedNames, jid)
		return
	}
	name := e.Action.GetFullName()
	if name == "" {
		name = e.Action.GetFirstName()
	}
	if name != "" {
		a.savedNames[jid] = name
	} else {
		delete(a.savedNames, jid)
	}
	for _, raw := range []string{e.Action.GetPnJID(), e.Action.GetLidJID()} {
		if other, err := parseJID(raw); err == nil && !other.IsEmpty() {
			a.rememberLIDMappingLocked(jid, other.ToNonAD())
			if name != "" {
				a.savedNames[other.ToNonAD()] = name
			}
		}
	}
}

// rememberLIDMapping records a LID<->phone pair from whichever side
// was seen first.
func (a *Adapter) rememberLIDMapping(x, y types.JID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rememberLIDMappingLocked(x.ToNonAD(), y.ToNonAD())
}

func (a *Adapter) rememberLIDMappingLocked(x, y types.JID) {
	switch {
	case x.Server == types.HiddenUserServer && y.Server == types.DefaultUserServer:
		a.lidPN[x] = y
	case y.Server == types.HiddenUserServer && x.Server == types.DefaultUserServer:
		a.lidPN[y] = x
	}
}

// setGroupName records a group's real name, preserving its preview
// and last-activity time, and persists it.
func (a *Adapter) setGroupName(jid types.JID, name string) {
	id := chatIDPrefix + jid.ToNonAD().String()
	a.mu.Lock()
	c, ok := a.chats[id]
	if !ok {
		c = core.Chat{ID: id, Platform: core.PlatformWhatsApp, IsGroup: true}
	}
	c.Name = name
	c.IsGroup = true
	a.chats[id] = c
	a.mu.Unlock()
	a.persistChats([]core.Chat{c})
}

// refreshChats pulls the joined group list into the chat map (merging,
// never wiping previews/timestamps) and re-resolves DM names against
// the contact store.
func (a *Adapter) refreshChats() {
	a.mu.Lock()
	client := a.client
	ctx := a.ctx
	a.mu.Unlock()
	if client != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		groups, err := client.GetJoinedGroups(ctx)
		if err == nil {
			var changed []core.Chat
			for _, g := range groups {
				name := g.Name
				if name == "" {
					name = "group-" + g.JID.User
				}
				id := chatIDPrefix + g.JID.ToNonAD().String()
				a.mu.Lock()
				c, ok := a.chats[id]
				if !ok {
					c = core.Chat{ID: id, Platform: core.PlatformWhatsApp}
				}
				// Only a real group name replaces a known one; the
				// placeholder never downgrades it. UpdatedAt and
				// LastMessage are left alone — joining/listing a
				// group is not message activity.
				if c.Name == "" || !isGroupPlaceholder(name) {
					c.Name = name
				}
				c.IsGroup = true
				a.chats[id] = c
				a.mu.Unlock()
				changed = append(changed, c)
			}
			a.persistChats(changed)
		}
		// Best effort: DMs come from history/live events anyway.
	}
	a.refreshAllChatNames()
}

func isGroupPlaceholder(name string) bool {
	return len(name) > 6 && name[:6] == "group-"
}
