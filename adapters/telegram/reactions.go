package telegram

import (
	"context"

	"github.com/gotd/td/tg"
)

// Reactions asks Telegram, which has a fixed list, some of it for Premium
// accounts only. Groups and channels can allow fewer.
func (a *Adapter) Reactions(_ context.Context, chatID string) (allowed []string, note string, err error) {
	allowed = []string{}
	err = a.call(chatID, func(ctx context.Context, raw *tg.Client, p peerInfo) error {
		var rule tg.ChatReactionsClass = &tg.ChatReactionsAll{}
		var ok bool
		switch p.kind {
		case "chat":
			full, err := raw.MessagesGetFullChat(ctx, p.id)
			if err != nil {
				return err
			}
			if f, is := full.FullChat.(*tg.ChatFull); is {
				if rule, ok = f.GetAvailableReactions(); !ok {
					rule = &tg.ChatReactionsNone{}
				}
			}
		case "channel":
			full, err := raw.ChannelsGetFullChannel(ctx, p.channel())
			if err != nil {
				return err
			}
			if f, is := full.FullChat.(*tg.ChannelFull); is {
				if rule, ok = f.GetAvailableReactions(); !ok {
					rule = &tg.ChatReactionsNone{}
				}
			}
		}
		if _, none := rule.(*tg.ChatReactionsNone); none {
			note = "Reactions are switched off in this chat"
			return nil
		}
		if some, is := rule.(*tg.ChatReactionsSome); is {
			note = "This chat takes only these reactions"
			for _, r := range some.Reactions {
				if e, is := r.(*tg.ReactionEmoji); is {
					allowed = append(allowed, e.Emoticon)
				}
			}
			if len(allowed) == 0 {
				note = "This chat takes only its own pictures as reactions, which work in the Telegram app"
			}
			return nil
		}
		res, err := raw.MessagesGetAvailableReactions(ctx, 0)
		if err != nil {
			return err
		}
		premium := a.Self() != nil && a.Self().Premium
		note = "Telegram takes only these reactions"
		if list, is := res.(*tg.MessagesAvailableReactions); is {
			for _, r := range list.Reactions {
				switch {
				case r.Inactive:
				case r.Premium && !premium:
					note = "Telegram takes only these reactions; a few more need Premium"
				default:
					allowed = append(allowed, r.Reaction)
				}
			}
		}
		return nil
	})
	return allowed, note, err
}
