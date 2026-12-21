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
}
