// Package discord connects a Discord bot. Discord forbids programs that run a
// personal account, so this is a bot with its own name: it sees the servers
// it was added to and what people write to it, nothing else. docs/discord.md
// has the details.
package discord

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/gorilla/websocket"

	"github.com/SaiArnav/ZetaChat/core"
)

// Memory is what ZetaChat remembers about chats. Bots have no unread counts,
// pins, mutes or list of direct messages of their own.
type Memory interface {
	CachedChatsFor(p core.Platform) ([]core.Chat, error)
}

// Switches in the Developer Portal; the flags are in Discord's documentation
// of the application object. The second of each is for apps below the review
// threshold.
const (
	flagPresence = 1<<12 | 1<<13
	flagMembers  = 1<<14 | 1<<15
	flagContent  = 1<<18 | 1<<19
)

const plainIntents = discordgo.IntentGuilds | discordgo.IntentGuildMessages | discordgo.IntentGuildMessageReactions |
	discordgo.IntentGuildMessageTyping | discordgo.IntentDirectMessages | discordgo.IntentDirectMessageReactions |
	discordgo.IntentDirectMessageTyping

// invitePermissions is what the invitation asks for: see channels, write (in
// threads too), send files, read the history, react.
const invitePermissions = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionSendMessagesInThreads |
	discordgo.PermissionAttachFiles | discordgo.PermissionReadMessageHistory | discordgo.PermissionAddReactions

var (
	retryAfter  = 15 * time.Second
	reloadAfter = 300 * time.Millisecond // servers arrive one by one
)

type Adapter struct {
	plat   core.Platform
	memory Memory
	forget func() error // drops the saved token

	client *http.Client
	files  *http.Client // the same, without the token

	mu      sync.Mutex
	token   string
	s       *discordgo.Session
	app     *discordgo.Application
	self    *discordgo.User
	runErr  error
	online  bool
	cancel  context.CancelFunc
	done    chan struct{}
	ready   chan struct{}
	kick    chan struct{} // do not wait, try now
	reload  *time.Timer
	people  map[string]*discordgo.User // by their ID
	direct  map[string]*discordgo.User // by the channel of their direct messages
	unread  map[string]int
	last    map[string]*core.Message
	greeted map[string]bool // chats that were compared with what is stored
	known   map[string]*known
	sending map[string]int // by channel
	members map[string]core.GroupInfo
	asked   map[string]time.Time

	updates chan core.Message
	events  chan core.Event
}

// New makes the service for a bot's token. forget is called when the user
// unlinks the bot.
func New(token string, memory Memory, forget func() error) *Adapter {
	a := &Adapter{
		plat: core.PlatformDiscord, token: token, memory: memory, forget: forget,
		client: &http.Client{Transport: counting{http.DefaultTransport}}, files: &http.Client{},
		ready: make(chan struct{}), kick: make(chan struct{}, 1),
		updates: make(chan core.Message, 64), events: make(chan core.Event, 256),
	}
	a.reset()
	return a
}

func (a *Adapter) reset() {
	a.people, a.direct = map[string]*discordgo.User{}, map[string]*discordgo.User{}
	a.unread, a.last, a.greeted = map[string]int{}, map[string]*core.Message{}, map[string]bool{}
	a.known, a.sending = map[string]*known{}, map[string]int{}
	a.members, a.asked = map[string]core.GroupInfo{}, map[string]time.Time{}
}

func (a *Adapter) PlatformName() core.Platform  { return a.plat }
func (a *Adapter) Updates() <-chan core.Message { return a.updates }
func (a *Adapter) Events() <-chan core.Event    { return a.events }
func (a *Adapter) StopLink()                    {}
func (a *Adapter) SendMessage(id, s string) error {
	_, err := a.Deliver(core.Outgoing{ChatID: id, Text: s})
	return err
}

func (a *Adapter) Ready() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}

func (a *Adapter) AuthErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runErr
}

func (a *Adapter) SelfName() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.self == nil {
		return ""
	}
	return a.self.DisplayName()
}

func (a *Adapter) Login() error {
	<-a.Ready()
	return a.AuthErr()
}

func (a *Adapter) Connect(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx, a.cancel = context.WithCancel(ctx)
	done := make(chan struct{})
	a.done = done
	go func() {
		defer close(done)
		a.run(ctx)
	}()
}

// StartLink tries again now. The token itself is asked for by the interface.
func (a *Adapter) StartLink(ctx context.Context) {
	a.mu.Lock()
	stopped := a.done == nil
	if !stopped {
		select {
		case <-a.done:
			stopped = true
		default:
		}
	}
	a.mu.Unlock()
	if stopped {
		a.Connect(ctx)
		return
	}
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *Adapter) Reconnect(ctx context.Context) {
	a.stop()
	a.Connect(ctx)
}

func (a *Adapter) stop() {
	a.mu.Lock()
	cancel, done := a.cancel, a.done
	a.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

func (a *Adapter) Close() error { a.stop(); return nil }

// Logout forgets the token. The bot itself stays in its servers.
func (a *Adapter) Logout() error {
	if a.forget != nil {
		if err := a.forget(); err != nil {
			return err
		}
	}
	a.stop()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.token, a.s, a.app, a.self, a.online = "", nil, nil, nil, false
	a.runErr = core.ErrNeedsLink
	a.reset()
	return nil
}

func (a *Adapter) run(ctx context.Context) {
	for {
		err := a.connection(ctx)
		if ctx.Err() != nil {
			a.mu.Lock()
			a.online = false
			a.mu.Unlock()
			return
		}
		log.Printf("discord: %v", err)
		final := errors.Is(err, core.ErrNeedsLink)
		a.mu.Lock()
		a.runErr, a.online = err, false
		if final {
			a.s = nil
		}
		closeOnce(a.ready)
		a.mu.Unlock()
		a.emit(core.Event{Kind: core.EventConn, Err: err})
		if final {
			return // asking again would not change the answer
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryAfter):
		case <-a.kick:
		}
	}
}

// connection connects and stays until something breaks, which it returns.
func (a *Adapter) connection(ctx context.Context) error {
	a.mu.Lock()
	s, app, token := a.s, a.app, a.token
	a.mu.Unlock()
	if token == "" {
		return core.ErrNeedsLink
	}
	lost := make(chan struct{}, 1)
	if s == nil {
		var err error
		if s, err = discordgo.New("Bot " + token); err != nil {
			return err
		}
		s.Client = a.client
		s.ShouldReconnectOnError = false // run does it, and says so
		s.SyncEvents = true              // or messages overtake each other
		s.State.TrackVoice, s.State.TrackEmojis, s.State.TrackStickers = false, false, false
		if app, err = s.Application("@me"); err != nil {
			return plain(err)
		}
		s.Identify.Intents = intents(app.Flags)
		a.listen(ctx, s)
	}
	drop := s.AddHandler(func(*discordgo.Session, *discordgo.Disconnect) {
		select {
		case lost <- struct{}{}:
		default:
		}
	})
	defer drop()
	if err := s.Open(); err != nil && !errors.Is(err, discordgo.ErrWSAlreadyOpen) {
		if err = plain(err); !errors.Is(err, core.ErrOffline) { // a switch was changed: start from nothing
			a.mu.Lock()
			a.s = nil
			a.mu.Unlock()
		}
		return err
	}
	a.mu.Lock()
	a.s, a.app, a.runErr, a.online = s, app, nil, true
	if a.self == nil {
		a.self = s.State.User
	}
	closeOnce(a.ready)
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventConn, On: true})
	select {
	case <-ctx.Done():
		_ = s.Close()
		a.mu.Lock()
		a.s = nil // its handlers listen to a context that is over
		a.mu.Unlock()
		return ctx.Err()
	case <-lost:
		return plainErr{"The connection to Discord broke. Trying again", core.ErrOffline}
	}
}

func intents(flags int) discordgo.Intent {
	in := discordgo.Intent(plainIntents)
	if flags&flagContent != 0 {
		in |= discordgo.IntentMessageContent
	}
	if flags&flagMembers != 0 {
		in |= discordgo.IntentGuildMembers
	}
	if flags&flagPresence != 0 {
		in |= discordgo.IntentGuildPresences
	}
	return in
}

// may tells whether a switch in the Developer Portal is on.
func (a *Adapter) may(flag int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.app != nil && a.app.Flags&flag != 0
}

// Guide says what the bot can see, and where to let it into a server.
func (a *Adapter) Guide() (note, link string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	note = "This is a bot, not your own account. It sees the servers it was added to and what people write to it. It never sees your friends or your own direct messages; Discord allows no app to do that."
	if a.app == nil {
		return note, ""
	}
	for _, s := range []struct {
		flag int
		text string
	}{
		{flagContent, " Message Content is off, so what others write in servers stays hidden."},
		{flagMembers, " Server Members is off, so there are no member lists."},
		{flagPresence, " Presence is off, so nobody shows as online."},
	} {
		if a.app.Flags&s.flag == 0 {
			note += s.text
		}
	}
	if a.app.Flags&flagContent == 0 || a.app.Flags&flagMembers == 0 || a.app.Flags&flagPresence == 0 {
		note += " Switch it on at discord.com/developers/applications, page Bot, then start ZetaChat again."
	}
	return note, fmt.Sprintf("https://discord.com/oauth2/authorize?client_id=%s&scope=bot&permissions=%d", a.app.ID, invitePermissions)
}

// session returns the connection, or why there is none.
func (a *Adapter) session() (*discordgo.Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.s == nil || !a.online {
		return nil, fmt.Errorf("%w: Discord is not connected", core.ErrOffline)
	}
	return a.s, nil
}

func (a *Adapter) emit(ev core.Event) {
	ev.Platform = a.plat
	select {
	case a.events <- ev:
	default: // the interface is far behind; it reads again on the next reload
	}
}

// chatsChanged asks for one new list, however many changes come at once.
func (a *Adapter) chatsChanged() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.reload != nil {
		a.reload.Stop()
	}
	a.reload = time.AfterFunc(reloadAfter, func() { a.emit(core.Event{Kind: core.EventReload}) })
}

func closeOnce(c chan struct{}) {
	select {
	case <-c:
	default:
		close(c)
	}
}

type plainErr struct {
	text string
	err  error
}

func (e plainErr) Error() string { return e.text }
func (e plainErr) Unwrap() error { return e.err }

// refused are answers that stay the same when asked again.
var refused = map[int]string{
	10003: "This Discord channel no longer exists",
	10014: "Discord does not know this emoji",

	30010:  "This message already has the most different reactions that Discord allows",
	40005:  "This file is too big for this Discord server",
	50001:  "The bot may not see this channel. An admin of the server can change that",
	50005:  "The bot can only edit its own messages",
	50006:  "Discord does not take an empty message",
	50007:  "This person takes no messages from the bot",
	50008:  "Nobody can write in this kind of channel",
	50013:  "The bot has no permission for this. An admin of the server can give it",
	50035:  "Discord did not accept this message",
	50083:  "This thread is archived",
	90001:  "This person has blocked the bot",
	160005: "This thread is locked",
	160014: "The bot may not read this message, so it cannot forward it",
}

// plain turns Discord's errors into sentences.
func plain(err error) error {
	if err == nil || errors.Is(err, core.ErrOffline) || errors.Is(err, context.Canceled) {
		return err
	}
	var closed *websocket.CloseError
	if errors.As(err, &closed) {
		switch closed.Code {
		case 4004:
			return plainErr{badToken, core.ErrNeedsLink}
		case 4013, 4014:
			return errors.New("Discord turned the connection down, because a switch of the bot (page Bot, Privileged Gateway Intents) was changed. Trying again")
		}
	}
	var rest *discordgo.RESTError
	if !errors.As(err, &rest) {
		return plainErr{"Discord cannot be reached", core.ErrOffline}
	}
	status, code, text := 0, 0, ""
	if rest.Response != nil {
		status = rest.Response.StatusCode
	}
	if rest.Message != nil {
		code, text = rest.Message.Code, rest.Message.Message
	}
	switch {
	case status == http.StatusUnauthorized:
		return plainErr{badToken, core.ErrNeedsLink}
	case code == 10008:
		return plainErr{"This message no longer exists", core.ErrGone}
	case refused[code] != "":
		return plainErr{refused[code], core.ErrUnsupported}
	case status == http.StatusRequestEntityTooLarge:
		return plainErr{refused[40005], core.ErrUnsupported}
	case text != "":
		return fmt.Errorf("Discord: %s (%d)", text, code)
	}
	return fmt.Errorf("Discord answered with error %d", status)
}

const badToken = "Discord does not accept this token. Make a new one on the page Bot with Reset Token"
