// Package vault keeps small secrets in files that only this account can read.
// Windows encrypts them itself (DPAPI). On a Mac and on Linux the system's
// keyring holds one random key and the files are encrypted with that. Where
// there is no keyring, the files stay as they are, for this user only.
//
// It helps against a stolen disk, a backup in the wrong hands and other users
// of the computer, not against a program that runs as the user.
package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// ErrLost: the file was encrypted with a key that does not exist any more.
var ErrLost = errors.New("it was locked with a key that this computer no longer has")

// sealer encrypts for this account.
type sealer interface {
	seal(b []byte) ([]byte, error)
	open(b []byte) ([]byte, error) // ErrLost if it never will
	name() string
}

var (
	mu   sync.Mutex
	with sealer // nil = files stay readable
	why  error
)

var magic = []byte("ZetaChat sealed file 1\n")

// Start looks for what the system offers. Until then, and in tests, files are
// written as they are.
func Start() {
	s, err := system()
	mu.Lock()
	defer mu.Unlock()
	with, why = s, err
}

// State says in words how sign-ins are kept.
func State() (sealed bool, how string) {
	mu.Lock()
	defer mu.Unlock()
	if with == nil {
		return false, "only file rights protect them"
	}
	return true, with.name()
}

// Problem is why nothing is encrypted, nil if it is.
func Problem() error {
	mu.Lock()
	defer mu.Unlock()
	return why
}

// On says whether files are encrypted.
func On() bool { s, _ := State(); return s }

// Read returns what a file holds. One that is not encrypted yet becomes so.
func Read(path string) ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if sealed, ok := bytes.CutPrefix(b, magic); ok {
		if with == nil {
			return nil, fmt.Errorf("%s is encrypted, and the keyring of this computer does not answer: %w", filepath.Base(path), cause())
		}
		out, err := with.open(sealed)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		return out, nil
	}
	if with != nil && len(b) > 0 {
		if err := write(path, b); err != nil {
			log.Printf("a sign-in could not be encrypted and stays as it is: %v", err)
		}
	}
	return b, nil
}

func cause() error {
	if why != nil {
		return why
	}
	return errors.New("not started")
}

// Write replaces a file in one step.
func Write(path string, b []byte) error {
	mu.Lock()
	defer mu.Unlock()
	// What cannot be opened now may be opened later, so it is not overwritten.
	if old, err := os.ReadFile(path); err == nil {
		if sealed, ok := bytes.CutPrefix(old, magic); ok {
			if with == nil {
				err = cause()
			} else {
				_, err = with.open(sealed)
			}
			if err != nil {
				if err := os.Rename(path, path+".locked"); err != nil {
					return err
				}
			}
		}
	}
	return write(path, b)
}

func write(path string, b []byte) error {
	out := b
	if with != nil {
		sealed, err := with.seal(b)
		if err != nil {
			return err
		}
		out = append(bytes.Clone(magic), sealed...)
	}
	tmp := path + ".tmp"
	_ = os.Remove(tmp) // its rights could be wider
	if err := put(tmp, out); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if with != nil { // the readable one goes only after this one has been read
		back, err := os.ReadFile(tmp)
		if err == nil {
			back, err = with.open(bytes.TrimPrefix(back, magic))
		}
		if err == nil && !bytes.Equal(back, b) {
			err = errors.New("it reads back differently")
		}
		if err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return os.Rename(tmp, path)
}

func put(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}

// Lost says whether err means that a file is not worth keeping the place for.
func Lost(err error) bool { return errors.Is(err, ErrLost) }

// Missing says whether there was no file.
func Missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
