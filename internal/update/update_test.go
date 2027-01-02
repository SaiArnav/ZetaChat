package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// hub pretends to be GitHub, with every host name.
type hub struct {
	t     *testing.T
	s     Source
	priv  ed25519.PrivateKey
	files map[string][]byte // by name
	rel   map[string]any
	seen  []*http.Request
	away  string // the zip is sent on to here
	short bool   // the download breaks off
}

// program builds something that answers --version.
func program(t *testing.T, says string) []byte {
	t.Helper()
	dir := t.TempDir()
	src, out := filepath.Join(dir, "main.go"), filepath.Join(dir, "p.exe")
	_ = os.WriteFile(src, []byte(fmt.Sprintf("package main\nimport \"os\"\nfunc main() { %s }\n", says)), 0o600)
	c := exec.Command("go", "build", "-o", out, src)
	c.Env = append(os.Environ(), "CGO_ENABLED=0")
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func packed(t *testing.T, files map[string][]byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, c := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(c)
	}
	_ = z.Close()
	return b.Bytes()
}

func newHub(t *testing.T, version string, zipped []byte) *hub {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	h := &hub{t: t, priv: priv, files: map[string][]byte{}}
	srv := httptest.NewTLSServer(http.HandlerFunc(h.serve))
	t.Cleanup(srv.Close)
	h.s = Source{Current: "1.0.0", Keys: []ed25519.PublicKey{pub}, HTTP: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{ServerName: "example.com", RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs},
	}}
	h.files[ZipName(version, runtime.GOOS, runtime.GOARCH)] = zipped
	h.rel = map[string]any{"tag_name": "v" + version, "body": "What is new"}
	h.sign()
	return h
}

// sign writes the list and its signature anew.
func (h *hub) sign() {
	var list strings.Builder
	for n, b := range h.files {
		if strings.HasSuffix(n, ".zip") {
			fmt.Fprintf(&list, "%x  %s\n", sha256.Sum256(b), n)
		}
	}
	h.files["checksums.txt"] = []byte(list.String())
	h.files["checksums.txt.sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(h.priv, []byte(list.String()))) + "\n")
}

func (h *hub) serve(w http.ResponseWriter, r *http.Request) {
	h.seen = append(h.seen, r)
	if r.Host == "api.github.com" {
		if h.rel == nil {
			http.NotFound(w, r)
			return
		}
		var all []map[string]any
		for n, b := range h.files {
			all = append(all, map[string]any{"name": n, "size": len(b), "browser_download_url": "https://github.com/dl/" + n})
		}
		h.rel["assets"] = all
		_ = json.NewEncoder(w).Encode(h.rel)
		return
	}
	n := filepath.Base(r.URL.Path)
	if r.Host == "github.com" {
		to := "https://release-assets.githubusercontent.com/x/"
		if h.away != "" && strings.HasSuffix(n, ".zip") {
			to = h.away
		}
		http.Redirect(w, r, to+n, http.StatusFound)
		return
	}
	b := h.files[n]
	if h.short && strings.HasSuffix(n, ".zip") {
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		b = b[:len(b)/2]
	}
	_, _ = w.Write(b)
}

func (h *hub) fetch() (string, string, error) {
	h.t.Helper()
	r, err := h.s.Latest(context.Background())
	if err != nil || r == nil {
		h.t.Fatal(r, err)
	}
	dir := h.t.TempDir()
	p, err := h.s.Fetch(context.Background(), r, dir, nil)
	return dir, p, err
}

func TestVersions(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"1.0.1", "1.0.0", true}, {"1.10.0", "1.9.9", true}, {"v2.0.0", "1.9.9", true}, {"1.0.0", "1.0.0", false}, {"0.9.9", "1.0.0", false},
		{"1.0.1-rc1", "1.0.0", false}, {"1.1", "1.0.0", false}, {"1.0.01", "1.0.0", false}, {"2.0.0", "dev", false}, {"-1.0.0", "0.0.0", false}} {
		if Newer(x.a, x.b) != x.want {
			t.Errorf("%s after %s: not %v", x.a, x.b, x.want)
		}
	}
}

func TestLatest(t *testing.T) {
	h := newHub(t, "1.2.0", []byte("zip"))
	r, err := h.s.Latest(context.Background())
	if err != nil || r == nil || r.Version != "1.2.0" || r.Notes != "What is new" || r.Size != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	q := h.seen[0]
	if q.Header.Get("User-Agent") != "ZetaChat/1.0.0" || q.Header.Get("Cookie") != "" || q.URL.RawQuery != "" {
		t.Fatalf("we tell more than our version: %v", q.Header)
	}
	none := func(why string) {
		t.Helper()
		if r, err := h.s.Latest(context.Background()); r != nil || err != nil {
			t.Errorf("%s: %+v %v", why, r, err)
		}
	}
	h.s.Current = "1.2.0"
	none("the same")
	h.s.Current = "1.3.0"
	none("an older one")
	h.s.Current = "dev"
	n := len(h.seen)
	if none("built by hand"); len(h.seen) != n {
		t.Error("asks GitHub although built by hand")
	}
	h.s.Current = "1.0.0"
	h.rel["prerelease"] = true
	none("a trial release")
	h.rel["prerelease"], h.rel["tag_name"] = false, "nightly"
	none("another tag")
	h.rel = nil
	none("no release yet")
}

func TestGoodUpdate(t *testing.T) {
	p := program(t, `os.Stdout.WriteString("zetachat 1.2.0\n")`)
	h := newHub(t, "1.2.0", packed(t, map[string][]byte{Program(runtime.GOOS): p, "LICENSE": []byte("MIT"), "../evil": []byte("x")}))
	dir, got, err := h.fetch()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(got); !bytes.Equal(b, p) || filepath.Dir(got) != dir {
		t.Fatal("another program")
	}
	if all, _ := os.ReadDir(dir); len(all) != 1 {
		t.Fatal("something is left behind", all)
	}
	// The spare key alone is enough.
	h.s.Keys = append([]ed25519.PublicKey{make([]byte, 32)}, h.s.Keys...)
	if _, _, err := h.fetch(); err != nil {
		t.Fatal(err)
	}

	// The same program under a higher number does not know that number.
	h2 := newHub(t, "1.3.0", h.files[ZipName("1.2.0", runtime.GOOS, runtime.GOARCH)])
	if _, _, err := h2.fetch(); err == nil || !strings.Contains(err.Error(), "claims") {
		t.Fatal(err)
	}
}

// Everything that somebody could do to a release without our key.
func TestBadUpdates(t *testing.T) {
	name := ZipName("1.2.0", runtime.GOOS, runtime.GOARCH)
	good := packed(t, map[string][]byte{Program(runtime.GOOS): []byte("not a program")})
	for what, x := range map[string]struct {
		do   func(h *hub)
		want string
	}{
		"swapped zip": {func(h *hub) { h.files[name] = append([]byte("x"), good[1:]...) }, "checksum"},
		"swapped zip and list": {func(h *hub) {
			s := h.files["checksums.txt.sig"]
			h.files[name] = good[1:]
			h.sign()
			h.files["checksums.txt.sig"] = s
		}, "signature"},
		"signed by somebody else": {func(h *hub) { _, h.priv, _ = ed25519.GenerateKey(rand.Reader); h.sign() }, "signature"},
		"no signature":            {func(h *hub) { delete(h.files, "checksums.txt.sig") }, "signature"},
		"empty signature":         {func(h *hub) { h.files["checksums.txt.sig"] = nil }, "signature"},
		"an old list, well signed": {func(h *hub) {
			z := h.files[name]
			delete(h.files, name)
			h.files[ZipName("1.1.0", runtime.GOOS, runtime.GOARCH)] = z
			h.sign()
			h.files[name] = z
		}, "signed list"},
		"sent on to another host":   {func(h *hub) { h.away = "https://evil.example/" }, "not its own"},
		"sent on without https":     {func(h *hub) { h.away = "http://github.com/" }, "not its own"},
		"a host that looks similar": {func(h *hub) { h.away = "https://github.com.evil.example/" }, "not its own"},
		"breaks off":                {func(h *hub) { h.short = true }, "broke off"},
		"not a zip":                 {func(h *hub) { h.files[name] = []byte("hello"); h.sign() }, "unpacked"},
		"no program in it": {func(h *hub) {
			h.files[name] = packed(t, map[string][]byte{"bin/" + Program(runtime.GOOS): []byte("x")})
			h.sign()
		}, "missing"},
		"does not start":          {func(h *hub) {}, "does not start"},
		"too large":               {func(h *hub) { h.s.HTTP = larger{h.s.HTTP} }, "larger"},
		"no key built in":         {func(h *hub) { h.s.Keys = nil }, ErrNoKey.Error()},
		"no file for this system": {func(h *hub) { h.s.OS = "plan9" }, "no file for plan9"},
	} {
		t.Run(what, func(t *testing.T) {
			h := newHub(t, "1.2.0", good)
			h.t = t
			x.do(h)
			dir, p, err := h.fetch()
			if err == nil || p != "" || !strings.Contains(err.Error(), x.want) {
				t.Errorf("%q %v", p, err)
			}
			if all, _ := os.ReadDir(dir); len(all) != 0 {
				t.Error("something is left behind", all)
			}
		})
	}
}

// larger lets GitHub announce a file that is too large.
type larger struct{ http.RoundTripper }

func (l larger) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := l.RoundTripper.RoundTrip(r)
	if err == nil && r.URL.Host == "api.github.com" {
		var v map[string]any
		_ = json.NewDecoder(res.Body).Decode(&v)
		for _, a := range v["assets"].([]any) {
			a.(map[string]any)["size"] = maxZip + 1
		}
		b, _ := json.Marshal(v)
		res.Body, res.ContentLength = readCloser{bytes.NewReader(b)}, int64(len(b))
	}
	return res, err
}

type readCloser struct{ *bytes.Reader }

func (readCloser) Close() error { return nil }
