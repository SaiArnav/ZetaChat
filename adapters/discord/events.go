package discord

import (
	"context"
	"slices"

	"github.com/bwmarrin/discordgo"

	"github.com/SaiArnav/ZetaChat/core"
)

// listen translates what Discord reports. The functions run one after the
// other, so none of them may ask Discord anything.
func (a *Adapter) listen(ctx context.Context, s *discordgo.Session) {
	s.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
		a.mu.Lock()
		a.self = r.User
		a.mu.Unlock()
	})
	s.AddHandler(func(s *discordgo.Session, m *discordgo.MessageCreate) { a.onMessage(ctx, s, m.Message) })
	s.AddHandler(func(s *discordgo.Session, m *discordgo.MessageUpdate) {
		// Discord also reports a new picture for a link as a change.
		if m.EditedTimestamp == nil || m.Author == nil {
			return
		}
		a.mu.Lock()
		old := a.known[m.ID]
		a.mu.Unlock()
		q := a.message(s, m.Message)
		if old != nil { // this report has no reactions
			a.mu.Lock()
			old.mentions = a.known[m.ID].mentions
			a.known[m.ID] = old
			a.mu.Unlock()
		}
		a.emit(core.Event{Kind: core.EventEdited, ChatID: m.ChannelID, MessageIDs: []string{m.ID}, Text: q.Text})
	})
	s.AddHandler(func(_ *discordgo.Session, m *discordgo.MessageDelete) {
		a.emit(core.Event{Kind: core.EventDeleted, ChatID: m.ChannelID, MessageIDs: []string{m.ID}})
	})
	s.AddHandler(func(_ *discordgo.Session, m *discordgo.MessageDeleteBulk) {
		a.emit(core.Event{Kind: core.EventDeleted, ChatID: m.ChannelID, MessageIDs: m.Messages})
	})
	s.AddHandler(func(_ *discordgo.Session, r *discordgo.MessageReactionAdd) { a.onReaction(r.MessageReaction, 1) })
	s.AddHandler(func(_ *discordgo.Session, r *discordgo.MessageReactionRemove) { a.onReaction(r.MessageReaction, -1) })
	s.AddHandler(func(_ *discordgo.Session, r *discordgo.MessageReactionRemoveAll) { a.onReaction(r.MessageReaction, 0) })
	s.AddHandler(func(s *discordgo.Session, t *discordgo.TypingStart) {
		if t.UserID == a.selfID() {
			return
		}
		a.mu.Lock()
		u := a.people[t.UserID]
		a.mu.Unlock()
		name := ""
		if m, err := s.State.Member(t.GuildID, t.UserID); err == nil {
			u, name = m.User, m.Nick
		}
		if u == nil {
			u = &discordgo.User{ID: t.UserID, Username: "Someone"}
		}
		a.emit(core.Event{Kind: core.EventTyping, ChatID: t.ChannelID, User: a.user(u, name), On: true})
	})
	s.AddHandler(func(_ *discordgo.Session, p *discordgo.PresenceUpdate) {
		if p.User == nil {
			return
		}
		a.mu.Lock()
		ch := ""
		for id, u := range a.direct {
			if u.ID == p.User.ID {
				ch = id
			}
		}
		a.mu.Unlock()
		if ch != "" {
			a.emit(core.Event{Kind: core.EventPresence, ChatID: ch, On: p.Status != discordgo.StatusOffline})
		}
	})

	s.AddHandler(func(*discordgo.Session, *discordgo.GuildCreate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.GuildUpdate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.GuildRoleUpdate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.ChannelCreate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.ChannelUpdate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.ThreadCreate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.ThreadUpdate) { a.chatsChanged() })
	s.AddHandler(func(*discordgo.Session, *discordgo.ThreadListSync) { a.chatsChanged() })
	s.AddHandler(func(_ *discordgo.Session, c *discordgo.ChannelDelete) { a.gone(c.Channel) })
	s.AddHandler(func(_ *discordgo.Session, c *discordgo.ThreadDelete) { a.gone(c.Channel) })
	s.AddHandler(func(_ *discordgo.Session, g *discordgo.GuildDelete) {
		if g.Unavailable || g.BeforeDelete == nil { // Discord has trouble; the server comes back
			return
		}
		for _, c := range slices.Concat(g.BeforeDelete.Channels, g.BeforeDelete.Threads) {
			a.gone(c)
		}
	})
}

// gone marks a chat that the bot can no longer use.
func (a *Adapter) gone(c *discordgo.Channel) {
	if c == nil || !isChat(c.Type) {
		return
	}
	old, ok := a.stored()[c.ID]
	if !ok {
		return
	}
	old.Left = true
	a.emit(core.Event{Kind: core.EventChat, ChatID: c.ID, Chat: &old})
}

func (a *Adapter) onMessage(ctx context.Context, s *discordgo.Session, m *discordgo.Message) {
	if m.Author == nil {
		return
	}
	mine := m.Author.ID == a.selfID()
	if m.GuildID == "" {
		if !mine {
			a.mu.Lock()
			a.direct[m.ChannelID] = m.Author
			a.mu.Unlock()
		}
	} else if c, _, ok := place(s, m.ChannelID); !ok || !isChat(c.Type) {
		return
	} else if see, _ := a.rights(s, &c); !see {
		return
	}
	q := a.message(s, m)
	a.mu.Lock()
	if mine && a.sending[m.ChannelID] > 0 { // Deliver reports it
		a.mu.Unlock()
		return
	}
	a.last[m.ChannelID] = &q
	if !mine {
		a.unread[m.ChannelID]++
	}
	a.mu.Unlock()
	select {
	case a.updates <- q:
	case <-ctx.Done():
	}
}

// onReaction counts by itself: Discord reports one step at a time. by is 0
// when all reactions went.
func (a *Adapter) onReaction(r *discordgo.MessageReaction, by int) {
	me := a.selfID()
	a.mu.Lock()
	k := a.known[r.MessageID]
	if k == nil { // not read yet; it brings its reactions when it is
		a.mu.Unlock()
		return
	}
	if by == 0 {
		k.reactions = nil
	} else {
		k.step(r, by, me)
	}
	all := append([]core.Reaction{}, k.reactions...)
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventReaction, ChatID: r.ChannelID, MessageIDs: []string{r.MessageID}, Reactions: all})
}

func (k *known) step(r *discordgo.MessageReaction, by int, me string) {
	name := k.shown(&r.Emoji)
	i := slices.IndexFunc(k.reactions, func(x core.Reaction) bool { return x.Emoji == name })
	if i < 0 {
		if by < 0 {
			return
		}
		k.reactions, i = append(k.reactions, core.Reaction{Emoji: name}), len(k.reactions)
	}
	x := &k.reactions[i]
	x.Count += by
	if r.UserID == me {
		x.Mine = by > 0
	}
	if x.Count <= 0 {
		k.reactions = slices.Delete(k.reactions, i, i+1)
	}
}
