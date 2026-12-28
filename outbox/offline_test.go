package outbox

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

// "Not connected yet" is not a delivery failure: the message must wait as
// long as it takes, then go out exactly once.
func TestOfflineNeverBurnsAttempts(t *testing.T) {
	st, err := storage.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.EnqueueOutbox(core.PlatformLocal, "local-x", "hi", "", ""); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	online, sent := false, 0
	w := &Worker{Store: st, Now: func() time.Time { return now }, Send: map[core.Platform]Sender{
		core.PlatformLocal: func(context.Context, storage.OutboxItem) error {
			if !online {
				return core.ErrOffline
			}
			sent++
			return nil
		}}}
	for i := 0; i < 50; i++ {
		now = now.Add(10 * time.Minute)
		w.Process(context.Background())
	}
	items, _ := st.ListOutbox()
	if len(items) != 1 || items[0].Status != core.StatusQueued || items[0].Attempts != 0 {
		t.Fatalf("item should still be queued with no attempts used: %+v", items)
	}
	online = true
	if err := st.WakeOutbox(core.PlatformLocal, ""); err != nil {
		t.Fatal(err)
	}
	w.Process(context.Background())
	w.Process(context.Background())
	if sent != 1 {
		t.Fatalf("sent %d times, want 1", sent)
	}
}
