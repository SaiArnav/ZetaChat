package telegram

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gotd/td/session"

	"github.com/SaiArnav/ZetaChat/internal/vault"
)

func TestSessionFileIsEncrypted(t *testing.T) {
	p, ctx := filepath.Join(t.TempDir(), "telegram.json"), context.Background()
	f, was := &sessionFile{path: p}, []byte(`{"AuthKey":"pretend"}`)
	if _, err := f.LoadSession(ctx); !errors.Is(err, session.ErrNotFound) {
		t.Fatal(err)
	}
	_ = os.WriteFile(p, was, 0o600) // from an older version
	vault.Pretend(t)
	for range 2 {
		if b, err := f.LoadSession(ctx); err != nil || !bytes.Equal(b, was) {
			t.Fatal("the link is lost", string(b), err)
		}
	}
	if b, _ := os.ReadFile(p); bytes.Contains(b, []byte("AuthKey")) {
		t.Fatal("still readable")
	}
	if err := f.StoreSession(ctx, []byte(`{"n":2}`)); err != nil {
		t.Fatal(err)
	}
	vault.Forget()
	// The keyring does not answer: say so, and do not ask to link again.
	if _, err := f.LoadSession(ctx); err == nil || errors.Is(err, session.ErrNotFound) {
		t.Fatal(err)
	}
	a := New(1, "x", p)
	if err := a.run(ctx); err == nil {
		t.Fatal("went on without the session")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}
