package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// A damaged file must not keep ZetaChat from starting. It is put aside, not
// deleted: there may be messages in it that were not sent yet.
func TestDamagedDatabaseIsPutAside(t *testing.T) {
	for name, spoil := range map[string]func(b []byte) []byte{
		"nonsense":  func([]byte) []byte { return []byte(strings.Repeat("not a database ", 400)) },
		"the start": func(b []byte) []byte { copy(b[100:4096], make([]byte, 3996)); return b },
		"cut off":   func(b []byte) []byte { return b[:len(b)/3] },
	} {
		p := filepath.Join(t.TempDir(), "cache.db")
		s, err := Open(p)
		if err != nil {
			t.Fatal(err)
		}
		_ = s.SaveMessages([]core.Message{{ID: "1", Platform: "demo", ChatID: "c", Text: "x", Timestamp: time.Now()}})
		s.Close()
		b, _ := os.ReadFile(p)
		_ = os.WriteFile(p, spoil(b), 0o600)
		s, err = Open(p)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := s.SaveMessages([]core.Message{{ID: "2", Platform: "demo", ChatID: "c", Text: "x", Timestamp: time.Now()}}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if old, _ := filepath.Glob(p + ".damaged-*"); len(old) == 0 || s.Damaged != old[0] {
			t.Errorf("%s: put aside %v, told %q", name, old, s.Damaged)
		}
		s.Close()
		if s, err = Open(p); err != nil || s.Damaged != "" {
			t.Errorf("%s: the next start: %v %q", name, err, s.Damaged)
		}
		s.Close()
	}
}
