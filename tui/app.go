package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
	"github.com/SaiArnav/ZetaChat/storage"
)

// stage is the high-level UI state.
type stage int

const (
	stageBooting   stage = iota // connecting to all platforms
	stageAuth                   // interactive auth prompt
	stageDashboard              // platform dashboard
	stageLoading                // fetching chats after auth
	stageReady                  // full app: sidebar + chat + composer
	stageQR                     // scan-to-pair screen (WhatsApp)
	stageError                  // recoverable app-level failure screen
)

// Pane identifies which chat-view pane holds keyboard focus. Its border
// glows ember while the others stay quiet.
type Pane int

const (
	PaneSidebar Pane = iota // zero value: chats list starts focused
	PaneMessages
	PaneComposer
	PaneInfo
)

// platformState tracks one platform's connection and account info.
type platformState struct {
	ready    bool
	pairing  bool // waiting for the user to scan a QR code
	err      error
	selfName string
	chatN    int
	unreadN  int
}

// Model is the root Bubble Tea model for ZetaChat.
type Model struct {
	cfg    *config.Config
	store  *storage.Store
	ctx    context.Context
	cancel context.CancelFunc

	adapters   map[core.Platform]core.LiveMessenger
	platOrder  []core.Platform
	platState  map[core.Platform]*platformState
	activePlat core.Platform
	dashIdx    int

	quitting bool
	width    int
	height   int

	sidebarWidth    int
	sidebarDragging bool
	sidebarOffset   int
	narrowChat      bool // single-pane: showing conversation vs list
	openGen         int  // debounce generation for sidebar j/k opening

	stage   stage
	spinner spinner.Model
	status  string

	authPrompt *authPromptState

	chats    []core.Chat
	allChats []core.Chat // every known chat (palette + counts)
	chatIdx  int
	messages []core.Message
	cached   bool

	viewport messagesViewport
	focus    Pane // explicit keyboard focus: sidebar/messages/composer
	composer textarea.Model

	helpOpen   bool // ? overlay across all stages
	mouseOn    bool // terminal mouse reporting (scroll); off = select/copy
	confirming bool // send-confirmation bar armed (cfg.ConfirmSend)
	fatal      string

	searchMode    bool
	search        textinput.Model
	searchResults []core.Message
	searchIdx     int

	flashUntil time.Time
	flashText  string
	flashIsErr bool

	paletteOpen  bool
	paletteInput textinput.Model
	paletteIdx   int

	outboxItems  []storage.OutboxItem
	outboxQueued int
	outboxFailed int
	editingID    string // outbox item being edited in composer
	selfName     string
	qrCode       string

	// readCleared remembers chats opened this session so a live chat-list
	// refresh can't resurrect their badge before/without a read receipt.
	readCleared map[string]bool
}

// NewModel builds the root Bubble Tea model.
func NewModel(cfg *config.Config, adapters map[core.Platform]core.LiveMessenger, store *storage.Store) Model {
	ctx, cancel := context.WithCancel(context.Background())

	sp := spinner.New()
	sp.Style = spinnerStyle()

	composer := textarea.New()
	composer.Prompt = "❯ "
	composer.FocusedStyle.Prompt = lipgloss.NewStyle().
		Foreground(lime).
		Bold(true)
	composer.BlurredStyle.Prompt = dimStyle
	composer.Placeholder = "Message…  (shift+enter = newline)"
	composer.BlurredStyle.Placeholder = dimStyle
	composer.CharLimit = 4096
	composer.MaxHeight = maxComposerLines
	composer.SetHeight(minComposerLines)
	composer.ShowLineNumbers = false
	composer.FocusedStyle.CursorLine = lipgloss.NewStyle()
	composer.Blur()

	search := textinput.New()
	search.Prompt = "/ "
	search.PromptStyle = baseText.Bold(true).Foreground(cyan)
	search.Placeholder = "Search messages…"
	search.PlaceholderStyle = dimStyle
	search.CharLimit = 200
	search.TextStyle = baseText

	palette := textinput.New()
	palette.Prompt = "❯ "
	palette.PromptStyle = baseText.Bold(true).Foreground(accent)
	palette.Placeholder = "Jump to chat or action…"
	palette.PlaceholderStyle = dimStyle
	palette.CharLimit = 100
	palette.TextStyle = baseText

	order := platOrder(keysOf(adapters))

	// State for both platforms always exists so opening-page cards
	// (and their cached counts) render even when unconfigured.
	states := map[core.Platform]*platformState{
		core.PlatformTelegram: {},
		core.PlatformWhatsApp: {},
		core.PlatformLocal:    {},
	}

	active := core.PlatformTelegram
	if len(order) > 0 {
		active = order[0]
	}

	m := Model{
		cfg:          cfg,
		store:        store,
		ctx:          ctx,
		cancel:       cancel,
		adapters:     adapters,
		platOrder:    order,
		platState:    states,
		activePlat:   active,
		stage:        stageDashboard, // dashboard first; platforms link in background
		spinner:      sp,
		sidebarWidth: 32,
		composer:     composer,
		search:       search,
		paletteInput: palette,
		viewport:     newMessagesViewport(),
		status:       bootingStatus(order),
		mouseOn:      true,
	}
	// Opening page counts from cache, before any platform connects.
	if store != nil {
		_ = store.ResetSendingOutbox()
		if cached, err := store.CachedChats(); err == nil {
			m.allChats = cached
		}
		// Per-platform counts straight from SQL GROUP BY platform —
		// a card can never show another platform's total.
		if counts, err := store.ChatCounts(); err == nil {
			for p, c := range counts {
				if st := m.platState[p]; st != nil {
					st.chatN, st.unreadN = c.Chats, c.Unread
				}
			}
		}
		if items, err := store.ListOutbox(); err == nil {
			m.outboxItems = items
			m.recountOutbox()
		}
	}
	return m
}

func keysOf(adapters map[core.Platform]core.LiveMessenger) []core.Platform {
	out := make([]core.Platform, 0, len(adapters))
	for p := range adapters {
		out = append(out, p)
	}
	return out
}

func bootingStatus(order []core.Platform) string {
	if len(order) == 0 {
		return "No platforms configured."
	}
	names := make([]string, 0, len(order))
	for _, p := range order {
		if meta, ok := platformRegistry[p]; ok {
			names = append(names, meta.name)
		} else {
			names = append(names, string(p))
		}
	}
	return "Connecting to " + strings.Join(names, " + ") + "…"
}

// activeAdapter returns the adapter for the platform being browsed.
// Nil in unified-inbox mode (PlatformAll) — per-chat operations must use
// adapterForChat instead.
func (m Model) activeAdapter() core.LiveMessenger {
	return m.adapters[m.activePlat]
}

// adapterForChat resolves the adapter that owns a chat.
func (m Model) adapterForChat(c core.Chat) core.LiveMessenger {
	if a, ok := m.adapters[c.Platform]; ok {
		return a
	}
	// Legacy cached rows predate the Platform tag.
	return m.adapters[core.PlatformTelegram]
}

// readyAdapters lists adapters whose connection succeeded.
func (m Model) readyAdapters() []core.Platform {
	out := make([]core.Platform, 0, len(m.platOrder))
	for _, p := range m.platOrder {
		if st := m.platState[p]; st != nil && st.ready && st.err == nil {
			out = append(out, p)
		}
	}
	return out
}

// Init starts background work: connects every configured platform and
// turns on terminal mouse reporting (trackpad/wheel scrolling). "M"
// toggles it off so native text selection works, like opencode.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick, bootGraceCmd(), tea.EnableMouseCellMotion, heartbeatCmd(), processOutboxCmd(m)}
	for _, p := range m.platOrder {
		a := m.adapters[p]
		a.Connect(m.ctx)
		cmds = append(cmds,
			waitReady(p, a),
			watchUpdates(p, a),
			watchQRCmd(p, a),
			watchPresence(p, a),
		)
	}
	return tea.Batch(cmds...)
}

// bootGraceCmd opens the dashboard after a short grace period.
func bootGraceCmd() tea.Cmd {
	return tea.Tick(8*time.Second, func(time.Time) tea.Msg {
		return bootGraceMsg{}
	})
}

// waitReady resolves when one platform's adapter is authed (or failed).
func waitReady(p core.Platform, a core.LiveMessenger) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-a.Ready():
			if err := a.AuthErr(); err != nil {
				return connMsg{plat: p, err: err}
			}
			return connMsg{plat: p}
		case <-time.After(5 * time.Minute):
			return connMsg{plat: p, err: errors.New("connection timed out after 5 minutes")}
		}
	}
}

// watchUpdates relays live messages from one adapter into the UI. It blocks
// until a message arrives; handleLive re-arms it after every message so the
// UI keeps listening for the lifetime of the program.
func watchUpdates(p core.Platform, a core.LiveMessenger) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-a.Updates()
		if !ok {
			return nil
		}
		return liveMsg{msg: msg}
	}
}

// watchPresence relays live peer join/leave events (Local discovery)
// into the UI, re-armed after every event like watchUpdates.
func watchPresence(p core.Platform, a core.LiveMessenger) tea.Cmd {
	ps, ok := a.(core.PresenceStreamer)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-ps.Presence()
		if !ok {
			return nil
		}
		return presenceMsg{ev: ev}
	}
}

// UIPrompter implements telegram.Prompter by surfacing prompts through the
// Bubble Tea program and waiting for the user's answer.
type UIPrompter struct {
	Program *tea.Program
}

func (p *UIPrompter) ask(kind authPromptKind, title, body string) (string, error) {
	reply := make(chan string, 1)
	p.Program.Send(authPromptMsg{
		kind:  kind,
		title: title,
		body:  body,
		reply: reply,
	})
	select {
	case v := <-reply:
		return v, nil
	case <-time.After(3 * time.Minute):
		return "", errors.New("authentication timed out")
	}
}

func (p *UIPrompter) AskPhone() (string, error) {
	return p.ask(authPhone, "Phone number",
		"Enter your phone number in international format, e.g. +15551234567")
}

func (p *UIPrompter) AskCode() (string, error) {
	return p.ask(authCode, "Login code",
		"Enter the code Telegram sent you (or check your other sessions).")
}

func (p *UIPrompter) AskPassword() (string, error) {
	return p.ask(authPassword, "Two-factor password",
		"Your account has 2FA enabled. Enter your password:")
}

func (p *UIPrompter) AskTerms(title, text string) (bool, error) {
	body := "Telegram requires accepting their Terms of Service first.\n\n" +
		truncate(text, 600) + "\n\nAccept? [y/N]"
	ans, err := p.ask(authTerms, title, body)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(ans), "y"), nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ---------------------------------------------------------------------------
// message types

type connMsg struct {
	plat core.Platform
	err  error
}

// bootGraceMsg forces the dashboard open shortly after launch, even if
// some platform never reaches a terminal state.
type bootGraceMsg struct{}

type cachedChatsMsg struct{ chats []core.Chat }
type chatsLoadedMsg struct {
	chats []core.Chat
	err   error
}
type messagesLoadedMsg struct {
	chatID string
	msgs   []core.Message
	err    error
}
type cachedMessagesMsg struct {
	chatID string
	msgs   []core.Message
}
type sendResultMsg struct {
	chatID string
	text   string
	err    error
}
type searchResultMsg struct {
	query string
	msgs  []core.Message
	err   error
}
type liveMsg struct{ msg core.Message }
type presenceMsg struct{ ev core.PresenceEvent }

// openChatDebouncedMsg fires after sidebar movement settles.
type openChatDebouncedMsg struct{ gen int }

// heartbeatMsg drives periodic outbox retries / status refresh.
type heartbeatMsg struct{}

// outboxDoneMsg carries delivery results + the refreshed queue.
type outboxDoneMsg struct {
	results []outbox.Result
	items   []storage.OutboxItem
}

// authPromptMsg asks the user for an auth input (phone/code/password/terms).
type authPromptMsg struct {
	kind  authPromptKind
	title string
	body  string
	reply chan string
}

type authPromptKind int

const (
	authPhone authPromptKind = iota
	authCode
	authPassword
	authTerms
)

// ---------------------------------------------------------------------------
// Update

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		// Keep the composer sized to its content and the search
		// input inside the available width of the chat pane.
		m.search.Width = m.chatPaneWidth() - 4
		if m.search.Width < 1 {
			m.search.Width = 1
		}
		m = m.syncComposer()
		m = m.refreshMessagesView()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case bootGraceMsg:
		if m.stage == stageBooting {
			m.stage = stageDashboard
		}
		return m, nil

	case connMsg:
		st := m.platState[msg.plat]
		if st == nil {
			return m, nil
		}
		st.ready = true
		st.err = msg.err
		st.pairing = false
		name := metaName(msg.plat)
		var cmds []tea.Cmd
		if msg.err != nil {
			m.flash(name+": "+msg.err.Error(), true)
		} else {
			st.selfName = m.adapters[msg.plat].SelfName()
			m.status = name + " connected as " + st.selfName
			cmds = append(cmds, processOutboxCmd(m))
		}
		// A late connection must not yank the user off whatever they are
		// doing; only the QR screen for this platform advances.
		if m.stage == stageQR && msg.plat == m.activePlat {
			if msg.err == nil {
				m.qrCode = ""
				m.stage = stageDashboard
			} else {
				m.qrCode = "" // qrView shows the error + retry hint
			}
		}
		return m, tea.Batch(cmds...)

	case qrMsg:
		if _, ok := m.adapters[msg.plat]; !ok {
			return m, nil
		}
		// Store the code but don't hijack the screen — the dashboard
		// stays in control; selecting the platform opens the QR view.
		if st := m.platState[msg.plat]; st != nil {
			st.pairing = true
		}
		if m.stage == stageQR && m.activePlat == msg.plat {
			m.qrCode = msg.code
		} else if m.qrCode == "" {
			m.qrCode = msg.code
		}
		return m, watchQRCmd(msg.plat, m.adapters[msg.plat])

	case authPromptMsg:
		m.stage = stageAuth
		return m, m.startAuthPrompt(msg)

	case cachedChatsMsg:
		if len(msg.chats) > 0 {
			m.allChats = msg.chats
			m.recountPlatforms()
		}
		if m.stage != stageLoading {
			return m, nil
		}
		msg.chats = filterPlatform(msg.chats, m.activePlat)
		if m.activePlat == core.PlatformAll {
			sortChatsByRecency(msg.chats)
		}
		m.applyReadClearedTo(msg.chats)
		if len(msg.chats) == 0 {
			return m, nil
		}

		m.chats = msg.chats
		m.stage = stageLoading

		if m.chatIdx >= len(m.chats) {
			m.chatIdx = 0
		}

		return m, openCachedChatCmd(m)

	case chatsLoadedMsg:
		if msg.err != nil && len(msg.chats) == 0 {
			m.flash("Failed to load chats: "+msg.err.Error(), true)
			if len(m.chats) == 0 {
				m.stage = stageDashboard
			} else {
				m.stage = stageReady
			}
			return m, nil
		}
		if len(msg.chats) > 0 {
			m.mergeAllChats(msg.chats)
		}

		m.chats = filterPlatform(msg.chats, m.activePlat)
		m.applyReadCleared()
		if m.activePlat == core.PlatformAll {
			sortChatsByRecency(m.chats)
		}
		m.stage = stageReady

		m.recountPlatforms()

		// Keep current selection when possible.
		keep := ""

		if m.chatIdx < len(m.chats) {
			keep = m.chats[m.chatIdx].ID
		}

		m.chatIdx = 0

		for i, c := range m.chats {
			if c.ID == keep {
				m.chatIdx = i
				break
			}
		}

		m.status = fmt.Sprintf(
			"%d chats on %s",
			len(m.chats),
			metaName(m.activePlat),
		)
		cmds := []tea.Cmd{refreshUnread(m)}

		if len(m.chats) > 0 {
			cmds = append(cmds, openChatCmd(m))
		}

		return m, tea.Batch(cmds...)

	case messagesLoadedMsg:
		if msg.err != nil {
			m.flash("Failed to load messages: "+msg.err.Error(), true)
			return m, nil
		}

		if msg.chatID != m.currentChatID() {
			return m, nil // stale response from a previous selection
		}

		m.messages = msg.msgs
		m = m.mergeOutboxIntoMessages()
		if len(m.messages) == 0 {
			m.status = "no messages here yet"
		} else {
			m.status = fmt.Sprintf("%d messages", len(m.messages))
		}
		m.cached = false
		m = m.markRead(m.currentChatID())
		m = m.refreshMessagesView().followLatest()

		cmds := []tea.Cmd{refreshUnread(m)}

		// Send a read receipt so the platform's own unread counter
		// clears and the badge doesn't come back on the next refresh.
		if len(msg.msgs) > 0 && msg.chatID == m.currentChatID() && m.chatIdx < len(m.chats) {
			if rm, ok := m.adapterForChat(
				m.chats[m.chatIdx],
			).(core.ChatReadMarker); ok {
				cmds = append(cmds, markReadCmd(rm, msg.chatID,
					msg.msgs[len(msg.msgs)-1].ID))
			}
		}

		return m, tea.Batch(cmds...)

	case cachedMessagesMsg:
		if msg.chatID != m.currentChatID() {
			return m, nil
		}

		m.messages = msg.msgs
		m = m.mergeOutboxIntoMessages()
		m.cached = true

		if len(msg.msgs) > 0 {
			m.status = fmt.Sprintf(
				"Showing %d cached messages…",
				len(msg.msgs),
			)
		}

		m = m.markRead(m.currentChatID())
		m = m.refreshMessagesView().followLatest()
		return m, refreshUnread(m)

	case sendResultMsg:
		// Ignore a delayed send response belonging to a chat
		// that is no longer selected.
		if msg.chatID != m.currentChatID() {
			return m, nil
		}

		if msg.err != nil {
			m.flash("Send failed: "+msg.err.Error(), true)
			return m, nil
		}

		m.flash("Sent", false)

		return m, refreshUnread(m)

	case searchResultMsg:
		if msg.err != nil {
			m.flash("Search failed: "+msg.err.Error(), true)
			return m, nil
		}

		m.searchResults = msg.msgs
		m.searchIdx = 0
		m.status = fmt.Sprintf(
			"%d results for %q",
			len(msg.msgs),
			msg.query,
		)

		return m, nil

	case openChatDebouncedMsg:
		if msg.gen != m.openGen || m.stage != stageReady || len(m.chats) == 0 {
			return m, nil
		}
		return m, openChatCmd(m)

	case heartbeatMsg:
		return m, tea.Batch(heartbeatCmd(), processOutboxCmd(m))

	case outboxDoneMsg:
		m.outboxItems = msg.items
		m.recountOutbox()
		for _, res := range msg.results {
			m = m.applyOutboxResult(res)
		}
		m = m.mergeOutboxIntoMessages()
		m = m.refreshMessagesView()
		return m, nil

	case liveMsg:
		return m.handleLive(msg.msg)

	case presenceMsg:
		return m.handlePresence(msg.ev)

	case tea.MouseMsg:
		return m.handleMouse(msg)
	}

	return m, nil
}

// applyOutboxResult reconciles one delivery outcome with local echoes.
func (m Model) applyOutboxResult(res outbox.Result) Model {
	for i := range m.messages {
		if m.messages[i].ClientID == res.Item.ID {
			if res.Err == nil {
				m.messages[i].Status = core.StatusSent
			} else if res.Permanent {
				m.messages[i].Status = core.StatusFailed
			} else {
				m.messages[i].Status = core.StatusQueued
			}
		}
	}
	if res.Err != nil && res.Permanent {
		m.flash("Message failed: "+res.Err.Error()+" (r to retry)", true)
	}
	return m
}

// recountPlatforms refreshes per-platform chat/unread counts.
func (m *Model) recountPlatforms() {
	for _, st := range m.platState {
		st.chatN, st.unreadN = 0, 0
	}
	for _, c := range m.allChats {
		p := c.Platform
		if p == "" {
			p = core.PlatformTelegram // legacy rows predate the tag
		}
		if st := m.platState[p]; st != nil {
			st.chatN++
			st.unreadN += c.UnreadCount
		}
	}
}

// mergeAllChats folds freshly loaded chats into allChats by platform+ID.
func (m *Model) mergeAllChats(chats []core.Chat) {
	seen := map[string]bool{}
	for _, c := range chats {
		seen[string(c.Platform)+"|"+c.ID] = true
	}
	out := append([]core.Chat{}, chats...)
	for _, c := range m.allChats {
		if !seen[string(c.Platform)+"|"+c.ID] {
			out = append(out, c)
		}
	}
	m.allChats = out
}

// handleMouse: click rows/tabs/panes, wheel scrolls the pane under the
// cursor, drag the sidebar divider.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.stage != stageReady {
		return m, nil
	}
	l := m.layout()
	wheel := msg.Action == tea.MouseActionPress &&
		(msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown)
	if wheel {
		delta := 3
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -3
		}
		switch {
		case l.SinglePane && l.ShowChats, !l.SinglePane && msg.X < l.SidebarW:
			// Sidebar: move selection.
			if len(m.chats) > 0 {
				m.chatIdx += delta / 3
				if m.chatIdx < 0 {
					m.chatIdx = 0
				}
				if m.chatIdx >= len(m.chats) {
					m.chatIdx = len(m.chats) - 1
				}
				m.openGen++
				return m, debounceOpenCmd(m.openGen)
			}
		default:
			if delta > 0 {
				m.viewport.vp.LineDown(3)
			} else {
				m.viewport.vp.LineUp(3)
			}
		}
		return m, nil
	}
	switch msg.Action {
	case tea.MouseActionPress:
		if msg.Button != tea.MouseButtonLeft {
			return m, nil
		}
		// Header tabs.
		if msg.Y == 0 {
			x := displayWidth(" ZetaChat") + 2
			for _, p := range append([]core.Platform{core.PlatformAll}, m.platOrder...) {
				w := displayWidth(m.platformTab(p)) + 1
				if msg.X >= x && msg.X < x+w {
					return m.switchTo(p)
				}
				x += w
			}
			return m, nil
		}
		dividerX := l.SidebarW
		if !l.SinglePane && msg.X >= dividerX-1 && msg.X <= dividerX {
			m.sidebarDragging = true
			return m, nil
		}
		// Sidebar row click opens the chat.
		sidebarW := l.SidebarW
		if l.SinglePane && l.ShowChats {
			sidebarW = l.W
		}
		if sidebarW > 0 && msg.X < sidebarW && msg.Y > 1 && msg.Y < 1+l.BodyH {
			row := (msg.Y - 2) / 2
			idx := m.sidebarOffset + row
			// sidebarOffset is computed in view; recompute window start.
			rowsVisible := (l.BodyH - 2) / 2
			offset := m.chatIdx - rowsVisible + 1
			if offset < 0 {
				offset = 0
			}
			if m.chatIdx < rowsVisible {
				offset = 0
			}
			idx = offset + row
			if idx >= 0 && idx < len(m.chats) {
				m.chatIdx = idx
				m.focus = PaneMessages
				m.narrowChat = true
				return m, openChatCmd(m)
			}
			return m, nil
		}
		// Clicks focus panes.
		msgX := l.SidebarW
		if l.SinglePane {
			msgX = 0
		}
		switch {
		case l.InfoW > 0 && msg.X >= l.W-l.InfoW:
			m.focus = PaneInfo
			m.composer.Blur()
		case msg.X >= msgX && msg.Y >= 1+l.MessagesH:
			m.focus = PaneComposer
			m.composer.Focus()
		case msg.X >= msgX:
			m.focus = PaneMessages
			m.composer.Blur()
		}
	case tea.MouseActionRelease:
		m.sidebarDragging = false
	case tea.MouseActionMotion:
		if m.sidebarDragging && !l.SinglePane {
			nw := msg.X
			if nw < 24 {
				nw = 24
			}
			if nw > 40 {
				nw = 40
			}
			if nw > l.W-30 {
				nw = l.W - 30
			}
			m.sidebarWidth = nw
			m = m.syncComposer()
			m = m.refreshMessagesView()
		}
	}
	return m, nil
}

// handlePresence applies a live peer join/leave (Local) to the UI:
// home card counts, merged inbox, and the open Local/Inbox list all
// update in place — no navigation, no manual refresh. The chat row
// itself stays after a leave (history remains readable offline).
func (m Model) handlePresence(ev core.PresenceEvent) (tea.Model, tea.Cmd) {
	var rearm tea.Cmd
	if a := m.adapters[ev.Platform]; a != nil {
		rearm = watchPresence(ev.Platform, a)
	}
	// Fold into allChats (counts + palette) preserving unread/preview.
	found := false
	for i, c := range m.allChats {
		if c.ID == ev.Chat.ID && c.Platform == ev.Platform {
			if ev.Chat.Name != "" {
				m.allChats[i].Name = ev.Chat.Name
			}
			found = true
		}
	}
	if !found && ev.Online {
		m.allChats = append(m.allChats, ev.Chat)
	}
	m.recountPlatforms()
	// Open list: insert a newly-seen peer live when viewing Local/Inbox.
	if ev.Online && m.stage == stageReady &&
		(m.activePlat == ev.Platform || m.activePlat == core.PlatformAll) {
		inList := false
		for _, c := range m.chats {
			if c.ID == ev.Chat.ID && c.Platform == ev.Platform {
				inList = true
			}
		}
		if !inList {
			keepID := m.currentChatID()
			m.chats = append(m.chats, ev.Chat)
			sortChatsByRecency(m.chats)
			for i, c := range m.chats {
				if c.ID == keepID {
					m.chatIdx = i
					break
				}
			}
			m = m.refreshMessagesView()
		}
	}
	if ev.Online && ev.Chat.Name != "" {
		m.flash(metaName(ev.Platform)+" · "+ev.Chat.Name+" is nearby", false)
	}
	return m, rearm
}

// handleLive routes an incoming live message.
func (m Model) handleLive(msg core.Message) (tea.Model, tea.Cmd) {
	var rearm tea.Cmd
	if a := m.adapters[msg.Platform]; a != nil {
		rearm = watchUpdates(msg.Platform, a)
	}
	// Update chat-list preview/unread wherever the chat lives.
	for i, c := range m.chats {
		if c.ID == msg.ChatID && (c.Platform == msg.Platform || c.Platform == "") {
			last := msg
			m.chats[i].LastMessage = &last
			m.chats[i].UpdatedAt = msg.Timestamp
			if !msg.Out && !(m.stage == stageReady && i == m.chatIdx) {
				m.chats[i].UnreadCount++
			}
		}
	}
	m.mergeAllChats(m.chats)
	m.recountPlatforms()

	focused := m.stage == stageReady && !m.searchMode &&
		m.chatIdx >= 0 && m.chatIdx < len(m.chats) &&
		m.chats[m.chatIdx].ID == msg.ChatID &&
		(m.chats[m.chatIdx].Platform == msg.Platform || m.chats[m.chatIdx].Platform == "")
	if focused {
		// Reconcile with our queued/local echo by client ID first.
		for i := range m.messages {
			if msg.ClientID != "" && m.messages[i].ClientID == msg.ClientID {
				m.messages[i] = msg
				m.messages[i].Status = core.StatusSent
				m = m.refreshMessagesView()
				return m, rearm
			}
		}
		if len(m.messages) > 0 {
			last := &m.messages[len(m.messages)-1]
			if msg.Out && strings.HasPrefix(last.ID, "local-") &&
				last.ChatID == msg.ChatID && last.Text == msg.Text &&
				time.Since(last.Timestamp) < 5*time.Minute {
				clientID := last.ClientID
				*last = msg
				last.ClientID = clientID
				last.Status = core.StatusSent
				m = m.refreshMessagesView()
				return m, rearm
			}
		}
		if len(m.messages) == 0 || m.messages[len(m.messages)-1].ID != msg.ID {
			m.messages = append(m.messages, msg)
		}
		m = m.markRead(msg.ChatID)
		m = m.refreshMessagesView()
		return m, rearm
	}
	if !msg.Out {
		sender := msg.Sender.DisplayName
		if sender == "" {
			sender = "Unknown"
		}
		m.flash(metaName(msg.Platform)+" · "+sender+": "+truncate(msg.Text, 60), false)
	}
	return m, rearm
}

// flash sets a transient notification message.
func (m *Model) flash(text string, isErr bool) {
	m.status = text
	m.flashText = text
	m.flashIsErr = isErr
	m.flashUntil = time.Now().Add(6 * time.Second)
}

// recountOutbox refreshes queued/failed totals from m.outboxItems.
func (m *Model) recountOutbox() {
	m.outboxQueued, m.outboxFailed = 0, 0
	for _, it := range m.outboxItems {
		if it.Status == core.StatusFailed {
			m.outboxFailed++
		} else {
			m.outboxQueued++
		}
	}
}

// mergeOutboxIntoMessages appends queued/failed items for the open chat
// that are not already represented (by client ID), in queue order.
func (m Model) mergeOutboxIntoMessages() Model {
	c, ok := m.currentChat()
	if !ok {
		return m
	}
	have := map[string]bool{}
	for _, msg := range m.messages {
		if msg.ClientID != "" {
			have[msg.ClientID] = true
		}
	}
	for _, it := range m.outboxItems {
		if it.ChatID == c.ID && it.Platform == c.Platform && !have[it.ID] {
			m.messages = append(m.messages, it.Message())
		}
	}
	return m
}

// switchTo adapts selectPlatform to (Model, Cmd) for palette/tabs.
func (m Model) switchTo(p core.Platform) (Model, tea.Cmd) {
	next, cmd := m.selectPlatform(p)
	if nm, ok := next.(Model); ok {
		return nm, cmd
	}
	return m, cmd
}

// refreshUnread persists state; kept as a trivial cmd so the UI re-renders.
func refreshUnread(m Model) tea.Cmd {
	return func() tea.Msg { return nil }
}

// allResolved reports whether every configured platform finished
// connecting — linked, errored, or waiting for a QR scan.
func (m Model) allResolved() bool {
	for _, p := range m.platOrder {
		st := m.platState[p]
		if st == nil {
			return false
		}
		if !st.ready && !st.pairing {
			return false
		}
	}
	return len(m.platOrder) > 0
}

// metaName returns the display name for a platform.
func metaName(p core.Platform) string {
	if meta, ok := platformRegistry[p]; ok {
		return meta.name
	}
	return strings.ToUpper(string(p))
}

// filterPlatform keeps only chats belonging to the platform (legacy rows
// with an empty Platform count as Telegram). PlatformAll keeps everything.
func filterPlatform(chats []core.Chat, p core.Platform) []core.Chat {
	if p == core.PlatformAll {
		return append(chats[:0:0], chats...)
	}
	out := chats[:0:0]
	for _, c := range chats {
		if c.Platform == p || c.Platform == "" && p == core.PlatformTelegram {
			out = append(out, c)
		}
	}
	return out
}

// showError switches to the recoverable error screen (§2.5).
func (m *Model) showError(context string, err error) {
	m.fatal = context
	if err != nil {
		m.fatal += ": " + err.Error()
	}
	m.stage = stageError
}

// openDashboard returns to the platform selection screen.
func (m *Model) openDashboard() {
	m.stage = stageDashboard
	m.chats = nil
	m.messages = nil
	m.chatIdx = 0
	m.searchMode = false
	m.search.Blur()
	m.focus = PaneSidebar
	m.composer.Blur()
	m.confirming = false
	m.fatal = ""
	m.viewport.dirty = true
}
