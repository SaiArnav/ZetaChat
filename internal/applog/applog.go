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
	"regexp"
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
	writer = clean{f}
	log.SetOutput(writer)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	return writer
}

// Writer returns the current log writer (io.Discard until Setup).
func Writer() io.Writer {
	mu.Lock()
	defer mu.Unlock()
	return writer
}

// clean keeps out what a log must not hold, whoever writes it: the libraries
// put telephone numbers and addresses that open a file into their warnings.
type clean struct{ w io.Writer }

var private = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)(?:[^\s/"?]*@)?([^\s/"?]+)[^\s"]*`), "$1$2/…"},
	{regexp.MustCompile(`[\w-]{20,}\.[\w-]{5,}\.[\w-]{20,}`), "[token]"},
	{regexp.MustCompile(`(?i)\b[0-9a-f]{24,}\b`), "[id]"},
	{regexp.MustCompile(`\+[0-9][0-9 ()-]{6,}[0-9]`), "[number]"},
	{regexp.MustCompile(`[0-9]{8,}`), "[number]"},
	{regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`), "?"},
}

func (c clean) Write(b []byte) (int, error) {
	out := b
	for _, p := range private {
		out = p.re.ReplaceAll(out, []byte(p.to))
	}
	if _, err := c.w.Write(out); err != nil {
		return 0, err
	}
	return len(b), nil
}
