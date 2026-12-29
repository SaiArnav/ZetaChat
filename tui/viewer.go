package tui

import (
	"fmt"
	"image"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// viewer shows a picture over the whole window.
type viewer struct {
	title, path string
	msg         core.Message
	img         image.Image // the whole file, never a thumbnail
	size        int64
	zoom        float64 // 1 = fits the window
	x, y        float64 // the middle, as a part of the picture
	scaled      *image.RGBA
	scaledFor   string
}

const maxZoom = 16

func newViewer(r mediaMsg) *viewer {
	v := &viewer{title: r.name, path: r.path, msg: r.msg, img: r.img}
	if st, err := os.Stat(r.path); err == nil {
		v.size = st.Size()
	}
	v.fit()
	return v
}

func (v *viewer) fit() { v.zoom, v.x, v.y = 1, .5, .5 }

// crop is the part of the picture that a box of w by h pixels shows.
func (v *viewer) crop(w, h int) image.Rectangle {
	b := v.img.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	scale := min(float64(w)/iw, float64(h)/ih) * v.zoom
	cw, ch := min(iw, max(1, float64(w)/scale)), min(ih, max(1, float64(h)/scale))
	// The middle stays where the edges of the picture allow.
	v.x = min(max(v.x, cw/2/iw), 1-cw/2/iw)
	v.y = min(max(v.y, ch/2/ih), 1-ch/2/ih)
	x, y := int(v.x*iw-cw/2+.5), int(v.y*ih-ch/2+.5)
	r := image.Rect(x, y, x+max(1, int(cw+.5)), y+max(1, int(ch+.5)))
	return r.Add(b.Min).Intersect(b)
}

func (m *Model) viewKey(s string) tea.Cmd {
	v := m.view
	step := .25 / v.zoom
	switch s {
	case "esc", "q", "enter":
		m.view = nil
	case "+", "=":
		v.zoom = min(maxZoom, v.zoom*1.5)
	case "-", "_":
		v.zoom = v.zoom / 1.5
		if v.zoom < 1.01 {
			v.fit()
		}
	case "0", "f":
		v.fit()
	case "left", "right":
		d := 1.0
		if s == "left" {
			d = -1
		}
		if v.zoom == 1 {
			return m.viewNext(int(d))
		}
		v.x += d * step
	case "up":
		v.y -= step
	case "down":
		v.y += step
	case "n", "pgdown":
		return m.viewNext(1)
	case "p", "pgup":
		return m.viewNext(-1)
	case "o":
		return m.openOutside(v.path)
	case "s":
		return v.save(m.set.Downloads)
	case "S":
		return m.askFolder(v.save)
	}
	return nil
}

func (v *viewer) save(dir string) tea.Cmd {
	return func() tea.Msg {
		to, err := copyInto(dir, v.title, v.path)
		if err != nil {
			return errMsg{"Not saved", err}
		}
		return mediaMsg{path: to, saved: true}
	}
}

// viewNext goes to the next or previous picture in this chat.
func (m *Model) viewNext(d int) tea.Cmd {
	if m.open == nil {
		return nil
	}
	at := -1
	for i, q := range m.open.msgs {
		if q.ID == m.view.msg.ID {
			at = i
		}
	}
	for i := at + d; at >= 0 && i >= 0 && i < len(m.open.msgs); i += d {
		q := m.open.msgs[i]
		if !q.Deleted && len(q.Attachments) > 0 && isPicture(q.Attachments[0]) {
			m.open.picked = i
			return m.fetchMedia(q, "")
		}
	}
	m.say(false, "%s", map[int]string{1: "This is the last photo here", -1: "This is the first photo here"}[d])
	return nil
}

func isPicture(a core.Attachment) bool {
	return a.Kind == core.KindPhoto || a.Kind == core.KindSticker
}

func (m *Model) drawViewer(c *Canvas) {
	v, t, s := m.view, m.theme, m.opt.Screen
	c.fill(c.all(), t.Bg)
	r := Rect{1, 1, c.W - 2, c.H - 2}
	pw, ph := r.W*s.CellW, r.H*s.CellH
	part := v.crop(pw, ph)
	k := min(float64(pw)/float64(part.Dx()), float64(ph)/float64(part.Dy()))
	cols := min(r.W, max(1, int(float64(part.Dx())*k/float64(s.CellW)+.5)))
	rows := min(r.H, max(1, int(float64(part.Dy())*k/float64(s.CellH)+.5)))

	key := fmt.Sprintf("view|%s|%v|%dx%d", v.path, part, cols, rows)
	im, _ := m.pics.need(picJob{key: key, cols: cols, rows: rows, load: func() (image.Image, image.Rectangle, error) { return v.img, part, nil }})
	if im == nil {
		if v.scaledFor != key { // rough, but at once
			v.scaled, v.scaledFor = media.Rough(v.img, part, 2*cols, 2*rows), key
		}
		im = v.scaled
	}
	c.place(s, key, r.center(cols, rows), im)

	c.fill(Rect{0, 0, c.W, 1}, t.Bar)
	b := v.img.Bounds()
	info := fmt.Sprintf("%d x %d  %s", b.Dx(), b.Dy(), sizeText(v.size))
	if v.zoom > 1 {
		info += fmt.Sprintf("  zoom %.1f", v.zoom)
	}
	n := c.right(c.W-2, 0, info, fg(t.Muted))
	c.textIn(2, 0, c.W-6-n, v.title, fg(t.Text).bold())
	c.zone(c.all(), "shut", 0)
}
