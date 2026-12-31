package whatsapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

// fakeNameStore stands in for whatsmeow's Store.Contacts / Store.LIDs.
type fakeNameStore struct {
	contacts map[types.JID]types.ContactInfo
	pnMap    map[types.JID]types.JID
}

func (f fakeNameStore) contact(_ context.Context, jid types.JID) (types.ContactInfo, error) {
	info, ok := f.contacts[jid]
	info.Found = ok
	return info, nil
}

func (f fakeNameStore) pnForLID(_ context.Context, lid types.JID) (types.JID, error) {
	return f.pnMap[lid], nil
}

func jid(s string) types.JID {
	j, err := types.ParseJID(s)
	if err != nil {
		panic(err)
	}
	return j
}

func TestResolveNameOrder(t *testing.T) {
	pn := jid("919876543210@s.whatsapp.net")
	a := New(filepath.Join(t.TempDir(), "whatsapp.db"))
	a.names = fakeNameStore{contacts: map[types.JID]types.ContactInfo{
		pn: {FullName: "Priya Sharma", FirstName: "Priya", PushName: "priya~"},
	}}

	// Saved contact name beats the push name seen with the message.
	if got := a.resolveIdentity(pn, types.JID{}, "priya~"); got.name != "Priya Sharma" || got.phone != "+919876543210" {
		t.Errorf("saved name: got %+v, want Priya Sharma / +919876543210", got)
	}

	// No saved name -> push name (stored or hinted).
	a.names = fakeNameStore{contacts: map[types.JID]types.ContactInfo{
		pn: {PushName: "stored-push"},
	}}
	if got := a.resolveIdentity(pn, types.JID{}, ""); got.name != "stored-push" {
		t.Errorf("stored push: got %+v", got)
	}
	if got := a.resolveIdentity(pn, types.JID{}, "fresh-push"); got.name != "fresh-push" {
		t.Errorf("hinted push: got %+v", got)
	}

	// First name alone still counts as the saved name.
	a.names = fakeNameStore{contacts: map[types.JID]types.ContactInfo{
		pn: {FirstName: "Priya", PushName: "priya~"},
	}}
	if got := a.resolveIdentity(pn, types.JID{}, ""); got.name != "Priya" {
		t.Errorf("first name: got %+v", got)
	}

	// Nothing known -> +number.
	a.names = fakeNameStore{}
	if got := a.resolveIdentity(pn, types.JID{}, ""); got.name != "+919876543210" || got.phone != "+919876543210" {
		t.Errorf("number fallback: got %+v", got)
	}
}

func TestResolveLIDToPhone(t *testing.T) {
	lid := jid("123456789012345@lid")
	pn := jid("919876543210@s.whatsapp.net")
	a := New(filepath.Join(t.TempDir(), "whatsapp.db"))
	a.names = fakeNameStore{
		contacts: map[types.JID]types.ContactInfo{
			pn: {FullName: "Priya Sharma"},
		},
		pnMap: map[types.JID]types.JID{lid: pn},
	}

	// LID resolves through Store.LIDs; saved name is keyed by phone.
	if got := a.resolveIdentity(lid, types.JID{}, ""); got.name != "Priya Sharma" || got.phone != "+919876543210" {
		t.Errorf("lid via store: got %+v", got)
	}

	// Alternate address alone (SenderAlt) also gives the number,
	// even with no LID store mapping.
	a2 := New(filepath.Join(t.TempDir(), "whatsapp.db"))
	a2.names = fakeNameStore{}
	if got := a2.resolveIdentity(lid, pn, "priya~"); got.name != "priya~" || got.phone != "+919876543210" {
		t.Errorf("lid via alt: got %+v", got)
	}

	// Unresolved LID: no fake "+number", and no bare ID either.
	if got := a2.resolveIdentity(lid, types.JID{}, ""); got.name != noPersonName || got.phone != "" {
		t.Errorf("unresolved lid: got %+v", got)
	}
}

func histMsg(id, participant string, fromMe bool, ts int64, text, push string) *waHistorySync.HistorySyncMsg {
	return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
		Key: &waCommon.MessageKey{
			ID: proto.String(id), FromMe: proto.Bool(fromMe),
			Participant: proto.String(participant),
		},
		Message:          &waE2E.Message{Conversation: proto.String(text)},
		MessageTimestamp: proto.Uint64(uint64(ts)),
		PushName:         proto.String(push),
	}}
}

func TestAbsorbHistoryPersistSortDedupe(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	a := New(filepath.Join(dir, "whatsapp.db"))
	a.cache = st
	a.paired = true
	a.selfJID = jid("910000000000@s.whatsapp.net")
	a.selfName = "linked: +910000000000"
	dm := jid("919876543210@s.whatsapp.net")
	participant := jid("918888888888@s.whatsapp.net")
	a.names = fakeNameStore{contacts: map[types.JID]types.ContactInfo{
		dm:          {FullName: "Priya Sharma", PushName: "priya~"},
		participant: {FullName: "Ravi Kumar", PushName: "ravi~"},
	}}

	const t0 = int64(1700000000)
	evt := &events.HistorySync{Data: &waHistorySync.HistorySync{
		Conversations: []*waHistorySync.Conversation{
			{
				ID: proto.String(dm.String()), DisplayName: proto.String("priya~"),
				UnreadCount: proto.Uint32(2),
				Messages: []*waHistorySync.HistorySyncMsg{
					histMsg("M2", "", false, t0+3600, "second", "priya~"),
					histMsg("M1", "", false, t0, "first needle", "priya~"),
					histMsg("M3", "", true, t0+7200, "mine", ""),
				},
			},
			{
				ID: proto.String("120363000000000000@g.us"), Name: proto.String("Family"),
				Messages: []*waHistorySync.HistorySyncMsg{
					histMsg("G1", participant.String(), false, t0+1800, "group hello", "ravi~"),
				},
			},
		},
	}}
	a.absorbHistory(evt)
	a.absorbHistory(evt) // re-delivered chunk must dedupe, not double

	chats, err := a.Chats()
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 2 {
		t.Fatalf("chats = %+v, want 2", chats)
	}
	// Sorted by last activity: DM (t0+2h) before group (t0+30m),
	// with real timestamps, not sync time.
	if chats[0].Name != "Priya Sharma" || chats[0].Phone != "+919876543210" {
		t.Errorf("dm chat = %+v, want saved name + phone", chats[0])
	}
	if !chats[0].UpdatedAt.Equal(time.Unix(t0+7200, 0).UTC()) {
		t.Errorf("dm UpdatedAt = %v, want last message time", chats[0].UpdatedAt)
	}
	if chats[0].LastMessage == nil || chats[0].LastMessage.Text != "mine" || !chats[0].LastMessage.Out {
		t.Errorf("dm LastMessage = %+v", chats[0].LastMessage)
	}
	if chats[0].UnreadCount != 2 {
		t.Errorf("dm unread = %d, want 2", chats[0].UnreadCount)
	}
	if chats[1].Name != "Family" || !chats[1].IsGroup {
		t.Errorf("group chat = %+v", chats[1])
	}
	if chats[1].LastMessage == nil || chats[1].LastMessage.Sender.DisplayName != "Ravi Kumar" ||
		chats[1].LastMessage.Sender.Handle != "+918888888888" {
		t.Errorf("group sender = %+v, want saved name + number", chats[1].LastMessage)
	}

	msgs, err := a.Messages("wa-" + dm.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 3 || msgs[0].Text != "first needle" || msgs[1].Text != "second" || msgs[2].Text != "mine" {
		t.Fatalf("dm messages = %+v, want 3 deduped oldest-first", msgs)
	}
	if msgs[0].Sender.DisplayName != "Priya Sharma" || msgs[0].Sender.Handle != "+919876543210" {
		t.Errorf("dm sender = %+v", msgs[0].Sender)
	}

	// Search reaches persisted history.
	found, err := a.Search("needle")
	if err != nil || len(found) != 1 {
		t.Errorf("search = %+v err=%v", found, err)
	}

	// Restart: a fresh adapter over the same cache reloads chats and
	// reads messages back from SQLite (nothing in memory).
	b := New(filepath.Join(dir, "whatsapp.db"))
	b.cache = st
	b.paired = true
	b.loadCached()
	bChats, err := b.Chats()
	if err != nil || len(bChats) != 2 || bChats[0].Name != "Priya Sharma" || bChats[0].Phone != "+919876543210" {
		t.Fatalf("after restart chats = %+v err=%v", bChats, err)
	}
	bMsgs, err := b.Messages("wa-" + dm.String())
	if err != nil || len(bMsgs) != 3 {
		t.Fatalf("after restart messages = %+v err=%v", bMsgs, err)
	}
}

func TestLiveMessageNameAndChatMerge(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := New(filepath.Join(dir, "whatsapp.db"))
	a.cache = st
	a.paired = true
	lid := jid("123456789012345@lid")
	pn := jid("919876543210@s.whatsapp.net")
	a.names = fakeNameStore{contacts: map[types.JID]types.ContactInfo{
		pn: {FullName: "Priya Sharma"},
	}}

	// Live DM addressed by LID with the phone as SenderAlt.
	a.onEvent(&events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: lid, Sender: lid, SenderAlt: pn},
			ID:            "LIVE1",
			PushName:      "priya~",
			Timestamp:     time.Unix(1700000000, 0),
		},
		Message: &waE2E.Message{Conversation: proto.String("hi there")},
	})
	chats, _ := a.Chats()
	if len(chats) != 1 || chats[0].Name != "Priya Sharma" || chats[0].Phone != "+919876543210" {
		t.Fatalf("live lid chat = %+v", chats)
	}
	select {
	case msg := <-a.Updates():
		if msg.Sender.DisplayName != "Priya Sharma" || msg.Sender.Handle != "+919876543210" {
			t.Errorf("live update sender = %+v", msg.Sender)
		}
	default:
		t.Fatal("live message was not relayed on Updates()")
	}
	msgs, _ := a.Messages(chats[0].ID)
	if len(msgs) != 1 || msgs[0].Text != "hi there" {
		t.Fatalf("live messages persisted = %+v", msgs)
	}
}

func TestRequestFullHistorySyncProps(t *testing.T) {
	props := store.DeviceProps
	cfg0 := props.HistorySyncConfig
	oldRequire, oldDays, oldSize := props.RequireFullSync, cfg0.FullSyncDaysLimit, cfg0.FullSyncSizeMbLimit
	oldRecent, oldInitial := cfg0.RecentSyncDaysLimit, cfg0.InitialSyncMaxMessagesPerChat
	oldOnDemand, oldComplete := cfg0.OnDemandReady, cfg0.CompleteOnDemandReady
	defer func() {
		props.RequireFullSync = oldRequire
		cfg0.FullSyncDaysLimit, cfg0.FullSyncSizeMbLimit = oldDays, oldSize
		cfg0.RecentSyncDaysLimit, cfg0.InitialSyncMaxMessagesPerChat = oldRecent, oldInitial
		cfg0.OnDemandReady, cfg0.CompleteOnDemandReady = oldOnDemand, oldComplete
	}()
	// Start from whatsmeow defaults.
	no := false
	props.RequireFullSync = &no
	props.HistorySyncConfig.OnDemandReady = nil

	requestFullHistorySync()
	if props.RequireFullSync == nil || !*props.RequireFullSync {
		t.Error("RequireFullSync not set")
	}
	cfg := props.HistorySyncConfig
	if cfg.FullSyncDaysLimit != nil || cfg.FullSyncSizeMbLimit != nil ||
		cfg.InitialSyncMaxMessagesPerChat != nil {
		t.Error("full-sync caps not cleared")
	}
	if cfg.OnDemandReady == nil || !*cfg.OnDemandReady ||
		cfg.CompleteOnDemandReady == nil || !*cfg.CompleteOnDemandReady {
		t.Error("on-demand readiness not signalled")
	}
}

func TestSortChatsByActivity(t *testing.T) {
	now := time.Unix(1700000000, 0)
	chats := []core.Chat{
		{Name: "Bravo", UpdatedAt: now.Add(-time.Hour)},
		{Name: "Alpha", UpdatedAt: now},
		{Name: "Charlie"}, // no activity: last, name tiebreak
		{Name: "Delta", UpdatedAt: now.Add(-2 * time.Hour),
			LastMessage: &core.Message{Timestamp: now.Add(time.Hour)}},
	}
	sortChats(chats)
	want := []string{"Delta", "Alpha", "Bravo", "Charlie"}
	for i, name := range want {
		if chats[i].Name != name {
			t.Fatalf("order = %v, want %v", chats, want)
		}
	}
}

// WhatsApp's own numbers for groups and hidden people mean nothing to anyone.
func TestNoInternalNumberIsEverAName(t *testing.T) {
	st, err := storage.Open(filepath.Join(t.TempDir(), "z.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	group, hidden := jid("120363000000000001@g.us"), jid("200000000000001@lid")
	old := core.Chat{ID: chatIDPrefix + "120363000000000002@g.us", Platform: core.PlatformWhatsApp, IsGroup: true, Name: "group-120363000000000002", UpdatedAt: time.Now()}
	if err := st.SaveChats([]core.Chat{old}); err != nil {
		t.Fatal(err)
	}
	a := New(filepath.Join(t.TempDir(), "whatsapp.db"))
	a.cache, a.names = st, fakeNameStore{}
	if n := a.resolveIdentity(group, types.JID{}, "").name; n != noGroupName || !isWeakName(n, "") {
		t.Errorf("group: %q", n)
	}
	if n := a.resolveIdentity(hidden, types.JID{}, "").name; n != noPersonName || !isWeakName(n, "") {
		t.Errorf("person: %q", n)
	}
	a.loadCached()
	if c := a.chats[old.ID]; c.Name != noGroupName || !isGroupPlaceholder(c.Name) {
		t.Errorf("stored by an older version: %+v", c)
	}
}

func TestEveryKindOfPollShowsItsAnswers(t *testing.T) {
	p := &waE2E.PollCreationMessage{Name: proto.String("Where?"), Options: []*waE2E.PollCreationMessage_Option{{OptionName: proto.String("Beach")}, {OptionName: proto.String("Hills")}}}
	for i, m := range []*waE2E.Message{{PollCreationMessage: p}, {PollCreationMessageV2: p}, {PollCreationMessageV3: p}, {PollCreationMessageV5: p}, {PollCreationMessageV6: p}} {
		if s, _ := extractContent(m); s != "Poll: Where?\n  - Beach\n  - Hills" {
			t.Errorf("%d: %q", i, s)
		}
	}
}
