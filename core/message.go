package core

import "time"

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

// Attachment represents a file, image, or media item attached to a message.
type Attachment struct {
	ID        string
	FileName  string
	MimeType  string
	URL       string // local cache path or remote URL, adapter-defined
	SizeBytes int64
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
}
