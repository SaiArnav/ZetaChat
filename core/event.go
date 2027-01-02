package core

import (
	"strconv"
	"strings"
	"time"
)

type EventKind int

const (
	EventEdited   EventKind = iota + 1 // MessageID, Text
	EventDeleted                       // MessageIDs; ChatID may be empty (Telegram private chats)
	EventReaction                      // MessageID; Reactions replaces all, else User+Emoji
	EventReceipt                       // MessageIDs or UpTo, Status
	EventTyping                        // User, On
	EventPresence                      // On, At = last seen
	EventConn                          // On, Err
	EventChat                          // Chat: flags or name changed
	EventReload                        // chat list changed as a whole
	EventAvatar                        // ChatID has another profile photo
	EventOffer                         // Offer: somebody wants to send a file
)

// Event is a live change that is not a new message.
type Event struct {
	Kind       EventKind
	Platform   Platform
	ChatID     string
	MessageIDs []string
	UpTo       string // numeric message ID: applies to every own message up to it
	Text       string
	Emoji      string
	Reactions  []Reaction
	User       User
	Mine       bool
	Status     MessageStatus
	On         bool
	At         time.Time
	Err        error
	Chat       *Chat
	Offer      *Offer
}

// EventStreamer is implemented by adapters that report live changes.
type EventStreamer interface {
	Events() <-chan Event
}

func (e Event) targets(m *Message) bool {
	// Telegram channels number their own messages; an event without a chat
	// is about private chats and basic groups, which share one sequence.
	if e.ChatID == "" && m.Platform.Base() == PlatformTelegram && strings.HasPrefix(m.ChatID, "s") {
		return false
	}
	if e.ChatID != "" && e.ChatID != m.ChatID {
		return false
	}
	if e.UpTo != "" {
		up, err1 := strconv.Atoi(e.UpTo)
		id, err2 := strconv.Atoi(m.ID)
		return err1 == nil && err2 == nil && id <= up
	}
	for _, id := range e.MessageIDs {
		if id == m.ID {
			return true
		}
	}
	return false
}

// Apply folds an event into m and reports whether anything changed.
func (e Event) Apply(m *Message) bool {
	if !e.targets(m) {
		return false
	}
	switch e.Kind {
	case EventEdited:
		if m.Deleted {
			return false
		}
		m.Text, m.Edited = e.Text, true
	case EventDeleted:
		m.Text, m.Attachments, m.Reactions, m.ReplyTo, m.Deleted = "", nil, nil, nil, true
	case EventReaction:
		if e.Reactions != nil {
			m.Reactions = e.Reactions
			return true
		}
		kept := make([]Reaction, 0, len(m.Reactions)+1)
		for _, r := range m.Reactions {
			if r.UserID != e.User.ID && !(r.Mine && e.Mine) {
				kept = append(kept, r)
			}
		}
		if e.Emoji != "" {
			kept = append(kept, Reaction{Emoji: e.Emoji, Count: 1, UserID: e.User.ID, Mine: e.Mine})
		}
		m.Reactions = kept
	case EventReceipt:
		if !m.Out || e.Status.Rank() <= m.Status.Rank() {
			return false
		}
		m.Status = e.Status
	default:
		return false
	}
	return true
}
