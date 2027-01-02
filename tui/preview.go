package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
	"github.com/SaiArnav/ZetaChat/storage"
)

// preview is the picture shown inside a message. Its size comes from what the
// service says about the photo, so nothing moves when it arrives.
type preview struct {
	picJob
	l     *loader
	shown map[string]string // the key last seen, by the one without a colour

	m      *Model // only for a picture that may move
	chosen bool   // its message is selected
	find   func() string
}

func (p *preview) draw(c *Canvas, x, y int) {
	j := p.picJob
	j.base = j.key
	if q := c.at(x, y); q != nil && !c.mono { // stickers let the bubble show through
		j.on = q.st.BG
	}
	j.key = fmt.Sprintf("%s on %x", j.base, j.on)
	im, known := p.l.need(j)
	if known {
		p.shown[j.base] = j.key
	} else { // the bubble has just changed its colour: the old one until this is ready
		j.key = p.shown[j.base]
		im = p.l.old(j.key)
	}
	r := Rect{x, y, p.cols, p.rows}
	if im != nil && p.moving(c, r, j) {
		return
	}
	c.place(p.l.screen, j.key, r, im)
}

const (
	previewCols = 36
	previewRows = 12
	minCols     = 8
	minRows     = 3
)

func (m *Model) previewSize(a core.Attachment, maxCols, maxRows int) (cols, rows int) {
	w, h := a.Width, a.Height
	if w <= 0 || h <= 0 {
		w, h = 4, 3
		if a.Kind == core.KindSticker {
			w, h = 1, 1
		}
	}
	cw, ch := m.opt.Screen.Cell()
	cols = maxCols
	rows = (cols*cw*h + w*ch/2) / (w * ch)
	if rows > maxRows {
		rows = maxRows
		cols = (rows*ch*w + h*cw/2) / (h * cw)
	}
	return max(minCols, min(cols, maxCols)), max(minRows, rows)
}

// preview is nil when a message has no picture to show.
func (m *Model) preview(q core.Message, maxCols, maxRows int) *preview {
	if !m.set.Photos || q.Deleted || len(q.Attachments) == 0 || maxCols < minCols || maxRows < minRows {
		return nil
	}
	a := q.Attachments[0]
	if a.Once || !isPicture(a) && a.Kind != core.KindVideo {
		return nil
	}
	if a.Kind == core.KindVideo && !m.set.Videos {
		return nil
	}
	src, _ := m.plats[q.Platform].(core.Previewer)
	if a.URL == "" && src == nil {
		return nil
	}
	if a.Kind == core.KindSticker {
		maxRows = min(maxRows, 7)
	}
	cols, rows := m.previewSize(a, maxCols, maxRows)
	key := fmt.Sprintf("chat %s %dx%d", mediaKey(q), cols, rows)
	play := m.mayPlay(q)
	if !play {
		key += " waits" // another picture once it may
	}
	if m.photos.failed(key) {
		return nil
	}
	cw, ch := m.opt.Screen.Cell()
	aspect := float64(cols*cw) / float64(rows*ch)
	p := &preview{l: m.photos, shown: m.faceShown, picJob: picJob{key: key, cols: cols, rows: rows, load: func() (image.Image, image.Rectangle, error) {
		im, err := m.loadPreview(src, q, play)
		if err != nil {
			return nil, image.Rectangle{}, err
		}
		return im, centre(im.Bounds(), aspect), nil
	}}}
	if moves(a) {
		p.m, p.find = m, func() string {
			if f := m.fullFile(q); play || !media.IsVideo(f) {
				return f
			}
			return ""
		}
	}
	return p
}

// mayPlay says whether ffmpeg may work on a received file by itself: only if
// the user has written in this chat, or has opened this very file.
func (m *Model) mayPlay(q core.Message) bool {
	if !m.set.Videos {
		return false
	}
	return q.Out || m.opened[mediaKey(q)] || m.open != nil && m.open.wrote
}

// centre is the largest part of r with this shape, from its middle.
func centre(r image.Rectangle, aspect float64) image.Rectangle {
	w, h := r.Dx(), r.Dy()
	if float64(w) > aspect*float64(h) {
		w = max(1, int(aspect*float64(h)+.5))
	} else {
		h = max(1, int(float64(w)/aspect+.5))
	}
	at := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
}

// mediaPath is where the full file of a message goes when it is downloaded.
func (m *Model) mediaPath(q core.Message) string {
	return filepath.Join(m.store.MediaDir(), storage.FilePrefix(q)+mediaName(q.Attachments[0]))
}

// still is the first picture of a file. Some moving stickers have no other way
// to be seen.
func still(path string, own, play bool) (image.Image, error) {
	open := media.Decode
	if own {
		open = media.DecodeOwn
	}
	im, err := open(path)
	if err != nil && (play || !media.IsVideo(path)) {
		if c, e := media.ReadClip(path, 512, 2); e == nil {
			return c.Frames[0], nil
		}
	}
	return im, err
}

// loadPreview runs beside the interface. The full file comes first, then what
// was kept before, then the service.
func (m *Model) loadPreview(src core.Previewer, q core.Message, play bool) (image.Image, error) {
	a := q.Attachments[0]
	full := m.fullFile(q)
	if full != "" && a.Kind != core.KindVideo {
		if im, err := still(full, q.Out, play); err == nil {
			return im, nil
		}
	}
	dir := filepath.Join(m.store.MediaDir(), "previews")
	small := filepath.Join(dir, filepath.Base(m.mediaPath(q))+".jpg")
	if im, err := media.Decode(small); err == nil {
		return im, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if full != "" && a.Kind == core.KindVideo && play {
		if b := media.VideoPoster(full, 640); b != nil {
			_ = os.WriteFile(small, b, 0o600)
			return media.Decode(small)
		}
	}
	if src == nil {
		return nil, errors.New("no picture")
	}
	ctx, cancel := context.WithTimeout(m.ctx, time.Minute)
	defer cancel()
	part := small + ".part"
	defer os.Remove(part)
	kind, err := src.Preview(ctx, q, a, part)
	if err != nil {
		if !errors.Is(err, core.ErrOffline) && m.ctx.Err() == nil {
			log.Printf("preview: %s %s: %s", q.Platform.Base(), a.Kind, logText(err))
		}
		return nil, err
	}
	im, err := still(part, q.Out, play)
	if err != nil {
		return nil, err
	}
	switch kind {
	case core.PreviewFile:
		_ = os.Rename(part, m.mediaPath(q))
	case core.PreviewGood:
		_ = os.Rename(part, small)
	}
	return im, nil
}
