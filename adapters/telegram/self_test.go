package telegram

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestTelegramOwnProfile(t *testing.T) {
	var profile *tg.AccountUpdateProfileRequest
	var rules *tg.AccountSetPrivacyRequest
	var removed, uploaded bool
	var fail error
	about := "Hello"
	f := &fakeServer{answer: func(req bin.Encoder) (bin.Encoder, error) {
		if fail != nil {
			return nil, fail
		}
		me := &tg.User{ID: 1, Self: true, FirstName: "Me", LastName: "Too", Username: "metoo", Photo: &tg.UserProfilePhoto{PhotoID: 7}}
		switch r := req.(type) {
		case *tg.UsersGetFullUserRequest:
			full := tg.UserFull{ID: 1}
			full.SetAbout(about)
			return &tg.UsersUserFull{FullUser: full, Users: []tg.UserClass{me}}, nil
		case *tg.AccountGetPrivacyRequest:
			if _, ok := r.Key.(*tg.InputPrivacyKeyStatusTimestamp); ok {
				return &tg.AccountPrivacyRules{Rules: []tg.PrivacyRuleClass{
					&tg.PrivacyValueDisallowUsers{Users: []int64{5}}, &tg.PrivacyValueAllowChatParticipants{Chats: []int64{8}}, &tg.PrivacyValueAllowContacts{}},
					Users: []tg.UserClass{&tg.User{ID: 5, AccessHash: 55}}}, nil
			}
			return &tg.AccountPrivacyRules{Rules: []tg.PrivacyRuleClass{&tg.PrivacyValueAllowAll{}}}, nil
		case *tg.AccountSetPrivacyRequest:
			rules = r
			return &tg.AccountPrivacyRules{}, nil
		case *tg.AccountUpdateProfileRequest:
			profile = r
			if n, ok := r.GetFirstName(); ok {
				me.FirstName = n
			}
			return me, nil
		case *tg.PhotosUploadProfilePhotoRequest:
			uploaded = r.File != nil
			return &tg.PhotosPhoto{Photo: &tg.Photo{ID: 9}, Users: []tg.UserClass{me}}, nil
		case *tg.PhotosUpdateProfilePhotoRequest:
			_, removed = r.ID.(*tg.InputPhotoEmpty)
			return &tg.PhotosPhoto{Photo: &tg.PhotoEmpty{}, Users: []tg.UserClass{me}}, nil
		}
		return nil, nil
	}}
	a := online(t, f)
	ctx := context.Background()
	fs, err := a.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	at := func(id string) core.SelfField {
		t.Helper()
		for _, f := range fs {
			if f.ID == id {
				return f
			}
		}
		t.Fatalf("no %q", id)
		return core.SelfField{}
	}
	if at("name").Value != "Me" || at("last-name").Value != "Too" || at("about").Value != "Hello" || at("username").Value != "metoo" || at("photo").Value == "" {
		t.Fatalf("%+v", fs)
	}
	if s := at("seen"); !s.Privacy || s.Shown() != "My contacts" || !strings.Contains(s.Note, "2") {
		t.Fatalf("%+v", s)
	}
	if at("phone").Shown() != "Everyone" {
		t.Fatalf("%+v", at("phone"))
	}

	if err := a.SetProfile(ctx, "name", "Neo"); err != nil || a.Self().FirstName != "Neo" {
		t.Fatal(err)
	}
	if _, ok := profile.GetLastName(); ok {
		t.Fatal("the last name was touched")
	}
	if err := a.SetProfile(ctx, "about", ""); err != nil {
		t.Fatal(err)
	}
	if v, ok := profile.GetAbout(); !ok || v != "" {
		t.Fatal("an empty text must be sent as empty")
	}
	// The exceptions that were made on the phone stay.
	if err := a.SetProfile(ctx, "seen", "none"); err != nil {
		t.Fatal(err)
	}
	var user, chat, base bool
	for _, r := range rules.Rules {
		switch r := r.(type) {
		case *tg.InputPrivacyValueDisallowUsers:
			u, ok := r.Users[0].(*tg.InputUser)
			user = ok && u.UserID == 5 && u.AccessHash == 55
		case *tg.InputPrivacyValueAllowChatParticipants:
			chat = r.Chats[0] == 8
		case *tg.InputPrivacyValueDisallowAll:
			base = true
		case *tg.InputPrivacyValueAllowContacts, *tg.InputPrivacyValueAllowAll:
			t.Fatal("the old choice is still there")
		}
	}
	if !user || !chat || !base {
		t.Fatalf("%v", rules.Rules)
	}
	if err := a.SetProfile(ctx, "photo", pngFile(t)); err != nil || !uploaded {
		t.Fatal(err)
	}
	if err := a.SetProfile(ctx, "photo", ""); err != nil || !removed {
		t.Fatal(err)
	}
	if a.SetProfile(ctx, "name", "") == nil || a.SetProfile(ctx, "seen", "x") == nil || a.SetProfile(ctx, "about", strings.Repeat("x", 71)) == nil {
		t.Fatal("bad values were taken")
	}
	if err := a.SetProfile(ctx, "nothing", "x"); !errors.Is(err, core.ErrUnsupported) {
		t.Fatal(err)
	}
	fail = tgerr.New(400, "USERNAME_OCCUPIED")
	if err := a.SetProfile(ctx, "username", "someone"); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Fatal(err)
	}
}
