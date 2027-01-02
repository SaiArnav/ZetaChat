package media

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSafeName(t *testing.T) {
	wide := strings.Repeat("文", 46)
	for in, want := range map[string]string{
		"lease.pdf": "lease.pdf", "../../etc/passwd": "passwd", `C:\Windows\a.png`: "a.png", "": "", "...": "", " .x. ": "x",
		"CON": "_CON", "com9.txt": "_com9.txt", "lpt1.tar.gz": "_lpt1.tar.gz", "a\u202egpj.exe": "agpj.exe", "x:y.png": "xy.png",
		"a\x1b]52;c;QQ\a.txt": "a]52;c;QQ.txt", "a.pdf\u200b.exe": "a.pdf.exe", "ok\xff.txt": "ok.txt",
	} {
		if got := SafeName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	// Shortened, a name keeps its real ending, and never shows one from its middle.
	for _, in := range []string{
		wide + ".pdf" + wide + ".appinstaller", wide + ".pdf" + wide + ".exe", strings.Repeat("a", 500) + ".pdf.scr",
		wide + ".pdf." + strings.Repeat("x", 90), wide + wide + ".pdf", strings.Repeat("a.pdf ", 60) + "." + strings.Repeat("é", 30),
	} {
		got := SafeName(in)
		if len(got) > 120 || !utf8.ValidString(got) {
			t.Errorf("%q has %d bytes", got, len(got))
		}
		if e := filepath.Ext(got); e == ".pdf" && !strings.HasSuffix(in, ".pdf") || e != "" && e != filepath.Ext(in) {
			t.Errorf("%q became %q", in, got)
		}
		if SafeName(got) != got {
			t.Errorf("%q changes again to %q", got, SafeName(got))
		}
	}
}
