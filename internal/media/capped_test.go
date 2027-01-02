package media

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCappedFile(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "x"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := NewCapped(f, 10)
	for range 2 { // a second try starts at the front again
		if n, err := io.Copy(c, bytes.NewReader(make([]byte, 10))); n != 10 || err != nil {
			t.Fatal(n, err)
		}
		if _, err := c.Write([]byte("x")); !errors.Is(err, ErrMore) {
			t.Fatal(err)
		}
		_, _ = c.Seek(0, io.SeekStart)
	}
	if _, err := io.Copy(c, endless{}); !errors.Is(err, ErrMore) {
		t.Fatal(err)
	}
	if _, err := c.WriteAt([]byte("xx"), 9); !errors.Is(err, ErrMore) {
		t.Fatal(err)
	}
	if st, _ := f.Stat(); st.Size() > 10 {
		t.Fatal(st.Size())
	}
}

type endless struct{}

func (endless) Read(b []byte) (int, error) { return len(b), nil }
