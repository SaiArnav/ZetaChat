package core

import (
	"context"
	"time"
)

// Everything below is an optional adapter capability. The UI asks with a
// type assertion and hides what a platform cannot do.

// Linker is implemented by adapters that need the user to link an account.
// Connect never starts an expiring step; StartLink does, when the user has
// chosen the platform and is looking at the screen.
type Linker interface {
	StartLink(ctx context.Context)
	// StopLink ends pairing when the user leaves the screen.
	StopLink()
}

type PromptKind string

const (
	PromptPhone    PromptKind = "phone"
	PromptCode     PromptKind = "code"
	PromptPassword PromptKind = "password"
)

// Prompt is one question during sign-in. Error explains why the previous
// answer was refused.
type Prompt struct {
	Kind  PromptKind
	Hint  string
	Error string
	Reply chan<- string // buffered; answer once
}

// PromptStreamer is implemented by adapters that sign in with typed answers
// (Telegram: phone, code, password).
type PromptStreamer interface {
	Prompts() <-chan Prompt
}

type Editor interface {
	EditMessage(chatID, msgID, text string) error
}

type Deleter interface {
	DeleteMessage(chatID, msgID string, forEveryone bool) error
}

// Reactor sets this account's reaction; an empty emoji removes it.
type Reactor interface {
	React(chatID, msgID, emoji string) error
}

// Forwarder forwards within one platform and returns the new message.
type Forwarder interface {
	ForwardMessage(fromChatID, msgID, toChatID string) (Message, error)
}

// Downloader saves an attachment to path.
type Downloader interface {
	Download(ctx context.Context, m Message, att Attachment, path string) error
}

type TypingSender interface {
	SendTyping(chatID string, typing bool) error
}

// PresenceWatcher asks the platform to report a contact's online state.
type PresenceWatcher interface {
	WatchPresence(chatID string)
}

// ChatManager changes chat state on the platform itself.
type ChatManager interface {
	SetPinned(chatID string, on bool) error
	SetArchived(chatID string, on bool) error
	SetMuted(chatID string, until time.Time) error
	SetUnread(chatID string, on bool) error
	ClearHistory(chatID string) error
}

type Member struct {
	User
	Admin bool
	Owner bool
	Self  bool
}

type GroupInfo struct {
	Name        string
	Description string
	Members     []Member
	// Total can exceed len(Members) when the platform hides the list.
	Total      int
	InviteLink string
}

type GroupManager interface {
	Group(chatID string) (GroupInfo, error)
	LeaveGroup(chatID string) error
	// JoinGroup accepts an invite link or @name.
	JoinGroup(link string) error
}

// PreviewKind says what a Previewer wrote.
type PreviewKind int

const (
	PreviewPoor PreviewKind = iota // blurry: fine for now, not worth keeping
	PreviewGood                    // good enough for a small picture
	PreviewFile                    // the whole file
)

// Previewer gets a picture for a photo, video or sticker, small if possible.
// It is used without being asked, so it must not bother anyone or cost much.
type Previewer interface {
	Preview(ctx context.Context, m Message, a Attachment, path string) (PreviewKind, error)
}

// AvatarSource gets profile photos. id is a chat's ID or a sender's. known is
// the version that is here already. It returns the current version, "" for
// none or a hidden one, and writes path only if that differs from known.
type AvatarSource interface {
	Avatar(ctx context.Context, id, known string, big bool, path string) (version string, err error)
}

// ReactionLimiter is a service that takes only some reactions.
type ReactionLimiter interface {
	// Reactions lists what a chat takes, and a note that says why. nil: any.
	Reactions(ctx context.Context, chatID string) (allowed []string, note string, err error)
}

// Guided is a service whose account sees only part of what a person sees.
type Guided interface {
	// Guide says what it sees and what is switched off, and gives the link
	// that lets it in elsewhere, if there is one.
	Guide() (note, link string)
}

// HistorySource reads messages that are older than the ones that came by
// themselves. start says that nothing is older than what it returned.
type HistorySource interface {
	Older(ctx context.Context, chatID string, before Message) (ms []Message, start bool, err error)
}

// ServerHistory is a service that keeps all messages: Messages returns the
// newest without a hole, Around the ones before and after any message, and
// Search looks through everything.
type ServerHistory interface {
	HistorySource
	Around(ctx context.Context, chatID, id string) ([]Message, error)
}

// Ad is a sponsored message. Telegram's terms ask every app that shows
// channels to show them too.
type Ad struct {
	ID          string
	Title       string
	Text        string
	Button      string
	URL         string
	Sponsor     string // who pays for it, if the service says so
	Recommended bool   // to be called that instead of "Sponsored"
}

// AdSource is a service with sponsored messages.
type AdSource interface {
	// Ad returns the one for a chat, nil if there is none.
	Ad(ctx context.Context, chatID string) (*Ad, error)
	AdSeen(chatID, id string) error
	AdOpened(chatID, id string) error
}

// Offer is a file that somebody wants to send and that is not here yet.
type Offer struct {
	ID, ChatID string
	From       User
	Name       string
	Size       int64
}

// OfferSource asks before it takes files from people the user does not know.
type OfferSource interface {
	Offers() []Offer
	AnswerOffer(o Offer, yes bool) error
}

// SafetyChecker lets two people find out whether really they write with each
// other, where no service vouches for who is who.
type SafetyChecker interface {
	SafetyCode(chatID string) (string, error) // digits, the same on both sides
	Checked(chatID string) bool
	SetChecked(chatID string, on bool) error
}
