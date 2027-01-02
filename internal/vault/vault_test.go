package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// turn is a sealer whose key can be changed.
type turn struct {
	key    byte
	broken bool
}

func (x *turn) name() string { return "test" }
func (x *turn) seal(b []byte) ([]byte, error) {
	out := []byte{x.key}
	for _, c := range b {
		out = append(out, c^x.key)
	}
	if x.broken {
		out = out[:len(out)-1]
	}
	return out, nil
}
func (x *turn) open(b []byte) ([]byte, error) {
	if len(b) == 0 || b[0] != x.key {
		return nil, ErrLost
	}
	out := []byte{}
	for _, c := range b[1:] {
		out = append(out, c^x.key)
	}
	return out, nil
}

func use(t *testing.T, s sealer) {
	mu.Lock()
	with, why = s, nil
	mu.Unlock()
	t.Cleanup(func() { with = nil })
}

func TestAReadableFileIsMovedOver(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	secret := []byte(`{"key":"very secret"}`)
	_ = os.WriteFile(p, secret, 0o600)

	use(t, &turn{key: 7, broken: true}) // goes wrong: the old file stays, and is used
	if b, err := Read(p); err != nil || !bytes.Equal(b, secret) {
		t.Fatal(string(b), err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, secret) {
		t.Fatal("the old file is gone although the new one is bad")
	}

	use(t, &turn{key: 7})
	for range 2 {
		if b, err := Read(p); err != nil || !bytes.Equal(b, secret) {
			t.Fatal(string(b), err)
		}
	}
	all, _ := os.ReadDir(filepath.Dir(p))
	b, _ := os.ReadFile(p)
	if bytes.Contains(b, []byte("very secret")) || len(all) != 1 {
		t.Fatal("still readable", all)
	}
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}

	use(t, nil) // the keyring is away: that is no reason to throw anything out
	if _, err := Read(p); err == nil || Lost(err) || Missing(err) {
		t.Fatal(err)
	}
	if err := Write(p, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if l, err := os.ReadFile(p + ".locked"); err != nil || !bytes.Equal(l, b) {
		t.Fatal("what could not be opened was overwritten", err)
	}

	_ = os.Rename(p+".locked", p)
	use(t, &turn{key: 8})
	if _, err := Read(p); !Lost(err) {
		t.Fatal(err)
	}
	if _, err := Read(p + "x"); !Missing(err) {
		t.Fatal(err)
	}
}

func TestWithoutAKeyringFilesStayReadable(t *testing.T) {
	use(t, nil)
	p := filepath.Join(t.TempDir(), "s")
	if err := Write(p, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if b, err := Read(p); err != nil || string(b) != "a" || On() {
		t.Fatal(string(b), err)
	}
}

// Each system with what it really has: DPAPI on Windows, elsewhere a keyring
// in memory in place of the user's own.
func TestTheSystemsOwnWay(t *testing.T) {
	pretend(t)
	Start()
	t.Cleanup(func() { with = nil })
	if Problem() != nil || !On() {
		t.Fatal(Problem())
	}
	p := filepath.Join(t.TempDir(), "s")
	if err := Write(p, []byte("top secret")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); bytes.Contains(b, []byte("secret")) {
		t.Fatal("readable")
	}
	Start() // the next start of the program finds the same key
	if b, err := Read(p); err != nil || string(b) != "top secret" {
		t.Fatal(string(b), err)
	}
	b, _ := os.ReadFile(p)
	b[len(b)-1] ^= 1
	_ = os.WriteFile(p, b, 0o600)
	if _, err := Read(p); !Lost(err) {
		t.Fatal("a changed file was accepted", err)
	}
}
