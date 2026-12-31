package whatsapp

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

type selfClient interface {
	GetUserInfo(ctx context.Context, jids []types.JID) (map[types.JID]types.UserInfo, error)
	TryFetchPrivacySettings(ctx context.Context, ignoreCache bool) (*types.PrivacySettings, error)
	SetPrivacySetting(ctx context.Context, name types.PrivacySettingType, value types.PrivacySetting) (types.PrivacySettings, error)
	SendAppState(ctx context.Context, patch appstate.PatchInfo) error
	SetStatusMessage(ctx context.Context, status types.SetStatusInput) error
	SetGroupPhoto(ctx context.Context, jid types.JID, avatar []byte) (string, error)
}

var (
	everyone = core.SelfOption{Value: string(types.PrivacySettingAll), Label: "Everyone"}
	contacts = core.SelfOption{Value: string(types.PrivacySettingContacts), Label: "My contacts"}
	nobody   = core.SelfOption{Value: string(types.PrivacySettingNone), Label: "Nobody"}
	except   = core.SelfOption{Value: string(types.PrivacySettingContactBlacklist), Label: "My contacts except some"}
)

// Profile is what WhatsApp lets a linked device change. The number, two-step
// verification and deleting the account stay on the phone.
func (a *Adapter) Profile(ctx context.Context) ([]core.SelfField, error) {
	c, err := a.online()
	if err != nil {
		return nil, err
	}
	return a.self(ctx, c)
}

func (a *Adapter) SetProfile(ctx context.Context, id, value string) error {
	c, err := a.online()
	if err != nil {
		return err
	}
	return a.setSelf(ctx, c, id, value)
}

func (a *Adapter) self(ctx context.Context, c selfClient) ([]core.SelfField, error) {
	a.mu.Lock()
	me, name := a.selfJID, a.selfName
	a.mu.Unlock()
	if strings.HasPrefix(name, "+") {
		name = "" // the number stands in until the phone tells the name
	}
	infos, err := c.GetUserInfo(ctx, []types.JID{me})
	if err != nil {
		return nil, selfErr(err)
	}
	p, err := c.TryFetchPrivacySettings(ctx, false)
	if err != nil {
		return nil, selfErr(err)
	}
	info := infos[me]
	out := []core.SelfField{
		{ID: "name", Label: "Name", Value: name, Least: 1, Most: 25, Note: "People who have not saved your number see it."},
		{ID: "about", Label: "About", Value: info.Status, Most: 139},
		{ID: "photo", Label: "Photo", Value: info.PictureID, Kind: core.SelfPhoto, Note: "WhatsApp shows the middle of the picture as a circle."},
	}
	add := func(id types.PrivacySettingType, label string, now types.PrivacySetting, note string, opts ...core.SelfOption) {
		if now == types.PrivacySettingContactBlacklist {
			opts = append(opts, except) // the list itself is made on the phone
		}
		out = append(out, core.SelfField{ID: string(id), Label: label, Value: string(now), Kind: core.SelfChoice, Privacy: true, Note: note, Choices: opts})
	}
	add(types.PrivacySettingTypeLastSeen, "Last seen", p.LastSeen, "Whoever you hide it from is hidden from you too.", everyone, contacts, nobody)
	add(types.PrivacySettingTypeOnline, "Online", p.Online, "", everyone,
		core.SelfOption{Value: string(types.PrivacySettingMatchLastSeen), Label: "Same as last seen"})
	add(types.PrivacySettingTypeProfile, "Profile photo", p.Profile, "", everyone, contacts, nobody)
	add(types.PrivacySettingTypeStatus, "About", p.Status, "", everyone, contacts, nobody)
	add(types.PrivacySettingTypeReadReceipts, "Read receipts", p.ReadReceipts, "If off, you do not see them from others either. Groups always send them.",
		core.SelfOption{Value: "all", Label: "On"}, core.SelfOption{Value: "none", Label: "Off"})
	add(types.PrivacySettingTypeGroupAdd, "Add me to groups", p.GroupAdd, "", everyone, contacts)
	add(types.PrivacySettingTypeCallAdd, "Call me", p.CallAdd, "", everyone,
		core.SelfOption{Value: string(types.PrivacySettingKnown), Label: "People I know"})
	return out, nil
}

func (a *Adapter) setSelf(ctx context.Context, c selfClient, id, v string) error {
	if id == "photo" {
		var b []byte
		if v != "" {
			var err error
			if b, err = media.Square(v, 640); err != nil {
				return err
			}
		}
		if _, err := c.SetGroupPhoto(ctx, types.EmptyJID, b); err != nil { // no group: my own
			return selfErr(err)
		}
		a.mu.Lock()
		me := a.selfJID
		a.mu.Unlock()
		a.emit(core.Event{Kind: core.EventAvatar, ChatID: me.String()})
		return nil
	}
	fs, err := a.self(ctx, c)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(fs, func(f core.SelfField) bool { return f.ID == id })
	if i < 0 {
		return core.ErrUnsupported
	}
	v = strings.TrimSpace(v)
	if err := fs[i].Check(v); err != nil || fs[i].Value == v {
		return err
	}
	switch id {
	case "name":
		if err := c.SendAppState(ctx, appstate.BuildSettingPushName(v)); err != nil {
			return selfErr(err)
		}
		a.mu.Lock()
		a.selfName = v
		a.mu.Unlock()
		return nil
	case "about":
		return selfErr(c.SetStatusMessage(ctx, types.SetStatusInput{Text: &v}))
	}
	_, err = c.SetPrivacySetting(ctx, types.PrivacySettingType(id), types.PrivacySetting(v))
	return selfErr(err)
}

func selfErr(err error) error {
	switch {
	case errors.Is(err, whatsmeow.ErrIQRateOverLimit):
		return errors.New("WhatsApp asks to wait a while before changing this again")
	case errors.Is(err, whatsmeow.ErrInvalidImageFormat):
		return errors.New("WhatsApp does not take this picture")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("WhatsApp did not answer")
	}
	return offline(err)
}
