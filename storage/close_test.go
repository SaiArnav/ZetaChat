package storage

import (
	"path/filepath"
	"testing"
	"time"
)

// Windows cannot delete or replace a file that is still open, so Close waits
// for a question that somebody is just asking.
func TestCloseWaitsForWhoStillReads(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.db.Query(`SELECT 1 UNION SELECT 2`)
	if err != nil || !rows.Next() {
		t.Fatal(err)
	}
	go func() { time.Sleep(100 * time.Millisecond); rows.Close() }()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if n := s.db.Stats().OpenConnections; n != 0 {
		t.Fatalf("%d connections are still open", n)
	}
}
