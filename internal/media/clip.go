package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"os"
	"time"

	xdraw "golang.org/x/image/draw"
)

// Clip is a short picture that moves: frames of one size, each shown for Step.
type Clip struct {
	Frames []*image.RGBA
	Step   time.Duration
}

// ErrStill: the file has only one picture, or is of a kind that does not move.
var ErrStill = errors.New("this picture does not move")

const (
	maxClipFile   = 32 << 20
	maxClipFrames = 1000
	maxClipTime   = 20 * time.Second
	clipStep      = 125 * time.Millisecond
	clipPixels    = 400 << 20 // worked through for one file, all frames together
)

// ReadClip reads what moves in a file: GIF, WebP, PNG, Lottie (also packed as
// .tgs or .was), and video if ffmpeg is there. No side is longer than size, and
// there are at most most frames.
func ReadClip(path string, size, most int) (_ *Clip, err error) {
	defer guard(&err)
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxClipFile {
		return nil, ErrStill
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch {
	case bytes.HasPrefix(b, []byte("GIF8")):
		return gifClip(b, size, most)
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return webpClip(b, size, most)
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return pngClip(b, size, most)
	case isVideo(b):
		return videoClip(path, size, most)
	case bytes.HasPrefix(b, []byte("\xff\xd8")):
		return nil, ErrStill
	}
	return lottieClip(b, size, most)
}

// taker keeps every frame that is on show when a step begins.
type taker struct {
	clip   Clip
	size   image.Point
	at     time.Duration // of the frame that comes now
	next   time.Duration // when the next one is kept
	most   int
	worked int
}

func newTaker(page image.Point, total time.Duration, size, most int) *taker {
	if total <= 0 || total > maxClipTime {
		total = maxClipTime
	}
	step := max(clipStep, total/time.Duration(most))
	w, h := Fit(page.X, page.Y, size)
	return &taker{clip: Clip{Step: step}, size: image.Pt(w, h), most: most}
}

// add shows im for d. It says whether more frames are wanted.
func (t *taker) add(im image.Image, d time.Duration) bool {
	if d < 10*time.Millisecond { // as browsers do
		d = 100 * time.Millisecond
	}
	t.worked += im.Bounds().Dx() * im.Bounds().Dy()
	for t.next < t.at+d && len(t.clip.Frames) < t.most {
		out := image.NewRGBA(image.Rectangle{Max: t.size})
		xdraw.ApproxBiLinear.Scale(out, out.Rect, im, im.Bounds(), xdraw.Src, nil)
		t.clip.Frames = append(t.clip.Frames, out)
		t.next += t.clip.Step
	}
	t.at += d
	return len(t.clip.Frames) < t.most && t.at < maxClipTime && t.worked < clipPixels
}

func (t *taker) done() (*Clip, error) {
	if len(t.clip.Frames) < 2 {
		return nil, ErrStill
	}
	return &t.clip, nil
}

// page is what the frames of a GIF, WebP or PNG are drawn onto.
type page struct {
	im, back *image.RGBA
}

func newPage(r image.Rectangle) *page { return &page{im: image.NewRGBA(r)} }

const (
	keepIt = iota
	clearIt
	restoreIt
)

func (p *page) show(im image.Image, at image.Rectangle, op draw.Op, after int, show func(image.Image) bool) bool {
	if after == restoreIt {
		p.back = image.NewRGBA(p.im.Rect)
		copy(p.back.Pix, p.im.Pix)
	}
	draw.Draw(p.im, at, im, im.Bounds().Min, op)
	more := show(p.im)
	switch after {
	case clearIt:
		draw.Draw(p.im, at, image.Transparent, image.Point{}, draw.Src)
	case restoreIt:
		p.im = p.back
	}
	return more
}

func gifClip(b []byte, size, most int) (*Clip, error) {
	cfg, err := gif.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	n := gifFrames(bytes.NewReader(b))
	if n < 2 {
		return nil, ErrStill
	}
	if n > maxClipFrames || cfg.Width*cfg.Height > maxShown || n*cfg.Width*cfg.Height > clipPixels/4 {
		return nil, ErrStill // too big to be worth it; it is shown as a still
	}
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	total := time.Duration(0)
	for _, d := range g.Delay {
		total += max(1, time.Duration(d)) * 10 * time.Millisecond
	}
	t := newTaker(image.Pt(cfg.Width, cfg.Height), total, size, most)
	p := newPage(image.Rect(0, 0, cfg.Width, cfg.Height))
	for i, im := range g.Image {
		after := map[byte]int{gif.DisposalBackground: clearIt, gif.DisposalPrevious: restoreIt}[g.Disposal[i]]
		if !p.show(im, im.Bounds(), draw.Over, after, func(f image.Image) bool {
			return t.add(f, time.Duration(g.Delay[i])*10*time.Millisecond)
		}) {
			break
		}
	}
	return t.done()
}

func webpClip(b []byte, size, most int) (*Clip, error) {
	if len(b) < 30 || string(b[12:16]) != "VP8X" || b[20]&2 == 0 {
		return nil, ErrStill
	}
	r := image.Rect(0, 0, 1+u24le(b[24:]), 1+u24le(b[27:]))
	if r.Dx()*r.Dy() > maxShown {
		return nil, ErrTooLarge
	}
	total, frames := time.Duration(0), 0
	each := func(f func(body []byte) bool) {
		for at := 30; at+8 <= len(b); {
			n := int(binary.LittleEndian.Uint32(b[at+4:]))
			body := b[at+8:]
			if n < 0 || n > len(body) {
				return
			}
			if string(b[at:at+4]) == "ANMF" && n > 24 && !f(body[:n]) {
				return
			}
			at += 8 + n + n%2
		}
	}
	each(func(f []byte) bool {
		total += time.Duration(u24le(f[12:])) * time.Millisecond
		frames++
		return frames < maxClipFrames
	})
	if frames < 2 {
		return nil, ErrStill
	}
	t, p := newTaker(r.Size(), total, size, most), newPage(r)
	each(func(f []byte) bool {
		at := image.Rect(0, 0, 1+u24le(f[6:]), 1+u24le(f[9:])).Add(image.Pt(2*u24le(f), 2*u24le(f[3:])))
		if !at.In(r) {
			return true // one damaged frame does not spoil the rest
		}
		im, err := stillWebP(f[16:], at.Dx(), at.Dy())
		if err != nil {
			t.worked += at.Dx() * at.Dy()
			return t.worked < clipPixels
		}
		op, after := draw.Over, keepIt
		if f[15]&2 != 0 {
			op = draw.Src
		}
		if f[15]&1 != 0 {
			after = clearIt
		}
		return p.show(im, at, op, after, func(im image.Image) bool {
			return t.add(im, time.Duration(u24le(f[12:]))*time.Millisecond)
		})
	})
	return t.done()
}

// pngClip reads an animated PNG: each frame is turned into a PNG of its own.
func pngClip(b []byte, size, most int) (*Clip, error) {
	type frame struct{ ctl, data []byte }
	var head, shared []byte
	var frames []frame
	for at := 8; at+12 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[at:]))
		if n < 0 || n > len(b)-at-12 {
			break
		}
		whole, body := b[at:at+12+n], b[at+8:at+8+n]
		switch kind := string(b[at+4 : at+8]); kind {
		case "IHDR":
			head = body
		case "PLTE", "tRNS":
			shared = append(shared, whole...)
		case "fcTL":
			if n < 26 || len(frames) >= maxClipFrames {
				return nil, image.ErrFormat
			}
			frames = append(frames, frame{ctl: body})
		case "IDAT", "fdAT":
			if len(frames) == 0 {
				break // a picture for programs that cannot do this
			}
			if kind == "fdAT" {
				if n < 4 {
					return nil, image.ErrFormat
				}
				body = body[4:]
			}
			f := &frames[len(frames)-1]
			f.data = append(f.data, body...)
		}
		at += 12 + n
	}
	if len(frames) < 2 || len(head) < 13 {
		return nil, ErrStill
	}
	u32 := func(b []byte) int { return int(binary.BigEndian.Uint32(b)) }
	w, h := u32(head), u32(head[4:])
	if w <= 0 || h <= 0 {
		return nil, image.ErrFormat
	}
	if per := 4 * max(1, int(head[8])/8); w > maxShown/h || w*h*per > maxBytes {
		return nil, ErrTooLarge
	}
	delay := func(c []byte) time.Duration {
		num, den := int(binary.BigEndian.Uint16(c[20:])), int(binary.BigEndian.Uint16(c[22:]))
		if den == 0 {
			den = 100
		}
		return time.Duration(num) * time.Second / time.Duration(den)
	}
	total := time.Duration(0)
	for _, f := range frames {
		total += delay(f.ctl)
	}
	r := image.Rect(0, 0, w, h)
	t, p := newTaker(r.Size(), total, size, most), newPage(r)
	for _, f := range frames {
		c := f.ctl
		at := image.Rect(0, 0, u32(c[4:]), u32(c[8:])).Add(image.Pt(u32(c[12:]), u32(c[16:])))
		if at.Empty() || !at.In(r) {
			return nil, image.ErrFormat
		}
		var one bytes.Buffer
		one.WriteString("\x89PNG\r\n\x1a\n")
		chunk := func(kind string, body []byte) {
			_ = binary.Write(&one, binary.BigEndian, uint32(len(body)))
			sum := crc32.NewIEEE()
			_, _ = io.MultiWriter(&one, sum).Write(append([]byte(kind), body...))
			_ = binary.Write(&one, binary.BigEndian, sum.Sum32())
		}
		hd := bytes.Clone(head)
		copy(hd, c[4:12])
		chunk("IHDR", hd)
		one.Write(shared)
		chunk("IDAT", f.data)
		chunk("IEND", nil)
		im, err := png.Decode(&one)
		if err != nil {
			return nil, err
		}
		op := draw.Src
		if c[25] == 1 {
			op = draw.Over
		}
		if !p.show(im, at, op, min(2, int(c[24])), func(im image.Image) bool { return t.add(im, delay(c)) }) {
			break
		}
	}
	return t.done()
}

// IsVideo: would this file need ffmpeg?
func IsVideo(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 16)
	n, _ := io.ReadFull(f, b)
	return isVideo(b[:n])
}

func isVideo(b []byte) bool {
	return bytes.HasPrefix(b, []byte("\x1a\x45\xdf\xa3")) || len(b) > 12 && string(b[4:8]) == "ftyp"
}
