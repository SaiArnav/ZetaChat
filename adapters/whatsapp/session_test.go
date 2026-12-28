package whatsapp

import (
	"os"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/types"

	"github.com/SaiArnav/ZetaChat/core"
)

// A linked device is found again by a new process, and nobody else on the
// computer can read it.
func TestSessionSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "whatsapp.db")
	first := New(path)
	first.ctx = t.Context()
	dev, err := first.loadDevice()
	if err != nil || dev.ID != nil {
		t.Fatalf("fresh store: %v %v", dev, err)
	}
	jid := types.NewJID("15550100", types.DefaultUserServer)
	jid.Device = 7
	dev.ID, dev.PushName = &jid, "Nila"
	dev.Account = &waAdv.ADVSignedDeviceIdentity{Details: []byte{1}, AccountSignatureKey: make([]byte, 32), AccountSignature: make([]byte, 64), DeviceSignature: make([]byte, 64)}
	if err := dev.Save(t.Context()); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(path + "*")
	for _, f := range files {
		if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v", filepath.Base(f), st.Mode())
		}
	}
	if st, _ := os.Stat(filepath.Dir(path)); st.Mode().Perm() != 0o700 {
		t.Errorf("folder is %v", st.Mode())
	}
	if err := first.container.Close(); err != nil {
		t.Fatal(err)
	}

	second := New(path)
	second.ctx = t.Context()
	again, err := second.loadDevice()
	if err != nil || again.ID == nil || *again.ID != jid || again.PushName != "Nila" {
		t.Fatalf("after restart: %+v %v", again, err)
	}
	if string(again.NoiseKey.Priv[:]) != string(dev.NoiseKey.Priv[:]) {
		t.Fatal("the keys changed, WhatsApp would refuse them")
	}
	_ = second.container.Close()
}

func TestChatReturnsWhatIsKnown(t *testing.T) {
	a := New(filepath.Join(t.TempDir(), "wa.db"))
	a.chats["wa-1"] = core.Chat{ID: "wa-1", Name: "Mum", UnreadCount: 2}
	if c, ok := a.Chat("wa-1"); !ok || c.UnreadCount != 2 {
		t.Fatalf("%+v %v", c, ok)
	}
	if _, ok := a.Chat("wa-2"); ok {
		t.Fatal("made up a chat")
	}
}
