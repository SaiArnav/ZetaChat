// Package settings holds what the user can change inside the app.
package settings

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

type Notify struct {
	On        bool   `json:"on"`
	Preview   bool   `json:"preview"` // message text in the notification
	Sound     bool   `json:"sound"`
	QuietFrom string `json:"quiet_from"` // "22:00", empty = no quiet hours
	QuietTo   string `json:"quiet_to"`
}

type Privacy struct {
	ReadReceipts bool   `json:"read_receipts"`
	Typing       bool   `json:"typing"`
	LinkPreviews string `json:"link_previews"` // off, ask, always
	PIN          string `json:"pin,omitempty"` // salted hash
}

type Pet struct {
	On      bool   `json:"on"`
	Kind    string `json:"kind"` // the Muelle crab
	Size    string `json:"size"` // auto, small, large
	Bubbles bool   `json:"bubbles"`
	Acts    string `json:"acts"`   // off, rare, often: idle acts (sunglasses, spin, stretch)
	Render  string `json:"render"` // auto, graphics, cells
}

type Settings struct {
	Theme         string            `json:"theme"`    // aurora, ledger, frame
	Mode          string            `json:"mode"`     // dark, light
	Accent        string            `json:"accent"`   // auto = the theme's own
	Welcomed      bool              `json:"welcomed"` // the first-run theme picker was shown
	Icons         string            `json:"icons"`    // unicode, ascii
	ReducedMotion bool              `json:"reduced_motion"`
	SidebarCompact bool             `json:"sidebar_compact"` // icon rail / chat list narrowed
	Notify        Notify            `json:"notify"`
	Privacy       Privacy           `json:"privacy"`
	Pet           Pet               `json:"pet"`
	Downloads     string            `json:"downloads"`
	Updates       bool              `json:"check_updates"`
	LocalName     string            `json:"local_name"`
	Keys          map[string]string `json:"keys,omitempty"`     // action -> key
	Accounts      map[string]int    `json:"accounts,omitempty"` // platform -> number of accounts

	path string
}

var (
	Themes  = []string{"aurora", "ledger", "frame"}
	Modes   = []string{"dark", "light"}
	Pets    = []string{"crab"}
	Accents = []string{"auto", "krill", "ice", "aurora", "amber", "violet"}
	Sizes   = []string{"auto", "small", "large"}
	Acts    = []string{"off", "rare", "often"}
	Renders = []string{"auto", "graphics", "cells"}
	Links   = []string{"off", "ask", "always"}
	Icons   = []string{"unicode", "ascii"}
)

func Default() *Settings {
	s := &Settings{
		Theme: "aurora", Mode: "dark", Accent: "auto", Icons: "unicode", Updates: true,
		Notify:  Notify{On: true, Preview: true},
		Privacy: Privacy{ReadReceipts: true, Typing: true, LinkPreviews: "ask"},
		Pet:     Pet{On: true, Kind: "crab", Size: "auto", Bubbles: true, Acts: "rare", Render: "auto"},
	}
	if home, err := os.UserHomeDir(); err == nil {
		s.Downloads = filepath.Join(home, "Downloads")
	}
	return s
}

// Load never fails to give usable settings. A file that cannot be read is
// moved aside, and the error says so.
func Load(path string) (*Settings, error) {
	s := Default()
	s.path = path
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, s)
	}
	if err != nil {
		_ = os.Rename(path, path+".broken")
		s = Default()
		s.path = path
		return s, fmt.Errorf("settings could not be read, so defaults are used. The old file is %s", filepath.Base(path)+".broken")
	}
	s.repair()
	return s, nil
}

func (s *Settings) repair() {
	d := Default()
	pick := func(v *string, allowed []string, def string) {
		if !slices.Contains(allowed, *v) {
			*v = def
		}
	}
	pick(&s.Theme, Themes, d.Theme)
	pick(&s.Mode, Modes, d.Mode)
	pick(&s.Accent, Accents, d.Accent)
	pick(&s.Pet.Kind, Pets, d.Pet.Kind)
	pick(&s.Pet.Size, Sizes, d.Pet.Size)
	pick(&s.Pet.Acts, Acts, d.Pet.Acts)
	pick(&s.Pet.Render, Renders, d.Pet.Render)
	pick(&s.Privacy.LinkPreviews, Links, d.Privacy.LinkPreviews)
	pick(&s.Icons, Icons, d.Icons)
	for _, v := range []*string{&s.Notify.QuietFrom, &s.Notify.QuietTo} {
		if _, err := time.Parse("15:04", *v); err != nil {
			*v = ""
		}
	}
	for k, n := range s.Accounts {
		if n < 0 || n > 9 {
			delete(s.Accounts, k)
		}
	}
	if s.Downloads == "" {
		s.Downloads = d.Downloads
	}
}

// Save replaces the file in one step, so a crash leaves the old one intact.
func (s *Settings) Save() error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Quiet reports whether t falls into the quiet hours.
func (n Notify) Quiet(t time.Time) bool {
	if n.QuietFrom == "" || n.QuietTo == "" || n.QuietFrom == n.QuietTo {
		return false
	}
	now := t.Format("15:04")
	if n.QuietFrom < n.QuietTo {
		return now >= n.QuietFrom && now < n.QuietTo
	}
	return now >= n.QuietFrom || now < n.QuietTo
}

func hashPIN(pin string, salt []byte) []byte {
	return argon2.IDKey([]byte(pin), salt, 3, 64<<10, 2, 32)
}

// SetPIN stores a salted hash; an empty pin removes the lock.
func (s *Settings) SetPIN(pin string) error {
	if pin == "" {
		s.Privacy.PIN = ""
		return nil
	}
	if len(pin) < 4 {
		return errors.New("use at least 4 characters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	e := base64.RawStdEncoding.EncodeToString
	s.Privacy.PIN = e(salt) + "." + e(hashPIN(pin, salt))
	return nil
}

func (s *Settings) CheckPIN(pin string) bool {
	a, b, ok := strings.Cut(s.Privacy.PIN, ".")
	salt, err1 := base64.RawStdEncoding.DecodeString(a)
	want, err2 := base64.RawStdEncoding.DecodeString(b)
	return ok && err1 == nil && err2 == nil && len(want) == 32 &&
		subtle.ConstantTimeCompare(hashPIN(pin, salt), want) == 1
}
