package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"io"

	"golang.org/x/image/webp"
)

// firstFrame makes a still picture of a moving WebP, which Go's decoder
// refuses. Frames that show nothing yet are passed over.
func firstFrame(r io.Reader) (image.Image, error) {
	b, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return nil, err
	}
	if len(b) < 30 || string(b[8:16]) != "WEBPVP8X" || b[20]&2 == 0 {
		return nil, image.ErrFormat
	}
	page := image.Rect(0, 0, 1+u24le(b[24:]), 1+u24le(b[27:]))
	if page.Dx()*page.Dy() > maxShown {
		return nil, ErrTooLarge
	}
	var last image.Image
	worked := 0
	for at := 30; at+8 <= len(b); {
		n := int(binary.LittleEndian.Uint32(b[at+4:]))
		body := b[at+8:]
		if n > len(body) {
			break
		}
		if string(b[at:at+4]) == "ANMF" && n > 16 {
			if worked += page.Dx() * page.Dy(); worked > clipPixels {
				break
			}
			pos := image.Pt(2*u24le(body), 2*u24le(body[3:]))
			size := image.Rect(0, 0, 1+u24le(body[6:]), 1+u24le(body[9:])).Add(pos)
			if im, err := stillWebP(body[16:n], size.Dx(), size.Dy()); err == nil && size.In(page) {
				out := image.NewNRGBA(page)
				draw.Draw(out, size, im, im.Bounds().Min, draw.Src)
				if last = out; seen(out) {
					return out, nil
				}
			}
		}
		at += 8 + n + n%2
	}
	if last == nil {
		return nil, image.ErrFormat
	}
	return last, nil
}

// stillWebP decodes the inside of one frame as a file of its own.
func stillWebP(frame []byte, w, h int) (image.Image, error) {
	if w*h > maxShown || len(frame) < 8 {
		return nil, image.ErrFormat
	}
	f := []byte("RIFF\x00\x00\x00\x00WEBP")
	if string(frame[:4]) == "ALPH" {
		f = append(f, "VP8X\x0a\x00\x00\x00\x10\x00\x00\x00"...)
		f = append(f, byte(w-1), byte((w-1)>>8), byte((w-1)>>16), byte(h-1), byte((h-1)>>8), byte((h-1)>>16))
	}
	f = append(f, frame...)
	binary.LittleEndian.PutUint32(f[4:], uint32(len(f)-8))
	// What is inside may be larger than the frame says.
	if c, err := webp.DecodeConfig(bytes.NewReader(f)); err == nil && c.Width*c.Height > maxShown {
		return nil, ErrTooLarge
	}
	return webp.Decode(bytes.NewReader(f))
}

func u24le(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

func seen(im *image.NRGBA) bool {
	for i := 3; i < len(im.Pix); i += 4 {
		if im.Pix[i] > 127 {
			return true
		}
	}
	return false
}
