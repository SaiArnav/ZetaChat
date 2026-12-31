package telegram

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/gotd/td/tg"

	"github.com/SaiArnav/ZetaChat/core"
)

// The answer about a channel is good for this long, says Telegram.
const adsKeep = 5 * time.Minute

type adEntry struct {
	at time.Time
	ad *core.Ad
}

// Ad gets the sponsored message of a channel or bot. An app that shows
// channels must show these: https://core.telegram.org/api/terms, 3.3.
func (a *Adapter) Ad(ctx context.Context, chatID string) (*core.Ad, error) {
	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	p, err := a.peer(chatID)
	if err != nil || !p.broadcast && !p.bot {
		return nil, err
	}
	a.mu.Lock()
	e, ok := a.ads[chatID]
	a.mu.Unlock()
	if ok && time.Since(e.at) < adsKeep {
		return e.ad, nil
	}
	r, err := raw.MessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: p.inputPeer()})
	if err != nil {
		return nil, plain(err)
	}
	e = adEntry{at: time.Now()}
	if s, ok := r.(*tg.MessagesSponsoredMessages); ok && len(s.Messages) > 0 {
		m := s.Messages[0]
		e.ad = &core.Ad{ID: base64.StdEncoding.EncodeToString(m.RandomID), Title: m.Title, Text: m.Message, Button: m.ButtonText,
			URL: m.URL, Recommended: m.Recommended, Sponsor: m.SponsorInfo}
		if m.AdditionalInfo != "" {
			e.ad.Sponsor += "\n" + m.AdditionalInfo
		}
	}
	a.mu.Lock()
	if a.ads == nil {
		a.ads = map[string]adEntry{}
	}
	a.ads[chatID] = e
	a.mu.Unlock()
	return e.ad, nil
}

func (a *Adapter) AdSeen(_, id string) error {
	return a.tellAd(id, func(ctx context.Context, raw *tg.Client, b []byte) error {
		_, err := raw.MessagesViewSponsoredMessage(ctx, b)
		return err
	})
}

func (a *Adapter) AdOpened(_, id string) error {
	return a.tellAd(id, func(ctx context.Context, raw *tg.Client, b []byte) error {
		_, err := raw.MessagesClickSponsoredMessage(ctx, &tg.MessagesClickSponsoredMessageRequest{RandomID: b})
		return err
	})
}

func (a *Adapter) tellAd(id string, tell func(context.Context, *tg.Client, []byte) error) error {
	raw, err := a.api()
	if err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(id)
	if err != nil {
		return err
	}
	ctx, cancel := a.short()
	defer cancel()
	return plain(tell(ctx, raw, b))
}
