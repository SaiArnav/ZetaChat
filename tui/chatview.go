package tui

import (
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"

	"github.com/SaiArnav/ZetaChat/core"
)

const (
	statusHeight = 1
	titleHeight  = 1

	minComposerLines = 1
	maxComposerLines = 5

	// messageCacheMax bounds rendered-message memoization.
	messageCacheMax = 512
)

type messagesViewport struct {
	vp     viewport.Model
	chatID string
	dirty  bool
	cache  map[string]string
}

func newMessagesViewport() messagesViewport {
	return messagesViewport{
		vp:    viewport.New(0, 0),
		dirty: true,
		cache: map[string]string{},
	}
}

// chatPaneWidth is the inner width of the messages panel.
func (m Model) chatPaneWidth() int { return m.layout().messageInnerW() }

func (m Model) composerBoxHeight() int { return m.layout().ComposerH }

func (m Model) composerHeight() int {
	h := m.composer.LineCount()
	if h < minComposerLines {
		h = minComposerLines
	}
	if h > maxComposerLines {
		h = maxComposerLines
	}
	return h
}

// syncComposer keeps the textarea sized to the layout. Call after any
// resize, focus change, or edit.
func (m Model) syncComposer() Model {
	l := m.layout()
	w := l.MessagesW - 4 // borders + prompt
	if l.SinglePane && l.ShowChats {
		w = l.W - 4
	}
	if w < 10 {
		w = 10
	}
	m.composer.SetWidth(w)
	m.composer.SetHeight(m.composerHeight())
	if sw := l.messageInnerW() - 2; sw >= 1 {
		m.search.Width = sw
	}
	return m
}

func (m Model) chatPaneHeight() int { return m.layout().BodyH }
func (m Model) messageVPHeight() int {
	return m.layout().messageInnerH()
}

func (m Model) currentChatID() string {
	if m.chatIdx < 0 || m.chatIdx >= len(m.chats) {
		return ""
	}
	return m.chats[m.chatIdx].ID
}

func (m Model) currentChat() (core.Chat, bool) {
	if m.chatIdx < 0 || m.chatIdx >= len(m.chats) {
		return core.Chat{}, false
	}
	return m.chats[m.chatIdx], true
}

// refreshMessagesView re-renders the viewport. The follow decision is
// captured BEFORE SetContent replaces the lines (checking AtBottom
// afterwards misfires because the offset no longer reaches the new end).
func (m Model) refreshMessagesView() Model {
	if m.stage != stageReady {
		return m
	}
	l := m.layout()
	v := m.viewport
	wasAtBottom := v.vp.AtBottom()
	v.vp.Width = l.messageInnerW()
	v.vp.Height = l.messageInnerH()

	cur := m.currentChatID()
	switched := v.chatID != cur || v.dirty
	if switched {
		v.chatID = cur
		v.dirty = false
		v.cache = map[string]string{}
	}
	v.vp.SetContent(renderMessages(m.messages, v.cache, l.messageInnerW()))
	if switched || wasAtBottom {
		v.vp.GotoBottom()
	}
	m.viewport = v
	return m
}

// renderMessages renders the timestamp-gutter transcript: grouped by
// sender, date separators, attachment lines, delivery status on
// outgoing messages. No bubbles — dense like iamb/nchat.
func renderMessages(msgs []core.Message, cache map[string]string, width int) string {
	if len(msgs) == 0 {
		return dimStyle.Render("No messages yet. Say hello below.")
	}
	if width < 20 {
		width = 20
	}
	var b strings.Builder
	var prev *core.Message
	for i := range msgs {
		msg := msgs[i]
		if prev == nil || !sameDay(prev.Timestamp, msg.Timestamp) {
			if prev != nil {
				b.WriteString("\n")
			}
			b.WriteString(dateSeparator(msg.Timestamp, width) + "\n")
			prev = nil
		}
		grouped := prev != nil && sameSender(*prev, msg) &&
			msg.Timestamp.Sub(prev.Timestamp) < 5*time.Minute &&
			msg.Timestamp.Sub(prev.Timestamp) >= 0
		b.WriteString(cachedMessageBlock(msg, cache, width, grouped))
		b.WriteString("\n")
		m := msg
		prev = &m
	}
	return strings.TrimRight(b.String(), "\n")
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func sameSender(a, b core.Message) bool {
	if a.Out != b.Out {
		return false
	}
	if a.Out {
		return true
	}
	return a.Sender.DisplayName == b.Sender.DisplayName && a.Sender.ID == b.Sender.ID
}

func dateSeparator(ts time.Time, width int) string {
	now := time.Now()
	label := ts.Format("Mon 2 Jan 2006")
	if sameDay(ts, now) {
		label = "Today"
	} else if sameDay(ts, now.AddDate(0, 0, -1)) {
		label = "Yesterday"
	}
	text := "── " + label + " ──"
	pad := (width - displayWidth(text)) / 2
	if pad < 0 {
		pad = 0
	}
	return strings.Repeat(" ", pad) + mutedSty.Render(text)
}

// cachedMessageBlock memoizes one rendered message. The key covers every
// field that affects rendering; the cache is bounded.
func cachedMessageBlock(msg core.Message, cache map[string]string, width int, grouped bool) string {
	var att strings.Builder
	for _, a := range msg.Attachments {
		fmt.Fprintf(&att, "%s:%d;", a.FileName, a.SizeBytes)
	}
	key := strings.Join([]string{
		msg.ID, msg.ClientID, msg.Text, msg.Sender.DisplayName, msg.Sender.ID,
		strconv.FormatInt(msg.Timestamp.Unix(), 10), string(msg.Status),
		strconv.FormatBool(msg.Out), strconv.FormatBool(grouped),
		strconv.Itoa(width), att.String(),
	}, "|")
	if s, ok := cache[key]; ok {
		return s
	}
	if len(cache) >= messageCacheMax {
		for k := range cache {
			delete(cache, k)
		}
	}
	s := renderMessage(msg, width, grouped)
	cache[key] = s
	return s
}

const gutterW = 17 // "10:42 Name       " column

func renderMessage(msg core.Message, width int, grouped bool) string {
	sender := msg.Sender.DisplayName
	if msg.Out {
		sender = "You"
	}
	if sender == "" {
		sender = "?"
	}
	senderStyle := inSender
	if msg.Out {
		senderStyle = lipgloss.NewStyle().Foreground(accent).Background(bg).Bold(true)
	}
	if msg.Status == core.StatusQueued || msg.Status == core.StatusSending {
		senderStyle = dimStyle
	}

	var gutter string
	if grouped {
		gutter = strings.Repeat(" ", gutterW)
	} else {
		ts := mutedSty.Render(msg.Timestamp.Format("15:04"))
		short := sender
		if parts := strings.Fields(sender); len(parts) > 0 && displayWidth(sender) > 10 {
			short = parts[0]
		}
		name := senderStyle.Render(truncateRight(short, 10))
		gutter = padRight(ts+" "+name, gutterW)
	}
	indent := strings.Repeat(" ", gutterW)
	textW := width - gutterW
	if textW < 10 {
		textW = 10
	}

	textStyle := baseText
	if msg.Status == core.StatusQueued || msg.Status == core.StatusSending {
		textStyle = dimStyle
	}
	if msg.Status == core.StatusFailed {
		textStyle = lipgloss.NewStyle().Foreground(clay).Background(bg)
	}

	var lines []string
	if strings.TrimSpace(msg.Text) != "" {
		for _, ln := range wrapText(msg.Text, textW) {
			lines = append(lines, textStyle.Render(ln))
		}
	}
	for _, a := range msg.Attachments {
		label := "[file] " + a.FileName
		if a.SizeBytes > 0 {
			label += " · " + humanSize(a.SizeBytes)
		}
		lines = append(lines, lipgloss.NewStyle().Foreground(gold).Background(bg).
			Render(truncateRight(label, textW)))
	}
	if len(lines) == 0 {
		lines = append(lines, dimStyle.Render("(empty)"))
	}
	if msg.Out {
		if mark := statusMark(msg.Status); mark != "" {
			lines[len(lines)-1] += " " + mark
		}
	}

	var b strings.Builder
	for i, ln := range lines {
		if i == 0 {
			b.WriteString(gutter + ln)
		} else {
			b.WriteString("\n" + indent + ln)
		}
	}
	return b.String()
}

func statusMark(st core.MessageStatus) string {
	switch st {
	case core.StatusQueued:
		return dimStyle.Render("◷")
	case core.StatusSending:
		return dimStyle.Render("…")
	case core.StatusFailed:
		return errorStyle.Render("! failed")
	case core.StatusRead:
		return lipgloss.NewStyle().Foreground(accent).Background(bg).Render("✓✓")
	case core.StatusDelivered:
		return dimStyle.Render("✓✓")
	default: // sent / legacy
		return dimStyle.Render("✓")
	}
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// --- sidebar ---------------------------------------------------------------

// sidebarView renders panel [1]: two-line chat rows with a scroll window
// that always keeps the selection visible.
func (m Model) sidebarView(l Layout) string {
	w, h := l.SidebarW, l.BodyH
	innerW, innerH := w-2, h-2

	totalUnread := 0
	for _, c := range m.chats {
		totalUnread += c.UnreadCount
	}
	title := "[1] Chats"
	if totalUnread > 0 {
		title += fmt.Sprintf(" (%d unread)", totalUnread)
	}

	if len(m.chats) == 0 {
		return panel(title, dimStyle.Render("No chats yet."), w, h, m.focus == PaneSidebar)
	}

	rowsVisible := innerH / 2
	if rowsVisible < 1 {
		rowsVisible = 1
	}
	offset := m.sidebarOffset
	if m.chatIdx < offset {
		offset = m.chatIdx
	}
	if m.chatIdx >= offset+rowsVisible {
		offset = m.chatIdx - rowsVisible + 1
	}
	if offset > len(m.chats)-rowsVisible {
		offset = len(m.chats) - rowsVisible
	}
	if offset < 0 {
		offset = 0
	}
	end := offset + rowsVisible
	if end > len(m.chats) {
		end = len(m.chats)
	}

	var lines []string
	for i := offset; i < end; i++ {
		lines = append(lines, m.chatRow(m.chats[i], i == m.chatIdx, innerW)...)
	}
	// Scroll hint replaces the last line when more chats exist below/above.
	if len(m.chats) > rowsVisible && len(lines) > 0 {
		hint := fmt.Sprintf(" %d–%d of %d", offset+1, end, len(m.chats))
		lines[len(lines)-1] = mutedSty.Render(truncateRight(hint, innerW))
	}
	return panel(title, strings.Join(lines, "\n"), w, h, m.focus == PaneSidebar)
}

// chatRow renders one two-line chat row at exactly innerW cells per line.
// The open chat stays highlighted regardless of which pane has focus.
func (m Model) chatRow(c core.Chat, selected bool, innerW int) []string {
	name := c.Name
	if name == "" {
		name = c.ID
	}
	tile := initialsTile(name)
	when := relativeTime(chatTime(c))
	tag := ""
	if m.activePlat == core.PlatformAll {
		tag = chatTag(c.Platform) + " "
	}
	nameW := innerW - displayWidth(tile) - 1 - displayWidth(tag) - displayWidth(when) - 1
	if nameW < 4 {
		nameW = 4
	}
	nameStyle := baseText.Bold(true)
	if selected {
		nameStyle = nameStyle.Background(selBg)
	}
	line1 := tile + " " + tag + nameStyle.Render(truncateRight(name, nameW))
	line1 = padRight(line1, innerW-displayWidth(when)) + mutedSty.Render(when)

	preview := chatPreview(c)
	if q := m.queuedFor(c); q != "" {
		preview = q
	}
	badge := ""
	if c.UnreadCount > 0 {
		badge = unreadBadge.Render(" " + strconv.Itoa(c.UnreadCount) + " ")
	}
	previewW := innerW - 5 - displayWidth(badge) - 1
	if previewW < 4 {
		previewW = 4
	}
	line2 := "     " + dimStyle.Render(truncateRight(preview, previewW))
	line2 = padRight(line2, innerW-displayWidth(badge)) + badge

	if selected {
		line1 = selectedRow.Render(padRight(line1, innerW))
		line2 = selectedRow.Render(padRight(line2, innerW))
	}
	return []string{padRight(line1, innerW), padRight(line2, innerW)}
}

func chatTime(c core.Chat) time.Time {
	if c.LastMessage != nil && !c.LastMessage.Timestamp.IsZero() {
		return c.LastMessage.Timestamp
	}
	return c.UpdatedAt
}

func chatPreview(c core.Chat) string {
	if c.LastMessage == nil {
		if c.IsGroup {
			return "group chat"
		}
		return ""
	}
	text := strings.ReplaceAll(c.LastMessage.Text, "\n", " ")
	if text == "" && len(c.LastMessage.Attachments) > 0 {
		text = "[file] " + c.LastMessage.Attachments[0].FileName
	}
	if c.LastMessage.Out {
		return "You: " + text
	}
	if c.IsGroup && c.LastMessage.Sender.DisplayName != "" {
		return c.LastMessage.Sender.DisplayName + ": " + text
	}
	return text
}

// queuedFor returns a clock preview if this chat has queued outbox items.
func (m Model) queuedFor(c core.Chat) string {
	for _, it := range m.outboxItems {
		if it.ChatID == c.ID && (it.Platform == c.Platform || c.Platform == "") {
			if it.Status == core.StatusFailed {
				return "! " + it.Text
			}
			return "◷ " + it.Text
		}
	}
	return ""
}

func relativeTime(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	now := time.Now()
	switch {
	case sameDay(ts, now):
		return ts.Format("15:04")
	case sameDay(ts, now.AddDate(0, 0, -1)):
		return "yday"
	case now.Sub(ts) < 7*24*time.Hour:
		return ts.Format("Mon")
	default:
		return ts.Format("2 Jan")
	}
}

var tileColors = []string{"#E8853D", "#5AB0E6", "#4CC38A", "#D9A441", "#B08968", "#CF6A5D", "#93A978"}

// initialsTile renders a coloured initials avatar tile, e.g. " AR ".
func initialsTile(name string) string {
	initials := "?"
	parts := strings.Fields(name)
	if len(parts) >= 2 {
		initials = strings.ToUpper(string([]rune(parts[0])[:1]) + string([]rune(parts[1])[:1]))
	} else if len(parts) == 1 && len([]rune(parts[0])) >= 2 {
		initials = strings.ToUpper(string([]rune(parts[0])[:2]))
	} else if len(parts) == 1 {
		initials = strings.ToUpper(parts[0])
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	color := tileColors[int(h.Sum32())%len(tileColors)]
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(colOnAccent)).
		Background(lipgloss.Color(color)).
		Bold(true).
		Render(" " + initials + " ")
}

// --- messages + composer + info ---------------------------------------------

// messagesPane renders panel [2] with the chat header line and viewport
// (or the search input + results while searching — the input is always
// visible, never typed blind).
func (m Model) messagesPane(l Layout) string {
	innerW := l.messageInnerW()
	var content string
	title := "[2] Messages"
	if c, ok := m.currentChat(); ok {
		title = "[2] " + c.Name
	}
	if m.searchMode {
		title = "[2] Search"
		header := m.search.View()
		results := scrollPane(m.searchResultsView(), innerW, l.messageInnerH())
		content = padRight(header, innerW) + "\n" + results
	} else {
		content = padRight(m.paneHeader(innerW), innerW) + "\n" + m.viewport.vp.View()
	}
	return panel(title, content, l.MessagesW, l.MessagesH, m.focus == PaneMessages)
}

// paneHeader is the one-line strip above the transcript: presence,
// platform, cached/queued state.
func (m Model) paneHeader(innerW int) string {
	c, ok := m.currentChat()
	if !ok {
		return dimStyle.Render("No chat selected")
	}
	parts := []string{}
	if st := m.platState[c.Platform]; st != nil && st.ready && st.err == nil {
		parts = append(parts, flashStyle.Render("●")+" "+dimStyle.Render("online"))
	} else {
		parts = append(parts, mutedSty.Render("○ offline"))
	}
	if c.Platform != "" {
		parts = append(parts, chatTag(c.Platform)+" "+dimStyle.Render(metaName(c.Platform)))
	}
	if c.Phone != "" && c.Phone != c.Name {
		parts = append(parts, dimStyle.Render(c.Phone))
	}
	if c.IsGroup {
		parts = append(parts, dimStyle.Render("group"))
	}
	if m.cached {
		parts = append(parts, dimStyle.Render("cached"))
	}
	if q := m.queuedFor(c); q != "" {
		parts = append(parts, dimStyle.Render("◷ queued"))
	}
	return truncateRight(strings.Join(parts, dimStyle.Render(" · ")), innerW)
}

// chatSubtitle is the info-panel line under the chat name:
// "WhatsApp · +91…" for a DM whose number is known (so a saved/push
// name never hides which number it is), just the platform otherwise.
func chatSubtitle(c core.Chat) string {
	parts := []string{metaName(c.Platform)}
	if c.Phone != "" && c.Phone != c.Name {
		parts = append(parts, c.Phone)
	}
	if c.IsGroup {
		parts = append(parts, "group")
	}
	return strings.Join(parts, " · ")
}

func (m Model) currentChatName() string {
	if c, ok := m.currentChat(); ok {
		if c.Name != "" {
			return c.Name
		}
		return c.ID
	}
	return "no chat selected"
}

// composerBox renders the composer panel. The draft is always visible,
// focused or not; confirming shows the full text being confirmed.
func (m Model) composerBox(l Layout) string {
	title := "Message"
	if c, ok := m.currentChat(); ok {
		title = "Message " + c.Name
	}
	var inner string
	if m.confirming {
		inner = flashStyle.Render("send? ") +
			baseText.Render(truncateRight(m.composer.Value(), l.MessagesW-10)) +
			dimStyle.Render("  enter confirm · esc cancel")
	} else {
		inner = m.composer.View()
	}
	return panel(title, inner, l.MessagesW, l.ComposerH,
		m.focus == PaneComposer || m.confirming)
}

// infoPane renders panel [3] on wide terminals.
func (m Model) infoPane(l Layout) string {
	c, ok := m.currentChat()
	if !ok {
		return panel("[3] Info", dimStyle.Render("No chat selected."), l.InfoW, l.BodyH, m.focus == PaneInfo)
	}
	media, files, links := 0, 0, 0
	for _, msg := range m.messages {
		for _, a := range msg.Attachments {
			if strings.HasPrefix(a.MimeType, "image/") {
				media++
			} else {
				files++
			}
		}
		links += strings.Count(msg.Text, "http://") + strings.Count(msg.Text, "https://")
	}
	queued := 0
	for _, it := range m.outboxItems {
		if it.ChatID == c.ID {
			queued++
		}
	}
	lines := []string{
		initialsTile(c.Name) + " " + baseText.Bold(true).Render(truncateRight(c.Name, l.InfoW-8)),
		dimStyle.Render(truncateRight(chatSubtitle(c), l.InfoW-4)),
		"",
		dimStyle.Render("Unread") + "   " + baseText.Render(strconv.Itoa(c.UnreadCount)),
		dimStyle.Render("Queued") + "   " + baseText.Render(strconv.Itoa(queued)),
		dimStyle.Render("Media") + "    " + baseText.Render(strconv.Itoa(media)),
		dimStyle.Render("Files") + "    " + baseText.Render(strconv.Itoa(files)),
		dimStyle.Render("Links") + "    " + baseText.Render(strconv.Itoa(links)),
		"",
		dimStyle.Render("Last active"),
		baseText.Render(relativeTime(chatTime(c))),
	}
	return panel("[3] Info", strings.Join(lines, "\n"), l.InfoW, l.BodyH, m.focus == PaneInfo)
}

func (m Model) followLatest() Model {
	v := m.viewport
	v.vp.GotoBottom()
	m.viewport = v
	return m
}

// markRead clears the unread badge for chatID once its messages were
// viewed, persisting the cleared count so it survives a restart.
func (m Model) markRead(chatID string) Model {
	if chatID == "" {
		return m
	}
	if m.readCleared == nil {
		m.readCleared = map[string]bool{}
	}
	m.readCleared[chatID] = true
	changed := false
	for i := range m.chats {
		if m.chats[i].ID == chatID && m.chats[i].UnreadCount > 0 {
			m.chats[i].UnreadCount = 0
			changed = true
		}
	}
	if changed && m.store != nil {
		_ = m.store.SaveChats(m.chats)
	}
	return m
}

func (m Model) applyReadCleared() {
	if m.readCleared == nil {
		return
	}
	m.applyReadClearedTo(m.chats)
}

func (m Model) applyReadClearedTo(chats []core.Chat) {
	if m.readCleared == nil {
		return
	}
	for i := range chats {
		if m.readCleared[chats[i].ID] {
			chats[i].UnreadCount = 0
		}
	}
}
