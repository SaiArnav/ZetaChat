package whatsapp

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
)

// memoryWindow bounds how many messages per chat are kept in RAM.
// It is only a window: the full history lives in the SQLite cache
// (see persistMessages) and Messages()/Search() read back from
// there, so nothing is lost when the window trims.
const memoryWindow = 1000

// Login waits until pairing + connecting finished.
func (a *Adapter) Login() error {
	if a.ctx == nil {
		return ErrNotAuthorized
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-a.Ready():
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runErr != nil {
		return a.runErr
	}
	if !a.paired {
		return ErrNotAuthorized
	}
	return nil
}

// Logout disconnects and deletes the local session (the phone keeps the
// linked-device entry until it expires; remove it from Linked Devices too).
func (a *Adapter) Logout() error {
	a.mu.Lock()
	client, paired := a.client, a.paired
	a.mu.Unlock()
	if !paired || client == nil {
		return ErrNotAuthorized
	}
	if err := client.Logout(a.context()); err != nil {
		return fmt.Errorf("whatsapp logout: %w", err)
	}
	a.mu.Lock()
	a.paired = false
	a.authed = false
	a.mu.Unlock()
	return nil
}

// Chats returns the known conversation list: joined groups, DMs seen in
// history sync or live messages, plus everything persisted in the
// cache from previous runs. Sorted by last activity, newest first
// (real message timestamps, not sync/arrival time).
func (a *Adapter) Chats() ([]core.Chat, error) {
	if !a.isPaired() {
		return nil, ErrNotAuthorized
	}

	a.mu.Lock()
	out := make([]core.Chat, 0, len(a.chats))
	for _, c := range a.chats {
		out = append(out, c)
	}
	a.mu.Unlock()
	sortChats(out)
	return out, nil
}

// sortChats orders by last activity descending; name breaks ties so
// the order is stable for chats with no messages yet.
func sortChats(chats []core.Chat) {
	activity := func(c core.Chat) time.Time {
		if c.LastMessage != nil && c.LastMessage.Timestamp.After(c.UpdatedAt) {
			return c.LastMessage.Timestamp
		}
		return c.UpdatedAt
	}
	sort.SliceStable(chats, func(i, j int) bool {
		ti, tj := activity(chats[i]), activity(chats[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return chats[i].Name < chats[j].Name
	})
}

// Messages returns the full locally stored history for one chat,
// oldest first: persisted messages merged with the in-memory window,
// deduped by message ID. Opening a chat also asks the phone for the
// next older chunk (on-demand history sync) when connected; the
// response is absorbed and persisted asynchronously and shows on the
// next open. WhatsApp has no server-side history API — content comes
// from the phone's history sync plus live events.
func (a *Adapter) Messages(chatID string) ([]core.Message, error) {
	if !a.isPaired() {
		return nil, ErrNotAuthorized
	}
	jid := strings.TrimPrefix(chatID, chatIDPrefix)

	a.mu.Lock()
	mem := append([]core.Message(nil), a.messages[jid]...)
	cache := a.cache
	a.mu.Unlock()

	var stored []core.Message
	if cache != nil {
		if msgs, err := cache.CachedMessagesFor(core.PlatformWhatsApp, chatIDPrefix+jid); err == nil {
			stored = msgs
		} else {
			a.logf("whatsapp cache read %s: %v", chatID, err)
		}
	}
	out := mergeMessages(stored, mem)
	a.requestOlderHistory(chatIDPrefix+jid, out)
	return out, nil
}

// mergeMessages dedupes by ID (later slices win — in-memory copies
// carry the freshest sender names) and sorts oldest first.
func mergeMessages(slices ...[]core.Message) []core.Message {
	byID := map[string]core.Message{}
	var order []string
	for _, msgs := range slices {
		for _, m := range msgs {
			key := m.ChatID + "\x00" + m.ID
			if _, ok := byID[key]; !ok {
				order = append(order, key)
			}
			byID[key] = m
		}
	}
	out := make([]core.Message, 0, len(order))
	for _, key := range order {
		out = append(out, byID[key])
	}
	sortMessages(out)
	return out
}

func sortMessages(msgs []core.Message) {
	sort.SliceStable(msgs, func(i, j int) bool {
		if !msgs[i].Timestamp.Equal(msgs[j].Timestamp) {
			return msgs[i].Timestamp.Before(msgs[j].Timestamp)
		}
		return msgs[i].ID < msgs[j].ID
	})
}

// requestOlderHistory asks the phone for up to 50 messages older than
// the oldest one we hold for this chat (whatsmeow
// BuildHistorySyncRequest + SendPeerMessage; the reply arrives as an
// ON_DEMAND HistorySync event and is absorbed/persisted like any
// other chunk). Throttled per oldest-message ID so reopening a chat
// doesn't re-ask for the same chunk; once older messages land, the
// next open asks for the chunk before those. Best effort: needs the
// phone online, failures are only logged.
func (a *Adapter) requestOlderHistory(chatID string, msgs []core.Message) {
	if len(msgs) == 0 {
		return
	}
	oldest := msgs[0]
	if oldest.Timestamp.IsZero() {
		return
	}
	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return
	}
	a.mu.Lock()
	client, paired := a.client, a.paired
	if !paired || client == nil || a.historyReq[chatID] == oldest.ID {
		a.mu.Unlock()
		return
	}
	a.historyReq[chatID] = oldest.ID
	a.mu.Unlock()
	sender := jid
	if oldest.Sender.ID != "" {
		if s, err := parseJID(oldest.Sender.ID); err == nil && !s.IsEmpty() {
			sender = s.ToNonAD()
		}
	}
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     jid.ToNonAD(),
			Sender:   sender,
			IsFromMe: oldest.Out,
			IsGroup:  jid.Server == types.GroupServer,
		},
		ID:        types.MessageID(strings.TrimPrefix(oldest.ID, chatIDPrefix)),
		Timestamp: oldest.Timestamp,
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
		defer cancel()
		if _, err := client.SendPeerMessage(ctx, client.BuildHistorySyncRequest(info, 50)); err != nil {
			a.logf("whatsapp on-demand history request %s: %v", chatID, err)
		}
	}()
}

// SendMessage delivers a text message to a chat JID.
func (a *Adapter) SendMessage(chatID string, text string) error {
	return a.SendMessageWithClientID(chatID, text, "", "")
}

// SendMessageWithClientID sends with the outbox client ID as the WhatsApp
// message ID, so a crash-and-retry reuses the same ID and WhatsApp dedupes
// it. attachmentPath, when set, is uploaded and sent as a document with
// the text as caption.
func (a *Adapter) SendMessageWithClientID(chatID, text, clientID, attachmentPath string) error {
	if err := core.GateSend(chatID, text); err != nil {
		return err
	}
	a.mu.Lock()
	client, paired := a.client, a.paired
	a.mu.Unlock()
	if !paired || client == nil {
		return ErrNotAuthorized
	}
	if strings.TrimSpace(text) == "" && attachmentPath == "" {
		return fmt.Errorf("whatsapp: empty message")
	}

	jid, err := parseJID(strings.TrimPrefix(chatID, chatIDPrefix))
	if err != nil {
		return err
	}

	msg := &waE2E.Message{Conversation: proto.String(text)}
	if attachmentPath != "" {
		data, err := os.ReadFile(attachmentPath)
		if err != nil {
			return fmt.Errorf("whatsapp: read attachment: %w", err)
		}
		resp, err := client.Upload(a.context(), data, whatsmeow.MediaDocument)
		if err != nil {
			return fmt.Errorf("whatsapp: upload attachment: %w", err)
		}
		mimeType := mime.TypeByExtension(filepath.Ext(attachmentPath))
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		msg = &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			FileSHA256:    resp.FileSHA256,
			FileEncSHA256: resp.FileEncSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
			Mimetype:      proto.String(mimeType),
			FileName:      proto.String(filepath.Base(attachmentPath)),
			Caption:       proto.String(text),
		}}
	}
	var extra []whatsmeow.SendRequestExtra
	if clientID != "" {
		extra = append(extra, whatsmeow.SendRequestExtra{ID: types.MessageID(clientID)})
	}
	ts, err := client.SendMessage(a.context(), jid, msg, extra...)
	if err != nil {
		return fmt.Errorf("whatsapp send: %w", err)
	}

	// Record our own send (persisted, chat preview updated) so it
	// shows up without waiting for an echo.
	when := ts.Timestamp
	if when.IsZero() {
		when = time.Now()
	}
	self := core.Message{
		ID:        chatIDPrefix + ts.ID,
		Platform:  core.PlatformWhatsApp,
		ChatID:    chatIDPrefix + jid.ToNonAD().String(),
		Text:      text,
		Timestamp: when.UTC(),
		Out:       true,
		ClientID:  clientID,
		Status:    core.StatusSent,
		Sender:    a.selfUser(),
	}
	if attachmentPath != "" {
		self.Attachments = []core.Attachment{{FileName: filepath.Base(attachmentPath)}}
	}
	a.ingestMessage(self, types.MessageInfo{MessageSource: types.MessageSource{
		Chat: jid.ToNonAD(), IsFromMe: true, IsGroup: jid.Server == types.GroupServer,
	}})
	return nil
}

// Search filters all stored WhatsApp messages by query, including
// persisted history beyond the in-memory window.
func (a *Adapter) Search(query string) ([]core.Message, error) {
	if !a.isPaired() {
		return nil, ErrNotAuthorized
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}

	a.mu.Lock()
	cache := a.cache
	var mem []core.Message
	lq := strings.ToLower(q)
	for _, msgs := range a.messages {
		for _, m := range msgs {
			if strings.Contains(strings.ToLower(m.Text), lq) {
				mem = append(mem, m)
			}
		}
	}
	a.mu.Unlock()

	var stored []core.Message
	if cache != nil {
		if msgs, err := cache.SearchMessages(core.PlatformWhatsApp, q, 0); err == nil {
			stored = msgs
		} else {
			a.logf("whatsapp cache search: %v", err)
		}
	}
	return mergeMessages(stored, mem), nil
}

// Close disconnects from WhatsApp and closes the cache if we opened it.
func (a *Adapter) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	cancel, client := a.cancel, a.client
	owned := a.cacheOwned
	st := a.cache
	if owned {
		a.cache = nil
		a.cacheOwned = false
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if client != nil {
		client.Disconnect()
	}
	if owned && st != nil {
		st.Close()
	}
	return nil
}

// ---------------------------------------------------------------------------
// name resolution

// nameStore is the slice of the whatsmeow store name resolution
// needs: saved/push contact info and LID->phone mapping. Tests fake it.
type nameStore interface {
	contact(ctx context.Context, jid types.JID) (types.ContactInfo, error)
	pnForLID(ctx context.Context, lid types.JID) (types.JID, error)
}

type clientNameStore struct{ dev *store.Device }

func (s clientNameStore) contact(ctx context.Context, jid types.JID) (types.ContactInfo, error) {
	if s.dev == nil || s.dev.Contacts == nil {
		return types.ContactInfo{}, nil
	}
	return s.dev.Contacts.GetContact(ctx, jid)
}

func (s clientNameStore) pnForLID(ctx context.Context, lid types.JID) (types.JID, error) {
	if s.dev == nil || s.dev.LIDs == nil {
		return types.JID{}, nil
	}
	return s.dev.LIDs.GetPNForLID(ctx, lid)
}

// identity is a resolved display name plus phone number for one user.
type identity struct {
	name  string
	phone string // "+91…" or "" when unknown (unresolved LID, group)
}

// pickName is the pure resolution order: saved contact name, then
// push name, then the phone number, then a bare ID fallback (an
// unresolved LID is not a phone number, so it gets no "+").
func pickName(saved, push, phone, fallbackID string) string {
	for _, n := range []string{saved, push, phone, fallbackID} {
		if strings.TrimSpace(n) != "" {
			return n
		}
	}
	return ""
}

// isWeakName reports whether a name carries no identity beyond the
// number/ID itself, so it must never downgrade a real name.
func isWeakName(name, phone string) bool {
	if name == "" || name == phone || strings.HasPrefix(name, "+") {
		return true
	}
	if isGroupPlaceholder(name) {
		return true
	}
	for _, r := range name {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true // bare digits: unresolved LID fallback
}

// resolveIdentity resolves one user JID (phone or LID) to a display
// name and phone number. alt is the alternate address WhatsApp
// sometimes supplies alongside (SenderAlt/RecipientAlt/PnJID/LidJID);
// pushHint is a push/display name seen with the current event.
// Order: saved contact name (Store.Contacts, incl. history inline
// contacts) -> push name -> verified business name -> +number.
// LIDs are mapped to phone numbers via the alternate address,
// mappings seen in history/contact events, then Store.LIDs.
func (a *Adapter) resolveIdentity(jid, alt types.JID, pushHint string) identity {
	jid = jid.ToNonAD()
	alt = alt.ToNonAD()
	if jid.Server == types.GroupServer || jid.Server == types.NewsletterServer ||
		jid.Server == types.BroadcastServer {
		return identity{name: pickName("", pushHint, "", "group-"+jid.User)}
	}

	var pn, lid types.JID
	switch jid.Server {
	case types.DefaultUserServer:
		pn = jid
	case types.HiddenUserServer:
		lid = jid
	}
	switch alt.Server {
	case types.DefaultUserServer:
		if pn.IsEmpty() {
			pn = alt
		}
	case types.HiddenUserServer:
		if lid.IsEmpty() {
			lid = alt
		}
	}
	if pn.IsEmpty() && !lid.IsEmpty() {
		a.mu.Lock()
		pn = a.lidPN[lid]
		a.mu.Unlock()
	}
	a.mu.Lock()
	names := a.names
	a.mu.Unlock()
	if pn.IsEmpty() && !lid.IsEmpty() && names != nil {
		ctx, cancel := context.WithTimeout(a.context(), 5*time.Second)
		if mapped, err := names.pnForLID(ctx, lid); err == nil && !mapped.IsEmpty() {
			pn = mapped.ToNonAD()
			a.rememberLIDMapping(lid, pn)
		}
		cancel()
	}
	phone := ""
	if !pn.IsEmpty() {
		phone = "+" + pn.User
	}

	// Saved/push names may be keyed by either address.
	candidates := []types.JID{pn, lid, jid}
	var saved, push, business string
	a.mu.Lock()
	for _, c := range candidates {
		if c.IsEmpty() {
			continue
		}
		if saved == "" {
			saved = a.savedNames[c]
		}
		if push == "" {
			push = a.pushNames[c]
		}
	}
	a.mu.Unlock()
	if names != nil && (saved == "" || push == "") {
		ctx, cancel := context.WithTimeout(a.context(), 5*time.Second)
		defer cancel()
		for _, c := range candidates {
			if c.IsEmpty() || (saved != "" && push != "" && business != "") {
				continue
			}
			info, err := names.contact(ctx, c)
			if err != nil || !info.Found {
				continue
			}
			if saved == "" {
				saved = info.FullName
				if saved == "" {
					saved = info.FirstName
				}
			}
			if push == "" {
				push = info.PushName
			}
			if business == "" {
				business = info.BusinessName
			}
		}
	}
	if pushHint != "" {
		push = pushHint // freshest push/display name wins over stored
	}
	name := pickName(saved, push, phone, jid.User)
	if isWeakName(name, phone) && business != "" {
		name = business
	}
	return identity{name: name, phone: phone}
}

// refreshChatName re-resolves one DM chat's name/phone (contact or
// push-name event) and fixes sender names on its in-memory messages.
// The event JID may be the phone or the LID while the chat is keyed
// by the other, so both directions are matched.
func (a *Adapter) refreshChatName(eventJID types.JID) {
	eventJID = eventJID.ToNonAD()
	a.mu.Lock()
	var ids []string
	for id, c := range a.chats {
		if c.IsGroup {
			continue
		}
		chatJID := mustParseJID(strings.TrimPrefix(id, chatIDPrefix)).ToNonAD()
		if chatJID == eventJID || a.lidPN[chatJID] == eventJID || a.lidPN[eventJID] == chatJID {
			ids = append(ids, id)
		}
	}
	a.mu.Unlock()
	for _, id := range ids {
		chatJID := mustParseJID(strings.TrimPrefix(id, chatIDPrefix)).ToNonAD()
		alt := types.JID{}
		if chatJID != eventJID {
			alt = eventJID
		}
		idn := a.resolveIdentity(chatJID, alt, "")
		a.mu.Lock()
		c, ok := a.chats[id]
		if !ok {
			a.mu.Unlock()
			continue
		}
		if idn.phone != "" {
			c.Phone = idn.phone
		}
		if idn.name != "" && (!isWeakName(idn.name, idn.phone) || isWeakName(c.Name, c.Phone)) {
			c.Name = idn.name
		}
		if c.LastMessage != nil && !c.LastMessage.Out &&
			(c.LastMessage.Sender.ID == chatJID.String() || c.LastMessage.Sender.ID == eventJID.String()) {
			c.LastMessage.Sender.DisplayName = c.Name
			c.LastMessage.Sender.Handle = c.Phone
		}
		a.chats[id] = c
		var changed []core.Message
		jidKey := strings.TrimPrefix(id, chatIDPrefix)
		for i := range a.messages[jidKey] {
			m := &a.messages[jidKey][i]
			if !m.Out && (m.Sender.ID == chatJID.String() || m.Sender.ID == eventJID.String()) &&
				(m.Sender.DisplayName != c.Name || m.Sender.Handle != c.Phone) {
				m.Sender.DisplayName = c.Name
				m.Sender.Handle = c.Phone
				changed = append(changed, *m)
			}
		}
		a.mu.Unlock()
		a.persistChats([]core.Chat{c})
		a.persistMessages(changed)
	}
}

// refreshAllChatNames re-resolves every DM chat (after connect and
// after app-state sync completes, when saved names land in bulk).
func (a *Adapter) refreshAllChatNames() {
	a.mu.Lock()
	var jids []types.JID
	for id, c := range a.chats {
		if !c.IsGroup {
			jids = append(jids, mustParseJID(strings.TrimPrefix(id, chatIDPrefix)))
		}
	}
	a.mu.Unlock()
	for _, jid := range jids {
		a.refreshChatName(jid)
	}
}

func (a *Adapter) rememberPushName(jid types.JID, pushName string) {
	if pushName == "" || jid.IsEmpty() {
		return
	}
	a.mu.Lock()
	a.pushNames[jid.ToNonAD()] = pushName
	a.mu.Unlock()
}

func (a *Adapter) selfUser() core.User {
	a.mu.Lock()
	selfJID := a.selfJID
	a.mu.Unlock()
	u := core.User{Platform: core.PlatformWhatsApp, DisplayName: a.SelfName()}
	if !selfJID.IsEmpty() {
		u.ID = selfJID.ToNonAD().String()
		if selfJID.Server == types.DefaultUserServer {
			u.Handle = "+" + selfJID.User
		}
	}
	return u
}

// ---------------------------------------------------------------------------
// ingestion + persistence

func (a *Adapter) persistChats(chats []core.Chat) {
	if len(chats) == 0 {
		return
	}
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if cache == nil {
		return
	}
	if err := cache.SaveChats(chats); err != nil {
		a.logf("whatsapp cache save chats: %v", err)
	}
}

func (a *Adapter) persistMessages(msgs []core.Message) {
	if len(msgs) == 0 {
		return
	}
	a.mu.Lock()
	cache := a.cache
	a.mu.Unlock()
	if cache == nil {
		return
	}
	if err := cache.SaveMessages(msgs); err != nil {
		a.logf("whatsapp cache save messages: %v", err)
	}
}

// mergeChatLocked folds name/phone/activity into the chat map entry.
// Caller holds a.mu. Activity (UpdatedAt/LastMessage) only moves
// forward, so older history chunks never regress the preview or the
// sort position; a weak name (number/placeholder) never downgrades a
// real one. Returns the merged snapshot.
func (a *Adapter) mergeChatLocked(id, name, phone string, isGroup bool,
	last *core.Message, activity time.Time, unread *int) core.Chat {
	c, ok := a.chats[id]
	if !ok {
		c = core.Chat{ID: id, Platform: core.PlatformWhatsApp}
	}
	if phone != "" {
		c.Phone = phone
	}
	if name != "" && (c.Name == "" || !isWeakName(name, phone) || isWeakName(c.Name, c.Phone)) {
		c.Name = name
	}
	c.IsGroup = isGroup
	if unread != nil {
		c.UnreadCount = *unread
	}
	if last != nil && (c.LastMessage == nil || !last.Timestamp.Before(c.LastMessage.Timestamp)) {
		cp := *last
		c.LastMessage = &cp
		if last.Timestamp.After(activity) {
			activity = last.Timestamp
		}
	}
	if activity.After(c.UpdatedAt) {
		c.UpdatedAt = activity
	}
	a.chats[id] = c
	return c
}

// ingestMessage records one live/own message: bounded in-memory
// window + SQLite persistence + chat preview/activity merge.
func (a *Adapter) ingestMessage(msg core.Message, info types.MessageInfo) {
	chatJID := mustParseJID(strings.TrimPrefix(msg.ChatID, chatIDPrefix)).ToNonAD()
	isGroup := chatJID.Server == types.GroupServer
	name, phone := "", ""
	if isGroup {
		a.mu.Lock()
		existing := a.chats[msg.ChatID].Name
		a.mu.Unlock()
		if existing == "" || isGroupPlaceholder(existing) {
			name = "group-" + chatJID.User
			a.fetchGroupName(chatJID)
		}
	} else {
		alt := info.SenderAlt
		hint := ""
		if msg.Out {
			alt = info.RecipientAlt
		} else {
			hint = info.PushName
		}
		idn := a.resolveIdentity(chatJID, alt, hint)
		name, phone = idn.name, idn.phone
	}
	a.pushMessage(msg)
	a.mu.Lock()
	c := a.mergeChatLocked(msg.ChatID, name, phone, isGroup, &msg, msg.Timestamp, nil)
	a.mu.Unlock()
	a.persistMessages([]core.Message{msg})
	a.persistChats([]core.Chat{c})
}

// fetchGroupName looks up a group's real name once (throttled) when
// messages arrive before the joined-group list named it.
func (a *Adapter) fetchGroupName(jid types.JID) {
	a.mu.Lock()
	client := a.client
	if client == nil || a.groupFetch[jid.String()] {
		a.mu.Unlock()
		return
	}
	a.groupFetch[jid.String()] = true
	a.mu.Unlock()
	go func() {
		defer func() {
			a.mu.Lock()
			delete(a.groupFetch, jid.String())
			a.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(a.context(), 15*time.Second)
		defer cancel()
		if info, err := client.GetGroupInfo(ctx, jid); err == nil && info.Name != "" {
			a.setGroupName(jid, info.Name)
		}
	}()
}

// pushMessage inserts into the in-memory window in chronological
// order, deduped by message ID (a re-delivered copy refreshes the
// stored one). The window keeps the newest memoryWindow messages;
// older ones remain in SQLite.
func (a *Adapter) pushMessage(msg core.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	jid := strings.TrimPrefix(msg.ChatID, chatIDPrefix)
	msgs := a.messages[jid]
	for i := range msgs {
		if msgs[i].ID == msg.ID {
			msgs[i] = msg
			a.messages[jid] = msgs
			return
		}
	}
	at := sort.Search(len(msgs), func(i int) bool {
		return msgs[i].Timestamp.After(msg.Timestamp)
	})
	msgs = append(msgs, core.Message{})
	copy(msgs[at+1:], msgs[at:])
	msgs[at] = msg
	if n := len(msgs); n > memoryWindow {
		msgs = append([]core.Message(nil), msgs[n-memoryWindow:]...)
	}
	a.messages[jid] = msgs
}

// absorbHistory ingests a history-sync payload: initial full/recent
// sync at pairing, push-name chunks, and on-demand older chunks.
// Everything is persisted (deduped by message ID in SQLite), chat
// activity/previews come from real message timestamps, and names go
// through the same saved -> push -> +number resolution as live mail.
func (a *Adapter) absorbHistory(e *events.HistorySync) {
	if e == nil || e.Data == nil {
		return
	}
	data := e.Data

	a.mu.Lock()
	for _, pn := range data.GetPushnames() {
		if jid, err := parseJID(pn.GetID()); err == nil && pn.GetPushname() != "" {
			a.pushNames[jid.ToNonAD()] = pn.GetPushname()
		}
	}
	for _, m := range data.GetPhoneNumberToLidMappings() {
		pnJID, err1 := parseJID(m.GetPnJID())
		lidJID, err2 := parseJID(m.GetLidJID())
		if err1 == nil && err2 == nil {
			a.rememberLIDMappingLocked(pnJID.ToNonAD(), lidJID.ToNonAD())
		}
	}
	for _, ic := range data.GetInlineContacts() {
		name := ic.GetFullName()
		if name == "" {
			name = ic.GetFirstName()
		}
		var pnJID, lidJID types.JID
		if j, err := parseJID(ic.GetPnJID()); err == nil {
			pnJID = j.ToNonAD()
		}
		if j, err := parseJID(ic.GetLidJID()); err == nil {
			lidJID = j.ToNonAD()
		}
		if !pnJID.IsEmpty() && !lidJID.IsEmpty() {
			a.rememberLIDMappingLocked(pnJID, lidJID)
		}
		if name != "" {
			if !pnJID.IsEmpty() {
				a.savedNames[pnJID] = name
			}
			if !lidJID.IsEmpty() {
				a.savedNames[lidJID] = name
			}
		}
	}
	a.mu.Unlock()

	var allMsgs []core.Message
	var allChats []core.Chat
	for _, conv := range data.GetConversations() {
		jid, err := parseJID(conv.GetID())
		if err != nil || jid.IsEmpty() {
			continue
		}
		jid = jid.ToNonAD()
		chatID := chatIDPrefix + jid.String()
		isGroup := jid.Server == types.GroupServer

		// Alternate address + name hints carried by the conversation.
		var alt types.JID
		for _, raw := range []string{conv.GetPnJID(), conv.GetLidJID()} {
			if other, err := parseJID(raw); err == nil && !other.IsEmpty() && other.ToNonAD() != jid {
				alt = other.ToNonAD()
				a.rememberLIDMapping(jid, alt)
			}
		}
		name, phone := "", ""
		var chatIdentity identity
		if isGroup {
			name = conv.GetName()
			if name == "" {
				name = conv.GetDisplayName()
			}
			if name == "" {
				name = "group-" + jid.User
			}
		} else {
			chatIdentity = a.resolveIdentity(jid, alt, conv.GetDisplayName())
			name, phone = chatIdentity.name, chatIdentity.phone
		}

		senders := map[string]identity{} // participant jid -> resolved
		var msgs []core.Message
		for _, hmsg := range conv.GetMessages() {
			web := hmsg.GetMessage()
			key := web.GetKey()
			if key.GetID() == "" {
				continue
			}
			text, atts := extractContent(web.GetMessage())
			if text == "" && len(atts) == 0 {
				continue
			}
			m := core.Message{
				ID:          chatIDPrefix + key.GetID(),
				Platform:    core.PlatformWhatsApp,
				ChatID:      chatID,
				Text:        text,
				Attachments: atts,
				Timestamp:   timeFromSeconds(int64(web.GetMessageTimestamp())),
				Status:      core.StatusSent,
				Out:         key.GetFromMe(),
			}
			switch {
			case m.Out:
				m.Sender = a.selfUser()
			case isGroup:
				participant := key.GetParticipant()
				if participant == "" {
					participant = web.GetParticipant()
				}
				pJID, err := parseJID(participant)
				if err != nil || pJID.IsEmpty() {
					m.Sender = core.User{Platform: core.PlatformWhatsApp,
						DisplayName: pickName("", web.GetPushName(), "", "unknown")}
					break
				}
				pJID = pJID.ToNonAD()
				idn, ok := senders[pJID.String()]
				if !ok {
					idn = a.resolveIdentity(pJID, types.JID{}, web.GetPushName())
					senders[pJID.String()] = idn
				}
				m.Sender = core.User{ID: pJID.String(), Platform: core.PlatformWhatsApp,
					DisplayName: idn.name, Handle: idn.phone}
			default:
				m.Sender = core.User{ID: jid.String(), Platform: core.PlatformWhatsApp,
					DisplayName: chatIdentity.name, Handle: chatIdentity.phone}
			}
			msgs = append(msgs, m)
		}
		sortMessages(msgs)
		for _, m := range msgs {
			a.pushMessage(m)
		}
		allMsgs = append(allMsgs, msgs...)

		activity := timeFromSeconds(int64(conv.GetLastMsgTimestamp()))
		if ct := timeFromSeconds(int64(conv.GetConversationTimestamp())); ct.After(activity) {
			activity = ct
		}
		var last *core.Message
		if len(msgs) > 0 {
			last = &msgs[len(msgs)-1]
		}
		var unread *int
		if conv.UnreadCount != nil {
			u := int(conv.GetUnreadCount())
			unread = &u
		}
		a.mu.Lock()
		c := a.mergeChatLocked(chatID, name, phone, isGroup, last, activity, unread)
		a.mu.Unlock()
		allChats = append(allChats, c)
	}
	a.persistMessages(allMsgs)
	a.persistChats(allChats)
	if len(data.GetPushnames()) > 0 || len(data.GetInlineContacts()) > 0 {
		// Names just landed in bulk; re-resolve existing chats.
		a.scheduleRefreshAllChatNames()
	}
}

// scheduleRefreshAllChatNames coalesces bulk name-refresh triggers
// (app-state sync completes once per patch; history push-name chunks
// arrive in bursts) into one pass a couple of seconds later.
func (a *Adapter) scheduleRefreshAllChatNames() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.nameRefreshTimer != nil {
		a.nameRefreshTimer.Stop()
	}
	a.nameRefreshTimer = time.AfterFunc(2*time.Second, a.refreshAllChatNames)
}

// extractContent pulls display text (or caption) and attachment metadata
// out of a WhatsApp message protobuf.
func extractContent(m *waE2E.Message) (string, []core.Attachment) {
	if m == nil {
		return "", nil
	}
	if t := m.GetConversation(); t != "" {
		return t, nil
	}
	if ext := m.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return ext.GetText(), nil
	}
	if img := m.GetImageMessage(); img != nil {
		return img.GetCaption(), []core.Attachment{{FileName: "photo.jpg", MimeType: img.GetMimetype(), SizeBytes: int64(img.GetFileLength())}}
	}
	if doc := m.GetDocumentMessage(); doc != nil {
		name := doc.GetFileName()
		if name == "" {
			name = "document"
		}
		return doc.GetCaption(), []core.Attachment{{FileName: name, MimeType: doc.GetMimetype(), SizeBytes: int64(doc.GetFileLength())}}
	}
	if vid := m.GetVideoMessage(); vid != nil {
		return vid.GetCaption(), []core.Attachment{{FileName: "video.mp4", MimeType: vid.GetMimetype(), SizeBytes: int64(vid.GetFileLength())}}
	}
	if aud := m.GetAudioMessage(); aud != nil {
		return "", []core.Attachment{{FileName: "audio.ogg", MimeType: aud.GetMimetype(), SizeBytes: int64(aud.GetFileLength())}}
	}
	return "", nil
}

// mapMessage converts a live event, resolving the sender name with
// the same saved -> push -> +number order (group participants too).
func (a *Adapter) mapMessage(info types.MessageInfo, content *waE2E.Message) core.Message {
	text, atts := extractContent(content)
	msg := core.Message{
		ID:          chatIDPrefix + info.ID,
		Platform:    core.PlatformWhatsApp,
		ChatID:      chatIDPrefix + info.Chat.ToNonAD().String(),
		Text:        text,
		Attachments: atts,
		Timestamp:   info.Timestamp.UTC(),
		Status:      core.StatusSent,
		Out:         info.IsFromMe,
	}
	if info.IsFromMe {
		msg.Sender = a.selfUser()
	} else {
		idn := a.resolveIdentity(info.Sender, info.SenderAlt, info.PushName)
		msg.Sender = core.User{
			ID:          info.Sender.ToNonAD().String(),
			Platform:    core.PlatformWhatsApp,
			DisplayName: idn.name,
			Handle:      idn.phone,
		}
	}
	return msg
}

// ---------------------------------------------------------------------------
// internals

func (a *Adapter) isPaired() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.paired && a.runErr == nil
}

func parseJID(s string) (types.JID, error) {
	if strings.TrimSpace(s) == "" {
		return types.JID{}, fmt.Errorf("whatsapp: empty jid")
	}
	j, err := types.ParseJID(s)
	if err != nil {
		return types.JID{}, fmt.Errorf("whatsapp: bad jid %q: %w", s, err)
	}
	return j, nil
}

func mustParseJID(s string) types.JID {
	j, _ := types.ParseJID(s)
	return j
}

// timeFromSeconds converts a unix-seconds timestamp into UTC.
func timeFromSeconds(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}
