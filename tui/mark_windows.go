package tui

import "os"

// markForeign tells Windows that a file came from the internet, as a browser
// does. Without the mark Windows would start a saved program without a word.
func markForeign(path string) {
	_ = os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o600)
}
