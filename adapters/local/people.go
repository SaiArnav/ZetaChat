package local

import (
	"bytes"
	"crypto/sha512"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// The ID of a person is a part of their key's hash. The whole key is kept of
// everybody who wrote or was written to, so that no other key can take the ID,
// and so that two people can compare what they have.

type person struct {
	Pub     []byte `json:"pub"`
	Checked bool   `json:"checked,omitempty"` // the user compared the safety code
}

var errOtherKey = errors.New("local: this is another key than before, so it may be somebody else")

func (a *Adapter) peoplePath() string { return filepath.Join(a.opts.DataDir, "local-people.json") }

func (a *Adapter) loadPeople() {
	b, err := os.ReadFile(a.peoplePath())
	if err != nil {
		return
	}
	got := map[string]person{}
	if err := json.Unmarshal(b, &got); err != nil {
		log.Printf("local: the list of keys cannot be read: %v", err)
		_ = os.Rename(a.peoplePath(), a.peoplePath()+".broken")
		return
	}
	for id, p := range got {
		if peerID(p.Pub) != id {
			delete(got, id)
		}
	}
	a.mu.Lock()
	a.people = got
	a.mu.Unlock()
}

func (a *Adapter) savePeopleLocked() error {
	b, _ := json.MarshalIndent(a.people, "", "  ")
	tmp := a.peoplePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.peoplePath())
}

// sameKey refuses a key that is not the one known for this ID.
func (a *Adapter) sameKey(id string, pub []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p, ok := a.people[id]; ok && !bytes.Equal(p.Pub, pub) {
		return errOtherKey
	}
	return nil
}

// remember keeps the key of somebody with whom something was written.
func (a *Adapter) remember(id string, pub []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.people[id]; ok || len(pub) == 0 {
		return
	}
	a.people[id] = person{Pub: pub}
	if err := a.savePeopleLocked(); err != nil {
		log.Printf("local: a key could not be kept: %v", err)
	}
}

func (a *Adapter) keyLocked(chatID string) ([]byte, string, error) {
	id, ok := strings.CutPrefix(chatID, chatPrefix)
	if p, known := a.people[id]; ok && known {
		return p.Pub, id, nil
	}
	if p := a.peers[id]; ok && p != nil && len(p.Pub) > 0 {
		return p.Pub, id, nil
	}
	return nil, id, errors.New("the code can be shown once this person is nearby")
}

// SafetyCode is a number of 60 digits that is the same on both sides, and for
// no two other people.
func (a *Adapter) SafetyCode(chatID string) (string, error) {
	a.mu.Lock()
	theirs, _, err := a.keyLocked(chatID)
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	x, y := half(a.priv.PublicKey().Bytes()), half(theirs)
	if x > y {
		x, y = y, x
	}
	return x + y, nil
}

// half is 30 digits for one key. The many rounds make it slow to look for a
// key that gives a similar number.
func half(pub []byte) string {
	sum := sha512.Sum512(append([]byte("ZetaChat safety code 1\x00"), pub...))
	for range 5200 {
		sum = sha512.Sum512(append(sum[:], pub...))
	}
	var s strings.Builder
	for i := range 6 {
		five := append([]byte{0, 0, 0}, sum[5*i:5*i+5]...)
		fmt.Fprintf(&s, "%05d", binary.BigEndian.Uint64(five)%100000)
	}
	return s.String()
}

func (a *Adapter) Checked(chatID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.people[strings.TrimPrefix(chatID, chatPrefix)].Checked
}

func (a *Adapter) SetChecked(chatID string, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	pub, id, err := a.keyLocked(chatID)
	if err != nil {
		return err
	}
	a.people[id] = person{Pub: pub, Checked: on}
	return a.savePeopleLocked()
}
