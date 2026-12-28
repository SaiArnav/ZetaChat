package core

import "testing"

func TestReceiptNeverRegresses(t *testing.T) {
	m := Message{ID: "7", ChatID: "c", Out: true, Status: StatusRead}
	if (Event{Kind: EventReceipt, ChatID: "c", MessageIDs: []string{"7"}, Status: StatusDelivered}).Apply(&m) {
		t.Fatal("late delivered receipt undid read")
	}
	m.Status = StatusSent
	if !(Event{Kind: EventReceipt, ChatID: "c", UpTo: "9", Status: StatusRead}).Apply(&m) || m.Status != StatusRead {
		t.Fatalf("UpTo receipt not applied: %v", m.Status)
	}
	in := Message{ID: "7", ChatID: "c", Status: StatusSent}
	if (Event{Kind: EventReceipt, ChatID: "c", UpTo: "9", Status: StatusRead}).Apply(&in) {
		t.Fatal("receipt applied to an incoming message")
	}
}

func TestReactionReplacesSameUser(t *testing.T) {
	m := Message{ID: "1", ChatID: "c"}
	react := func(user, e string) {
		(Event{Kind: EventReaction, ChatID: "c", MessageIDs: []string{"1"}, User: User{ID: user}, Emoji: e}).Apply(&m)
	}
	react("a", "👍")
	react("b", "👍")
	react("a", "❤️")
	if len(m.Reactions) != 2 {
		t.Fatalf("%+v", m.Reactions)
	}
	react("a", "")
	if len(m.Reactions) != 1 || m.Reactions[0].UserID != "b" {
		t.Fatalf("%+v", m.Reactions)
	}
}

func TestEditAfterDeleteIsIgnored(t *testing.T) {
	m := Message{ID: "1", ChatID: "c", Text: "secret"}
	(Event{Kind: EventDeleted, ChatID: "c", MessageIDs: []string{"1"}}).Apply(&m)
	(Event{Kind: EventEdited, ChatID: "c", MessageIDs: []string{"1"}, Text: "back"}).Apply(&m)
	if m.Text != "" || !m.Deleted {
		t.Fatalf("%+v", m)
	}
}

func TestPlatformAccounts(t *testing.T) {
	p := PlatformWhatsApp.WithAccount(2)
	if p != "whatsapp#2" || p.Base() != PlatformWhatsApp || p.Account() != 2 || PlatformWhatsApp.Account() != 1 {
		t.Fatal(p, p.Base(), p.Account())
	}
}

// Telegram numbers messages per channel, so "message 5 was deleted" without
// a chat refers to private chats and basic groups only.
func TestDeleteWithoutChatSparesChannels(t *testing.T) {
	ev := Event{Kind: EventDeleted, Platform: PlatformTelegram, MessageIDs: []string{"5"}}
	ch := Message{ID: "5", ChatID: "s1", Platform: PlatformTelegram, Text: "x"}
	dm := Message{ID: "5", ChatID: "u1", Platform: PlatformTelegram, Text: "x"}
	if ev.Apply(&ch) || !ev.Apply(&dm) {
		t.Fatal("wrong message deleted")
	}
}
