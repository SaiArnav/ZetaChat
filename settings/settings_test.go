package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRoundTripAndPermissions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	s, err := Load(p)
	if err != nil || s.Theme != "aurora" || s.Mode != "dark" || !s.Notify.On || !s.Pet.On || !s.Privacy.ReadReceipts {
		t.Fatalf("defaults: %+v %v", s, err)
	}
	s.Theme, s.Mode = "ledger", "light"
	s.Keys = map[string]string{"search": "ctrl+g"}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil || got.Theme != "ledger" || got.Mode != "light" || got.Keys["search"] != "ctrl+g" {
		t.Fatalf("%+v %v", got, err)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestCorruptFileFallsBackAndIsKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(p, []byte(`{"theme": "light", oops`), 0o600)
	s, err := Load(p)
	if err == nil || s == nil || s.Theme != "aurora" {
		t.Fatalf("%+v %v", s, err)
	}
	if b, _ := os.ReadFile(p + ".broken"); len(b) == 0 {
		t.Fatal("the user's file was thrown away")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	CalmSystem = func() bool { return true }
	t.Cleanup(func() { CalmSystem = calm })
	_ = os.WriteFile(p, []byte("{"), 0o600)
	if s, _ = Load(p); s.Animation != "reduced" {
		t.Fatalf("the system wants it calm, but: %q", s.Animation)
	}
}

func TestNonsenseValuesAreRepaired(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(p, []byte(`{"theme":"neon","accent":"x","pet":{"on":true,"size":"huge"},"accounts":{"whatsapp":-3},"notify":{"quiet_from":"25:99"}}`), 0o600)
	s, err := Load(p)
	if err != nil || s.Theme != "aurora" || !s.Pet.On || s.Accounts["whatsapp"] != 0 || s.Notify.QuietFrom != "" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestQuietHoursCrossMidnight(t *testing.T) {
	n := Notify{QuietFrom: "22:00", QuietTo: "07:30"}
	at := func(h, m int) time.Time { return time.Date(2026, 1, 1, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{at(23, 0), true}, {at(3, 0), true}, {at(7, 29), true}, {at(7, 30), false}, {at(12, 0), false}} {
		if n.Quiet(c.t) != c.want {
			t.Fatalf("%v", c.t)
		}
	}
	if (Notify{}).Quiet(at(3, 0)) {
		t.Fatal("off by default")
	}
}

// Settings that did nothing are gone; a file that still has them is read.
func TestOldPrivacySettingsAreLeftOut(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(p, []byte(`{"theme":"ledger","privacy":{"read_receipts":false,"link_previews":"always","pin":"a.b"}}`), 0o600)
	s, err := Load(p)
	if err != nil || s.Theme != "ledger" || s.Privacy.ReadReceipts {
		t.Fatalf("%+v %v", s, err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "link_previews") || strings.Contains(string(b), `"pin"`) {
		t.Fatal(string(b))
	}
}

func TestUnknownThemeKeepsOtherSettings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(p, []byte(`{"theme":"gone","mode":"light","pet":{"on":true,"kind":"cat"},"local_name":"Nila"}`), 0o600)
	s, err := Load(p)
	if err != nil || s.Theme != "aurora" || s.Mode != "light" || !s.Pet.On || s.LocalName != "Nila" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestAnimationFollowsTheSystemUntilItIsChosen(t *testing.T) {
	CalmSystem = func() bool { return true }
	t.Cleanup(func() { CalmSystem = calm })
	p := filepath.Join(t.TempDir(), "s.json")
	for text, want := range map[string]string{"": "reduced", `{"theme":"ember"}`: "reduced", `{"animation":"full"}`: "full", `{"reduced_motion":true}`: "off", `{"animation":"wild"}`: "full"} {
		_ = os.Remove(p)
		if text != "" {
			_ = os.WriteFile(p, []byte(text), 0o600)
		}
		if s, err := Load(p); err != nil || s.Animation != want {
			t.Errorf("%q: %q, want %q (%v)", text, s.Animation, want, err)
		}
	}
}
