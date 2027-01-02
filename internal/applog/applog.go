// Package applog routes all library logging to a file so nothing ever
// writes to stdout/stderr while the TUI owns the terminal. Stray log
// lines below an alt-screen TUI shift the frame and duplicate card
// tops / borders — exactly the corruption seen in the field.
package applog

import (
	"bytes"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	re   *regexp.Regexp
	to   string
	only func(s string) bool // nil = always
}{
	{regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)(?:[^\s/"?]*@)?([^\s/"?]+)[^\s"]*`), "$1$2/…", nil},
	{regexp.MustCompile(`(^|[\s"'(=])(?:[A-Za-z]:[\\/]|\\\\|~?/)[^\n:"]*`), "$1[path]", nil},
	{regexp.MustCompile(`(?i)[\w.:+-]+@(s\.whatsapp\.net|c\.us|g\.us|lid|broadcast|newsletter)\b`), "[id]@$1", nil},
	{regexp.MustCompile(`[\pL\pN._%+-]+@[\pL\pN-]+(?:\.[\pL\pN-]+)+`), "[email]", nil},
	{regexp.MustCompile(`(?i)"[^"\n]+\.` + fileKinds + `"`), `"[file]"`, nil},
	{regexp.MustCompile(`(?i)[^\s"':,/]+\.` + fileKinds + `\b`), "[file]", nil},
	{regexp.MustCompile(`[\w-]{20,}\.[\w-]{5,}\.[\w-]{20,}`), "[token]", nil},
	{regexp.MustCompile(`(?i)\b[0-9a-f]{24,}\b`), "[id]", nil},
	{regexp.MustCompile(`[\w+/-]{32,}={0,2}|[\w+/-]{20,}={1,2}`), "[key]", mixed},
	{regexp.MustCompile(`\+[0-9][0-9 ()-]{6,}[0-9]`), "[number]", nil},
	{regexp.MustCompile(`[0-9]{8,}`), "[number]", nil},
	{regexp.MustCompile(`\b[0-9]{2,}(?:[ ()-]{1,2}[0-9]{2,})+\b`), "[number]", long},
	{regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`), "?", nil},
}

const fileKinds = `(?:jpe?g|png|gif|webp|heic|bmp|tiff?|svg|mp4|mov|mkv|webm|avi|3gp|mp3|m4a|ogg|opus|oga|wav|flac|aac|pdf|docx?|xlsx?|pptx?|odt|ods|txt|csv|rtf|zip|rar|7z|gz|tar|apk|exe|msi|dmg|vcf|tgs|was)`

// mixed tells a key from a long name or an import path.
func mixed(s string) bool {
	return strings.ContainsAny(s, "0123456789") && strings.ToUpper(s) != s && strings.ToLower(s) != s
}

func long(s string) bool {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n >= 7
}

// Clean takes out what could name a person or open something.
func Clean(b []byte) []byte {
	for _, p := range private {
		b = p.re.ReplaceAllFunc(b, func(m []byte) []byte {
			if p.only != nil && !p.only(string(m)) {
				return m
			}
			return p.re.ReplaceAll(m, []byte(p.to))
		})
	}
	return b
}

// Tail is the end of the log for somebody who wants to help, cleaned once
// more: older versions kept less out.
func Tail(dataDir string, lines int) ([]string, error) {
	f, err := os.Open(filepath.Join(dataDir, "zetachat.log"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	cut := err == nil && st.Size() > 512<<10
	if cut {
		_, _ = f.Seek(-512<<10, io.SeekEnd)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if cut {
		b = b[bytes.IndexByte(b, '\n')+1:] // half a number would not be seen as one
	}
	all := strings.Split(strings.TrimRight(string(Clean(b)), "\n"), "\n")
	return all[max(0, len(all)-lines):], nil
}

func (c clean) Write(b []byte) (int, error) {
	if _, err := c.w.Write(Clean(b)); err != nil {
		return 0, err
	}
	return len(b), nil
}
