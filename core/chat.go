package core

import "time"

// Chat represents a conversation thread on any platform (DM, group, channel).
type Chat struct {
	ID       string
	Platform Platform
	Name     string
	// Phone is the DM counterpart's phone number in international
	// format ("+91…") when the platform exposes one (WhatsApp).
	// Empty for groups and platforms without phone numbers. Shown
	// next to the name in the info panel so a saved/push name never
	// hides which number it belongs to.
	Phone       string
	IsGroup     bool
	UnreadCount int
	LastMessage *Message
	UpdatedAt   time.Time

	Pinned       bool
	Archived     bool
	MutedUntil   time.Time // zero = not muted; MuteForever = until unmuted
	MarkedUnread bool
	// Left is set when the account is no longer in the group/channel.
	Left bool
	// ReadOnly is set when the account may not post (broadcast channels).
	ReadOnly bool
}

// MuteForever is the MutedUntil value for "until I unmute it".
var MuteForever = time.Unix(1<<31-1, 0).UTC()

// Muted reports whether notifications are silenced at t.
func (c Chat) Muted(t time.Time) bool { return c.MutedUntil.After(t) }

// Passing reports whether this is only somebody nearby in Local: nobody wrote
// yet, and the user did nothing with the chat.
func (c Chat) Passing() bool {
	return c.Platform == PlatformLocal && !c.IsGroup && c.UpdatedAt.IsZero() && c.LastMessage == nil &&
		!c.Pinned && !c.Archived && !c.MarkedUnread && c.MutedUntil.IsZero()
}
