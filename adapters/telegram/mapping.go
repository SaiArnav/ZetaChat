package telegram

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

// entityIndex holds the user/chat/channel maps built from an API response.
type entityIndex struct {
	users    map[int64]*tg.User
	basicG   map[int64]*tg.Chat
	channels map[int64]*tg.Channel
}

func newEntityIndex() entityIndex {
	return entityIndex{
		users:    make(map[int64]*tg.User),
		basicG:   make(map[int64]*tg.Chat),
		channels: make(map[int64]*tg.Channel),
	}
}

func (e entityIndex) indexUsers(users []tg.UserClass) {
	for _, u := range users {
		if user, ok := u.(*tg.User); ok {
			e.users[user.ID] = user
		}
	}
}

func (e entityIndex) indexChats(chats []tg.ChatClass) {
	for _, c := range chats {
		switch c := c.(type) {
		case *tg.Chat:
			e.basicG[c.ID] = c
		case *tg.Channel:
			e.channels[c.ID] = c
		case *tg.ChatForbidden: // removed from the group; history stays readable
			e.basicG[c.ID] = &tg.Chat{ID: c.ID, Title: c.Title, Left: true}
		case *tg.ChannelForbidden:
			e.channels[c.ID] = &tg.Channel{ID: c.ID, Title: c.Title, AccessHash: c.AccessHash, Broadcast: c.Broadcast, Left: true}
		}
	}
}

// buildIndex updates the adapter's shared name index from raw entity lists.
func (a *Adapter) buildIndex(users []tg.UserClass, chats []tg.ChatClass) {
	idx := newEntityIndex()
	idx.indexUsers(users)
	idx.indexChats(chats)

	a.mu.Lock()
	defer a.mu.Unlock()
	for id, u := range idx.users {
		a.users[id] = userName(u)
	}
	for id, c := range idx.basicG {
		a.basicG[id] = c.Title
	}
	for id, c := range idx.channels {
		a.channels[id] = c.Title
	}
}

// userName renders a display name for a user.
func userName(u *tg.User) string {
	if u.FirstName != "" && u.LastName != "" {
		return u.FirstName + " " + u.LastName
	}
	if u.FirstName != "" {
		return u.FirstName
	}
	if u.LastName != "" {
		return u.LastName
	}
	if u.Username != "" {
		return "@" + u.Username
	}
	return fmt.Sprintf("user %d", u.ID)
}

// chatIDFor produces the stable core chatID for a peer.
func chatIDFor(p tg.PeerClass) string {
	switch p := p.(type) {
	case *tg.PeerUser:
		return "u" + fmt.Sprint(p.UserID)
	case *tg.PeerChat:
		return "g" + fmt.Sprint(p.ChatID)
	case *tg.PeerChannel:
		return "s" + fmt.Sprint(p.ChannelID)
	}
	return ""
}

// senderName resolves a peer (sender) to a display name.
func (a *Adapter) senderName(p tg.PeerClass) (core.User, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch p := p.(type) {
	case *tg.PeerUser:
		name, ok := a.users[p.UserID]
		if !ok {
			name = fmt.Sprintf("user %d", p.UserID)
		}
		return core.User{
			ID:          fmt.Sprint(p.UserID),
			Platform:    a.plat,
			DisplayName: name,
		}, true
	case *tg.PeerChat:
		return core.User{
			ID:          fmt.Sprint(p.ChatID),
			Platform:    a.plat,
			DisplayName: a.basicG[p.ChatID],
		}, true
	case *tg.PeerChannel:
		return core.User{
			ID:          fmt.Sprint(p.ChannelID),
			Platform:    a.plat,
			DisplayName: a.channels[p.ChannelID],
		}, true
	}
	return core.User{}, false
}

// sortChats orders chats by most recent activity first.
func sortChats(chats []core.Chat) {
	sort.SliceStable(chats, func(i, j int) bool {
		return chats[i].UpdatedAt.After(chats[j].UpdatedAt)
	})
}

// refreshPeers rebuilds the chatID -> peer resolver map.
func (a *Adapter) refreshPeers(users []tg.UserClass, chats []tg.ChatClass) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, cls := range users {
		u, ok := cls.(*tg.User)
		if !ok {
			continue
		}
		a.setStatusLocked(u.ID, u.Status)
		if u.Min && a.peers["u"+fmt.Sprint(u.ID)].id != 0 {
			continue // "min" users carry an access hash that cannot be used for sending
		}
		a.setPeerLocked("u"+fmt.Sprint(u.ID), peerInfo{
			kind:       "user",
			id:         u.ID,
			accessHash: u.AccessHash,
			username:   u.Username,
			photo:      userPhoto(u.Photo),
			contact:    u.Contact, bot: u.Bot,
		})
	}
	for _, cls := range chats {
		switch c := cls.(type) {
		case *tg.Chat:
			a.setPeerLocked("g"+fmt.Sprint(c.ID), peerInfo{kind: "chat", id: c.ID, title: c.Title, photo: chatPhoto(c.Photo)})
		case *tg.Channel:
			a.setPeerLocked("s"+fmt.Sprint(c.ID), peerInfo{
				kind:       "channel",
				id:         c.ID,
				accessHash: c.AccessHash,
				title:      c.Title,
				username:   c.Username,
				photo:      chatPhoto(c.Photo),
				broadcast:  c.Broadcast,
			})
		}
	}
}

// resolvePeerOrUsername resolves a core chatID or "@username" to an input peer.
func (a *Adapter) resolvePeerOrUsername(chatID string) (tg.InputPeerClass, error) {
	if strings.HasPrefix(chatID, "@") {
		ctx, cancel := a.short()
		defer cancel()
		return a.resolveUsername(ctx, chatID)
	}
	return a.resolvePeer(chatID)
}

// Search searches all chats and returns matching messages.
func (a *Adapter) Search(query string) ([]core.Message, error) {
	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.short()
	defer cancel()
	res, err := raw.MessagesSearchGlobal(ctx, &tg.MessagesSearchGlobalRequest{
		Filter:     &tg.InputMessagesFilterEmpty{},
		OffsetPeer: &tg.InputPeerEmpty{},
		Q:          query,
		Limit:      50,
	})
	if err != nil {
		return nil, plain(err)
	}

	messages, users, chats := mapSearchResults(res)

	a.buildIndex(users, chats)
	a.refreshPeers(users, chats)

	out := a.mapPage(messages)
	slices.Reverse(out) // newest first
	return out, nil
}
func mapSearchResults(
	res tg.MessagesMessagesClass,
) (
	messages []tg.MessageClass,
	users []tg.UserClass,
	chats []tg.ChatClass,
) {
	switch v := res.(type) {
	case *tg.MessagesMessages:
		return v.GetMessages(), v.GetUsers(), v.GetChats()

	case *tg.MessagesMessagesSlice:
		return v.GetMessages(), v.GetUsers(), v.GetChats()

	case *tg.MessagesChannelMessages:
		return v.GetMessages(), v.GetUsers(), v.GetChats()

	case *tg.MessagesMessagesNotModified:
		return nil, nil, nil

	default:
		return nil, nil, nil
	}
}

// resolveUsername resolves a username like "username" or "@username" to an
// input peer, so `zeta send @arnav "hi"` works even for unknown chats.
func (a *Adapter) resolveUsername(ctx context.Context, username string) (tg.InputPeerClass, error) {
	uname := strings.TrimPrefix(strings.TrimSpace(username), "@")

	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	resolved, err := raw.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: uname})
	if err != nil {
		return nil, plain(err)
	}

	for _, cls := range resolved.Users {
		if u, ok := cls.(*tg.User); ok {
			a.mu.Lock()
			a.setPeerLocked("u"+fmt.Sprint(u.ID), peerInfo{
				kind:       "user",
				id:         u.ID,
				accessHash: u.AccessHash,
				username:   u.Username,
				photo:      userPhoto(u.Photo),
				contact:    u.Contact, bot: u.Bot,
			})
			a.users[u.ID] = userName(u)
			a.mu.Unlock()
			return &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}, nil
		}
	}
	for _, cls := range resolved.Chats {
		if ch, ok := cls.(*tg.Channel); ok {
			a.mu.Lock()
			a.setPeerLocked("s"+fmt.Sprint(ch.ID), peerInfo{
				kind:       "channel",
				id:         ch.ID,
				accessHash: ch.AccessHash,
				title:      ch.Title,
				username:   ch.Username,
				photo:      chatPhoto(ch.Photo),
				broadcast:  ch.Broadcast,
			})
			a.channels[ch.ID] = ch.Title
			a.mu.Unlock()
			return &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}, nil
		}
	}
	return nil, ErrChatNotFound
}
