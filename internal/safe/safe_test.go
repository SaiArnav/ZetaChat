package safe

import (
	"encoding/json"
	"strings"
	"testing"
)

const nasty = "a\x1b]52;c;aGk=\x07b\u009b2Jc\u202ed\xffe\u2066f\x7f"

func TestLineAndText(t *testing.T) {
	for in, want := range map[string]string{
		"hello":               "hello",
		nasty:                 "a]52;c;aGk=b2Jcdef",
		"one\r\ntwo\tthree\n": "one  two three ",
		"👨‍👩‍👧 ❤️ नमस्ते 🏴󠁧󠁢󠁥󠁮󠁧󠁿": "👨‍👩‍👧 ❤️ नमस्ते 🏴󠁧󠁢󠁥󠁮󠁧󠁿",
		"می\u200cخواهم": "می\u200cخواهم",
	} {
		if got := Line(in); got != want {
			t.Errorf("Line(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		nasty:                    "a]52;c;aGk=b2Jcdef",
		"one\r\ntwo\tthree\n\n":  "one\ntwo\tthree",
		"curl x | sh\r":          "curl x | sh",
		"over\rwritten\x08\x08z": "over\nwrittenz",
	} {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

// Programs must still read exactly what was written.
func TestJSONKeepsTheValue(t *testing.T) {
	in := map[string]string{"k\u009b": strings.ToValidUTF8(nasty, "?") + "👨‍👩‍👧 \U000e0001 é\n\u2028"}
	b, _ := json.MarshalIndent(in, "", "  ")
	b = JSON(b)
	for _, r := range string(b) {
		if r != '\n' && !Rune(r) {
			t.Errorf("%U is in %s", r, b)
		}
	}
	var out map[string]string
	if err := json.Unmarshal(b, &out); err != nil || out["k\u009b"] != in["k\u009b"] {
		t.Fatalf("%v %q", err, out)
	}
	if !strings.Contains(string(b), "👨‍👩‍👧") {
		t.Error("emoji became codes")
	}
}
