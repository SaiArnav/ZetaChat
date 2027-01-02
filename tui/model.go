// Package tui is ZetaChat's interface. The model holds what is going on; a
// theme's skin decides where it goes; a Canvas turns it into text.
package tui

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/config"
	"golang.org/x/sync/singleflight"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/update"
	"github.com/SaiArnav/ZetaChat/outbox"
	"github.com/SaiArnav/ZetaChat/settings"
	"github.com/SaiArnav/ZetaChat/storage"
)

type chatKey = storage.DraftKey

type focus int

const (
	focusList focus = iota
	focusComposer
	focusMessages
)

type Options struct {
	Config   *config.Config
	Settings *settings.Settings
	Store    *storage.Store
	Adapters map[core.Platform]core.LiveMessenger
	Demo     bool
	Version  string
	Profile  termenv.Profile
	Now      func() time.Time // nil = time.Now

	// What reaches outside the terminal. nil = the system's own way, or for
	// Notify nothing at all.
	Notify   func(title, body string, sound bool) error
	Open     func(path string) error
	Copy     func(text string)
	Recorder func(path string) (*exec.Cmd, error)

	// Screen shows real pictures. nil = only block characters.
	Screen *graphics.Screen

	// NewTelegram makes the service once its keys are known.
	NewTelegram func(id int, hash string) core.LiveMessenger
	NewDiscord  func(token string) core.LiveMessenger

	// NewLocal makes the service for the own network once it is switched on.
	// LocalName is what it suggests to be called.
	NewLocal  func(name string) core.LiveMessenger
	LocalName string

	// Updater is nil in copies built from source, and in the demo.
	Updater Updater
}

type connState struct {
	known, on bool
	err       error
}

type conversation struct {
	model      *Model
	moves      map[string]*transfer
	sending    *sends
	preview    func(q core.Message, maxCols, maxRows int) *preview
	picW, picH int // the most room for a picture
	chat       core.Chat
	msgs       []core.Message
	limit      int
	scroll     int    // rows from the bottom
	rows       int    // rows at the last drawing
	anchor     string // the message at the bottom edge while reading further up
	anchorOff  int    // how many of its rows are below the edge
	anchorAt   int    // scroll when that was noted
	atTop      bool
	holes      map[string]bool // messages are missing before these
	reading    bool            // older messages are on their way
	start      bool            // the chat begins with the first message here
	picked     int             // selected message, -1 = none
	reveal     bool
	newFrom    string
	newCount   int
	ad         *core.Ad     // what the service wants shown below the messages
	offers     []core.Offer // files that wait for a yes
	adShown    bool         // all of it has been on the screen
	adTold     bool         // and the service knows
	newShort   int          // unread messages that are not here yet
	wrote      bool         // the user has written here
}

type Model struct {
	inParts bool // rows are cut at the panes, for the Screen

	opt    Options
	set    *settings.Settings
	store  *storage.Store
	plats  map[core.Platform]core.LiveMessenger
	worker *outbox.Worker
	ctx    context.Context
	stop   context.CancelFunc

	theme *Theme
	pet   *pet
	stage stage
	reels reels
	slots [2]slot

	opened map[string]bool // files the user opened, by mediaKey
	w, h   int

	home    bool
	card    int
	plat    core.Platform
	look    listView // which chats the list shows
	folders map[core.Platform][]core.Folder
	focus   focus

	chats     []core.Chat
	sel       chatKey
	listTop   int
	follow    bool // scroll the list to the selection
	listQuery string
	finding   bool // typing into listQuery

	link      *linkView // set while linking an account
	jobs      chan func()
	pop       *popup  // over everything
	view      *viewer // a picture over everything
	pics      *loader
	photos    *loader // pictures inside chats: may wait for the network
	faces     *loader // profile photos
	loading   sync.WaitGroup
	faceOnce  singleflight.Group
	faceDisk  sync.RWMutex      // the files of profile photos
	faceDue   sync.Map          // file -> when the service said that there is a new one
	faceNews  *loader           // looks whether old ones have changed
	faceShown map[string]string // person and size -> the key shown last

	transfers  map[string]*transfer // downloads by mediaKey
	watching   bool
	facesTried time.Time // when missing profile photos were last asked for
	sending    *sends
	typedAt    time.Time
	draftDue   bool   // a timer will store the draft
	delivering bool   // the outbox is sending files
	saveDir    string // where the last "save in a folder" went
	rec        *recording
	found      foundMsg
	searching  atomic.Value // the words that services look for
	lastDir    string
	noted      map[chatKey]time.Time // last notification
	titled     string                // the window title now
	open       *conversation
	edit       editor
	replyTo    *core.Message
	editing    *core.Message
	attached   string
	drafts     map[chatKey]storage.Draft

	conn   map[core.Platform]connState
	names  map[core.Platform]string
	typing map[chatKey]map[string]time.Time
	online map[chatKey]core.Event
	groups map[chatKey]core.GroupInfo
	peers  int
	queue  []storage.OutboxItem
	waited map[string]bool // queued messages that could not go out at once

	toast      string
	toastBad   bool
	toastUntil time.Time
	lastTyping time.Time

	canvas   *Canvas
	tickAt   time.Time
	tickGen  int
	focused  bool
	quitting bool
	newer    newer
}

func New(o Options) *Model {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Settings == nil {
		o.Settings = settings.Default()
	}
	ctx, stop := context.WithCancel(context.Background())
	m := &Model{
		opt: o, set: o.Settings, store: o.Store, plats: o.Adapters, ctx: ctx, stop: stop,
		home: true, plat: core.PlatformAll, focused: true, pet: newPet(o.Now()),
		drafts: map[chatKey]storage.Draft{}, conn: map[core.Platform]connState{}, names: map[core.Platform]string{},
		typing: map[chatKey]map[string]time.Time{}, online: map[chatKey]core.Event{}, groups: map[chatKey]core.GroupInfo{}, noted: map[chatKey]time.Time{}, transfers: map[string]*transfer{}, opened: map[string]bool{}, sending: &sends{}, faceShown: map[string]string{},
	}
	m.reels.began, m.reels.rested, m.reels.drawn = map[string]time.Duration{}, map[string]bool{}, map[string]bool{}
	m.stage.last = o.Now()
	m.useScreen(o.Screen)
	m.jobs = make(chan func(), 16)
	go m.runJobs()
	if o.Updater != nil {
		if f := o.Updater.Load().Found; update.Newer(f, o.Version) {
			m.newer.found = f
		}
	}
	m.applySettings()
	m.worker = &outbox.Worker{Store: m.store, Send: map[core.Platform]outbox.Sender{}}
	for p, a := range m.plats {
		m.worker.Send[p] = m.sender(a)
	}
	_ = m.store.ResetSendingOutbox()
	if d, err := m.store.Drafts(); err == nil {
		m.drafts = d
	}
	m.chats, _ = m.store.CachedChats()
	m.knownFolders()
	m.setQueue(m.store.ListOutbox())
	return m
}

func (m *Model) setQueue(items []storage.OutboxItem, err error) {
	if err != nil {
		return
	}
	m.queue, m.waited = items, map[string]bool{}
	for _, it := range items {
		m.waited[it.ID] = true
	}
}

func (m *Model) now() time.Time { return m.opt.Now() }

// applySettings makes every setting that can be seen take effect now.
func (m *Model) applySettings() {
	s := m.set
	m.theme = newTheme(s.Theme, s.Mode, s.Accent)
	for _, a := range m.plats {
		if r, ok := a.(interface{ SetReadReceipts(bool) }); ok {
			r.SetReadReceipts(s.Privacy.ReadReceipts)
		}
	}
	p := m.pet
	p.on, p.bubbles, p.still, p.calm, p.stands = s.Pet.On, s.Pet.Bubbles, s.Animation == "off", s.Animation == "reduced", m.theme.Domain != nil
}

func (m *Model) keyOf(c core.Chat) chatKey { return chatKey{Platform: c.Platform, ChatID: c.ID} }

func (m *Model) openKey() chatKey {
	if m.open == nil {
		return chatKey{}
	}
	return m.keyOf(m.open.chat)
}

func (m *Model) chat(k chatKey) *core.Chat {
	for i := range m.chats {
		if m.keyOf(m.chats[i]) == k {
			return &m.chats[i]
		}
	}
	return nil
}

func (m *Model) selfName() string {
	if m.set.LocalName != "" {
		return m.set.LocalName
	}
	for _, p := range platformsInOrder {
		if n := m.names[p]; n != "" && p != core.PlatformDiscord { // that is the bot's
			return n
		}
	}
	return ""
}

func (m *Model) waiting() int {
	n := 0
	for _, it := range m.queue {
		if it.Status != core.StatusFailed {
			n++
		}
	}
	return n
}

// platformState says in words how a service is doing. ok is false when the
// user can do something about it.
func (m *Model) platformState(p core.Platform) (ok bool, s string) {
	if m.plats[p] == nil {
		switch p.Base() {
		case core.PlatformTelegram:
			return false, "Not set up. Open to start"
		case core.PlatformDiscord:
			return false, "Not set up. Needs a bot"
		case core.PlatformWhatsApp:
			return false, "Turned off"
		}
		if p == core.PlatformLocal && m.opt.NewLocal != nil {
			return false, "Off. Open to switch on"
		}
		return false, "Turned off"
	}
	st := m.conn[p]
	switch {
	case st.on && p.Base() == core.PlatformLocal:
		if m.peers == 0 {
			return true, "Nobody nearby yet"
		}
		return true, plural(m.peers, "person nearby", "people nearby")
	case st.on:
		if n := m.names[p]; n != "" {
			return true, "Connected as " + n
		}
		return true, "Connected"
	case isNotLinked(st.err):
		if p.Base() == core.PlatformWhatsApp {
			return false, "Not linked. Open to scan"
		}
		if p.Base() == core.PlatformDiscord {
			return false, "Not set up. Needs a bot"
		}
		return false, "Not linked. Open to sign in"
	case !st.known:
		return true, "Connecting…"
	}
	if st.err != nil {
		return false, "Offline: " + st.err.Error()
	}
	return false, "Offline. Messages will wait"
}

func (m *Model) typingText(k chatKey, group bool) string {
	var who []string
	for n, until := range m.typing[k] {
		if until.After(m.now()) {
			who = append(who, n)
		}
	}
	switch {
	case len(who) == 0:
		return ""
	case !group:
		return "typing…"
	case len(who) == 1 && who[0] != "":
		return who[0] + " is typing…"
	}
	return plural(len(who), "person is typing…", "people are typing…")
}

// chatStatus is the line under a chat's name.
func (m *Model) chatStatus(c core.Chat) (string, bool) {
	s, good := m.presence(c)
	if k := m.safety(c); k != nil && s != "" && !k.Checked(c.ID) {
		s += ", not checked"
	}
	return s, good
}

func (m *Model) presence(c core.Chat) (s string, good bool) {
	k := m.keyOf(c)
	if s := m.typingText(k, c.IsGroup); s != "" {
		return s, true
	}
	if ok, s := m.platformState(c.Platform); !m.conn[c.Platform].on {
		_ = ok
		return s, false
	}
	if c.IsGroup {
		if g, ok := m.groups[k]; ok && g.Total > 0 {
			return plural(g.Total, "member", "members"), false
		}
		return "Group", false
	}
	if ev, ok := m.online[k]; ok {
		if ev.On {
			return "online", true
		}
		if !ev.At.IsZero() {
			return "last seen " + shortTime(ev.At, m.now()), false
		}
		if ev.Text != "" {
			return ev.Text, false
		}
		return "away", false
	}
	if c.Phone == (rowView{chat: c}).name() {
		return "", false // already the title
	}
	return c.Phone, false
}

func (m *Model) say(bad bool, format string, a ...any) {
	for i := range a {
		if err, ok := a[i].(error); ok {
			a[i] = plain(err)
		}
	}
	m.toast, m.toastBad, m.toastUntil = fmt.Sprintf(format, a...), bad, m.now().Add(5*time.Second)
}

// reload reads the open chat again: what is stored, then what still waits.
func (m *Model) reload() {
	cv := m.open
	if cv == nil {
		return
	}
	var picked string
	if cv.picked >= 0 && cv.picked < len(cv.msgs) {
		picked = cv.msgs[cv.picked].ID
	}
	msgs, err := m.store.RecentMessages(cv.chat.Platform, cv.chat.ID, cv.limit)
	if err != nil {
		m.say(true, "The chat could not be read: %v", err)
		return
	}
	cv.wrote = cv.wrote || m.store.Wrote(cv.chat.Platform, cv.chat.ID)
	cv.holes, _ = m.store.Holes(cv.chat.Platform, cv.chat.ID)
	waiting, _ := m.store.OutboxForChat(cv.chat.Platform, cv.chat.ID)
	for _, it := range waiting {
		w := it.Message()
		if w.ReplyTo != nil {
			if q, ok := m.store.Message(it.Platform, it.ChatID, it.ReplyTo); ok {
				w.ReplyTo.Sender, w.ReplyTo.Text = msgView{m: q}.name(), q.Preview()
			}
		}
		msgs = append(msgs, w)
	}
	for i := range msgs {
		if q := msgs[i].ReplyTo; q != nil && q.Sender == "" {
			if o, ok := m.store.Message(cv.chat.Platform, cv.chat.ID, q.ID); ok {
				if q.Sender = (msgView{m: o}).name(); q.Text == "" {
					q.Text = o.Preview()
				}
			}
		}
	}
	cv.msgs, cv.picked = msgs, -1
	for i := range msgs {
		if picked != "" && msgs[i].ID == picked {
			cv.picked = i
		}
	}
	cv.offers = slices.DeleteFunc(m.allOffers(), func(o core.Offer) bool { return o.ChatID != cv.chat.ID || cv.chat.Platform != core.PlatformLocal })
	if c := m.chat(m.keyOf(cv.chat)); c != nil {
		cv.chat = *c
	}
}

// findNew puts the "new messages" line above the first unread message. When
// the stored messages do not reach back that far, it is called again once
// the platform has sent the rest.
func (cv *conversation) findNew() {
	n := cv.newCount
	for i := len(cv.msgs) - 1; i >= 0 && n > 0; i-- {
		if !cv.msgs[i].Out {
			cv.newFrom = cv.msgs[i].ID
			n--
		}
	}
	cv.newShort = n
}

// openChat shows a chat; everything slow happens in the returned command.
func (m *Model) openChat(k chatKey) tea.Cmd {
	c := m.chat(k)
	if c == nil {
		return nil
	}
	m.leaveLink()
	m.saveDraft()
	m.editing = nil
	m.dropRecording()
	m.home, m.sel, m.follow, m.focus = false, k, true, focusComposer
	cv := &conversation{model: m, preview: m.preview, moves: m.transfers, sending: m.sending, chat: *c, limit: 100, picked: -1}
	m.open = cv
	m.reload()
	cv.newCount = c.UnreadCount
	cv.findNew()
	d := m.drafts[k]
	m.edit.set(d.Text)
	m.attached, m.replyTo = d.Attachment, nil
	if d.ReplyTo != "" {
		if q, ok := m.store.Message(k.Platform, k.ChatID, d.ReplyTo); ok {
			m.replyTo = &q
		}
	}
	m.petOffline()
	return tea.Batch(m.markRead(), m.fetchHistory(k), m.watch(*c))
}

func (m *Model) closeChat() {
	m.saveDraft()
	m.editing = nil
	m.dropRecording()
	m.open, m.focus, m.replyTo, m.attached = nil, focusList, nil, ""
	m.edit.set("")
	m.petOffline()
}

func (m *Model) saveDraft() {
	if m.open == nil || m.editing != nil {
		return
	}
	k := m.openKey()
	d := storage.Draft{Text: m.edit.text, Attachment: m.attached}
	if m.replyTo != nil {
		d.ReplyTo = m.replyTo.ID
	}
	if m.drafts[k] == d {
		return
	}
	if d == (storage.Draft{}) {
		delete(m.drafts, k)
	} else {
		m.drafts[k] = d
	}
	if err := m.store.SaveDraft(k.Platform, k.ChatID, d); err != nil {
		m.say(true, "The draft could not be saved: %v", err)
	}
}

func (m *Model) petOffline() {
	off := m.open != nil && m.conn[m.open.chat.Platform].known && !m.conn[m.open.chat.Platform].on
	m.pet.setOffline(off, m.now())
}

// setTheme changes the whole look at once. Nothing else moves.
func (m *Model) setTheme(name, mode string) {
	if m.set.Theme = name; !night(name) { // the wish for a light side is kept
		m.set.Mode = mode
	}
	m.applySettings()
	m.follow = true
	m.saveSettings()
}

func (m *Model) saveSettings() {
	if err := m.set.Save(); err != nil {
		m.say(true, "Settings could not be saved: %v", err)
	}
}

// Warn shows a problem found before the interface started.
func (m *Model) Warn(s string) { m.say(true, "%s", s) }

// Tell shows something at the start that is no fault.
func (m *Model) Tell(s string) { m.say(false, "%s", s) }

func (m *Model) keepSent(msg core.Message) { _ = m.store.SaveMessages([]core.Message{msg}) }
