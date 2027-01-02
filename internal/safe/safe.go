// Package safe takes out of other people's text what a terminal would obey or
// what swaps the letters around. Everything that leaves ZetaChat for a
// terminal or the clipboard goes through it.
package safe

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Rune says whether r only ever draws something, alone or as part of a
// character.
func Rune(r rune) bool {
	switch {
	case r == utf8.RuneError, unicode.Is(unicode.Bidi_Control, r):
		return false
	case r == '\u200c', r == '\u200d', r >= 0xe0020 && r <= 0xe007f: // joins, and the flags of regions
		return true
	}
	return unicode.IsPrint(r) || NewEmoji(r)
}

// NewEmoji finds emoji that this Go does not know yet and takes for
// unprintable, in the blocks where Unicode adds some every year.
func NewEmoji(r rune) bool {
	return !unicode.IsPrint(r) && (r >= 0x1f6d0 && r <= 0x1f6ff || r >= 0x1fa70 && r <= 0x1faff)
}

// Part keeps what Rune allows.
func Part(s string) string {
	for _, r := range s {
		if !Rune(r) {
			return strings.Map(func(r rune) rune {
				if Rune(r) {
					return r
				}
				return -1
			}, s)
		}
	}
	return s
}

// Line makes one line of a text.
func Line(s string) string {
	return Part(strings.NewReplacer("\n", " ", "\t", " ", "\r", " ").Replace(s))
}

// Text keeps lines and tabs, for the clipboard. It does not end with a line
// break, which would start a command when it is pasted into a shell.
func Text(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || Rune(r) {
			return r
		}
		return -1
	}, s)
	return strings.TrimRight(s, "\n")
}

// JSON writes what a terminal would obey as \u codes; the value is the same.
func JSON(b []byte) []byte {
	var out []byte
	for _, r := range string(b) {
		switch {
		case r == '\n' || Rune(r):
			out = utf8.AppendRune(out, r)
		case r > 0xffff:
			h, l := utf16.EncodeRune(r)
			out = fmt.Appendf(out, `\u%04x\u%04x`, h, l)
		default:
			out = fmt.Appendf(out, `\u%04x`, r)
		}
	}
	return out
}
