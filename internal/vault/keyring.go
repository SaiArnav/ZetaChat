//go:build !windows

package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/zalando/go-keyring"
)

const service, entry = "ZetaChat", "key for files"

// patience is how long a locked keyring may ask for its password.
var patience = 30 * time.Second

// ring encrypts with a key that lies in the keyring.
type ring struct{ aead cipher.AEAD }

func system() (sealer, error) {
	if runtime.GOOS != "darwin" && !bus() {
		return nil, errors.New("this system has no keyring")
	}
	type result struct {
		s   *ring
		err error
	}
	done := make(chan result, 1)
	go func() { s, err := openRing(); done <- result{s, err} }()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.s, nil
	case <-time.After(patience):
		return nil, errors.New("the keyring did not answer")
	}
}

// bus: without one the library would start a program of its own to get it.
func bus() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	_, err := os.Stat(filepath.Join(dir, "bus"))
	return dir != "" && err == nil
}

func openRing() (*ring, error) {
	s, err := keyring.Get(service, entry)
	if errors.Is(err, keyring.ErrNotFound) {
		key := make([]byte, 32)
		_, _ = rand.Read(key)
		if err := keyring.Set(service, entry, base64.StdEncoding.EncodeToString(key)); err != nil {
			return nil, err
		}
		s, err = keyring.Get(service, entry) // what is really there counts
	}
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(key) != 32 {
		return nil, errors.New("the key in the keyring is damaged")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	return &ring{aead}, err
}

func (r *ring) name() string {
	if runtime.GOOS == "darwin" {
		return "encrypted, key in the Keychain"
	}
	return "encrypted, key in the keyring"
}

func (r *ring) seal(b []byte) ([]byte, error) {
	nonce := make([]byte, r.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return r.aead.Seal(nonce, nonce, b, magic), nil
}

func (r *ring) open(b []byte) ([]byte, error) {
	n := r.aead.NonceSize()
	if len(b) < n {
		return nil, ErrLost
	}
	out, err := r.aead.Open(nil, b[:n], b[n:], magic)
	if err != nil {
		return nil, ErrLost
	}
	return out, nil
}
