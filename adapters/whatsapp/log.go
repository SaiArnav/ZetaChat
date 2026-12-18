package whatsapp

import (
	"fmt"
	"io"
	"sync"
	"time"

	waLog "go.mau.fi/whatsmeow/util/log"
)

// fileLogger is a waLog.Logger that writes to a file (never stdout).
// whatsmeow's waLog.Stdout printed ERROR lines under the TUI and
// corrupted the frame, so it must never be used here.
type fileLogger struct {
	mu  *sync.Mutex
	w   io.Writer
	mod string
	min int
}

var levelInt = map[string]int{"DEBUG": 0, "INFO": 1, "WARN": 2, "ERROR": 3}

func newFileLogger(w io.Writer, mod, minLevel string) waLog.Logger {
	if w == nil {
		return waLog.Noop
	}
	return &fileLogger{mu: &sync.Mutex{}, w: w, mod: mod, min: levelInt[minLevel]}
}

func (l *fileLogger) output(level, msg string, args ...any) {
	if levelInt[level] < l.min {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(l.w, "%s [%s %s] %s\n",
		time.Now().Format("2006-01-02 15:04:05.000"), l.mod, level,
		fmt.Sprintf(msg, args...))
}

func (l *fileLogger) Errorf(msg string, args ...any) { l.output("ERROR", msg, args...) }
func (l *fileLogger) Warnf(msg string, args ...any)  { l.output("WARN", msg, args...) }
func (l *fileLogger) Infof(msg string, args ...any)  { l.output("INFO", msg, args...) }
func (l *fileLogger) Debugf(msg string, args ...any) { l.output("DEBUG", msg, args...) }
func (l *fileLogger) Sub(mod string) waLog.Logger {
	return &fileLogger{mu: l.mu, w: l.w, mod: l.mod + "/" + mod, min: l.min}
}
