package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/internal/update"
)

// folder answers as GitHub would with the files of a release.
type folder struct{ dir, version string }

func (f folder) RoundTrip(r *http.Request) (*http.Response, error) {
	var b []byte
	if r.URL.Host == "api.github.com" {
		var assets []map[string]any
		all, _ := os.ReadDir(f.dir)
		for _, e := range all {
			i, _ := e.Info()
			assets = append(assets, map[string]any{"name": e.Name(), "size": i.Size(), "browser_download_url": "https://github.com/" + e.Name()})
		}
		b, _ = json.Marshal(map[string]any{"tag_name": "v" + f.version, "assets": assets})
	} else {
		b, _ = os.ReadFile(filepath.Join(f.dir, filepath.Base(r.URL.Path)))
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(b)), Body: io.NopCloser(bytes.NewReader(b)), Request: r}, nil
}

// What this tool makes, an installed ZetaChat accepts: the real program goes
// the whole way.
func TestAReleaseCanBeInstalled(t *testing.T) {
	file, one, two := filepath.Join(t.TempDir(), "k"), t.TempDir(), t.TempDir()
	pub, err := newKey(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newKey(file); err == nil {
		t.Fatal("writes over a key")
	}
	secret, _ := os.ReadFile(file)
	raw, _ := base64.StdEncoding.DecodeString(pub)
	keys := []ed25519.PublicKey{raw}

	here := []string{runtime.GOOS + "/" + runtime.GOARCH}
	for _, dir := range []string{one, two} {
		if err := pack("9.8.7", dir, here); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := os.ReadFile(filepath.Join(one, "checksums.txt"))
	b, _ := os.ReadFile(filepath.Join(two, "checksums.txt"))
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatalf("two builds differ:\n%s%s", a, b)
	}

	for bad, ks := range map[string][]ed25519.PublicKey{"": keys, "bm90IGEga2V5": keys, string(secret): {make([]byte, 32)}} {
		if err := sign(one, bad, ks); err == nil || bad != "" && strings.Contains(err.Error(), strings.TrimSpace(bad)) {
			t.Fatal("signs with a wrong key, or shows it", err != nil)
		}
	}
	if err := sign(one, string(secret), keys); err != nil {
		t.Fatal(err)
	}
	s := update.Source{Current: "9.8.6", Keys: keys, HTTP: folder{one, "9.8.7"}}
	r, err := s.Latest(context.Background())
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	if _, err := s.Fetch(context.Background(), r, t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAndNotes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "CHANGELOG.md")
	_ = os.WriteFile(p, []byte("# Changes\n\n## Next\n\n- soon\n\n## 1.2.0 (2027-01-02)\n\n- new\n\n## 1.1.0\n"), 0o600)
	key := []ed25519.PublicKey{make([]byte, 32)}
	if s, err := check("1.2.0", p, key); err != nil || s != "- new" {
		t.Fatalf("%q %v", s, err)
	}
	for _, v := range []string{"v1.2.0", "1.2", "1.1.0", "1.3.0", "1.2.0-rc1", ""} {
		if _, err := check(v, p, key); err == nil {
			t.Errorf("%q may be released", v)
		}
	}
	if _, err := check("1.2.0", p, nil); err == nil {
		t.Error("releases something that nobody can update")
	}
}
