// Package update finds a newer ZetaChat on GitHub, checks that it really is
// one, and puts it in the place of this one. It does nothing by itself: the
// user says when.
package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/quiet"
)

const (
	latest = "https://api.github.com/repos/SaiArnav/ZetaChat/releases/latest"
	// Page is where a person finds the releases.
	Page = "https://github.com/SaiArnav/ZetaChat/releases"

	maxZip     = 100 << 20
	maxProgram = 300 << 20
	maxText    = 1 << 20
)

// hosts are GitHub's own. Nothing is taken from anywhere else, also not after
// being sent on.
var hosts = []string{"api.github.com", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}

// ErrNoKey: this copy was built without a key to check updates with.
var ErrNoKey = errors.New("this copy of ZetaChat cannot check updates, so it does not install any")

// Source is GitHub, or a pretend one in tests.
type Source struct {
	Current string // the running version, without the v
	Keys    []ed25519.PublicKey
	HTTP    http.RoundTripper // nil = the usual
	OS      string            // "" = this system
	Arch    string
}

// Release is a version that somebody can download.
type Release struct {
	Version string // without the v
	Notes   string
	Page    string
	Size    int64
	zip     asset
	sums    asset
	sig     asset
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Parse reads 1.2.3 or v1.2.3. Anything else, such as "dev", is no release.
func Parse(s string) (v [3]int, ok bool) {
	p := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(p) != 3 {
		return v, false
	}
	for i, x := range p {
		n, err := strconv.Atoi(x)
		if err != nil || strconv.Itoa(n) != x || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Newer says whether a is a later version than b.
func Newer(a, b string) bool {
	x, ok1 := Parse(a)
	y, ok2 := Parse(b)
	return ok1 && ok2 && slices.Compare(x[:], y[:]) > 0
}

func (s Source) system() (goos, arch string) {
	if goos, arch = s.OS, s.Arch; goos == "" {
		goos = runtime.GOOS
	}
	if arch == "" {
		arch = runtime.GOARCH
	}
	return goos, arch
}

// ZipName is the file for one system.
func ZipName(version, goos, arch string) string {
	return fmt.Sprintf("zetachat_v%s_%s_%s.zip", version, goos, arch)
}

// Program is the name of the program inside.
func Program(goos string) string {
	if goos == "windows" {
		return "ZetaChat.exe"
	}
	return "zetachat"
}

func trusted(u *url.URL) bool {
	return u.Scheme == "https" && slices.Contains(hosts, u.Host) && u.User == nil
}

func (s Source) get(ctx context.Context, address string, limit int64, accept string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || !trusted(u) {
		return nil, errors.New("the update is not on GitHub's own pages")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ZetaChat/"+s.Current)
	req.Header.Set("Accept", accept)
	c := http.Client{Transport: s.HTTP, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !trusted(r.URL) {
			return errors.New("GitHub sent us to a page that is not its own")
		}
		r.Header.Del("Referer")
		return nil
	}}
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		switch res.StatusCode {
		case http.StatusNotFound:
			return nil, errNone
		case http.StatusForbidden, http.StatusTooManyRequests:
			return nil, errors.New("GitHub answers no more questions for now. Try again in an hour")
		}
		return nil, fmt.Errorf("GitHub answered with %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		res.Body.Close()
		return nil, errors.New("the file is larger than it may be")
	}
	return res, nil
}

var errNone = errors.New("there is no such file")

func (s Source) read(ctx context.Context, address, accept string) ([]byte, error) {
	res, err := s.get(ctx, address, maxText, accept)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxText+1))
	if err == nil && len(b) > maxText {
		err = errors.New("the answer is larger than it may be")
	}
	return b, err
}

// Latest returns the newest release if it is newer than this one, else nil.
func (s Source) Latest(ctx context.Context) (*Release, error) {
	if _, ok := Parse(s.Current); !ok {
		return nil, nil // built by hand
	}
	b, err := s.read(ctx, latest, "application/vnd.github+json")
	if errors.Is(err, errNone) {
		return nil, nil // none yet
	}
	if err != nil {
		return nil, err
	}
	var r struct {
		Tag        string  `json:"tag_name"`
		Body       string  `json:"body"`
		Draft      bool    `json:"draft"`
		Prerelease bool    `json:"prerelease"`
		Assets     []asset `json:"assets"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("GitHub's answer cannot be read: %w", err)
	}
	version := strings.TrimPrefix(r.Tag, "v")
	if r.Draft || r.Prerelease || !strings.HasPrefix(r.Tag, "v") || !Newer(version, s.Current) {
		return nil, nil
	}
	out := &Release{Version: version, Notes: r.Body, Page: Page + "/tag/v" + version}
	goos, arch := s.system()
	for name, to := range map[string]*asset{ZipName(version, goos, arch): &out.zip, "checksums.txt": &out.sums, "checksums.txt.sig": &out.sig} {
		if i := slices.IndexFunc(r.Assets, func(a asset) bool { return a.Name == name }); i >= 0 {
			*to = r.Assets[i]
		}
	}
	out.Size = out.zip.Size
	return out, nil
}

// Fetch downloads a release into dir and returns the checked program. Nothing
// is left behind when a check fails. tell hears how much has arrived.
func (s Source) Fetch(ctx context.Context, r *Release, dir string, tell func(done, all int64)) (path string, err error) {
	if len(s.Keys) == 0 {
		return "", ErrNoKey
	}
	goos, arch := s.system()
	name := ZipName(r.Version, goos, arch)
	switch {
	case !Newer(r.Version, s.Current):
		return "", errors.New("this is no newer version")
	case r.zip.URL == "":
		return "", fmt.Errorf("the release has no file for %s %s", goos, arch)
	case r.sums.URL == "" || r.sig.URL == "":
		return "", errors.New("the release has no signature")
	case r.zip.Size <= 0 || r.zip.Size > maxZip:
		return "", errors.New("the file is larger than it may be")
	}
	sums, err := s.read(ctx, r.sums.URL, "*/*")
	if err != nil {
		return "", fmt.Errorf("the checksums did not arrive: %w", err)
	}
	sig, err := s.read(ctx, r.sig.URL, "*/*")
	if err != nil {
		return "", fmt.Errorf("the signature did not arrive: %w", err)
	}
	if !Signed(s.Keys, sums, sig) {
		return "", errors.New("the signature is wrong, so this may not come from ZetaChat's makers")
	}
	want, err := sumOf(sums, name) // the name holds the version: an old list does not fit
	if err != nil {
		return "", err
	}

	f, err := os.CreateTemp(dir, ".zetachat-*.zip")
	if err != nil {
		return "", err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	res, err := s.get(ctx, r.zip.URL, r.zip.Size, "application/octet-stream")
	if err != nil {
		return "", fmt.Errorf("the download did not start: %w", err)
	}
	defer res.Body.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, &counter{all: r.zip.Size, tell: tell}), io.LimitReader(res.Body, r.zip.Size+1))
	if err != nil {
		return "", fmt.Errorf("the download broke off: %w", err)
	}
	if n != r.zip.Size {
		return "", errors.New("the download has another size than announced")
	}
	if !bytes.Equal(h.Sum(nil), want) {
		return "", errors.New("the checksum of the download is wrong")
	}
	path, err = unpack(f, n, dir, Program(goos))
	if err != nil {
		return "", fmt.Errorf("the download could not be unpacked: %w", err)
	}
	if err := trial(ctx, path, r.Version); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

type counter struct {
	n, all int64
	tell   func(done, all int64)
}

func (c *counter) Write(b []byte) (int, error) {
	c.n += int64(len(b))
	if c.tell != nil {
		c.tell(c.n, c.all)
	}
	return len(b), nil
}

// sumOf finds one file in what sha256sum writes.
func sumOf(list []byte, name string) ([]byte, error) {
	for _, l := range strings.Split(string(list), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			if b, err := hex.DecodeString(f[0]); err == nil && len(b) == sha256.Size {
				return b, nil
			}
		}
	}
	return nil, errors.New("the file is not in the signed list")
}

// unpack takes the program out and nothing else. No path comes from the zip.
func unpack(f *os.File, size int64, dir, name string) (path string, err error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(z.File, func(e *zip.File) bool { return e.Name == name && e.Mode().IsRegular() })
	if i < 0 {
		return "", errors.New("the program is missing in it")
	}
	in, err := z.File[i].Open()
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, ".zetachat-new-*"+filepath.Ext(name))
	if err != nil {
		return "", err
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			_ = os.Remove(out.Name())
			path = ""
		}
	}()
	n, err := io.Copy(out, io.LimitReader(in, maxProgram+1))
	if err == nil && n > maxProgram {
		err = errors.New("the program is larger than it may be")
	}
	if err == nil && runtime.GOOS != "windows" {
		err = out.Chmod(0o755)
	}
	if err == nil {
		err = out.Sync()
	}
	return out.Name(), err
}

// trial asks the new program for its version, so that one that cannot start
// never takes the place of this one.
func trial(ctx context.Context, path, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c := quiet.CommandContext(ctx, path, "--version")
	c.WaitDelay = time.Second
	out, err := c.Output()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("the new version does not start on this computer: %w", err)
	}
	if got := string(trim(out)); got != "zetachat "+version {
		return errors.New("the new program is not the version it claims to be")
	}
	return nil
}

func trim(b []byte) []byte { return bytes.TrimSpace(b) }
