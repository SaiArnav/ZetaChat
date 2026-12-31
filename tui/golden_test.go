package tui

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

// Whole screens, as text and with a sum of the colours and picture places of
// each row. Look at the difference before keeping a new one:
//
//	ZETA_GOLDEN=1 go test ./tui -run TestGolden
func TestGoldenScreens(t *testing.T) {
	for _, size := range []image.Point{{80, 24}, {120, 35}, {150, 45}} {
		for _, mode := range []string{"dark", "light"} {
			for _, proto := range []graphics.Protocol{graphics.Sixel, graphics.None} {
				name := fmt.Sprintf("%dx%d-%s-%v", size.X, size.Y, mode, proto)
				t.Run(name, func(t *testing.T) {
					g := newGlass(t, proto, size.X, size.Y)
					g.m.setTheme("aurora", mode)
					var b bytes.Buffer
					add := func(what string) {
						g.wait("pictures", func() bool { g.show(); return g.m.pics.idle() && g.m.faces.idle() && g.m.photos.idle() })
						g.check(what)
						c := g.m.draw()
						fmt.Fprintf(&b, "== %s\n", what)
						for y, row := range rows(c) {
							h := sha256.New()
							for x := range c.W {
								q := c.at(x, y)
								fmt.Fprint(h, q.st, q.pic != 0)
							}
							fmt.Fprintf(&b, "%x|%s\n", h.Sum(nil)[:3], row)
						}
					}
					add("home")
					g.open(wa, "trek")
					add("chat")
					g.keys("ctrl+k")
					add("commands")
					path := filepath.Join("testdata", "golden", name+".txt")
					if os.Getenv("ZETA_GOLDEN") != "" {
						if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
							t.Fatal(err)
						}
						return
					}
					want, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					got, old := bytes.Split(b.Bytes(), []byte("\n")), bytes.Split(bytes.ReplaceAll(want, []byte("\r"), nil), []byte("\n"))
					for i := range max(len(got), len(old)) {
						if i >= len(got) || i >= len(old) || !bytes.Equal(got[i], old[i]) {
							t.Fatalf("line %d is\n%s\nnot\n%s", i+1, line(got, i), line(old, i))
						}
					}
				})
			}
		}
	}
}

func line(ls [][]byte, i int) []byte {
	if i < len(ls) {
		return ls[i]
	}
	return nil
}

func (l *loader) idle() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.busy) == 0
}
