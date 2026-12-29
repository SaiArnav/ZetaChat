package discord

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/SaiArnav/ZetaChat/core"
)

// known is what a message says beyond what ZetaChat keeps of it.
type known struct {
	reactions []core.Reaction
	emoji     map[string]string // a reaction as shown → as Discord wants it
	mentions  []core.Mention
}

const keepKnown = 5000

// text channels, and threads in them. Voice channels, forums (only their
// posts, which are threads) and the like are not chats.
func isChat(t discordgo.ChannelType) bool {
	return t == discordgo.ChannelTypeGuildText || t == discordgo.ChannelTypeGuildNews || isThread(t)
}

func isThread(t discordgo.ChannelType) bool {
	return t == discordgo.ChannelTypeGuildNewsThread || t == discordgo.ChannelTypeGuildPublicThread || t == discordgo.ChannelTypeGuildPrivateThread
}

func chatName(c *discordgo.Channel, server string) string {
	if isThread(c.Type) {
		return c.Name + " (" + server + ")"
	}
	return "#" + c.Name + " (" + server + ")"
}

func (a *Adapter) user(u *discordgo.User, nick string) core.User {
	if u == nil {
		return core.User{Platform: a.plat, DisplayName: "Discord"}
	}
	name := nick
	if name == "" {
		name = u.DisplayName()
	}
	return core.User{ID: u.ID, Platform: a.plat, DisplayName: name, Handle: u.Username}
}

// nick is what someone is called in a server.
func nick(s *discordgo.Session, guild string, m *discordgo.Message) string {
	if m.Member != nil {
		return m.Member.Nick
	}
	if m.Author != nil && guild != "" && s != nil {
		if mem, err := s.State.Member(guild, m.Author.ID); err == nil {
			return mem.Nick
		}
	}
	return ""
}

func (a *Adapter) selfID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.self == nil {
		return ""
	}
	return a.self.ID
}

// message translates one of Discord's messages.
func (a *Adapter) message(s *discordgo.Session, m *discordgo.Message) core.Message {
	guild := m.GuildID
	if guild == "" && s != nil {
		if c, err := s.State.Channel(m.ChannelID); err == nil {
			guild = c.GuildID
		}
	}
	me := a.selfID()
	out := core.Message{
		ID: m.ID, Platform: a.plat, ChatID: m.ChannelID, Sender: a.user(m.Author, nick(s, guild, m)),
		Timestamp: m.Timestamp, Out: m.Author != nil && m.Author.ID == me, Status: core.StatusSent,
		Edited: m.EditedTimestamp != nil, MentionsMe: m.MentionEveryone,
	}
	body := m
	if len(m.MessageSnapshots) > 0 && m.MessageSnapshots[0].Message != nil {
		body, out.Forwarded = m.MessageSnapshots[0].Message, true
	}
	k := &known{reactions: []core.Reaction{}, emoji: map[string]string{}}
	for _, u := range m.Mentions {
		n := ""
		if s != nil {
			if mem, err := s.State.Member(guild, u.ID); err == nil {
				n = mem.Nick
			}
		}
		k.mentions = append(k.mentions, core.Mention{ID: u.ID, Name: a.user(u, n).DisplayName})
		out.MentionsMe = out.MentionsMe || u.ID == me
	}
	out.Mentions = k.mentions
	out.Text = a.words(s, guild, body, k.mentions)
	for _, f := range body.Attachments {
		out.Attachments = append(out.Attachments, attachment(f))
	}
	for _, st := range body.StickerItems {
		if st.FormatType == discordgo.StickerFormatTypeLottie {
			out.Text = strings.TrimSpace(out.Text + "\nSticker: " + st.Name) // not a picture
			continue
		}
		ext := "png"
		if st.FormatType == discordgo.StickerFormatTypeGIF {
			ext = "gif"
		}
		out.Attachments = append(out.Attachments, core.Attachment{ID: st.ID, Kind: core.KindSticker, FileName: st.Name + "." + ext, MimeType: "image/" + ext, Ref: "sticker"})
	}
	if q := m.ReferencedMessage; q != nil && !out.Forwarded {
		out.ReplyTo = &core.Quote{ID: q.ID, Sender: a.user(q.Author, nick(s, guild, q)).DisplayName, Text: a.words(s, guild, q, nil)}
	} else if r := m.MessageReference; r != nil && !out.Forwarded && m.Type == discordgo.MessageTypeReply {
		out.ReplyTo = &core.Quote{ID: r.MessageID}
	}
	if out.Text == "" && len(out.Attachments) == 0 {
		out.Text = "(something that only Discord's own app can show)"
		if !out.Out && !a.may(flagContent) {
			out.Text = "(hidden: Message Content is off for this bot)"
		}
	}
	for _, r := range m.Reactions {
		if r.Emoji != nil && r.Count > 0 {
			name := k.shown(r.Emoji)
			k.reactions = append(k.reactions, core.Reaction{Emoji: name, Count: r.Count, Mine: r.Me})
		}
	}
	out.Reactions = slices.Clone(k.reactions)
	a.mu.Lock()
	if len(a.known) >= keepKnown {
		a.known = map[string]*known{}
	}
	a.known[m.ID] = k
	if m.Author != nil && m.WebhookID == "" {
		a.people[m.Author.ID] = m.Author
	}
	a.mu.Unlock()
	return out
}

func (k *known) shown(e *discordgo.Emoji) string {
	name := e.Name
	if e.ID != "" {
		name = ":" + e.Name + ":"
	}
	k.emoji[name] = e.APIName()
	return name
}

func attachment(f *discordgo.MessageAttachment) core.Attachment {
	k := core.KindFile
	mime, _, _ := strings.Cut(f.ContentType, ";")
	switch {
	case f.Waveform != "":
		k = core.KindVoice
	case strings.HasPrefix(mime, "image/") && mime != "image/svg+xml":
		k = core.KindPhoto
	case strings.HasPrefix(mime, "video/"):
		k = core.KindVideo
	case strings.HasPrefix(mime, "audio/"):
		k = core.KindAudio
	}
	return core.Attachment{ID: f.ID, FileName: f.Filename, MimeType: mime, SizeBytes: int64(f.Size), Kind: k,
		Width: f.Width, Height: f.Height, Seconds: int(f.DurationSecs + 0.5), Ref: "file"}
}

var (
	tagRE = regexp.MustCompile(`<(@!?|@&|#)(\d+)>|<a?(:\w+:)\d+>|<t:(-?\d+)(?::[tTdDfFR])?>`)
	// what happened, for messages without words
	happened = map[discordgo.MessageType]string{
		discordgo.MessageTypeRecipientAdd:                          "was added",
		discordgo.MessageTypeRecipientRemove:                       "left",
		discordgo.MessageTypeCall:                                  "called",
		discordgo.MessageTypeChannelPinnedMessage:                  "pinned a message",
		discordgo.MessageTypeGuildMemberJoin:                       "joined the server",
		discordgo.MessageTypeUserPremiumGuildSubscription:          "boosted the server",
		discordgo.MessageTypeUserPremiumGuildSubscriptionTierOne:   "boosted the server",
		discordgo.MessageTypeUserPremiumGuildSubscriptionTierTwo:   "boosted the server",
		discordgo.MessageTypeUserPremiumGuildSubscriptionTierThree: "boosted the server",
		discordgo.MessageTypeThreadStarterMessage:                  "started this thread",
	}
)

// words is a message as text, with names in place of Discord's numbers.
func (a *Adapter) words(s *discordgo.Session, guild string, m *discordgo.Message, names []core.Mention) string {
	switch m.Type {
	case discordgo.MessageTypeThreadCreated:
		return "started a thread: " + m.Content
	case discordgo.MessageTypeChannelNameChange:
		return "changed the name to " + m.Content
	}
	if what := happened[m.Type]; what != "" {
		return what
	}
	text := tagRE.ReplaceAllStringFunc(m.Content, func(tag string) string {
		p := tagRE.FindStringSubmatch(tag)
		switch {
		case p[3] != "":
			return p[3]
		case p[4] != "":
			n, err := strconv.ParseInt(p[4], 10, 64)
			if err != nil {
				return tag
			}
			return time.Unix(n, 0).Local().Format("2 Jan 2006 15:04")
		case p[1] == "#":
			if s != nil {
				if c, err := s.State.Channel(p[2]); err == nil {
					return "#" + c.Name
				}
			}
			return "#channel"
		case p[1] == "@&":
			if s != nil {
				if r, err := s.State.Role(guild, p[2]); err == nil {
					return "@" + r.Name
				}
			}
			return "@role"
		}
		for _, n := range names {
			if n.ID == p[2] {
				return "@" + n.Name
			}
		}
		for _, u := range m.Mentions {
			if u.ID == p[2] {
				return "@" + a.user(u, "").DisplayName
			}
		}
		return "@someone"
	})
	if p := m.Poll; p != nil {
		text = strings.TrimSpace(text + "\nPoll: " + p.Question.Text)
		for _, o := range p.Answers {
			if o.Media != nil {
				text += "\n- " + o.Media.Text
			}
		}
	}
	if text == "" { // links bring boxes of their own, which repeat the page
		for _, e := range m.Embeds {
			for _, part := range []string{e.Title, e.Description, e.URL} {
				if part != "" {
					text += part + "\n"
				}
			}
			for _, f := range e.Fields {
				text += f.Name + ": " + f.Value + "\n"
			}
		}
	}
	return strings.TrimSpace(text)
}

// outgoing puts Discord's numbers back in place of the names.
func outgoing(text string, names []core.Mention) string {
	names = slices.Clone(names)
	slices.SortFunc(names, func(x, y core.Mention) int { return len(y.Name) - len(x.Name) }) // "@Ann Lee" before "@Ann"
	for _, n := range names {
		if n.Name != "" {
			text = strings.ReplaceAll(text, "@"+n.Name, "<@"+n.ID+">")
		}
	}
	return text
}

// Chats lists every channel that the bot can see, and the direct messages it
// knows about.
func (a *Adapter) Chats() ([]core.Chat, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	stored := a.stored()
	type row struct {
		c      discordgo.Channel
		server string
		quiet  bool
	}
	var rows []row
	s.State.RLock()
	for _, g := range s.State.Guilds {
		for _, c := range slices.Concat(g.Channels, g.Threads) {
			if isChat(c.Type) {
				rows = append(rows, row{*c, g.Name, g.DefaultMessageNotifications == 1}) // 1: only mentions
			}
		}
	}
	s.State.RUnlock()
	var out []core.Chat
	seen := map[string]bool{}
	for _, r := range rows {
		see, write := a.rights(s, &r.c)
		if !see || seen[r.c.ID] {
			continue
		}
		seen[r.c.ID] = true
		c := core.Chat{ID: r.c.ID, Platform: a.plat, Name: chatName(&r.c, r.server), IsGroup: true, ReadOnly: !write, UpdatedAt: sentAt(r.c.LastMessageID)}
		if r.quiet && stored[c.ID].ID == "" {
			c.MutedUntil = core.MuteForever // the server's own choice; mentions still notify
		}
		out = append(out, a.remembered(c, stored))
	}
	a.mu.Lock()
	for id, u := range a.direct {
		seen[id] = true
		c := core.Chat{ID: id, Platform: a.plat, Name: u.DisplayName()}
		a.mu.Unlock()
		out = append(out, a.remembered(c, stored))
		a.mu.Lock()
	}
	a.mu.Unlock()
	for id, c := range stored {
		if !c.IsGroup && !seen[id] {
			out = append(out, a.remembered(core.Chat{ID: id, Platform: a.plat, Name: c.Name}, stored))
		}
	}
	return out, nil
}

func (a *Adapter) stored() map[string]core.Chat {
	out := map[string]core.Chat{}
	if a.memory != nil {
		cs, _ := a.memory.CachedChatsFor(a.plat)
		for _, c := range cs {
			out[c.ID] = c
		}
	}
	return out
}

// remembered adds what only ZetaChat knows about a chat.
func (a *Adapter) remembered(c core.Chat, stored map[string]core.Chat) core.Chat {
	a.mu.Lock()
	defer a.mu.Unlock()
	if old, ok := stored[c.ID]; ok {
		c.Pinned, c.Archived, c.MutedUntil, c.MarkedUnread = old.Pinned, old.Archived, old.MutedUntil, old.MarkedUnread
		if !a.greeted[c.ID] {
			a.unread[c.ID] += old.UnreadCount
			// Written while ZetaChat was closed: Discord does not say how many.
			if a.last[c.ID] == nil && a.unread[c.ID] == 0 && !old.UpdatedAt.IsZero() && c.UpdatedAt.Unix() > old.UpdatedAt.Unix() {
				c.MarkedUnread = true
			}
		}
		if old.UpdatedAt.After(c.UpdatedAt) {
			c.UpdatedAt = old.UpdatedAt
		}
	}
	a.greeted[c.ID] = true
	c.UnreadCount = a.unread[c.ID]
	if m := a.last[c.ID]; m != nil {
		c.LastMessage = m
		if m.Timestamp.After(c.UpdatedAt) {
			c.UpdatedAt = m.Timestamp
		}
	}
	return c
}

// Chat is one chat as it is now.
func (a *Adapter) Chat(id string) (core.Chat, bool) {
	s, err := a.session()
	if err != nil {
		return core.Chat{}, false
	}
	a.mu.Lock()
	u := a.direct[id]
	a.mu.Unlock()
	if u != nil {
		return a.remembered(core.Chat{ID: id, Platform: a.plat, Name: u.DisplayName()}, a.stored()), true
	}
	c, g, ok := place(s, id)
	if !ok || !isChat(c.Type) {
		return core.Chat{}, false
	}
	_, write := a.rights(s, &c)
	out, stored := core.Chat{ID: id, Platform: a.plat, Name: chatName(&c, g.Name), IsGroup: true, ReadOnly: !write}, a.stored()
	if g.DefaultMessageNotifications == 1 && stored[id].ID == "" {
		out.MutedUntil = core.MuteForever
	}
	return a.remembered(out, stored), true
}

// place copies a channel and what matters of its server, because the library
// changes its own while messages come in.
func place(s *discordgo.Session, id string) (c discordgo.Channel, g discordgo.Guild, ok bool) {
	ch, err := s.State.Channel(id)
	if err != nil {
		return c, g, false
	}
	gu, err := s.State.Guild(ch.GuildID)
	if err != nil {
		return c, g, false
	}
	s.State.RLock()
	defer s.State.RUnlock()
	return *ch, *gu, true
}

func sentAt(id string) time.Time {
	t, err := discordgo.SnowflakeTimestamp(id)
	if err != nil {
		return time.Time{}
	}
	return t
}

// rights says whether the bot may see a channel and write in it. When it
// cannot tell, it says yes, and Discord decides.
func (a *Adapter) rights(s *discordgo.Session, c *discordgo.Channel) (see, write bool) {
	of, send := c.ID, int64(discordgo.PermissionSendMessages)
	if isThread(c.Type) {
		of, send = c.ParentID, discordgo.PermissionSendMessagesInThreads
	}
	p, err := s.State.UserChannelPermissions(a.selfID(), of)
	if err != nil {
		return true, true
	}
	all := p&discordgo.PermissionAdministrator != 0
	return all || p&discordgo.PermissionViewChannel != 0, all || p&send != 0
}

// Folders are the servers.
func (a *Adapter) serverFolders(s *discordgo.Session) (out []core.Folder) {
	s.State.RLock()
	defer s.State.RUnlock()
	for _, g := range s.State.Guilds {
		f := core.Folder{Name: g.Name}
		for _, c := range slices.Concat(g.Channels, g.Threads) {
			if isChat(c.Type) {
				f.Chats = append(f.Chats, c.ID)
			}
		}
		if g.Name != "" && len(f.Chats) > 0 {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(x, y core.Folder) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return out
}
