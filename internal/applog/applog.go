// Package applog routes all library logging to a file so nothing ever
// writes to stdout/stderr while the TUI owns the terminal. Stray log
// lines below an alt-screen TUI shift the frame and duplicate card
// tops / borders — exactly the corruption seen in the field.
package applog

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

var (
	mu     sync.Mutex
	writer io.Writer = io.Discard
	file   *os.File
)

const maxSize = 5 << 20

// Setup opens <dataDir>/zetachat.log (append) and points the standard
// logger at it. Returns the writer for library loggers. On any error
// logging is discarded rather than falling back to the terminal.
func Setup(dataDir string) io.Writer {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		return writer
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return writer
	}
	path := filepath.Join(dataDir, "zetachat.log")
	if st, err := os.Stat(path); err == nil && st.Size() > maxSize {
		_ = os.Rename(path, path+".old")
	}
	_ = os.Chmod(path, 0o600)
	f, err := os.OpenFile(path,
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return writer
	}
	file = f
	writer = f
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	return writer
}

// Writer returns the current log writer (io.Discard until Setup).
func Writer() io.Writer {
	mu.Lock()
	defer mu.Unlock()
	return writer
}
