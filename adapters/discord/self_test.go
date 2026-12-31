package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/core"
)

func picture(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 30)))
	p := filepath.Join(t.TempDir(), "me.png")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBotProfile(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything, answer: map[string]string{
		"PATCH /users/@me":        `{"id":"1","username":"Pebble Two","avatar":"a9","bot":true}`,
		"PATCH /applications/@me": `{"id":"900","name":"Pebble","description":"Hi"}`,
	}}
	a := online(t, f)
	fs, err := a.Profile(t.Context())
	if err != nil || len(fs) != 3 || fs[0].Value != "pebble" || !strings.Contains(fs[0].Note, "bot") {
		t.Fatalf("%+v %v", fs, err)
	}
	sent := func(what string) map[string]any {
		t.Helper()
		cs := f.called("PATCH " + what)
		m := map[string]any{}
		if len(cs) == 0 || json.Unmarshal(cs[len(cs)-1].body, &m) != nil {
			t.Fatal("not sent:", what)
		}
		return m
	}
	if err := a.SetProfile(t.Context(), "name", "Pebble Two"); err != nil || a.SelfName() != "Pebble Two" {
		t.Fatal(err, a.SelfName())
	}
	if m := sent("/users/@me"); m["username"] != "Pebble Two" || len(m) != 1 {
		t.Fatal("more than the name was changed", m)
	}
	if err := a.SetProfile(t.Context(), "photo", picture(t)); err != nil {
		t.Fatal(err)
	}
	if v, _ := sent("/users/@me")["avatar"].(string); !strings.HasPrefix(v, "data:image/jpeg;base64,") {
		t.Fatalf("%.40q", v)
	}
	if err := a.SetProfile(t.Context(), "photo", ""); err != nil {
		t.Fatal(err)
	}
	if v, ok := sent("/users/@me")["avatar"]; !ok || v != nil {
		t.Fatal("removing a photo needs null")
	}
	if err := a.SetProfile(t.Context(), "about", "Hi"); err != nil || sent("/applications/@me")["description"] != "Hi" {
		t.Fatal(err)
	}
	if fs, _ = a.Profile(t.Context()); fs[1].Value != "Hi" || fs[2].Value != "a9" {
		t.Fatalf("%+v", fs)
	}
	if a.SetProfile(t.Context(), "name", "x") == nil {
		t.Fatal("one letter is too short")
	}
	if err := a.SetProfile(context.Background(), "last", "none"); err != core.ErrUnsupported {
		t.Fatal(err)
	}
}

// Unlinked while the answer is on its way: an error, not a crash.
func TestUnlinkedDuringAChange(t *testing.T) {
	t.Parallel()
	a := online(t, &fake{flags: everything})
	a.mu.Lock()
	a.app = nil
	a.mu.Unlock()
	if _, err := a.Profile(t.Context()); err == nil {
		t.Fatal("a profile without a bot")
	}
	a.described("Hi")
}
