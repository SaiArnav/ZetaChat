package demo

import (
	"fmt"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func (a *Adapter) fill() {
	now := a.now()
	at := func(h, m int) time.Time { // the latest such time that is not in the future
		t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		if t.After(now) {
			t = t.AddDate(0, 0, -1)
		}
		return t
	}
	ago := func(days, h, m int) time.Time { return at(h, m).AddDate(0, 0, -days) }
	chat := func(p core.Platform, id, name string, group bool, unread int, ms ...core.Message) {
		if p != a.plat {
			return
		}
		c := core.Chat{ID: id, Platform: p, Name: name, IsGroup: group, UnreadCount: unread}
		for i := range ms {
			m := &ms[i]
			m.ID, m.ChatID, m.Platform = fmt.Sprintf("%s-%d", id, i+1), id, p
			if m.Sender.DisplayName == "" && !m.Out {
				m.Sender = core.User{ID: name, DisplayName: name}
			}
			if m.Out {
				m.Sender = core.User{ID: "me", DisplayName: Self}
			}
		}
		if n := len(ms); n > 0 {
			last := ms[n-1]
			c.LastMessage, c.UpdatedAt = &last, last.Timestamp
		}
		a.chats[id], a.msgs[id] = c, ms
	}
	from := func(who, text string, t time.Time) core.Message {
		return core.Message{Text: text, Timestamp: t, Sender: core.User{ID: who, DisplayName: who}}
	}
	me := func(text string, t time.Time, s core.MessageStatus) core.Message {
		return core.Message{Text: text, Timestamp: t, Out: true, Status: s}
	}
	file := func(m core.Message, att core.Attachment) core.Message {
		m.Attachments = []core.Attachment{att}
		return m
	}
	tg, wa, lo := core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal

	trek := []core.Message{
		from("Mina", "Route is up: www.example.org/ridge-loop", at(18, 51)),
		from("Mina", "12 km, mostly shade", at(18, 51)),
		me("I can bring the stove and coffee", at(18, 58), core.StatusRead),
		file(from("Tomas", "", at(19, 20)), core.Attachment{Kind: core.KindPhoto, FileName: "ridge.jpg", Width: 4032, Height: 3024, SizeBytes: 2_400_000}),
		from("Tomas", "Then I am bringing cake", at(19, 39)),
		from("Mina", "@Nila can you book the train seats?", at(19, 41)),
		from("Tomas", "train leaves 7:40", at(19, 42)),
	}
	trek[0].Reactions = []core.Reaction{{Emoji: "♥", Count: 3}}
	trek[4].ReplyTo = &core.Quote{ID: "trek-3", Sender: Self, Text: "I can bring the stove and coffee"}
	trek[5].MentionsMe = true
	trek[5].Mentions = []core.Mention{{ID: "me", Name: Self}}
	chat(wa, "trek", "Weekend trek", true, 3, trek...)
	if a.plat == wa {
		g := core.GroupInfo{Name: "Weekend trek", Description: "Saturday, ridge loop. Meet at platform 4 at 7:20.", Total: 6}
		for i, n := range []string{Self, "Mina", "Tomas", "Asha", "Priya", "Dev"} {
			g.Members = append(g.Members, core.Member{User: core.User{ID: n, DisplayName: n}, Self: i == 0, Owner: i == 1, Admin: i == 2})
		}
		a.groups["trek"] = g
	}

	chat(tg, "asha", "Asha Raman", false, 2,
		from("Asha Raman", "Did the plumber ever call back?", at(19, 30)),
		from("Asha Raman", "Also, dinner on Thursday?", at(19, 38)))
	mum := file(me("", at(18, 55), core.StatusRead), core.Attachment{Kind: core.KindPhoto, FileName: "balcony.jpg", Width: 3000, Height: 2000, SizeBytes: 1_800_000})
	chat(wa, "mum", "Mum", false, 0, from("Mum", "How are the tomatoes?", at(18, 40)), mum)
	chat(lo, "room", "Nearby room", true, 5,
		from("Leo", "Hi all, table by the window", at(18, 2)), from("Kei", "On my way down", at(18, 5)),
		from("Leo", "Nice", at(18, 6)), from("Kei", "Which floor again?", at(18, 15)), from("Leo", "anyone got a charger?", at(18, 20)))
	chat(tg, "dev", "Dev Kapoor", false, 0, from("Dev Kapoor", "Can you look at section 2?", at(16, 50)), me("Sent you the draft", at(17, 4), core.StatusDelivered))
	chat(tg, "crit", "Design crit", true, 0,
		from("Ira", "Agenda is in the doc", at(15, 58)),
		file(from("Mina", "", at(16, 31)), core.Attachment{Kind: core.KindVoice, FileName: "voice.ogg", Seconds: 42, SizeBytes: 98_000}))
	chat(lo, "leo", "Leo", false, 0, from("Leo", "Heading out, back tonight", at(14, 40)))
	chat(wa, "priya", "Priya N", false, 0, file(from("Priya N", "", ago(1, 12, 5)), core.Attachment{Kind: core.KindFile, FileName: "lease-final.pdf", MimeType: "application/pdf", SizeBytes: 412_000}))
	chat(wa, "book", "Book club", true, 0, from("Sam", "How far is everyone?", ago(2, 10, 0)), me("chapter 9 by Friday", ago(2, 10, 12), core.StatusRead))
	chat(tg, "flat", "Flat 4B", false, 0, from("Flat 4B", "Boiler is fixed now", ago(3, 9, 30)))
	chat(tg, "sam", "Sam Ortiz", false, 0, me("Thank you!", ago(3, 8, 10), core.StatusRead))
	chat(wa, "hostel", "Hostel Lena", false, 0, from("Hostel Lena", "Two beds are free", ago(4, 20, 0)))
	chat(wa, "climb", "Climbing", true, 0, from("Mina", "Tuesday at 7?", ago(5, 18, 0)))
	chat(tg, "ben", "Uncle Ben", false, 0, file(from("Uncle Ben", "", ago(6, 11, 0)), core.Attachment{Kind: core.KindVoice, FileName: "voice.ogg", Seconds: 70, SizeBytes: 160_000}))
	for _, id := range []string{"crit", "book", "climb"} {
		if c, ok := a.chats[id]; ok {
			c.MutedUntil = core.MuteForever
			a.chats[id] = c
		}
	}
}
