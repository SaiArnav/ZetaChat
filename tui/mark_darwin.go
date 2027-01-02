package tui

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

const quarantine = "com.apple.quarantine"

// markForeign tells macOS that a file came from the internet, as a browser
// does. With the mark macOS checks a program before it runs.
func markForeign(path string) {
	_ = unix.Setxattr(path, quarantine, fmt.Appendf(nil, "0081;%08x;ZetaChat;", time.Now().Unix()), 0)
}
