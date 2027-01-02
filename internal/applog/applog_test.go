package applog

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheLogKeepsSecretsOut(t *testing.T) {
	dir := t.TempDir()
	w := Setup(dir)
	t.Cleanup(func() { log.SetOutput(os.Stderr); _ = file.Close(); file = nil })
	token := "MTExMTExMTExMTExMTExMTEx" + ".Gabcde." + "abcdefghijklmnopqrstuvwxyz0123456789AB"
	secrets := []string{"15550001111", "+1 555 000 2222", "0123456789abcdef0123456789abcdef", token, "sig=qqq", "\x1b[2J", "hunter2", "bob"}
	log.Printf("failed for %s@s.whatsapp.net and %s", secrets[0], secrets[1])
	log.Printf("hash %s token %s at https://cdn.example/a/b.png?ex=1&sig=qqq\x1b[2J", secrets[2], token)
	if n, err := w.Write([]byte("15550001111:7@lid data centre 4: rpc error code 401, 123456 bytes\n")); err != nil || n == 0 {
		t.Fatal(n, err)
	}
	log.Printf(`proxyconnect: http://bob:hunter2@proxy.example:8080/x and socks5://bob:hunter2@proxy.example`)
	b, _ := os.ReadFile(filepath.Join(dir, "zetachat.log"))
	for _, x := range secrets {
		if strings.Contains(string(b), x) {
			t.Errorf("%q is in the log:\n%s", x, b)
		}
	}
	for _, x := range []string{"cdn.example", "proxy.example:8080", "data centre 4: rpc error code 401, 123456 bytes", "@s.whatsapp.net", "/"} {
		if !strings.Contains(string(b), x) {
			t.Errorf("%q is missing:\n%s", x, b)
		}
	}
}

// What the audit found going through, and what must still be readable.
func TestCleanTextCanBeShared(t *testing.T) {
	key := "q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA" + "="
	for in, want := range map[string]string{
		"no answer from 1234567@s.whatsapp.net":   "no answer from [id]@s.whatsapp.net",
		"12345678901:12@lid and 12036304@g.us":    "[id]@lid and [id]@g.us",
		"call 555 010 2222 or (030) 1234-567 now": "call [number] or ([number] now",
		"from ada.b+x@mail.example.org:":          "from [email]:",
		"identity " + key + " is new":             "identity [key] is new",
		"url-safe " + strings.NewReplacer("+", "-", "/", "_").Replace("ab+/Cd0123456789ab+/Cd0123456789XY"): "url-safe [key]",
		"open /home/ada/Scan of passport.pdf: no such file":                                                 "open [path]: no such file",
		`open C:\Users\Ada\My photo.jpg: The system`:                                                        `open [path]: The system`,
		`file "Letter to Bob.docx" refused`:                                                                 `file "[file]" refused`,
		"saving IMG_2034.JPG failed":                                                                        "saving [file] failed",
		"2027/01/02 07:23:07 telegram: rpc error code 401: x":                                               "2027/01/02 07:23:07 telegram: rpc error code 401: x",
		"pictures: sixel, cell 10x20":                                                                       "pictures: sixel, cell 10x20",
		"shown to the user: dial tcp 149.154.167.50:443: i/o timeout":                                       "shown to the user: dial tcp 149.154.167.50:443: i/o timeout",
		"goroutine 7: github.com/SaiArnav/ZetaChat/adapters/whatsapp.Connect":                               "goroutine 7: github.com/SaiArnav/ZetaChat/adapters/whatsapp.Connect",
	} {
		if got := string(Clean([]byte(in))); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestTailIsCleanedAgain(t *testing.T) {
	dir := t.TempDir()
	// An older version wrote this.
	_ = os.WriteFile(filepath.Join(dir, "zetachat.log"), []byte("one\ntwo 1234567@s.whatsapp.net\nthree\n"), 0o600)
	got, err := Tail(dir, 2)
	if err != nil || strings.Join(got, "|") != "two [id]@s.whatsapp.net|three" {
		t.Fatal(got, err)
	}
	if got, err := Tail(t.TempDir(), 5); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
