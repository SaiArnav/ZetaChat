package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

func userPhoto(p tg.UserProfilePhotoClass) int64 {
	if p, ok := p.(*tg.UserProfilePhoto); ok {
		return p.PhotoID
	}
	return 0
}

func chatPhoto(p tg.ChatPhotoClass) int64 {
	if p, ok := p.(*tg.ChatPhoto); ok {
		return p.PhotoID
	}
	return 0
}

// setPeerLocked keeps what is known about a chat, and tells when it has
// another photo than before.
func (a *Adapter) setPeerLocked(chatID string, p peerInfo) {
	old, ok := a.peers[chatID]
	a.peers[chatID] = p
	if ok && old.photo != p.photo {
		a.emit(core.Event{Kind: core.EventAvatar, ChatID: chatID})
		a.emit(core.Event{Kind: core.EventAvatar, ChatID: fmt.Sprint(p.id)}) // as a sender
	}
}

func (a *Adapter) Avatar(ctx context.Context, id, known string, big bool, path string) (string, error) {
	raw, err := a.api()
	if err != nil {
		return "", err
	}
	var p peerInfo
	if id != "" && id[0] >= '0' && id[0] <= '9' { // a sender: a person or a channel
		if p, err = a.peer("u" + id); errors.Is(err, ErrChatNotFound) {
			p, err = a.peer("s" + id)
		}
	} else {
		p, err = a.peer(id)
	}
	if err != nil {
		return "", err
	}
	if p.photo == 0 {
		return "", nil
	}
	v := fmt.Sprint(p.photo)
	if v == known {
		return v, nil
	}
	_, err = downloader.NewDownloader().Download(raw, &tg.InputPeerPhotoFileLocation{Big: big, Peer: p.inputPeer(), PhotoID: p.photo}).ToPath(ctx, path)
	return v, plain(err)
}
