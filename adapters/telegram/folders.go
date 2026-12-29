package telegram

import (
	"context"

	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

// Folders returns the chat folders made in a Telegram app. It fits the chats
// that Chats has read.
func (a *Adapter) Folders(ctx context.Context) ([]core.Folder, error) {
	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	res, err := raw.MessagesGetDialogFilters(ctx)
	if err != nil {
		return nil, plain(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []core.Folder
	for _, cls := range res.Filters {
		switch f := cls.(type) {
		case *tg.DialogFilter:
			never := map[string]bool{}
			for _, id := range a.peerIDs(f.ExcludePeers) {
				never[id] = true
			}
			g := core.Folder{Name: f.Title.Text, Chats: a.peerIDs(f.PinnedPeers, f.IncludePeers),
				NoRead: f.ExcludeRead, NoMuted: f.ExcludeMuted, NoArchived: f.ExcludeArchived}
			for id := range a.chats {
				if !never[id] && a.peers[id].fits(f) {
					g.Kind = append(g.Kind, id)
				}
			}
			out = append(out, g)
		case *tg.DialogFilterChatlist:
			out = append(out, core.Folder{Name: f.Title.Text, Chats: a.peerIDs(f.PinnedPeers, f.IncludePeers)})
		}
	}
	return out, nil
}

// fits says whether a folder takes all chats of this kind.
func (p peerInfo) fits(f *tg.DialogFilter) bool {
	switch {
	case p.id == 0:
		return false
	case p.kind == "chat", p.kind == "channel" && !p.broadcast:
		return f.Groups
	case p.kind == "channel":
		return f.Broadcasts
	case p.bot:
		return f.Bots
	case p.contact:
		return f.Contacts
	}
	return f.NonContacts
}

func (a *Adapter) peerIDs(lists ...[]tg.InputPeerClass) (ids []string) {
	for _, l := range lists {
		for _, cls := range l {
			switch p := cls.(type) {
			case *tg.InputPeerSelf:
				if a.self != nil {
					ids = append(ids, chatIDFor(&tg.PeerUser{UserID: a.self.ID}))
				}
			case *tg.InputPeerUser:
				ids = append(ids, chatIDFor(&tg.PeerUser{UserID: p.UserID}))
			case *tg.InputPeerChat:
				ids = append(ids, chatIDFor(&tg.PeerChat{ChatID: p.ChatID}))
			case *tg.InputPeerChannel:
				ids = append(ids, chatIDFor(&tg.PeerChannel{ChannelID: p.ChannelID}))
			}
		}
	}
	return ids
}
