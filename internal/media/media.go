// Package media decides what a file is, so photos arrive as photos and
// voice notes as voice notes. Content decides; the extension only breaks
// ties for formats that cannot be recognised from their first bytes.
package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"math"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/SaiArnav/ZetaChat/core"
)

// maxPixels guards against decompression bombs.
const maxPixels = 100 << 20

var errCrash = errors.New("this file is damaged in a way that nobody expected")

// guard turns a crash while reading a file into an error: strangers send
// files, and one of them must not end the program.
func guard(err *error) {
	if p := recover(); p != nil {
		log.Printf("a file could not be read, the reader crashed: %v", p)
		*err = errCrash
	}
}

type Info struct {
	Kind     core.AttachmentKind
	Mime     string
	Name     string
	Size     int64
	Width    int
	Height   int
	Duration time.Duration
	Thumb    []byte // small JPEG, photos only
	Animated bool   // GIF with more than one frame
}

// Inspect reads just enough of the user's own file to classify it.
func Inspect(path string) (Info, error) { return inspect(path, true) }

// InspectReceived is Inspect for a file that somebody else made.
func InspectReceived(path string) (Info, error) { return inspect(path, false) }

func inspect(path string, own bool) (_ Info, err error) {
	defer guard(&err)
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Info{}, err
	}
	in := Info{Kind: core.KindFile, Name: filepath.Base(path), Size: st.Size()}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	in.Mime = http.DetectContentType(head)
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case in.Mime == "image/webp" && isSticker(head, st.Size()):
		in.Kind, in.Width, in.Height = core.KindSticker, stickerSize, stickerSize
		in.Animated = head[12+3] == 'X' && head[20]&2 != 0
	case strings.HasPrefix(in.Mime, "image/"):
		cfg, kind, err := image.DecodeConfig(rewind(f))
		if err != nil || cfg.Width*cfg.Height > maxPixels {
			break // bmp, ico, broken or absurdly large: send as a file
		}
		in.Kind, in.Width, in.Height = core.KindPhoto, cfg.Width, cfg.Height
		if in.Mime == "image/gif" {
			in.Animated = gifFrames(rewind(f)) > 1
		}
		o := 1
		if in.Mime == "image/jpeg" {
			o = headOrientation(rewind(f))
		}
		if o >= 5 {
			in.Width, in.Height = in.Height, in.Width
		}
		if !own && fits(f, cfg, kind) != nil {
			break // a photo, but not one to unpack
		}
		defer alone(unpacked(cfg, kind))()
		if im, _, err := image.Decode(quickly(f, kind)); err == nil {
			in.Thumb = thumbnail(upright(im, o))
		} else {
			in.Kind = core.KindFile
		}
	case len(head) > 12 && string(head[4:8]) == "ftyp":
		in.Kind, in.Mime = core.KindVideo, "video/mp4"
		switch brand := string(head[8:12]); {
		case strings.HasPrefix(brand, "M4A"), strings.HasPrefix(brand, "M4B"), ext == ".m4a":
			in.Kind, in.Mime = core.KindAudio, "audio/mp4"
		case brand == "qt  ":
			in.Mime = "video/quicktime"
		case strings.HasPrefix(brand, "3g"):
			in.Mime = "video/3gpp"
		case strings.HasPrefix(brand, "hei"), strings.HasPrefix(brand, "mif"), strings.HasPrefix(brand, "avif"):
			in.Kind, in.Mime = core.KindFile, "image/heic"
		}
		if in.Kind != core.KindFile {
			in.Width, in.Height, in.Duration = mp4Info(f, st.Size())
		}
	case bytes.HasPrefix(head, []byte("OggS")):
		in.Kind, in.Mime = core.KindAudio, "audio/ogg"
		if bytes.Contains(head, []byte("OpusHead")) {
			in.Kind, in.Mime = core.KindVoice, "audio/ogg; codecs=opus"
			in.Duration = opusDuration(f, st.Size())
		}
	case bytes.HasPrefix(head, []byte("ID3")), ext == ".mp3" && len(head) > 1 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		in.Kind, in.Mime = core.KindAudio, "audio/mpeg"
	case ext == ".aac" && len(head) > 1 && head[0] == 0xff && head[1]&0xf0 == 0xf0:
		in.Kind, in.Mime = core.KindAudio, "audio/aac"
	case strings.HasPrefix(in.Mime, "video/"):
		in.Kind = core.KindVideo
	case strings.HasPrefix(in.Mime, "audio/"):
		in.Kind = core.KindAudio
	case in.Mime == "application/octet-stream" || in.Mime == "application/zip":
		// Office files are zips; the extension knows better.
		if m := mime.TypeByExtension(ext); m != "" && !isMedia(m) {
			in.Mime = m
		}
	}
	return in, nil
}

func isMedia(m string) bool {
	return strings.HasPrefix(m, "image/") || strings.HasPrefix(m, "video/") || strings.HasPrefix(m, "audio/")
}

func rewind(f *os.File) io.Reader {
	_, _ = f.Seek(0, io.SeekStart)
	return f
}

// quickly is rewind for a whole picture. The WebP library reads single bytes,
// and at the end of a cut file it asks again for every pixel: from the disk
// that takes minutes, from memory a moment.
func quickly(f *os.File, kind string) io.Reader {
	if kind != "webp" {
		return rewind(f)
	}
	b, err := io.ReadAll(io.LimitReader(rewind(f), maxFile))
	if err != nil {
		return rewind(f)
	}
	return bytes.NewReader(b)
}

// gifFrames counts image descriptors without decoding pixels.
func gifFrames(r io.Reader) int {
	b, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil || len(b) < 13 {
		return 0
	}
	at := 13
	if b[10]&0x80 != 0 {
		at += 3 << (b[10]&7 + 1)
	}
	skip := func() {
		for at < len(b) && b[at] != 0 {
			at += int(b[at]) + 1
		}
		at++
	}
	frames := 0
	for at < len(b) {
		switch b[at] {
		case 0x21:
			at += 2
			skip()
		case 0x2c:
			frames++
			if at+9 >= len(b) {
				return frames
			}
			flags := b[at+9]
			at += 10
			if flags&0x80 != 0 {
				at += 3 << (flags&7 + 1)
			}
			at++
			skip()
		default:
			return frames
		}
	}
	return frames
}

// Fit makes w by h smaller, so that no side is longer than max.
func Fit(w, h, max int) (int, int) {
	if w <= max && h <= max {
		return w, h
	}
	if w >= h {
		return max, atLeast1(h * max / w)
	}
	return atLeast1(w * max / h), max
}

func atLeast1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

// Scale draws im into a w×h image on white, so transparency stays legible.
func Scale(im image.Image, w, h int) *image.RGBA { return ScalePart(im, im.Bounds(), w, h) }

// ScalePart resizes a part of a picture. Every pixel counts: a resize that
// skips pixels makes text in a photo unreadable.
func ScalePart(im image.Image, part image.Rectangle, w, h int) *image.RGBA {
	return ScaleOn(im, part, w, h, color.White)
}

// ScaleOn is ScalePart with another colour behind what is transparent.
func ScaleOn(im image.Image, part image.Rectangle, w, h int, on color.Color) *image.RGBA {
	return scale(xdraw.BiLinear, im, part, w, h, on)
}

// Rough is quick and coarse, for what is replaced a moment later.
func Rough(im image.Image, part image.Rectangle, w, h int) *image.RGBA {
	return scale(xdraw.ApproxBiLinear, im, part, w, h, color.White)
}

func scale(by xdraw.Scaler, im image.Image, part image.Rectangle, w, h int, on color.Color) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), image.NewUniform(on), image.Point{}, draw.Src)
	by.Scale(out, out.Bounds(), im, part, draw.Over, nil)
	return out
}

func thumbnail(im image.Image) []byte {
	w, h := Fit(im.Bounds().Dx(), im.Bounds().Dy(), 100)
	var b bytes.Buffer
	if jpeg.Encode(&b, Scale(im, w, h), &jpeg.Options{Quality: 60}) != nil {
		return nil
	}
	return b.Bytes()
}

// Decode opens a picture that somebody else may have made.
func Decode(path string) (image.Image, error) { return decode(path, false) }

// DecodeOwn opens a picture of the user's own, refusing only absurd dimensions.
func DecodeOwn(path string) (image.Image, error) { return decode(path, true) }

func decode(path string, own bool) (_ image.Image, err error) {
	defer guard(&err)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, kind, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, ErrTooLarge
	}
	if !own {
		if err := fits(f, cfg, kind); err != nil {
			return nil, err
		}
	}
	defer alone(unpacked(cfg, kind))()
	im, format, err := image.Decode(quickly(f, kind))
	if err != nil && kind == "webp" {
		return firstFrame(rewind(f))
	}
	if err == nil && format == "jpeg" {
		im = upright(im, headOrientation(rewind(f)))
	}
	return im, err
}

// JPEG converts any supported image to a JPEG no larger than max pixels on
// its long side. WhatsApp phones only show JPEG reliably as a photo.
func JPEG(path string, max int) (data []byte, w, h int, err error) {
	im, err := DecodeOwn(path)
	if err != nil {
		return nil, 0, 0, err
	}
	w, h = Fit(im.Bounds().Dx(), im.Bounds().Dy(), max)
	var b bytes.Buffer
	small := Scale(im, w, h)
	// JPEG has no transparency; on white it looks as it did in a chat.
	page := image.NewRGBA(small.Bounds())
	draw.Draw(page, page.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(page, page.Rect, small, image.Point{}, draw.Over)
	err = jpeg.Encode(&b, page, &jpeg.Options{Quality: 88})
	return b.Bytes(), w, h, err
}

// mp4Info walks top-level boxes for moov/mvhd/tkhd.
func mp4Info(f io.ReaderAt, size int64) (w, h int, d time.Duration) {
	var walk func(at, end int64, depth int)
	walk = func(at, end int64, depth int) {
		var hdr [16]byte
		for at+8 <= end {
			if _, err := f.ReadAt(hdr[:8], at); err != nil {
				return
			}
			n, body := int64(binary.BigEndian.Uint32(hdr[:])), at+8
			if n == 1 {
				if _, err := f.ReadAt(hdr[8:], at+8); err != nil {
					return
				}
				n, body = int64(binary.BigEndian.Uint64(hdr[8:])), at+16
			} else if n == 0 {
				n = end - at
			}
			if n < 8 || at+n > end {
				return
			}
			switch string(hdr[4:8]) {
			case "moov", "trak":
				if depth < 3 {
					walk(body, at+n, depth+1)
				}
			case "mvhd":
				b := make([]byte, 32)
				if _, err := f.ReadAt(b, body); err != nil {
					return
				}
				scale, dur := uint64(binary.BigEndian.Uint32(b[12:])), uint64(binary.BigEndian.Uint32(b[16:]))
				if b[0] == 1 {
					scale, dur = uint64(binary.BigEndian.Uint32(b[20:])), binary.BigEndian.Uint64(b[24:])
				}
				if scale > 0 && dur/scale < 1<<20 {
					d = time.Duration(float64(dur) / float64(scale) * float64(time.Second))
				}
			case "tkhd":
				b := make([]byte, 8)
				if _, err := f.ReadAt(b, at+n-8); err != nil {
					return
				}
				if tw, th := int(binary.BigEndian.Uint32(b)>>16), int(binary.BigEndian.Uint32(b[4:])>>16); tw > 0 && th > 0 && w == 0 {
					w, h = tw, th
				}
			}
			at += n
		}
	}
	walk(0, size, 0)
	return
}

// opusDuration reads the last page's granule position (48 kHz samples).
func opusDuration(f io.ReaderAt, size int64) time.Duration {
	n := size
	if n > 64<<10 {
		n = 64 << 10
	}
	b := make([]byte, n)
	if _, err := f.ReadAt(b, size-n); err != nil && err != io.EOF {
		return 0
	}
	i := bytes.LastIndex(b, []byte("OggS"))
	if i < 0 || i+14 > len(b) {
		return 0
	}
	g := binary.LittleEndian.Uint64(b[i+6:])
	if g > 48000*86400 {
		return 0
	}
	return time.Duration(g) * time.Second / 48000
}

// CleanPath turns what a terminal pastes when a file is dropped on it
// (quoted, backslash-escaped, file:// URL, ~) into a path to an existing
// regular file, or "" when the text is not one.
func CleanPath(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "\n\r\x00") {
		return ""
	}
	try := []string{s}
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		try = []string{s[1 : len(s)-1]}
	}
	link := s
	if runtime.GOOS == "windows" && strings.HasPrefix(s, "file://") && len(s) > 8 && s[8] == ':' {
		link = "file:///" + s[7:] // file://C:/ would read C as a computer's name
	}
	if u, err := url.Parse(link); err == nil && u.Scheme == "file" {
		p := u.Path
		if runtime.GOOS == "windows" {
			p = strings.TrimPrefix(p, "/")
		}
		try = append(try, filepath.FromSlash(p))
	}
	if runtime.GOOS != "windows" && strings.Contains(s, `\`) {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			b.WriteByte(s[i])
		}
		try = append(try, b.String())
	}
	if strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			try = append(try, filepath.Join(home, s[2:]))
		}
	}
	for _, p := range try {
		// A bare word that happens to match a file here is a message.
		if !strings.ContainsAny(p, `/\`) {
			continue
		}
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// Round cuts an oval out of a picture and puts it on a colour, with a little
// room around it. In a picture made for character cells that are not square,
// that is a circle on screen.
func Round(im *image.RGBA, on color.RGBA) {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	r := float64(min(w, h)) / 2 * .97
	for y := range h {
		for x := range w {
			dx, dy := (float64(x)+.5)/float64(w)*2-1, (float64(y)+.5)/float64(h)*2-1
			in := min(1, max(0, (.97-math.Sqrt(dx*dx+dy*dy))*r+.5))
			p := im.Pix[im.PixOffset(x, y):][:4]
			for i, b := range [4]uint8{on.R, on.G, on.B, 255} {
				p[i] = uint8(float64(p[i])*in + float64(b)*(1-in) + .5)
			}
		}
	}
}

// Portrait makes a profile photo out of a picture: a JPEG with no side longer
// than side, and none of the hidden data of the original.
func Portrait(path string, side int) ([]byte, error) {
	im, err := DecodeOwn(path)
	if err != nil {
		return nil, err
	}
	w, h := Fit(im.Bounds().Dx(), im.Bounds().Dy(), side)
	return portrait(im, im.Bounds(), w, h)
}

// Square is Portrait for services that take only squares: it keeps the middle.
func Square(path string, side int) ([]byte, error) {
	im, err := DecodeOwn(path)
	if err != nil {
		return nil, err
	}
	r := im.Bounds()
	n := min(r.Dx(), r.Dy())
	r.Min = r.Min.Add(image.Pt((r.Dx()-n)/2, (r.Dy()-n)/2))
	r.Max = r.Min.Add(image.Pt(n, n))
	return portrait(im, r, side, side)
}

func portrait(im image.Image, part image.Rectangle, w, h int) ([]byte, error) {
	var out bytes.Buffer
	err := jpeg.Encode(&out, ScalePart(im, part, w, h), &jpeg.Options{Quality: 88})
	return out.Bytes(), err
}
