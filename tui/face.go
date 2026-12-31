package tui

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/badge"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// face is the profile photo of a person or group, or initials on a colour
// where there is none. id is a chat's ID or a sender's.
type face struct {
	m        *Model
	plat     core.Platform
	id, name string
	sign     bool // with the sign of its service at the corner
}

func (m *Model) faceOf(c core.Chat) face {
	return face{m: m, plat: c.Platform, id: c.ID, name: rowView{chat: c}.name()}
}

var errNoFace = errors.New("no profile photo")

// Photos are looked at again after this time, or when the service says so.
const faceFresh = 24 * time.Hour

func (f face) draw(c *Canvas, r Rect, t *Theme) {
	if !f.drawPhoto(c, r, t) && f.sign { // where only blocks can be shown it stands in front
		at := Rect{r.X + r.W - 2, r.Y + r.H - 1, 2, 1}
		c.sign(at.X, at.Y, f.plat, t)
	}
}

// signOver puts the sign of a service on a round photo, with a ring in the
// colour behind it.
func signOver(im *image.RGBA, p core.Platform, on Color) {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	k, d := badges[baseOrAll(p)], w*2/5
	ring := max(2, d/9)
	at := image.Pt(w-d, h-d)
	big := badge.Disc(d+2*ring, d+2*ring, rgba(on))
	draw.Draw(im, big.Rect.Add(at.Sub(image.Pt(ring, ring))), big, image.Point{}, draw.Over)
	draw.Draw(im, image.Rectangle{at, im.Rect.Max}, badge.Draw(k, d, d, k.Brand(), color.RGBA{255, 255, 255, 255}, false), image.Point{}, draw.Over)
}

// drawPhoto says whether the sign is in the picture already.
func (f face) drawPhoto(c *Canvas, r Rect, t *Theme) bool {
	if f.m != nil && f.id != "" && !c.mono {
		if src, ok := f.m.plats[f.plat].(core.AvatarSource); ok {
			m, big := f.m, r.W > 8
			on := t.Bg
			if p := c.at(r.X, r.Y); p != nil && p.st.BG != 0 {
				on = p.st.BG
			}
			any := fmt.Sprintf("%s%dx%d", faceKey(f.plat, f.id), r.W, r.H)
			var over func(*image.RGBA)
			if f.sign {
				any += " signed"
				over = func(im *image.RGBA) { signOver(im, f.plat, on) }
			}
			key := fmt.Sprintf("%s on %x", any, on)
			im, known := m.faces.need(picJob{key: key, cols: r.W, rows: r.H, on: on, round: true, over: over, load: func() (image.Image, image.Rectangle, error) {
				im, err := m.loadFace(src, f.plat, f.id, big)
				if err != nil {
					return nil, image.Rectangle{}, err
				}
				return im, centre(im.Bounds(), 1), nil
			}})
			if !known { // chosen just now: the one for the old colour until this is ready
				key = m.faceShown[any]
				im = m.faces.old(key)
			}
			if im != nil {
				m.faceShown[any] = key
				return c.place(m.faces.screen, key, r, im)
			}
		}
	}
	var p core.Platform
	if f.sign {
		p = f.plat
	}
	return c.initials(r, f.name, p, t)
}

func faceKey(p core.Platform, id string) string { return "face " + string(p) + " " + id + "\x00" }

// facePath is where a photo is kept. Beside it, in a file that ends in .v,
// stands which photo it is; its time is when that was last checked.
func (m *Model) facePath(p core.Platform, id string, big bool) string {
	size := "s"
	if big {
		size = "b"
	}
	return filepath.Join(m.store.FaceDir(p), fmt.Sprintf("%x-%s", sha256.Sum256([]byte(id)), size))
}

// loadFace runs beside the interface. A photo on disk is shown at once, also
// an old one; a newer one takes its place when it is here.
func (m *Model) loadFace(src core.AvatarSource, p core.Platform, id string, big bool) (image.Image, error) {
	path := m.facePath(p, id, big)
	if _, err := os.Stat(path + ".v"); err != nil {
		if _, err := m.fetchFace(src, p, id, big); err != nil {
			return nil, err
		}
		return m.openFace(path)
	}
	if m.faceIsDue(path) {
		m.faceNews.need(picJob{key: faceKey(p, id) + path, load: func() (image.Image, image.Rectangle, error) {
			for range 3 { // again if it changed once more meanwhile
				changed, err := m.fetchFace(src, p, id, big)
				if err != nil {
					break
				}
				if changed {
					m.faces.forget(faceKey(p, id))
				}
				if !m.faceIsDue(path) {
					break
				}
			}
			return nil, image.Rectangle{}, errNoFace // nothing to draw here
		}})
	}
	return m.openFace(path)
}

// faceIsDue says that a photo was last checked too long ago, or before the
// service reported a change.
func (m *Model) faceIsDue(path string) bool {
	st, err := os.Stat(path + ".v")
	if err != nil {
		return true
	}
	at, _ := m.faceDue.Load(path)
	changed, _ := at.(time.Time)
	return time.Since(st.ModTime()) > faceFresh || !changed.IsZero() && !st.ModTime().After(changed)
}

func (m *Model) openFace(path string) (image.Image, error) {
	m.faceDisk.RLock()
	defer m.faceDisk.RUnlock()
	if v, err := os.ReadFile(path + ".v"); err != nil || len(v) == 0 {
		return nil, errNoFace
	}
	im, err := media.Decode(path)
	if err != nil {
		_ = os.Remove(path + ".v") // damaged: get it again next time
	}
	return im, err
}

// fetchFace asks the service, once for all places that want the same photo.
func (m *Model) fetchFace(src core.AvatarSource, p core.Platform, id string, big bool) (changed bool, err error) {
	path := m.facePath(p, id, big)
	v, err, _ := m.faceOnce.Do(path, func() (any, error) { return m.askFace(src, p, id, big, path) })
	changed, _ = v.(bool)
	return changed, err
}

func (m *Model) askFace(src core.AvatarSource, p core.Platform, id string, big bool, path string) (changed bool, err error) {
	m.faceDisk.RLock()
	known, _ := os.ReadFile(path + ".v")
	m.faceDisk.RUnlock()
	asked := time.Now()
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	defer cancel()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	defer os.Remove(path + ".part")
	v, err := src.Avatar(ctx, id, string(known), big, path+".part")
	if err != nil {
		if !errors.Is(err, core.ErrOffline) && m.ctx.Err() == nil {
			log.Printf("profile photo: %s: %s", p.Base(), logText(err))
		}
		return false, err
	}
	m.faceDisk.Lock()
	defer m.faceDisk.Unlock()
	switch {
	case v == "":
		_ = os.Remove(path)
	case v != string(known):
		if err := os.Rename(path+".part", path); err != nil {
			return false, err
		}
	}
	err = os.WriteFile(path+".v", []byte(v), 0o600)
	_ = os.Chtimes(path+".v", time.Time{}, asked)
	return v != string(known), err
}

// newFace is told when someone has another photo.
func (m *Model) newFace(p core.Platform, id string) {
	for _, big := range []bool{false, true} {
		path := m.facePath(p, id, big)
		m.faceDue.Store(path, time.Now()) // an answer that is on its way may be too old
		_ = os.Chtimes(path+".v", time.Time{}, time.Unix(1, 0))
	}
	m.faceNews.forget(faceKey(p, id))
	m.faces.forget(faceKey(p, id))
}

// showFace opens the full profile photo.
func (m *Model) showFace(f face) tea.Cmd {
	none := func() tea.Msg { return noteMsg{s: f.name + " has no profile photo that you can see"} }
	src, ok := m.plats[f.plat].(core.AvatarSource)
	if !ok || f.id == "" {
		return none
	}
	return func() tea.Msg {
		im, err := m.loadFace(src, f.plat, f.id, true)
		switch {
		case errors.Is(err, errNoFace):
			return none()
		case err != nil:
			return errMsg{"The profile photo did not arrive", err}
		}
		name := strings.Map(func(r rune) rune {
			if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
				return '_'
			}
			return r
		}, f.name)
		return mediaMsg{path: m.facePath(f.plat, f.id, true), name: name + ".jpg", img: im}
	}
}
