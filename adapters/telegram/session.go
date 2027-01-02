package telegram

import (
	"context"
	"sync"

	"github.com/gotd/td/session"

	"github.com/SaiArnav/ZetaChat/internal/vault"
)

// sessionFile keeps the sign-in, encrypted where the system can.
type sessionFile struct {
	path string
	mu   sync.Mutex
}

func (f *sessionFile) LoadSession(context.Context) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := vault.Read(f.path)
	if vault.Missing(err) || vault.Lost(err) || err == nil && len(b) == 0 {
		return nil, session.ErrNotFound // linking again is the only way
	}
	return b, err
}

func (f *sessionFile) StoreSession(_ context.Context, b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return vault.Write(f.path, b)
}
