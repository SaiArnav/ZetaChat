package main

import "testing"

// What strangers wrote goes to the terminal as it is with the commands that
// print. It must not be able to give the terminal orders or swap letters.
func TestLineIsOnlyText(t *testing.T) {
	for in, want := range map[string]string{
		"hello":                        "hello",
		"a\x1b]52;c;aGk=\x07b\x1b[2Jc": "a]52;c;aGk=b[2Jc",
		"a\u009b2Jb\u202Ecod.exe":      "a2Jbcod.exe",
		"one\ntwo\tthree\r":            "one two three ",
		"👨‍👩‍👧 ❤️ नमस्ते e\u0301": "👨‍👩‍👧 ❤️ नमस्ते e\u0301",
		"می\u200cخواهم":           "می\u200cخواهم",
		"bad \xff byte":           "bad  byte",
	} {
		if got := line(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
