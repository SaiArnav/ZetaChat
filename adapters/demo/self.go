package demo

import (
	"context"
	"slices"

	"github.com/SaiArnav/ZetaChat/core"
)

// Profile is the sample user's own, with the fields of the real service.
func (a *Adapter) Profile(context.Context) ([]core.SelfField, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.self == nil {
		a.self = sampleSelf(a.plat.Base())
	}
	return slices.Clone(a.self), nil
}

func (a *Adapter) SetProfile(ctx context.Context, id, v string) error {
	_, _ = a.Profile(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.self {
		if f := &a.self[i]; f.ID == id {
			if err := f.Check(v); err != nil {
				return err
			}
			f.Value = v
			return nil
		}
	}
	return core.ErrUnsupported
}

func sampleSelf(p core.Platform) []core.SelfField {
	who := []core.SelfOption{{Value: "all", Label: "Everyone"}, {Value: "contacts", Label: "My contacts"}, {Value: "none", Label: "Nobody"}}
	hide := func(id, label, now string) core.SelfField {
		return core.SelfField{ID: id, Label: label, Value: now, Kind: core.SelfChoice, Privacy: true, Choices: who}
	}
	name := core.SelfField{ID: "name", Label: "Name", Value: Self, Least: 1, Most: 25}
	about := core.SelfField{ID: "about", Label: "About", Value: "Somewhere cold", Most: 139}
	photo := core.SelfField{ID: "photo", Label: "Photo", Kind: core.SelfPhoto}
	switch p {
	case core.PlatformWhatsApp:
		name.Note = "People who have not saved your number see it."
		return []core.SelfField{name, about, photo, hide("last", "Last seen", "contacts"), hide("profile", "Profile photo", "all"), hide("status", "About", "contacts"), hide("groupadd", "Add me to groups", "contacts")}
	case core.PlatformTelegram:
		return []core.SelfField{name, {ID: "username", Label: "Username", Value: "nila_demo", Most: 32}, about, photo,
			hide("seen", "Last seen and online", "contacts"), hide("phone", "Phone number", "none"), hide("calls", "Call me", "contacts"), hide("groups", "Add me to groups", "contacts")}
	case core.PlatformDiscord:
		name.Label, name.Value, about.Label, photo.Label = "Name of the bot", "Pebble", "About the bot", "Photo of the bot"
		return []core.SelfField{name, about, photo}
	}
	return []core.SelfField{name, photo}
}
