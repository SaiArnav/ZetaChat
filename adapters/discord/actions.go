package discord

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/bwmarrin/discordgo"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

const (
	maxText  = 2000
	maxFile  = 100 << 20 // servers with the most boosts take this much; the file is held in memory
	autoMax  = 5 << 20   // pictures that are fetched without being asked for
	page     = 100       // the most messages that one request returns
	quick    = 30 * time.Second
	upload   = 15 * time.Minute
	membersN = 1000
)

func within(d time.Duration) (discordgo.RequestOption, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	return discordgo.WithContext(ctx), cancel
}

// post is discordgo.MessageSend with the field that stops doubles, which the
// library does not have.
type post struct {
	Content         string                           `json:"content,omitempty"`
	Nonce           string                           `json:"nonce,omitempty"`
	EnforceNonce    bool                             `json:"enforce_nonce,omitempty"`
	AllowedMentions discordgo.MessageAllowedMentions `json:"allowed_mentions"`
	Reference       *discordgo.MessageReference      `json:"message_reference,omitempty"`
}

func (a *Adapter) Deliver(o core.Outgoing) (core.Message, error) {
	if err := core.GateSend(o.ChatID, o.Text); err != nil {
		return core.Message{}, err
	}
	s, err := a.session()
	if err != nil {
		return core.Message{}, err
	}
	text := outgoing(o.Text, o.Mentions)
	if n := len(utf16.Encode([]rune(text))); n > maxText {
		return core.Message{}, plainErr{fmt.Sprintf("Discord takes up to %d characters in a message, and this one has %d", maxText, n), core.ErrUnsupported}
	}
	p := post{Content: text, AllowedMentions: discordgo.MessageAllowedMentions{
		Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeUsers}, RepliedUser: true}} // never @everyone by accident
	if o.ClientID != "" {
		h := sha256.Sum256([]byte(o.ClientID))
		p.Nonce, p.EnforceNonce = hex.EncodeToString(h[:12]), true // at most 25 characters
	}
	if o.ReplyTo != "" {
		must := false
		p.Reference = &discordgo.MessageReference{MessageID: o.ReplyTo, ChannelID: o.ChatID, FailIfNotExists: &must}
	}
	return a.post(s, o.ChatID, p, o)
}

func (a *Adapter) post(s *discordgo.Session, chat string, p post, o core.Outgoing) (core.Message, error) {
	where := discordgo.EndpointChannelMessages(chat)
	body, kind, limit := []byte(nil), "application/json", quick
	var err error
	if o.Attachment == "" {
		body, err = json.Marshal(p)
	} else {
		limit = upload
		var f *discordgo.File
		if f, err = file(o); err == nil {
			kind, body, err = discordgo.MultipartBodyWithJSON(p, []*discordgo.File{f})
		}
	}
	if err != nil {
		return core.Message{}, err
	}
	a.busy(chat, 1)
	defer a.busy(chat, -1)
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), progressKey{}, o.Progress), limit)
	defer cancel()
	res, err := s.RequestRaw("POST", where, kind, body, where, 0, discordgo.WithContext(ctx))
	if err != nil {
		return core.Message{}, plain(err)
	}
	var m discordgo.Message
	if err := json.Unmarshal(res, &m); err != nil {
		return core.Message{}, fmt.Errorf("Discord sent an answer that makes no sense: %w", err)
	}
	q := a.message(s, &m)
	q.ClientID = o.ClientID
	a.mu.Lock()
	a.last[chat] = &q
	a.mu.Unlock()
	return q, nil
}

func (a *Adapter) busy(chat string, by int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sending[chat] += by; a.sending[chat] <= 0 {
		delete(a.sending, chat)
	}
}

// file reads what is to be sent. Discord shows pictures as pictures by their
// name, so nothing has to be said about the kind.
func file(o core.Outgoing) (*discordgo.File, error) {
	in, err := media.Inspect(o.Attachment)
	if err != nil {
		return nil, err
	}
	if in.Size > maxFile {
		return nil, plainErr{fmt.Sprintf("Discord takes files up to %d MB", maxFile>>20), core.ErrUnsupported}
	}
	var b []byte
	if in.Mime == "image/jpeg" {
		b, _, _, err = media.CleanJPEG(o.Attachment)
	}
	if b == nil || err != nil {
		if b, err = os.ReadFile(o.Attachment); err != nil {
			return nil, err
		}
	}
	return &discordgo.File{Name: o.FileName(), ContentType: in.Mime, Reader: bytes.NewReader(b)}, nil
}

type progressKey struct{}

// counting tells how much of a request has gone out.
type counting struct{ http.RoundTripper }

func (c counting) RoundTrip(r *http.Request) (*http.Response, error) {
	if tell, _ := r.Context().Value(progressKey{}).(func(done, total int64)); tell != nil && r.Body != nil {
		r = r.Clone(r.Context())
		r.Body, r.GetBody = &counted{ReadCloser: r.Body, total: r.ContentLength, tell: tell}, nil
	}
	return c.RoundTripper.RoundTrip(r)
}

type counted struct {
	io.ReadCloser
	done, total int64
	tell        func(done, total int64)
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.ReadCloser.Read(b)
	c.done += int64(n)
	c.tell(c.done, c.total)
	return n, err
}

// history asks for one page and returns it oldest first.
func (a *Adapter) history(ctx context.Context, chat, before, around string) ([]core.Message, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, quick)
	defer cancel()
	ms, err := s.ChannelMessages(chat, page, before, "", around, discordgo.WithContext(ctx))
	if err != nil {
		return nil, plain(err)
	}
	out := make([]core.Message, 0, len(ms))
	for _, m := range slices.Backward(ms) {
		out = append(out, a.message(s, m))
	}
	return out, nil
}

func (a *Adapter) Messages(chat string) ([]core.Message, error) {
	return a.history(context.Background(), chat, "", "")
}

func (a *Adapter) Older(ctx context.Context, chat string, before core.Message) ([]core.Message, bool, error) {
	ms, err := a.history(ctx, chat, before.ID, "")
	return ms, err == nil && len(ms) < page, err
}

func (a *Adapter) Around(ctx context.Context, chat, id string) ([]core.Message, error) {
	ms, err := a.history(ctx, chat, "", id)
	if err == nil && !slices.ContainsFunc(ms, func(m core.Message) bool { return m.ID == id }) {
		return nil, core.ErrGone
	}
	return ms, err
}

// Search asks every server. Direct messages have no search for bots.
func (a *Adapter) Search(query string) ([]core.Message, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	if !a.may(flagContent) {
		return nil, plainErr{"Discord searches only for bots with Message Content switched on", core.ErrUnsupported}
	}
	var ids []string
	s.State.RLock()
	for _, g := range s.State.Guilds {
		ids = append(ids, g.ID)
	}
	s.State.RUnlock()
	var out []core.Message
	var failed error
	for _, g := range ids[:min(len(ids), 10)] {
		ms, err := a.searchServer(s, g, query)
		if err != nil {
			failed = err
			continue
		}
		out = append(out, ms...)
	}
	if len(out) > 0 {
		failed = nil
	}
	return out, failed
}

func (a *Adapter) searchServer(s *discordgo.Session, guild, query string) ([]core.Message, error) {
	where := discordgo.EndpointGuild(guild) + "/messages/search"
	opt, cancel := within(quick)
	defer cancel()
	res, err := s.RequestWithBucketID("GET", where+"?"+url.Values{"content": {query}, "limit": {"25"}}.Encode(), nil, where, opt)
	if err != nil {
		return nil, plain(err) // also "the index is not ready yet"
	}
	var found struct {
		Messages [][]*discordgo.Message `json:"messages"`
	}
	if err := json.Unmarshal(res, &found); err != nil {
		return nil, err
	}
	var out []core.Message
	for _, group := range found.Messages {
		for _, m := range group {
			c, _, ok := place(s, m.ChannelID)
			if !ok || !isChat(c.Type) {
				continue
			}
			if see, _ := a.rights(s, &c); see {
				a.mu.Lock()
				old := a.known[m.ID]
				a.mu.Unlock()
				out = append(out, a.message(s, m))
				if old != nil { // results come without reactions
					a.mu.Lock()
					a.known[m.ID] = old
					a.mu.Unlock()
				}
			}
		}
	}
	return out, nil
}

func (a *Adapter) EditMessage(chat, id, text string) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	k, err := a.know(s, chat, id)
	if err != nil {
		return err
	}
	opt, cancel := within(quick)
	defer cancel()
	_, err = s.ChannelMessageEdit(chat, id, outgoing(text, k.mentions), opt)
	return plain(err)
}

// DeleteMessage: Discord has no "only for me", so that one stays here.
func (a *Adapter) DeleteMessage(chat, id string, everyone bool) error {
	if !everyone {
		return nil
	}
	s, err := a.session()
	if err != nil {
		return err
	}
	opt, cancel := within(quick)
	defer cancel()
	if err = plain(s.ChannelMessageDelete(chat, id, opt)); errors.Is(err, core.ErrGone) {
		return nil
	}
	return err
}

func (a *Adapter) ForwardMessage(from, id, to string) (core.Message, error) {
	s, err := a.session()
	if err != nil {
		return core.Message{}, err
	}
	return a.post(s, to, post{Reference: &discordgo.MessageReference{Type: discordgo.MessageReferenceTypeForward, MessageID: id, ChannelID: from}}, core.Outgoing{})
}

// know returns what is known about a message, and reads it if it must.
func (a *Adapter) know(s *discordgo.Session, chat, id string) (known, error) {
	a.mu.Lock()
	k := a.known[id]
	a.mu.Unlock()
	if k == nil {
		opt, cancel := within(quick)
		defer cancel()
		m, err := s.ChannelMessage(chat, id, opt)
		if err != nil {
			return known{}, plain(err)
		}
		a.message(s, m)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if k = a.known[id]; k == nil {
		return known{}, core.ErrGone
	}
	c := *k
	c.reactions = slices.Clone(k.reactions)
	return c, nil
}

// React leaves the bot with one reaction, as elsewhere in ZetaChat.
func (a *Adapter) React(chat, id, emoji string) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	k, err := a.know(s, chat, id)
	if err != nil {
		return err
	}
	api := func(e string) string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if n := k.emoji[e]; n != "" {
			return n
		}
		return e
	}
	opt, cancel := within(quick)
	defer cancel()
	if emoji != "" {
		err = s.MessageReactionAdd(chat, id, api(emoji), opt)
		if bare := strings.ReplaceAll(emoji, "\ufe0f", ""); code(err) == 10014 && bare != emoji {
			err = s.MessageReactionAdd(chat, id, bare, opt) // it knows some only without the mark for colour
		}
		if err != nil {
			return plain(err)
		}
	}
	for _, r := range k.reactions {
		if r.Mine && r.Emoji != emoji {
			if err := s.MessageReactionRemove(chat, id, api(r.Emoji), "@me", opt); err != nil {
				return plain(err)
			}
		}
	}
	return nil
}

func code(err error) int {
	var rest *discordgo.RESTError
	if errors.As(err, &rest) && rest.Message != nil {
		return rest.Message.Code
	}
	return 0
}

func (a *Adapter) SendTyping(chat string, typing bool) error {
	if !typing {
		return nil // it ends by itself after ten seconds
	}
	s, err := a.session()
	if err != nil {
		return err
	}
	opt, cancel := within(quick)
	defer cancel()
	return plain(s.ChannelTyping(chat, opt))
}

// MarkChatRead only counts here: bots have no read marks.
func (a *Adapter) MarkChatRead(chat, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.unread[chat] = 0
	return nil
}

func (a *Adapter) Folders(context.Context) ([]core.Folder, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	return a.serverFolders(s), nil
}

func (a *Adapter) WatchPresence(chat string) {
	s, err := a.session()
	if err != nil || !a.may(flagPresence) {
		return
	}
	u, err := a.person(s, chat)
	if err != nil {
		return
	}
	s.State.RLock()
	on, seen := false, false
	for _, g := range s.State.Guilds {
		for _, p := range g.Presences {
			if p.User != nil && p.User.ID == u.ID {
				on, seen = on || p.Status != discordgo.StatusOffline, true
			}
		}
	}
	s.State.RUnlock()
	if seen {
		a.emit(core.Event{Kind: core.EventPresence, ChatID: chat, On: on})
	}
}

// person is whom a direct chat is with.
func (a *Adapter) person(s *discordgo.Session, chat string) (*discordgo.User, error) {
	a.mu.Lock()
	u := a.direct[chat]
	a.mu.Unlock()
	if u != nil {
		return u, nil
	}
	opt, cancel := within(quick)
	defer cancel()
	c, err := s.Channel(chat, opt)
	if err != nil {
		return nil, plain(err)
	}
	if len(c.Recipients) == 0 {
		return nil, core.ErrGone
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.direct[chat] = c.Recipients[0]
	return c.Recipients[0], nil
}

// Group describes the server that a channel is in. Discord has member lists
// only for whole servers.
func (a *Adapter) Group(chat string) (core.GroupInfo, error) {
	s, err := a.session()
	if err != nil {
		return core.GroupInfo{}, err
	}
	c, g, ok := place(s, chat)
	if !ok {
		return core.GroupInfo{}, core.ErrGone
	}
	about := "Channel in the server " + g.Name
	if c.Topic != "" {
		about = c.Topic + "\n" + about
	}
	if !a.may(flagMembers) {
		return core.GroupInfo{Name: c.Name, Description: about + ". Its member list needs the switch Server Members, on the bot's page at Discord", Total: g.MemberCount}, nil
	}
	a.mu.Lock()
	info, fresh := a.members[g.ID], time.Since(a.asked[g.ID]) < 10*time.Minute
	a.mu.Unlock()
	if !fresh {
		opt, cancel := within(quick)
		defer cancel()
		ms, err := s.GuildMembers(g.ID, "", membersN, opt)
		if err != nil {
			return core.GroupInfo{}, plain(err)
		}
		admin := map[string]bool{}
		for _, r := range g.Roles {
			admin[r.ID] = r.Permissions&discordgo.PermissionAdministrator != 0
		}
		info, me := core.GroupInfo{}, a.selfID()
		for _, m := range ms {
			if m.User != nil {
				info.Members = append(info.Members, core.Member{User: a.user(m.User, m.Nick), Self: m.User.ID == me, Owner: m.User.ID == g.OwnerID,
					Admin: slices.ContainsFunc(m.Roles, func(r string) bool { return admin[r] })})
			}
		}
		a.mu.Lock()
		for _, m := range ms {
			if m.User != nil {
				a.people[m.User.ID] = m.User
			}
		}
		a.members[g.ID], a.asked[g.ID] = info, time.Now()
		a.mu.Unlock()
		return a.server(info, c.Name, about, g.MemberCount), nil
	}
	return a.server(info, c.Name, about, g.MemberCount), nil
}

func (a *Adapter) server(info core.GroupInfo, name, about string, total int) core.GroupInfo {
	info.Name, info.Description, info.Total = name, about, max(total, len(info.Members))
	return info
}

func (a *Adapter) LeaveGroup(string) error {
	return plainErr{"A channel cannot be left alone. An admin can remove the bot from the server in Discord", core.ErrUnsupported}
}

func (a *Adapter) JoinGroup(string) error {
	return plainErr{"Bots cannot use invitations. Open the bot's own link, from the commands, and pick a server there", core.ErrUnsupported}
}

// Download asks for the message again, because links to files run out.
func (a *Adapter) Download(ctx context.Context, m core.Message, att core.Attachment, path string) error {
	if att.Ref == "sticker" {
		if att.MimeType == "image/gif" { // these live elsewhere
			return a.fetch(ctx, "https://media.discordapp.net/stickers/"+att.ID+".gif", path, autoMax)
		}
		ext := ".png"
		if att.MimeType == "application/json" { // Lottie
			ext = ".json"
		}
		return a.fetch(ctx, discordgo.EndpointCDN+"stickers/"+att.ID+ext, path, autoMax)
	}
	s, err := a.session()
	if err != nil {
		return err
	}
	dm, err := s.ChannelMessage(m.ChatID, m.ID, discordgo.WithContext(ctx))
	if err != nil {
		return plain(err)
	}
	all := dm.Attachments
	for _, snap := range dm.MessageSnapshots {
		if snap.Message != nil {
			all = append(all, snap.Message.Attachments...)
		}
	}
	for _, f := range all {
		if f.ID == att.ID {
			return a.fetch(ctx, f.URL, path, int64(f.Size)+1<<20)
		}
	}
	return plainErr{"This file is no longer in the message", core.ErrGone}
}

func (a *Adapter) fetch(ctx context.Context, link, path string, most int64) error {
	r, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return err
	}
	res, err := a.files.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: Discord cannot be reached", core.ErrOffline)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Discord did not give the file (error %d). Try again", res.StatusCode)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(media.NewCapped(f, most), res.Body)
	return errors.Join(err, f.Close())
}

// Preview: bots get no small versions, so small pictures come whole.
func (a *Adapter) Preview(ctx context.Context, m core.Message, att core.Attachment, path string) (core.PreviewKind, error) {
	if att.Kind != core.KindPhoto && att.Kind != core.KindSticker || att.SizeBytes > autoMax {
		return 0, core.ErrUnsupported
	}
	if err := a.Download(ctx, m, att, path); err != nil {
		return 0, err
	}
	return core.PreviewFile, nil
}

// Avatar: a channel shows its server's picture.
func (a *Adapter) Avatar(ctx context.Context, id, known string, big bool, path string) (string, error) {
	s, err := a.session()
	if err != nil {
		return "", err
	}
	size, hash, link := 128, "", ""
	if big {
		size = 1024
	}
	if _, g, ok := place(s, id); ok {
		hash, link = g.Icon, discordgo.EndpointGuildIcon(g.ID, g.Icon)
	} else {
		a.mu.Lock()
		u := a.people[id]
		a.mu.Unlock()
		if c, stored := a.stored()[id]; u == nil && stored && !c.IsGroup || a.isDirect(id) {
			if u, err = a.person(s, id); err != nil {
				return "", err
			}
		} else if u == nil {
			if u, err = s.User(id, discordgo.WithContext(ctx)); err != nil {
				return "", plain(err)
			}
			a.mu.Lock()
			a.people[id] = u
			a.mu.Unlock()
		}
		hash, link = u.Avatar, discordgo.EndpointUserAvatar(u.ID, u.Avatar)
	}
	if hash == "" || hash == known {
		return hash, nil
	}
	return hash, a.fetch(ctx, fmt.Sprintf("%s?size=%d", link, size), path, autoMax)
}

func (a *Adapter) isDirect(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.direct[id] != nil
}
