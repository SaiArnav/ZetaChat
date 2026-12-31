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
	"slices"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	_ "modernc.org/sqlite"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

var (
	// ErrNotAuthorized is returned when an operation needs a paired session.
	ErrNotAuthorized = errors.New("WhatsApp is not linked yet")
)

const chatIDPrefix = "wa-"

// Adapter implements core.LiveMessenger for WhatsApp.
type Adapter struct {
	plat      core.Platform // carries the account number
	storePath string
	logOut    io.Writer // library logs go here (file), never stdout

	mu         sync.Mutex
	photoMu    sync.Mutex
	photoNext  time.Time // when the next profile photo may be asked for
	client     *whatsmeow.Client
	authed     bool
	paired     bool
	ready      chan struct{}
	runErr     error
	ctx        context.Context
	cancel     context.CancelFunc
	parent     context.Context // what Connect was given
	qrCodes    chan string
	updates    chan core.Message
	events     chan core.Event
	container  *sqlstore.Container
	linkCancel context.CancelFunc // set while pairing
	quiet      bool               // do not tell senders their messages were read
	closed     bool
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
	// older waits for the phone's answer, per chat.
	older      map[string]chan olderPage
	askHistory func(ctx context.Context, before *types.MessageInfo) error
	// groupFetch throttles async group-name lookups per chat.
	groupFetch map[string]bool
	// retries are the files that the phone was asked to upload again.
	retries map[string]chan *events.MediaRetry
	// nameRefreshTimer debounces bulk chat-name re-resolution.
	nameRefreshTimer *time.Timer
}

// New creates a WhatsApp adapter. The session database lives at storePath;
// the chat/message cache is cache.db in the same directory.
func New(storePath string) *Adapter {
	a := &Adapter{
		plat:       core.PlatformWhatsApp,
		events:     make(chan core.Event, 512),
		storePath:  storePath,
		ready:      make(chan struct{}),
		qrCodes:    make(chan string, 4),
		updates:    make(chan core.Message, 256),
		chats:      map[string]core.Chat{},
		messages:   map[string][]core.Message{},
		pushNames:  map[types.JID]string{},
		savedNames: map[types.JID]string{},
		lidPN:      map[types.JID]types.JID{},
		older:      map[string]chan olderPage{},
		groupFetch: map[string]bool{},
	}
	a.askHistory = a.requestHistory
	return a
}

// SetLogWriter routes whatsmeow's internal logging to w (a log file).
// Without it, library logs are discarded — they must never reach the
// terminal while the TUI is running.
func (a *Adapter) SetLogWriter(w io.Writer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logOut = w
}

// SetAccount makes this adapter serve another account of the platform.
// Call before Connect; storePath must be unique per account.
func (a *Adapter) SetAccount(p core.Platform) { a.plat = p }

// SetReadReceipts chooses whether senders see that you read their messages.
func (a *Adapter) SetReadReceipts(on bool) {
	a.mu.Lock()
	a.quiet = !on
	a.mu.Unlock()
}

// PlatformName reports the platform served by this adapter.
func (a *Adapter) PlatformName() core.Platform { return a.plat }

// Events streams ticks, edits, reactions, typing and connection changes.
func (a *Adapter) Events() <-chan core.Event { return a.events }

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
	if a.cache == nil && !a.closed {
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
	chats, err := cache.CachedChatsFor(a.plat)
	if err != nil {
		a.logf("whatsapp cache load: %v", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range chats {
		if _, ok := a.chats[c.ID]; !ok {
			if isGroupPlaceholder(c.Name) && !strings.HasPrefix(c.Name, groupWith) {
				c.Name = noGroupName
			}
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

// onEvent processes connection lifecycle, message and name events.
func (a *Adapter) onEvent(evt interface{}) {
	switch e := evt.(type) {

	case *events.PairSuccess:
		a.mu.Lock()
		a.selfJID = e.ID.ToNonAD()
		a.selfName = "+" + e.ID.User
		a.mu.Unlock()
		// The server restarts the stream now; Connected follows.

	case *events.Connected:
		a.markConnected()
		go a.refreshChats()

	case *events.Disconnected, *events.KeepAliveTimeout:
		a.emit(core.Event{Kind: core.EventConn})

	case *events.KeepAliveRestored:
		a.emit(core.Event{Kind: core.EventConn, On: true})

	case *events.LoggedOut:
		a.mu.Lock()
		a.paired = false
		a.mu.Unlock()
		a.markFailed(fmt.Errorf("%w: this device was unlinked from your phone", core.ErrNeedsLink))

	case *events.StreamReplaced:
		a.markFailed(errors.New("ZetaChat is open somewhere else with this WhatsApp account. Close it there, then retry"))

	case *events.TemporaryBan:
		a.markFailed(fmt.Errorf("WhatsApp has temporarily blocked this account: %s", e))

	case *events.ClientOutdated:
		a.markFailed(errOutdated)

	case *events.ConnectFailure:
		err := fmt.Errorf("WhatsApp refused the connection (%s). Trying again in a minute", e.Reason)
		a.markFailed(err)
		a.retryLater(err)

	case *events.HistorySync:
		a.absorbHistory(e)

	case *events.Message:
		a.onMessage(e)

	case *events.UndecryptableMessage:
		if !e.IsUnavailable || e.UnavailableType == "" {
			// The sender's phone resends it; the real one replaces this.
			a.onMessage(&events.Message{Info: e.Info, Message: &waE2E.Message{
				Conversation: proto.String("Waiting for this message. Open WhatsApp on your phone if it does not appear.")}})
		}

	case *events.MediaRetry:
		a.mu.Lock()
		c := a.retries[string(e.MessageID)]
		a.mu.Unlock()
		if c != nil {
			select {
			case c <- e:
			default: // answered twice
			}
		}

	case *events.Receipt:
		a.onReceipt(e)

	case *events.ChatPresence:
		a.emit(core.Event{Kind: core.EventTyping, ChatID: a.chatID(e.Chat, e.SenderAlt), On: e.State == types.ChatPresenceComposing,
			User: core.User{DisplayName: a.resolveIdentity(e.Sender, e.SenderAlt, "").name}})

	case *events.Presence:
		a.emit(core.Event{Kind: core.EventPresence, ChatID: a.chatID(e.From, types.JID{}), On: !e.Unavailable, At: e.LastSeen})

	case *events.Pin:
		a.updateChat(e.JID, func(c *core.Chat) { c.Pinned = e.Action.GetPinned() })
	case *events.Archive:
		a.updateChat(e.JID, func(c *core.Chat) { c.Archived = e.Action.GetArchived() })
	case *events.Mute:
		a.updateChat(e.JID, func(c *core.Chat) { c.MutedUntil = muteTime(e.Action.GetMuted(), e.Action.GetMuteEndTimestamp()) })
	case *events.MarkChatAsRead:
		a.updateChat(e.JID, func(c *core.Chat) {
			c.MarkedUnread = !e.Action.GetRead()
			if e.Action.GetRead() {
				c.UnreadCount = 0
			}
		})
	case *events.DeleteForMe:
		a.hide(a.chatID(e.ChatJID, types.JID{}), chatIDPrefix+e.MessageID)
	case *events.ClearChat:
		a.clear(a.chatID(e.JID, types.JID{}), e.Timestamp)
	case *events.DeleteChat:
		a.clear(a.chatID(e.JID, types.JID{}), e.Timestamp)

	case *events.Contact:
		// Saved-contact name added/changed/removed on the phone.
		// whatsmeow has already written it to Store.Contacts.
		a.rememberContactEvent(e)
		go a.refreshChatName(e.JID)

	case *events.Picture:
		a.photoChanged(e)

	case *events.PushNameSetting: // changed on the phone, or by ourselves
		if n := e.Action.GetName(); n != "" {
			a.mu.Lock()
			a.selfName = n
			a.mu.Unlock()
		}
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
		for _, j := range e.Leave {
			if a.isSelf(j) {
				a.updateChat(e.JID, func(c *core.Chat) { c.Left = true })
			}
		}
		for _, j := range e.Join {
			if a.isSelf(j) {
				a.updateChat(e.JID, func(c *core.Chat) { c.Left = false })
			}
		}
		if e.Ephemeral != nil {
			a.setTimer(a.chatID(e.JID, types.JID{}), e.Ephemeral.DisappearingTimer)
		}
		if e.Announce != nil {
			ro := e.Announce.IsAnnounce
			a.updateChat(e.JID, func(c *core.Chat) { c.ReadOnly = ro })
		}

	case *events.JoinedGroup:
		a.updateChat(e.JID, func(c *core.Chat) { c.IsGroup, c.Left = true, false })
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
		c = core.Chat{ID: id, Platform: a.plat, IsGroup: true}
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
					name = noGroupName
				}
				id := chatIDPrefix + g.JID.ToNonAD().String()
				a.mu.Lock()
				c, ok := a.chats[id]
				if !ok {
					c = core.Chat{ID: id, Platform: a.plat}
				}
				// Only a real group name replaces a known one; the
				// placeholder never downgrades it. UpdatedAt and
				// LastMessage are left alone — joining/listing a
				// group is not message activity.
				if c.Name == "" || !isGroupPlaceholder(name) {
					c.Name = name
				}
				c.IsGroup, c.Left = true, false
				c.ReadOnly = g.IsAnnounce && !a.adminLocked(g.Participants)
				a.chats[id] = c
				a.mu.Unlock()
				changed = append(changed, c)
			}
			joined := map[string]bool{}
			for _, c := range changed {
				joined[c.ID] = true
			}
			a.mu.Lock()
			for id, c := range a.chats {
				if c.IsGroup && !joined[id] && !c.Left && strings.HasSuffix(id, "@"+types.GroupServer) {
					c.Left = true
					a.chats[id] = c
					changed = append(changed, c)
				}
			}
			a.mu.Unlock()
			a.persistChats(changed)
		}
		// Best effort: DMs come from history/live events anyway.
	}
	a.refreshAllChatNames()
	a.emit(core.Event{Kind: core.EventReload})
}

// What is shown until WhatsApp tells a name. Its own numbers for groups and for
// people who hide theirs mean nothing to a reader.
const (
	noGroupName  = "Unnamed group"
	noPersonName = "Unknown person"
)

// groupWith starts the name of a group that WhatsApp tells none for. It ends
// with a no-break space, so no group that somebody named like this is meant.
const groupWith = "Group with\u00a0"

// isGroupPlaceholder also knows "group-<number>", which older versions stored.
func isGroupPlaceholder(name string) bool {
	return name == noGroupName || strings.HasPrefix(name, groupWith) || strings.HasPrefix(name, "group-")
}

// nameUnknownGroups names groups after who wrote in them last. WhatsApp tells
// no name for a group that was left, and all of them would look the same.
func (a *Adapter) nameUnknownGroups() {
	a.mu.Lock()
	cache := a.cache
	var ids []string
	for id, c := range a.chats {
		if c.IsGroup && isGroupPlaceholder(c.Name) {
			ids = append(ids, id)
		}
	}
	a.mu.Unlock()
	if cache == nil {
		return
	}
	var changed []core.Chat
	for _, id := range ids {
		msgs, err := cache.RecentMessages(a.plat, id, 100)
		if err != nil {
			a.logf("whatsapp group names: %v", err)
			return
		}
		var names []string
		for i := len(msgs) - 1; i >= 0 && len(names) < 3; i-- {
			n := msgs[i].Sender.DisplayName
			if !msgs[i].Out && n != "" && n != noPersonName && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			continue
		}
		a.mu.Lock()
		c := a.chats[id]
		if name := groupWith + strings.Join(names, ", "); isGroupPlaceholder(c.Name) && c.Name != name {
			c.Name = name
			a.chats[id] = c
			changed = append(changed, c)
		}
		a.mu.Unlock()
	}
	a.persistChats(changed)
	if len(changed) > 0 {
		a.emit(core.Event{Kind: core.EventReload})
	}
}

// Chat returns one chat as it is now; its unread count is the true one.
func (a *Adapter) Chat(id string) (core.Chat, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats[id]
	return c, ok
}
