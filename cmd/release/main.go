// The command release builds and signs what users download. Only the release
// workflow and the keeper of the signing key need it.
//
//	go run ./cmd/release key FILE            make a signing key, once
//	go run ./cmd/release check VERSION       may this version be released?
//	go run ./cmd/release pack VERSION DIR    build for every system
//	go run ./cmd/release sign DIR            sign checksums.txt, key from RELEASE_SIGNING_KEY
//	go run ./cmd/release notes VERSION       what CHANGELOG.md says about it
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/update"
)

var systems = []string{"windows/amd64", "windows/arm64", "darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64"}

const keyVar = "RELEASE_SIGNING_KEY"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	switch what := arg(0); {
	case what == "key" && len(args) == 2:
		pub, err := newKey(arg(1))
		if err != nil {
			return err
		}
		fmt.Printf("The secret key is in %s. Keep it out of the repository, chats and mails.\nThe public key, for internal/update/keys.go:\n\n\t%q,\n", arg(1), pub)
		return nil
	case what == "check" && len(args) == 2:
		_, err := check(arg(1), "CHANGELOG.md", update.Keys())
		return err
	case what == "pack" && len(args) == 3:
		return pack(arg(1), arg(2), systems)
	case what == "sign" && len(args) == 2:
		return sign(arg(1), os.Getenv(keyVar), update.Keys())
	case what == "notes" && len(args) == 2:
		s, err := notes("CHANGELOG.md", arg(1))
		fmt.Println(s)
		return err
	}
	return errors.New("use: key FILE | check VERSION | pack VERSION DIR | sign DIR | notes VERSION")
}

// newKey writes the secret half to a new file and returns the public one.
func newKey(path string) (string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // never over an older key
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintln(f, base64.StdEncoding.EncodeToString(priv.Seed()))
	return base64.StdEncoding.EncodeToString(pub), errors.Join(err, f.Close())
}

func check(version, changelog string, keys []ed25519.PublicKey) (string, error) {
	if _, ok := update.Parse(version); !ok || strings.HasPrefix(version, "v") {
		return "", fmt.Errorf("%q is no version like 1.2.3", version)
	}
	if len(keys) == 0 {
		return "", errors.New("there is no public key in internal/update/keys.go, so nobody could update")
	}
	return notes(changelog, version)
}

// notes takes the part under "## 1.2.3" or "## 1.2.3 (date)".
func notes(path, version string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var out []string
	in := false
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if h, ok := strings.CutPrefix(l, "## "); ok {
			f := strings.Fields(h)
			in = len(f) > 0 && f[0] == version
			continue
		}
		if in {
			out = append(out, l)
		}
	}
	if s := strings.TrimSpace(strings.Join(out, "\n")); s != "" {
		return s, nil
	}
	return "", fmt.Errorf("CHANGELOG.md says nothing about %s", version)
}

const readme = `ZetaChat %s

%s

Unofficial client. Not affiliated with or endorsed by Telegram, WhatsApp/Meta or Discord.

How to start, update and report a problem: https://github.com/SaiArnav/ZetaChat
New versions: ZetaChat tells you, and ctrl+y shows them.
`

// pack builds the program for each system and writes the list of checksums.
// The same source and the same Go give the same bytes.
func pack(version, dir string, systems []string) error {
	if _, ok := update.Parse(version); !ok || strings.HasPrefix(version, "v") {
		return fmt.Errorf("%q is no version like 1.2.3", version)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		return err
	}
	top := strings.TrimSpace(string(root))
	license, err := os.ReadFile(filepath.Join(top, "LICENSE"))
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "zetachat-release")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var list strings.Builder
	for _, s := range systems {
		goos, arch, _ := strings.Cut(s, "/")
		prog := filepath.Join(tmp, goos+"-"+arch)
		c := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w -X main.version="+version, "-o", prog, "./cmd/zetachat")
		c.Dir = top
		c.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch)
		c.Stdout, c.Stderr = os.Stderr, os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
		b, err := os.ReadFile(prog)
		if err != nil {
			return err
		}
		start := "Mac and Linux: open a terminal in this folder and type ./zetachat"
		if goos == "windows" {
			start = "Start ZetaChat.exe, best in Windows Terminal. Put it in a folder of your own, not in Program Files: it updates itself there."
		}
		name := update.ZipName(version, goos, arch)
		sum, err := writeZip(filepath.Join(dir, name), []entry{
			{update.Program(goos), 0o755, b}, {"LICENSE", 0o644, license}, {"README.txt", 0o644, fmt.Appendf(nil, readme, version, start)},
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(&list, "%x  %s\n", sum, name)
	}
	return os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(list.String()), 0o644)
}

type entry struct {
	name string
	mode os.FileMode
	data []byte
}

func writeZip(path string, files []entry) ([]byte, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	z := zip.NewWriter(io.MultiWriter(f, h))
	for _, e := range files {
		// A fixed time keeps the bytes the same.
		head := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		head.SetMode(e.mode)
		w, err := z.CreateHeader(head)
		if err == nil {
			_, err = w.Write(e.data)
		}
		if err != nil {
			f.Close()
			return nil, err
		}
	}
	err = errors.Join(z.Close(), f.Close())
	return h.Sum(nil), err
}

// sign refuses a key that the programs in the release would not accept.
func sign(dir, secret string, keys []ed25519.PublicKey) error {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(secret))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("%s is missing or is no key made by this tool", keyVar) // never show it
	}
	priv := ed25519.NewKeyFromSeed(seed)
	if !slices.ContainsFunc(keys, func(k ed25519.PublicKey) bool { return k.Equal(priv.Public()) }) {
		return errors.New("this key does not belong to a public key in internal/update/keys.go")
	}
	list, err := os.ReadFile(filepath.Join(dir, "checksums.txt"))
	if err != nil {
		return err
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, list)) + "\n"
	return os.WriteFile(filepath.Join(dir, "checksums.txt.sig"), []byte(sig), 0o644)
}
