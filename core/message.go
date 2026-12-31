package core

import (
	"strconv"
	"strings"
	"time"
)

// Platform identifies which messaging service a message/chat belongs to.
type Platform string

const (
	PlatformTelegram Platform = "telegram"
	PlatformWhatsApp Platform = "whatsapp"
	PlatformLocal    Platform = "local"
	PlatformDiscord  Platform = "discord"

	// PlatformAll is a pseudo-platform: the unified inbox view that
	// merges chats from every connected platform into one list.
	PlatformAll Platform = "all"
)

// A second account of a platform has its number in the key ("whatsapp#2").
// Caches, outbox and UI state are keyed by Platform, so accounts are
// isolated from each other without a separate account column.

// Base strips the account suffix: "whatsapp#2" -> "whatsapp".
func (p Platform) Base() Platform {
	b, _, _ := strings.Cut(string(p), "#")
	return Platform(b)
}

// Account is the 1-based account number.
func (p Platform) Account() int {
	_, n, _ := strings.Cut(string(p), "#")
	if i, err := strconv.Atoi(n); err == nil && i > 1 {
		return i
	}
	return 1
}

// WithAccount returns the key for account n of p's platform.
func (p Platform) WithAccount(n int) Platform {
	if n <= 1 {
		return p.Base()
	}
	return Platform(string(p.Base()) + "#" + strconv.Itoa(n))
}

// AttachmentKind drives icons, previews and which player opens it.
type AttachmentKind string

const (
	KindFile    AttachmentKind = "file"
	KindPhoto   AttachmentKind = "photo"
	KindVideo   AttachmentKind = "video"
	KindAudio   AttachmentKind = "audio"
	KindVoice   AttachmentKind = "voice"
	KindSticker AttachmentKind = "sticker"
)

// Attachment represents a file, image, or media item attached to a message.
type Attachment struct {
	ID        string
	FileName  string
	MimeType  string
	URL       string // local cache path or remote URL, adapter-defined
	SizeBytes int64
	Kind      AttachmentKind
	Width     int
	Height    int
	Seconds   int
	Once      bool // may be opened only once, so it is neither shown nor saved here
	Animated  bool // a video without sound that plays by itself, a GIF
	// Ref is what the adapter needs to download the file later.
	Ref string
}

// Quote is the message a reply refers to.
type Quote struct {
	ID     string
	Sender string
	Text   string
}

// Reaction is one emoji on a message. Platforms that report who reacted
// fill UserID (Count 1 each); platforms that only report totals do not.
type Reaction struct {
	Emoji  string
	Count  int
	Mine   bool
	UserID string
}

// Mention links "@Name" in a message text to a platform user.
type Mention struct {
	ID   string
	Name string
}

// MessageStatus is the delivery state of an outgoing message. Incoming
// and already-delivered history messages use StatusSent (or empty from
// older cache rows, treated as sent).
type MessageStatus string

const (
	StatusQueued    MessageStatus = "queued"
	StatusSending   MessageStatus = "sending"
	StatusSent      MessageStatus = "sent"
	StatusDelivered MessageStatus = "delivered"
	StatusRead      MessageStatus = "read"
	StatusFailed    MessageStatus = "failed"
)

// Message is the platform-agnostic representation every adapter must produce.
type Message struct {
	ID          string
	Platform    Platform
	ChatID      string
	Sender      User
	Text        string
	Timestamp   time.Time
	Attachments []Attachment
	// Out is true when the message was sent by the current account.
	Out bool
	// ClientID is the locally generated ID of an outbox message. It is
	// passed to platforms that support send dedupe (Telegram random_id,
	// WhatsApp message ID) so a crash-and-retry cannot double-send.
	ClientID string
	// Status is the outgoing delivery state (queued clock, ticks, failed).
	Status MessageStatus

	// Expires is when a disappearing message must be gone, zero = never.
	Expires time.Time

	ReplyTo    *Quote
	Reactions  []Reaction
	Mentions   []Mention
	Edited     bool
	Deleted    bool
	Forwarded  bool
	MentionsMe bool
}

// Gone says whether a disappearing message's time is up.
func (m Message) Gone(now time.Time) bool { return !m.Expires.IsZero() && !m.Expires.After(now) }

// Rank orders delivery states so an older receipt never undoes a newer one.
func (s MessageStatus) Rank() int {
	switch s {
	case StatusRead:
		return 3
	case StatusDelivered:
		return 2
	case StatusSent, "":
		return 1
	}
	return 0
}

// Preview is the one-line form used in chat lists and notifications.
func (m Message) Preview() string {
	if m.Deleted {
		return "Message deleted"
	}
	if m.Text != "" || len(m.Attachments) == 0 {
		return strings.Join(strings.Fields(m.Text), " ")
	}
	a := m.Attachments[0]
	switch a.Kind {
	case KindPhoto:
		return "Photo"
	case KindVideo:
		if a.Animated {
			return "GIF"
		}
		return "Video"
	case KindVoice:
		return "Voice message"
	case KindAudio:
		return "Audio"
	case KindSticker:
		return "Sticker"
	}
	return "File: " + a.FileName
}
