package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

// handleKey routes keys by stage/focus. Typing contexts (composer,
// search, palette, auth) own the keyboard: global single-letter bindings
// like M (mouse) and q never fire while typing — capital M in a message
// is just a letter.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.quitting = true
		return m, tea.Quit
	}
	if m.helpOpen {
		switch msg.String() {
		case "?", "esc", "q":
			m.helpOpen = false
		}
		return m, nil
	}
	if m.paletteOpen {
		nm, cmd := m.updatePalette(msg)
		return nm, cmd
	}
	if msg.String() == "ctrl+k" && m.stage == stageReady && !m.searchMode {
		m.paletteOpen = true
		m.paletteIdx = 0
		m.paletteInput.SetValue("")
		m.paletteInput.Focus()
		return m, nil
	}
	// Mouse toggle + help only outside typing contexts.
	if !m.focusTyping() {
		switch msg.String() {
		case "M":
			m.mouseOn = !m.mouseOn
			if m.mouseOn {
				return m, tea.EnableMouseCellMotion
			}
			return m, tea.DisableMouse
		case "?":
			if m.stage != stageAuth {
				m.helpOpen = true
				return m, nil
			}
		}
	}

	switch m.stage {
	case stageAuth:
		return m.handleAuthKey(msg)
	case stageDashboard, stageBooting:
		return m.handleDashboardKey(msg)
	case stageQR:
		switch msg.String() {
		case "q":
			m.quitting = true
			return m, tea.Quit
		case "esc":
			m.stage = stageDashboard
		case "r":
			return m.retryPlatform(m.activePlat)
		}
		return m, nil
	case stageError:
		switch msg.String() {
		case "q":
			m.quitting = true
			return m, tea.Quit
		case "enter", "esc":
			m.openDashboard()
		}
		return m, nil
	case stageLoading:
		if msg.String() == "q" {
			m.quitting = true
			return m, tea.Quit
		}
		if msg.String() == "esc" {
			m.openDashboard()
		}
		return m, nil
	case stageReady:
		if m.searchMode {
			return m.handleSearchKey(msg)
		}
		// Global ready-stage keys (not while typing in composer).
		if m.focus != PaneComposer {
			if nm, cmd, handled := m.handlePaneKeys(msg); handled {
				return nm, cmd
			}
		}
		switch m.focus {
		case PaneComposer:
			next, cmd := m.handleComposerKey(msg)
			if nm, ok := next.(Model); ok {
				return nm.syncComposer(), cmd
			}
			return next, cmd
		case PaneMessages, PaneInfo:
			return m.handleViewportKey(msg)
		default:
			return m.handleSidebarKey(msg)
		}
	}
	return m, nil
}

// focusTyping reports whether a text input owns the keyboard.
func (m Model) focusTyping() bool {
	return (m.stage == stageReady && (m.focus == PaneComposer || m.searchMode)) ||
		m.stage == stageAuth || m.paletteOpen
}

// handlePaneKeys: 1/2/3 focus, tab cycle, [/] platform tabs, q quit,
// / search, i reply. Only called outside the composer.
func (m Model) handlePaneKeys(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch msg.String() {
	case "1":
		m.focus = PaneSidebar
		m.narrowChat = false
		m.composer.Blur()
		return m, nil, true
	case "2":
		m.focus = PaneMessages
		m.narrowChat = true
		m.composer.Blur()
		return m, nil, true
	case "3":
		if m.layout().InfoW > 0 {
			m.focus = PaneInfo
			m.composer.Blur()
		}
		return m, nil, true
	case "tab", "shift+tab":
		order := []Pane{PaneSidebar, PaneMessages, PaneComposer}
		if m.layout().InfoW > 0 {
			order = []Pane{PaneSidebar, PaneMessages, PaneInfo, PaneComposer}
		}
		idx := 0
		for i, p := range order {
			if p == m.focus {
				idx = i
			}
		}
		if msg.String() == "tab" {
			idx = (idx + 1) % len(order)
		} else {
			idx = (idx - 1 + len(order)) % len(order)
		}
		m.focus = order[idx]
		m.narrowChat = m.focus != PaneSidebar
		if m.focus == PaneComposer {
			m.composer.Focus()
		} else {
			m.composer.Blur()
		}
		return m, nil, true
	case "[", "]":
		tabs := append([]core.Platform{core.PlatformAll}, m.platOrder...)
		idx := 0
		for i, p := range tabs {
			if p == m.activePlat {
				idx = i
			}
		}
		if msg.String() == "]" {
			idx = (idx + 1) % len(tabs)
		} else {
			idx = (idx - 1 + len(tabs)) % len(tabs)
		}
		nm, cmd := m.switchTo(tabs[idx])
		return nm, cmd, true
	case "q":
		m.quitting = true
		return m, tea.Quit, true
	case "/":
		m.searchMode = true
		m.search.SetValue("")
		m.searchResults = nil
		m.search.Focus()
		return m, nil, true
	case "i":
		m.focus = PaneComposer
		m.narrowChat = true
		m.composer.Focus()
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) dashCardAt() core.Platform {
	cards := dashCards()
	if m.dashIdx < 0 || m.dashIdx >= len(cards) {
		return ""
	}
	return cards[m.dashIdx]
}

// refreshLocal rescans for nearby Local peers now (re-announce +
// network re-check) instead of waiting for the discovery timer.
func (m *Model) refreshLocal() {
	if a, ok := m.adapters[core.PlatformLocal].(core.Refresher); ok {
		a.Refresh()
		m.flash("Local · scanning for nearby peers…", false)
	}
}

func (m Model) handleDashboardKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	cards := dashCards()
	n := len(cards)
	if m.dashIdx >= n {
		m.dashIdx = 0
	}
	switch msg.String() {
	case "q":
		m.quitting = true
		return m, tea.Quit
	case "r":
		m.refreshLocal()
	case "down", "j", "right", "l":
		if n > 0 {
			m.dashIdx = (m.dashIdx + 1) % n
		}
	case "up", "k", "left", "h":
		if n > 0 {
			m.dashIdx = (m.dashIdx - 1 + n) % n
		}
	case "1", "2", "3", "4":
		if i, _ := strconv.Atoi(msg.String()); i-1 < n {
			m.dashIdx = i - 1
			return m.selectPlatform(cards[i-1])
		}
	case "enter":
		if p := m.dashCardAt(); p != "" {
			return m.selectPlatform(p)
		}
	}
	return m, nil
}

// selectPlatform enters the chat view for one platform (or merged inbox).
func (m Model) selectPlatform(p core.Platform) (tea.Model, tea.Cmd) {
	if p == core.PlatformAll {
		return m.selectInbox()
	}
	st := m.platState[p]
	a := m.adapters[p]
	if a == nil {
		if p == core.PlatformTelegram {
			m.flash("Telegram is not set up — add TELEGRAM_API_ID and TELEGRAM_API_HASH to .env, then restart", true)
		} else if p == core.PlatformLocal {
			m.flash("Local is disabled — remove LOCAL_ENABLED=0 from .env, then restart", true)
		} else {
			m.flash(metaName(p)+" is disabled — set WHATSAPP_ENABLED=1 in .env, then restart", true)
		}
		return m, nil
	}
	if st == nil {
		st = &platformState{}
		m.platState[p] = st
	}
	if !st.ready && p == core.PlatformWhatsApp {
		m.activePlat = p
		m.stage = stageQR
		return m, nil
	}
	if st.err != nil {
		// Still enter with cached chats so history + outbox stay usable
		// offline; the footer shows the offline state.
		m.flash(metaName(p)+" offline ("+st.err.Error()+") — cached chats", true)
	}
	if p == core.PlatformLocal {
		if r, ok := a.(core.Refresher); ok {
			r.Refresh() // announce burst: peers answer immediately
		}
	}
	m.activePlat = p
	m.stage = stageLoading
	m.chats = nil
	m.messages = nil
	m.chatIdx = 0
	m.focus = PaneSidebar
	m.narrowChat = false
	m.viewport.dirty = true
	m.status = "Loading " + metaName(p) + " chats…"
	return m, tea.Batch(loadCachedChatsCmd(m.store), loadChatsCmd(a, m.store))
}

func (m Model) selectInbox() (tea.Model, tea.Cmd) {
	ready := m.readyAdapters()
	if len(ready) == 0 {
		// Offline: cached merged inbox is still useful.
		if len(m.allChats) == 0 {
			m.flash("No platform is connected yet.", true)
			return m, nil
		}
	}
	if len(ready) == 1 {
		return m.selectPlatform(ready[0])
	}
	m.activePlat = core.PlatformAll
	m.stage = stageLoading
	m.chats = nil
	m.messages = nil
	m.chatIdx = 0
	m.focus = PaneSidebar
	m.narrowChat = false
	m.viewport.dirty = true
	m.status = "Merging chats…"
	return m, tea.Batch(loadCachedChatsCmd(m.store), loadAllChatsCmd(m))
}

func (m Model) handleSidebarKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	move := func(delta int) (tea.Model, tea.Cmd) {
		if len(m.chats) == 0 {
			return m, nil
		}
		m.chatIdx += delta
		if m.chatIdx < 0 {
			m.chatIdx = 0
		}
		if m.chatIdx >= len(m.chats) {
			m.chatIdx = len(m.chats) - 1
		}
		// Debounced open: passing over chats neither opens nor
		// marks them read.
		m.openGen++
		return m, debounceOpenCmd(m.openGen)
	}
	switch msg.String() {
	case "esc":
		m.openDashboard()
		return m, nil
	case "down", "j":
		return move(1)
	case "up", "k":
		return move(-1)
	case "g":
		if len(m.chats) > 0 {
			m.chatIdx = 0
			m.openGen++
			return m, debounceOpenCmd(m.openGen)
		}
	case "G":
		if len(m.chats) > 0 {
			m.chatIdx = len(m.chats) - 1
			m.openGen++
			return m, debounceOpenCmd(m.openGen)
		}
	case "enter", "right", "l":
		if len(m.chats) > 0 {
			m.focus = PaneMessages
			m.narrowChat = true
			m.openGen++
			return m, openChatCmd(m)
		}
	case "r":
		if m.activePlat == core.PlatformLocal || m.activePlat == core.PlatformAll {
			m.refreshLocal()
			if m.activePlat == core.PlatformAll {
				return m, loadAllChatsCmd(m)
			}
			return m, loadChatsCmd(m.activeAdapter(), m.store)
		}
	case "R":
		if m.activePlat == core.PlatformAll {
			return m, loadAllChatsCmd(m)
		}
		return m, loadChatsCmd(m.activeAdapter(), m.store)
	}
	return m, nil
}

func (m Model) handleViewportKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "left", "h":
		m.focus = PaneSidebar
		m.narrowChat = false
	case "down", "j":
		m.viewport.vp.LineDown(1)
	case "up", "k":
		m.viewport.vp.LineUp(1)
	case "g":
		m.viewport.vp.GotoTop()
	case "G":
		m.viewport.vp.GotoBottom()
	case "ctrl+d", "pgdown":
		m.viewport.vp.HalfViewDown()
	case "ctrl+u", "pgup":
		m.viewport.vp.HalfViewUp()
	case "e", "r", "d":
		return m.handleOutboxKey(msg.String())
	}
	return m, nil
}

// handleOutboxKey acts on the latest queued/failed message in this chat:
// e edit (into composer), r retry failed, d delete.
func (m Model) handleOutboxKey(key string) (tea.Model, tea.Cmd) {
	c, ok := m.currentChat()
	if !ok || m.store == nil {
		return m, nil
	}
	var target *struct{ id, text, status string }
	for i := len(m.outboxItems) - 1; i >= 0; i-- {
		it := m.outboxItems[i]
		if it.ChatID == c.ID && it.Platform == c.Platform {
			target = &struct{ id, text, status string }{it.ID, it.Text, string(it.Status)}
			break
		}
	}
	if target == nil {
		m.flash("No queued message in this chat", false)
		return m, nil
	}
	switch key {
	case "e":
		m.editingID = target.id
		m.composer.SetValue(target.text)
		m.focus = PaneComposer
		m.composer.Focus()
		m.flash("Editing queued message — enter to save", false)
		return m.syncComposer(), nil
	case "r":
		if target.status != string(core.StatusFailed) {
			m.flash("Only failed messages can be retried", false)
			return m, nil
		}
		_ = m.store.RetryOutbox(target.id)
		m.refreshOutboxItems()
		m = m.syncOutboxEchoes()
		return m, processOutboxCmd(m)
	case "d":
		if err := m.store.DeleteOutbox(target.id); err != nil {
			m.flash(err.Error(), true)
			return m, nil
		}
		m.refreshOutboxItems()
		kept := m.messages[:0]
		for _, msg := range m.messages {
			if msg.ClientID != target.id {
				kept = append(kept, msg)
			}
		}
		m.messages = kept
		m.flash("Queued message deleted", false)
		return m.refreshMessagesView(), nil
	}
	return m, nil
}

func (m *Model) refreshOutboxItems() {
	if m.store == nil {
		return
	}
	if items, err := m.store.ListOutbox(); err == nil {
		m.outboxItems = items
		m.recountOutbox()
	}
}

// syncOutboxEchoes updates local echo statuses from the queue.
func (m Model) syncOutboxEchoes() Model {
	byID := map[string]core.MessageStatus{}
	for _, it := range m.outboxItems {
		byID[it.ID] = it.Status
	}
	for i := range m.messages {
		if st, ok := byID[m.messages[i].ClientID]; ok {
			m.messages[i].Status = st
		}
	}
	return m.refreshMessagesView()
}

// handleComposerKey: enter sends via the outbox (queued clock first,
// auto-delivery when online), shift+enter newline, esc back to panes
// keeping the draft visible.
func (m Model) handleComposerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.confirming = false
		m.editingID = ""
		m.focus = PaneMessages
		m.composer.Blur()
		return m, nil
	case "tab":
		m.focus = PaneSidebar
		m.narrowChat = false
		m.composer.Blur()
		return m, nil
	case "shift+enter", "alt+enter":
		var cmd tea.Cmd
		m.composer, cmd = m.composer.Update(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
		return m, cmd
	case "enter":
		text := strings.TrimSpace(m.composer.Value())
		if text == "" {
			return m, nil
		}
		if m.cfg != nil && m.cfg.ConfirmSend && !m.confirming {
			m.confirming = true
			return m, nil
		}
		m.confirming = false
		c, ok := m.currentChat()
		if !ok {
			return m, nil
		}
		m.composer.Reset()

		// Editing a queued message: update the row, requeue.
		if m.editingID != "" && m.store != nil {
			id := m.editingID
			m.editingID = ""
			if err := m.store.UpdateOutboxText(id, text); err != nil {
				m.flash(err.Error(), true)
				return m, nil
			}
			m.refreshOutboxItems()
			for i := range m.messages {
				if m.messages[i].ClientID == id {
					m.messages[i].Text = text
					m.messages[i].Status = core.StatusQueued
				}
			}
			m.flash("Queued message updated", false)
			return m.refreshMessagesView(), processOutboxCmd(m)
		}

		// Attachment convention: a lone existing file path is queued as
		// an attachment copy (see README). Plain text otherwise.
		attachment := ""
		if isExistingFile(text) {
			attachment = text
			text = ""
		}

		if m.store == nil {
			// No local store: direct send fallback, still echo locally.
			m.messages = append(m.messages, core.Message{
				ID: "local-direct", Platform: c.Platform, ChatID: c.ID,
				Text: text, Out: true, Status: core.StatusSending,
			})
			m = m.refreshMessagesView().followLatest()
			return m, sendCmd(m.adapterForChat(c), c.ID, text)
		}
		it, err := m.store.EnqueueOutbox(c.Platform, c.ID, text, attachment, "")
		if err != nil {
			m.flash("Queue failed: "+err.Error(), true)
			return m, nil
		}
		m.refreshOutboxItems()
		m.messages = append(m.messages, it.Message())
		// Preview in chat list.
		for i := range m.chats {
			if m.chats[i].ID == c.ID && m.chats[i].Platform == c.Platform {
				last := it.Message()
				m.chats[i].LastMessage = &last
			}
		}
		m = m.refreshMessagesView().followLatest()
		return m, processOutboxCmd(m)
	default:
		if m.confirming {
			m.confirming = false
		}
		var cmd tea.Cmd
		m.composer, cmd = m.composer.Update(msg)
		return m, cmd
	}
}

func isExistingFile(path string) bool {
	if strings.Contains(path, "\n") || strings.Contains(path, " ") {
		return false
	}
	info, err := statFile(path)
	return err == nil && !info.IsDir()
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searchMode = false
		m.search.Blur()
		m.searchResults = nil
		m.searchIdx = 0
		m.search.SetValue("")
		return m, nil
	case "enter":
		if len(m.searchResults) == 0 {
			q := strings.TrimSpace(m.search.Value())
			if q == "" {
				return m, nil
			}
			if m.activePlat == core.PlatformAll {
				return m, searchAllCmd(m, q)
			}
			if a := m.activeAdapter(); a != nil {
				return m, searchCmd(a, q)
			}
			return m, searchAllCmd(m, q)
		}
		return m.openChatFromSearch(m.searchResults[m.searchIdx])
	case "down", "ctrl+n":
		if len(m.searchResults) > 0 {
			m.searchIdx = (m.searchIdx + 1) % len(m.searchResults)
		}
		return m, nil
	case "up", "ctrl+p":
		if len(m.searchResults) > 0 {
			m.searchIdx = (m.searchIdx - 1 + len(m.searchResults)) % len(m.searchResults)
		}
		return m, nil
	default:
		// Live local search over loaded messages as you type.
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		m.searchResults = localSearch(m.messages, m.search.Value())
		m.searchIdx = 0
		return m, cmd
	}
}

func localSearch(msgs []core.Message, q string) []core.Message {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	var out []core.Message
	for _, msg := range msgs {
		if strings.Contains(strings.ToLower(msg.Text), q) {
			out = append(out, msg)
		}
	}
	return out
}

func (m Model) openChatFromSearch(res core.Message) (tea.Model, tea.Cmd) {
	if res.ChatID != m.currentChatID() {
		found := false
		for i, c := range m.chats {
			if c.ID == res.ChatID && (c.Platform == res.Platform || res.Platform == "") {
				m.chatIdx = i
				found = true
				break
			}
		}
		if !found {
			m.chats = append(m.chats, core.Chat{
				ID: res.ChatID, Name: res.Sender.DisplayName, Platform: res.Platform,
			})
			m.chatIdx = len(m.chats) - 1
		}
	}
	m.searchMode = false
	m.search.Blur()
	m.searchResults = nil
	m.searchIdx = 0
	m.search.SetValue("")
	m.focus = PaneMessages
	m.narrowChat = true
	return m, openChatCmd(m)
}

// retryPlatform restarts a failed/stuck platform connection (the
// pairing screen's "r" key) and re-arms its ready/QR watchers.
func (m Model) retryPlatform(p core.Platform) (tea.Model, tea.Cmd) {
	a := m.adapters[p]
	if a == nil {
		return m, nil
	}
	rc, ok := a.(core.Reconnector)
	if !ok {
		m.flash(metaName(p)+" cannot reconnect in place — restart ZetaChat", true)
		return m, nil
	}
	if st := m.platState[p]; st != nil {
		st.ready = false
		st.err = nil
		st.pairing = false
	}
	m.qrCode = ""
	m.flashText = ""
	m.activePlat = p
	m.stage = stageQR
	rc.Reconnect(m.ctx)
	return m, tea.Batch(waitReady(p, a), watchQRCmd(p, a))
}
