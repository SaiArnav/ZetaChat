package discord

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// Profile is the bot's. Discord lets no other program change a person's own.
func (a *Adapter) Profile(context.Context) ([]core.SelfField, error) {
	if _, err := a.session(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.app == nil || a.self == nil { // unlinked just now
		return nil, core.ErrOffline
	}
	return []core.SelfField{
		{ID: "name", Label: "Name of the bot", Value: a.self.Username, Least: 2, Most: 32, Note: "This is the bot's name, not yours. Discord takes two changes an hour."},
		{ID: "about", Label: "About the bot", Value: a.app.Description, Most: 400},
		{ID: "photo", Label: "Photo of the bot", Value: a.self.Avatar, Kind: core.SelfPhoto},
	}, nil
}

func (a *Adapter) SetProfile(ctx context.Context, id, v string) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	fs, err := a.Profile(ctx)
	if err != nil {
		return err
	}
	patch := func(link string, data map[string]any, into any) error {
		b, err := s.RequestWithBucketID("PATCH", link, data, link, discordgo.WithContext(ctx))
		if err != nil {
			return plain(err)
		}
		return json.Unmarshal(b, into)
	}
	data := map[string]any{}
	v = strings.TrimSpace(v)
	switch id {
	case "name":
		if err := fs[0].Check(v); err != nil {
			return err
		}
		data["username"] = v
	case "about":
		if err := fs[1].Check(v); err != nil {
			return err
		}
		var got struct{ Description string }
		if err := patch(discordgo.EndpointApplications+"/@me", map[string]any{"description": v}, &got); err != nil {
			return err
		}
		a.described(got.Description)
		return nil
	case "photo":
		data["avatar"] = nil // takes it away
		if v != "" {
			b, err := media.Square(v, 512)
			if err != nil {
				return err
			}
			data["avatar"] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
		}
	default:
		return core.ErrUnsupported
	}
	var me discordgo.User
	if err := patch(discordgo.EndpointUser("@me"), data, &me); err != nil {
		return err
	}
	a.mu.Lock()
	if a.self != nil { // else it was unlinked meanwhile
		a.self = &me
		a.people[me.ID] = &me
	}
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventAvatar, ChatID: me.ID})
	return nil
}

func (a *Adapter) described(text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.app != nil { // else it was unlinked meanwhile
		app := *a.app
		app.Description = text
		a.app = &app
	}
}
