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
