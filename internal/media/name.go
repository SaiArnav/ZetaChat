package media

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const maxName = 120 // bytes: every file system takes that, with something put before it

var reserved = strings.Fields("CON PRN AUX NUL COM1 COM2 COM3 COM4 COM5 COM6 COM7 COM8 COM9 LPT1 LPT2 LPT3 LPT4 LPT5 LPT6 LPT7 LPT8 LPT9")

// SafeName turns a file name from somebody else into one that is safe in any
// folder on any system, or "" if nothing is left. Shortened, it keeps the real
// ending: what may be opened is decided by it.
func SafeName(s string) string {
	s = s[strings.LastIndexAny(s, `/\`)+1:]
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || r == unicode.ReplacementChar || strings.ContainsRune(`<>:"|?*`, r) {
			return -1 // also the marks that turn text around and hide an ending
		}
		return r
	}, s)
	s = strings.Trim(s, ". ")
	if len(s) > maxName {
		ext := filepath.Ext(s)
		if len(ext) > 24 { // no ending any more; one from the middle must not take its place
			s, ext = strings.ReplaceAll(s, ".", "_"), ""
		}
		stem := strings.TrimSuffix(s, ext)
		stem = strings.ToValidUTF8(stem[:min(len(stem), maxName-len(ext))], "")
		s = strings.TrimRight(stem, ". ") + ext
	}
	if first, _, _ := strings.Cut(s, "."); slices.Contains(reserved, strings.ToUpper(strings.TrimSpace(first))) {
		s = "_" + s
	}
	return s
}
