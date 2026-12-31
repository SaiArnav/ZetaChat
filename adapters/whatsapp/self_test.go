package whatsapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"

	"github.com/SaiArnav/ZetaChat/core"
)

type fakeSelf struct {
	info    types.UserInfo
	privacy types.PrivacySettings
	err     error
	patches []appstate.PatchInfo
	about   *string
	photoTo types.JID
	photo   []byte
	photos  int
}

func (f *fakeSelf) GetUserInfo(_ context.Context, js []types.JID) (map[types.JID]types.UserInfo, error) {
	return map[types.JID]types.UserInfo{js[0]: f.info}, f.err
}
func (f *fakeSelf) TryFetchPrivacySettings(context.Context, bool) (*types.PrivacySettings, error) {
	p := f.privacy
	return &p, f.err
}
func (f *fakeSelf) SetPrivacySetting(_ context.Context, n types.PrivacySettingType, v types.PrivacySetting) (types.PrivacySettings, error) {
	if n == types.PrivacySettingTypeLastSeen {
		f.privacy.LastSeen = v
	}
	return f.privacy, f.err
}
func (f *fakeSelf) SendAppState(_ context.Context, p appstate.PatchInfo) error {
	f.patches = append(f.patches, p)
	return f.err
}
func (f *fakeSelf) SetStatusMessage(_ context.Context, s types.SetStatusInput) error {
	f.about = s.Text
	return f.err
}
func (f *fakeSelf) SetGroupPhoto(_ context.Context, to types.JID, b []byte) (string, error) {
	f.photoTo, f.photo, f.photos = to, b, f.photos+1
	return "1", f.err
}

func field(t *testing.T, fs []core.SelfField, id string) core.SelfField {
	t.Helper()
	for _, f := range fs {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no %q in %+v", id, fs)
	return core.SelfField{}
}

func TestOwnProfile(t *testing.T) {
	a, me := liveAdapter(t)
	a.selfJID, a.selfName = me, "Old"
	f := &fakeSelf{info: types.UserInfo{Status: "At work", PictureID: "77"},
		privacy: types.PrivacySettings{LastSeen: types.PrivacySettingContactBlacklist, ReadReceipts: types.PrivacySettingAll}}
	ctx := context.Background()
	fs, err := a.self(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if field(t, fs, "name").Value != "Old" || field(t, fs, "about").Value != "At work" || field(t, fs, "photo").Value != "77" {
		t.Fatalf("%+v", fs)
	}
	// "All except some" can be seen and left, but the list is made on the phone.
	last := field(t, fs, "last")
	if !last.Privacy || last.Shown() != "My contacts except some" || last.Check("contacts") != nil || last.Check("contact_blacklist") != nil {
		t.Fatalf("%+v", last)
	}
	if r := field(t, fs, "readreceipts"); r.Check("contact_blacklist") == nil || r.Shown() != "On" {
		t.Fatalf("%+v", r)
	}

	if err := a.setSelf(ctx, f, "name", "  New Name "); err != nil || a.SelfName() != "New Name" {
		t.Fatal(err, a.SelfName())
	}
	if p := f.patches[0]; p.Type != appstate.WAPatchCriticalBlock || p.Mutations[0].Value.GetPushNameSetting().GetName() != "New Name" {
		t.Fatalf("%+v", p)
	}
	if err := a.setSelf(ctx, f, "about", ""); err != nil || f.about == nil || *f.about != "" {
		t.Fatal(err, f.about)
	}
	if err := a.setSelf(ctx, f, "last", "none"); err != nil || f.privacy.LastSeen != types.PrivacySettingNone {
		t.Fatal(err, f.privacy)
	}
	for id, v := range map[string]string{"name": strings.Repeat("x", 26), "last": "nonsense", "readreceipts": "contacts", "about": strings.Repeat("ü", 140)} {
		if a.setSelf(ctx, f, id, v) == nil {
			t.Errorf("%s takes %q", id, v)
		}
	}
	if err := a.setSelf(ctx, f, "password", "x"); !errors.Is(err, core.ErrUnsupported) {
		t.Fatal(err)
	}
	f.err = whatsmeow.ErrIQRateOverLimit
	if err := a.setSelf(ctx, f, "name", "Third"); err == nil || a.SelfName() != "New Name" || strings.Contains(err.Error(), "429") {
		t.Fatal(err, a.SelfName())
	}
}

// WhatsApp takes only square JPEGs, and the own photo has no target.
func TestOwnPhotoIsSquare(t *testing.T) {
	a, me := liveAdapter(t)
	a.selfJID = me
	f := &fakeSelf{}
	im := image.NewRGBA(image.Rect(0, 0, 900, 300))
	for x := range 900 {
		for y := range 300 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 300 && x < 600 {
				c = color.RGBA{0, 0, 255, 255}
			}
			im.Set(x, y, c)
		}
	}
	p := filepath.Join(t.TempDir(), "me.png")
	w, _ := os.Create(p)
	_ = png.Encode(w, im)
	w.Close()
	if err := a.setSelf(context.Background(), f, "photo", p); err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(f.photo))
	if err != nil || got.Bounds().Dx() != got.Bounds().Dy() || !f.photoTo.IsEmpty() {
		t.Fatal(err, got.Bounds(), f.photoTo)
	}
	if r, _, b, _ := got.At(4, got.Bounds().Dy()/2).RGBA(); b < 0xc000 || r > 0x4000 {
		t.Fatal("the middle was not kept")
	}
	if e := <-a.events; e.Kind != core.EventAvatar {
		t.Fatalf("%+v", e)
	}
	if err := a.setSelf(context.Background(), f, "photo", ""); err != nil || f.photo != nil || f.photos != 2 {
		t.Fatal(err, f.photos)
	}
	if a.setSelf(context.Background(), f, "photo", p+"x") == nil || f.photos != 2 {
		t.Fatal("a missing file was sent")
	}
}

// WhatsApp tells no name for a group that was left. Ten rows called "Unnamed
// group" help nobody.
func TestGroupsWithoutANameSayWhoIsInThem(t *testing.T) {
	a, _ := liveAdapter(t)
	id := chatIDPrefix + "123@g.us"
	a.chats[id] = core.Chat{ID: id, Platform: core.PlatformWhatsApp, Name: noGroupName, IsGroup: true}
	a.chats[id+"x"] = core.Chat{ID: id + "x", Platform: core.PlatformWhatsApp, Name: noGroupName, IsGroup: true}
	var ms []core.Message
	for i, n := range []string{"Mina", "Tomas", "Mina", "", "Asha", "Leo"} {
		ms = append(ms, core.Message{ID: string(rune('a' + i)), Platform: core.PlatformWhatsApp, ChatID: id, Text: "hi",
			Sender: core.User{ID: n, DisplayName: n}, Timestamp: time.Unix(int64(1000+i), 0), Status: core.StatusRead})
	}
	ms = append(ms, core.Message{ID: "z", Platform: core.PlatformWhatsApp, ChatID: id, Text: "me", Out: true, Sender: core.User{DisplayName: "Nila"}, Timestamp: time.Unix(1, 0)})
	a.persistMessages(ms)
	a.refreshAllChatNames() // what follows after the history has come
	n := a.chats[id].Name
	if n != groupWith+"Leo, Asha, Mina" || !isGroupPlaceholder(n) {
		t.Fatalf("%q", n)
	}
	if a.chats[id+"x"].Name != noGroupName {
		t.Fatal("a name out of nothing")
	}
	a.mergeChatLocked(id, noGroupName, "", true, nil, time.Time{}, nil)
	if a.chats[id].Name != n {
		t.Fatal("no name replaced the guess")
	}
	a.setGroupName(jid("123@g.us"), "Climbing")
	a.nameUnknownGroups()
	if a.chats[id].Name != "Climbing" {
		t.Fatal("the real name must win")
	}
}
