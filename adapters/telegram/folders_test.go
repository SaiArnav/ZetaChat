package telegram

import (
	"context"
	"slices"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestTelegramFolders(t *testing.T) {
	text := func(s string) tg.TextWithEntities { return tg.TextWithEntities{Text: s} }
	f := &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		if _, ok := req.(*tg.MessagesGetDialogFiltersRequest); !ok {
			return nil, nil
		}
		return &tg.MessagesDialogFilters{Filters: []tg.DialogFilterClass{
			&tg.DialogFilterDefault{},
			&tg.DialogFilter{Title: text("Work"), Groups: true, Contacts: true, ExcludeMuted: true,
				IncludePeers: []tg.InputPeerClass{&tg.InputPeerUser{UserID: 3}},
				ExcludePeers: []tg.InputPeerClass{&tg.InputPeerChannel{ChannelID: 5}}},
			&tg.DialogFilter{Title: text("News"), Broadcasts: true, ExcludeRead: true},
			&tg.DialogFilterChatlist{Title: text("Shared"), IncludePeers: []tg.InputPeerClass{&tg.InputPeerChat{ChatID: 4}, &tg.InputPeerSelf{}}},
		}}, nil
	}}
	a := online(t, f)
	a.refreshPeers([]tg.UserClass{&tg.User{ID: 2, Contact: true}, &tg.User{ID: 3}, &tg.User{ID: 8, Bot: true}},
		[]tg.ChatClass{&tg.Chat{ID: 4}, &tg.Channel{ID: 5, Megagroup: true}, &tg.Channel{ID: 6, Broadcast: true}, &tg.Channel{ID: 7, Megagroup: true}})
	for _, id := range []string{"u2", "u3", "u8", "g4", "s5", "s6", "s7"} {
		a.chats[id] = core.Chat{ID: id}
	}
	got, err := a.Folders(context.Background())
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	for i, want := range []core.Folder{
		{Name: "Work", Chats: []string{"u3"}, Kind: []string{"g4", "s7", "u2"}, NoMuted: true},
		{Name: "News", Kind: []string{"s6"}, NoRead: true},
		{Name: "Shared", Chats: []string{"g4", "u1"}},
	} {
		g := got[i]
		slices.Sort(g.Kind)
		if g.Name != want.Name || !slices.Equal(g.Chats, want.Chats) || !slices.Equal(g.Kind, want.Kind) ||
			g.NoRead != want.NoRead || g.NoMuted != want.NoMuted || g.NoArchived {
			t.Errorf("\n got %+v\nwant %+v", g, want)
		}
	}
}
