package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

var privacyKeys = []struct {
	id, label string
	key       tg.InputPrivacyKeyClass
}{
	{"seen", "Last seen and online", &tg.InputPrivacyKeyStatusTimestamp{}},
	{"photos", "Profile photo", &tg.InputPrivacyKeyProfilePhoto{}},
	{"bio", "About", &tg.InputPrivacyKeyAbout{}},
	{"phone", "Phone number", &tg.InputPrivacyKeyPhoneNumber{}},
	{"forwards", "Link to me in forwarded messages", &tg.InputPrivacyKeyForwards{}},
	{"calls", "Call me", &tg.InputPrivacyKeyPhoneCall{}},
	{"groups", "Add me to groups", &tg.InputPrivacyKeyChatInvite{}},
}

var privacyChoices = []core.SelfOption{{Value: "all", Label: "Everyone"}, {Value: "contacts", Label: "My contacts"}, {Value: "none", Label: "Nobody"}}

func (a *Adapter) Profile(ctx context.Context) ([]core.SelfField, error) {
	raw, err := a.api()
	if err != nil {
		return nil, err
	}
	full, err := raw.UsersGetFullUser(ctx, &tg.InputUserSelf{})
	if err != nil {
		return nil, plain(err)
	}
	me := a.Self()
	for _, u := range full.Users {
		if u, ok := u.(*tg.User); ok && u.Self {
			me = u
			a.setSelf(u)
		}
	}
	if me == nil {
		return nil, core.ErrOffline
	}
	about, _ := full.FullUser.GetAbout()
	photo := core.SelfField{ID: "photo", Label: "Photo", Kind: core.SelfPhoto}
	if id := userPhoto(me.Photo); id != 0 {
		photo.Value = fmt.Sprint(id)
	}
	most := 70
	if me.Premium {
		most = 140
	}
	out := []core.SelfField{
		{ID: "name", Label: "First name", Value: me.FirstName, Least: 1, Most: 64},
		{ID: "last-name", Label: "Last name", Value: me.LastName, Most: 64},
		{ID: "username", Label: "Username", Value: me.Username, Most: 32, Note: "Anyone can find you by it. Empty: nobody can."},
		{ID: "about", Label: "About", Value: about, Most: most},
		photo,
	}
	for _, k := range privacyKeys {
		r, err := raw.AccountGetPrivacy(ctx, k.key)
		if _, refused := tgerr.As(err); refused { // only this one is not shown
			log.Printf("telegram: privacy %s: %v", k.id, err)
			continue
		}
		if err != nil {
			return nil, plain(err)
		}
		f := core.SelfField{ID: k.id, Label: k.label, Kind: core.SelfChoice, Privacy: true, Choices: privacyChoices}
		var kept []tg.InputPrivacyRuleClass
		f.Value, kept = privacy(r)
		if len(kept) > 0 {
			f.Note = fmt.Sprintf("The exceptions made on the phone stay (%d).", len(kept))
		}
		out = append(out, f)
	}
	return out, nil
}

// privacy splits rules into the choice for all others and the exceptions.
func privacy(r *tg.AccountPrivacyRules) (base string, except []tg.InputPrivacyRuleClass) {
	hash := map[int64]int64{}
	for _, u := range r.Users {
		if u, ok := u.(*tg.User); ok {
			hash[u.ID] = u.AccessHash
		}
	}
	users := func(ids []int64) (out []tg.InputUserClass) {
		for _, id := range ids {
			out = append(out, &tg.InputUser{UserID: id, AccessHash: hash[id]})
		}
		return out
	}
	base = "none"
	for _, r := range r.Rules {
		switch r := r.(type) {
		case *tg.PrivacyValueAllowAll:
			base = "all"
		case *tg.PrivacyValueAllowContacts:
			base = "contacts"
		case *tg.PrivacyValueAllowUsers:
			except = append(except, &tg.InputPrivacyValueAllowUsers{Users: users(r.Users)})
		case *tg.PrivacyValueDisallowUsers:
			except = append(except, &tg.InputPrivacyValueDisallowUsers{Users: users(r.Users)})
		case *tg.PrivacyValueAllowChatParticipants:
			except = append(except, &tg.InputPrivacyValueAllowChatParticipants{Chats: r.Chats})
		case *tg.PrivacyValueDisallowChatParticipants:
			except = append(except, &tg.InputPrivacyValueDisallowChatParticipants{Chats: r.Chats})
		case *tg.PrivacyValueAllowCloseFriends:
			except = append(except, &tg.InputPrivacyValueAllowCloseFriends{})
		case *tg.PrivacyValueAllowPremium:
			except = append(except, &tg.InputPrivacyValueAllowPremium{})
		case *tg.PrivacyValueAllowBots:
			except = append(except, &tg.InputPrivacyValueAllowBots{})
		case *tg.PrivacyValueDisallowBots:
			except = append(except, &tg.InputPrivacyValueDisallowBots{})
		}
	}
	return base, except
}

func (a *Adapter) SetProfile(ctx context.Context, id, v string) error {
	raw, err := a.api()
	if err != nil {
		return err
	}
	v = strings.TrimSpace(v)
	for _, k := range privacyKeys {
		if k.id == id {
			return setPrivacy(ctx, raw, k.key, v)
		}
	}
	if id == "photo" {
		return a.setPhoto(ctx, raw, v)
	}
	var p tg.AccountUpdateProfileRequest
	least, most := 0, 64
	switch id {
	case "name":
		least = 1
		p.SetFirstName(v)
	case "last-name":
		p.SetLastName(v)
	case "about":
		if most = 70; a.Self() != nil && a.Self().Premium {
			most = 140
		}
		p.SetAbout(v)
	case "username":
		most = 32
		v = strings.TrimPrefix(v, "@")
	default:
		return core.ErrUnsupported
	}
	if err := (core.SelfField{Least: least, Most: most}).Check(v); err != nil {
		return err
	}
	var u tg.UserClass
	if id == "username" {
		u, err = raw.AccountUpdateUsername(ctx, v)
	} else {
		u, err = raw.AccountUpdateProfile(ctx, &p)
	}
	if tgerr.Is(err, "USERNAME_INVALID") {
		return errors.New("a username has 5 to 32 letters, digits or _, and starts with a letter")
	}
	if err != nil {
		return plain(err)
	}
	if u, ok := u.(*tg.User); ok {
		a.setSelf(u)
	}
	return nil
}

func (a *Adapter) setSelf(u *tg.User) {
	a.mu.Lock()
	a.self = u
	a.mu.Unlock()
}

func setPrivacy(ctx context.Context, raw *tg.Client, key tg.InputPrivacyKeyClass, v string) error {
	all := map[string]tg.InputPrivacyRuleClass{"all": &tg.InputPrivacyValueAllowAll{}, "contacts": &tg.InputPrivacyValueAllowContacts{}, "none": &tg.InputPrivacyValueDisallowAll{}}[v]
	if all == nil {
		return (core.SelfField{Kind: core.SelfChoice}).Check(v)
	}
	now, err := raw.AccountGetPrivacy(ctx, key)
	if err != nil {
		return plain(err)
	}
	was, rules := privacy(now)
	if was == v {
		return nil
	}
	_, err = raw.AccountSetPrivacy(ctx, &tg.AccountSetPrivacyRequest{Key: key, Rules: append(slices.Clip(rules), all)})
	return plain(err)
}

func (a *Adapter) setPhoto(ctx context.Context, raw *tg.Client, path string) error {
	var res *tg.PhotosPhoto
	if path == "" {
		var err error
		if res, err = raw.PhotosUpdateProfilePhoto(ctx, &tg.PhotosUpdateProfilePhotoRequest{ID: &tg.InputPhotoEmpty{}}); err != nil {
			return plain(err)
		}
	} else {
		b, err := media.Square(path, 800)
		if err != nil {
			return err
		}
		f, err := uploader.NewUploader(raw).FromBytes(ctx, "me.jpg", b)
		if err != nil {
			return plain(err)
		}
		var r tg.PhotosUploadProfilePhotoRequest
		r.SetFile(f)
		if res, err = raw.PhotosUploadProfilePhoto(ctx, &r); err != nil {
			return plain(err)
		}
	}
	for _, u := range res.Users {
		if u, ok := u.(*tg.User); ok && u.Self {
			a.setSelf(u)
		}
	}
	a.refreshPeers(res.Users, nil)
	return nil
}
