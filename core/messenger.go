package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Messenger is the contract every platform adapter must satisfy.
// The TUI, CLI, and AI-agent tools only ever talk to this interface —
// never to a platform-specific client directly.
type Messenger interface {
	// Login authenticates with the platform (may trigger an interactive
	// flow, e.g. QR code or phone code, handled by the adapter itself).
	Login() error

	// Chats returns the list of conversations visible to the account.
	Chats() ([]Chat, error)

	// Messages returns message history for a given chat.
	Messages(chatID string) ([]Message, error)

	// SendMessage sends a text message to a chat.
	// Callers (CLI/TUI/agent) are responsible for confirming intent
	// with the user before calling this — see SPEC.md section 9.
	SendMessage(chatID string, text string) error

	// Search returns messages matching a query within this platform.
	Search(query string) ([]Message, error)

	// Logout ends the session and clears any cached credentials.
	Logout() error
}

// LiveMessenger extends Messenger for adapters that stream live updates
// and manage their own connection lifecycle. The TUI drives platforms
// exclusively through this interface.
type LiveMessenger interface {
	Messenger

	// PlatformName reports which platform this adapter serves.
	PlatformName() Platform

	// Connect starts the client in the background and returns immediately.
	Connect(ctx context.Context)

	// Ready is closed once the adapter finished connecting (success or error).
	Ready() <-chan struct{}

	// AuthErr returns the connection/auth error, if any.
	AuthErr() error

	// SelfName returns a display name for the authenticated account.
	SelfName() string

	// Updates yields incoming messages until the adapter is closed.
	Updates() <-chan Message

	// Close shuts the connection down.
	Close() error
}

// QRStreamer is implemented by adapters that pair by scanning a QR code
// (e.g. WhatsApp). The TUI renders each streamed code on screen until the
// user scans it; an empty string means that a phone has scanned the code.
type QRStreamer interface {
	QRCodes() <-chan string
}

// PresenceEvent reports a peer/chat appearing or disappearing live
// (Local discovery). Chat is the affected conversation; PeerCount is
// the adapter's current nearby-peer total after the change.
type PresenceEvent struct {
	Platform  Platform
	Chat      Chat
	Online    bool
	PeerCount int
}

// PresenceStreamer is an optional adapter capability: live peer
// join/leave events so the UI refreshes like a live message arrival,
// with no navigation or manual reload.
type PresenceStreamer interface {
	Presence() <-chan PresenceEvent
}

// Refresher is an optional adapter capability: rescan now (Local:
// re-announce + re-check the network) instead of waiting for a timer.
type Refresher interface {
	Refresh()
}

// Reconnector is an optional adapter capability: tear down a failed
// connection attempt and start a fresh one (pairing-screen retry).
type Reconnector interface {
	Reconnect(ctx context.Context)
}

// ChatReadMarker is an optional adapter capability: sending a read
// receipt so the platform's own unread counter clears (otherwise the
// count resurrects on every Chats() refresh).
type ChatReadMarker interface {
	// MarkChatRead tells the platform every message in chatID up to
	// lastMsgID has been seen by the user.
	MarkChatRead(chatID, lastMsgID string) error
}

// Outgoing is one message to deliver.
type Outgoing struct {
	ChatID     string
	Text       string
	ClientID   string // stable across retries so platforms drop duplicates
	Attachment string // local file path, "" for text only
	ReplyTo    string // ID of the quoted message
	Mentions   []Mention
	// Progress, when set, is told how much of the attachment is sent.
	Progress func(done, total int64)
}

// FileName is the attachment's name without the ID that the outbox puts in
// front of its copy.
func (o Outgoing) FileName() string {
	return strings.TrimPrefix(filepath.Base(o.Attachment), o.ClientID+"-")
}

// Deliverer is an optional adapter capability: idempotent sends with
// attachments and quotes. The returned message carries the platform's ID.
type Deliverer interface {
	Deliver(o Outgoing) (Message, error)
}

// ErrOffline means "not now": the platform is not connected, or the peer is
// away. The outbox waits without counting it as a failed attempt.
var ErrOffline = errors.New("offline")

// ErrOtherVersion is an ErrOffline that lasts until somebody updates.
var ErrOtherVersion = fmt.Errorf("%w: the other computer has another version of ZetaChat", ErrOffline)

// ErrNeedsLink is reported by AuthErr when the account is not linked yet.
var ErrNeedsLink = errors.New("not linked yet")

// ErrUnsupported marks an action the platform does not offer.
var ErrUnsupported = errors.New("not supported on this platform")

// sendGate is the process-wide confirmation gate consulted before any
// adapter delivers a message. Nil means sends are allowed.
var sendGate func(chatID, text string) error

// ErrSendDenied is returned by a gate that refuses a delivery.
var ErrSendDenied = errSendDenied{}

type errSendDenied struct{}

func (errSendDenied) Error() string { return "send denied by confirmation gate" }

// SetSendGate installs the global send gate — the single choke point
// every SendMessage passes through (SPEC.md section 9: "no silent
// sends, ever"). Agent/automation layers MUST install a gate that asks
// a human before returning nil.
func SetSendGate(g func(chatID, text string) error) { sendGate = g }

// GateSend applies the installed gate. Adapters call this at the top of
// SendMessage; a non-nil error aborts the delivery.
func GateSend(chatID, text string) error {
	if sendGate == nil {
		return nil
	}
	return sendGate(chatID, text)
}

// ErrGone means that the service no longer has what was asked for.
var ErrGone = errors.New("it no longer exists")
