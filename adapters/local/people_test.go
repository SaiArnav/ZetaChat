package local

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/SaiArnav/ZetaChat/internal/vault"
)

func TestSafetyCode(t *testing.T) {
	a, b, c := startNode(t, "a"), startNode(t, "b"), startNode(t, "c")
	peerUp(a, b)
	peerUp(a, c)
	ab, err := a.SafetyCode(chatPrefix + b.id)
	ba, err2 := b.SafetyCode(chatPrefix + a.id)
	if err != nil || err2 != nil || ab != ba || !regexp.MustCompile(`^\d{60}$`).MatchString(ab) {
		t.Fatalf("%q %q %v %v", ab, ba, err, err2)
	}
	if ac, _ := a.SafetyCode(chatPrefix + c.id); ac == ab {
		t.Fatal("the same code for two people")
	}
	if _, err := a.SafetyCode(chatPrefix + "nobody"); err == nil {
		t.Fatal("a code without a key")
	}
	if a.Checked(chatPrefix + b.id) {
		t.Fatal("nobody has checked")
	}
	if err := a.SetChecked(chatPrefix+b.id, true); err != nil || !a.Checked(chatPrefix+b.id) || b.Checked(chatPrefix+a.id) {
		t.Fatal("marking one side says nothing about the other", err)
	}
	// It is known after a restart, also while the other is away.
	d := New(Options{DataDir: a.opts.DataDir, DisableDisc: true})
	if err := d.loadIdentity(); err != nil {
		t.Fatal(err)
	}
	if again, err := d.SafetyCode(chatPrefix + b.id); err != nil || again != ab || !d.Checked(chatPrefix+b.id) {
		t.Fatal(again, err)
	}
	if st, err := os.Stat(a.peoplePath()); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatal(st, err)
	}
}

// The ID is only a part of the key's hash, so somebody with much computing
// power could find another key for it.
func TestAnotherKeyWithTheSameIDIsRefused(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	known(t, a, b) // from here on the key is kept
	other, _ := ecdh.P256().GenerateKey(rand.Reader)
	if err := a.sameKey(b.id, other.PublicKey().Bytes()); err == nil {
		t.Fatal("another key was taken")
	}
	if err := b.sameKey(a.id, other.PublicKey().Bytes()); err == nil {
		t.Fatal("the one who was written to has to remember too")
	}
	a.learn(b.id, "b", "10.0.0.66:1", other.PublicKey().Bytes())
	if a.peers[b.id].Addr == "10.0.0.66:1" {
		t.Fatal("an announcement with another key moved somebody")
	}
	if err := a.SendMessage(chatPrefix+b.id, "still works"); err != nil {
		t.Fatal(err)
	}
}

// Who only walks past leaves nothing behind.
func TestKeysOfPassersAreNotKept(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	if err := a.SendMessage(RoomChatID, "hello all"); err != nil {
		t.Fatal(err)
	}
	waitMsg(t, b, "hello all")
	if len(a.people) != 0 || len(b.people) != 0 {
		t.Fatal(a.people, b.people)
	}
}

// Encrypting the key must not make the user somebody new.
func TestIdentityIsEncryptedAndStays(t *testing.T) {
	dir := t.TempDir()
	load := func() (*Adapter, error) {
		a := New(Options{DataDir: dir, DisableDisc: true})
		return a, a.loadIdentity()
	}
	a, err := load()
	if err != nil {
		t.Fatal(err)
	}
	vault.Pretend(t)
	for range 2 {
		if b, err := load(); err != nil || b.id != a.id {
			t.Fatal("somebody new", err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, identityFile)); bytes.Contains(b, []byte(a.id)) {
		t.Fatal("still readable")
	}
	vault.Forget()
	if b, err := load(); err == nil {
		t.Fatal("a new identity because the keyring was away", b.id)
	}
}
