package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
)

var errJPEG = errors.New("this JPEG is damaged")

// segments walks through a JPEG. Compressed data belongs to the part before
// it. What follows the end of the picture is not visited.
func segments(b []byte, visit func(marker byte, whole []byte) (more bool)) error {
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return errJPEG
	}
	for at := 2; at+4 <= len(b); {
		if b[at] != 0xff {
			return errJPEG
		}
		if b[at+1] == 0xff { // padding
			at++
			continue
		}
		marker := b[at+1]
		end := at + 2 + int(binary.BigEndian.Uint16(b[at+2:]))
		if end > len(b) {
			return errJPEG
		}
		if marker == 0xda { // picture data until the next real marker
			for ; end+1 < len(b); end++ {
				if n := b[end+1]; b[end] == 0xff && n != 0 && n != 0xff && (n < 0xd0 || n > 0xd7) {
					break
				}
			}
		}
		if !visit(marker, b[at:end]) {
			return nil
		}
		if marker == 0xda && end+1 < len(b) && b[end+1] == 0xd9 {
			return nil
		}
		at = end
	}
	return errJPEG
}

// orientation is how a camera held the picture, 1 to 8, from a JPEG's EXIF.
func orientation(b []byte) int {
	o := 1
	_ = segments(b, func(marker byte, s []byte) bool {
		if marker == 0xda {
			return false
		}
		if s = s[4:]; marker != 0xe1 || len(s) < 14 || string(s[:6]) != "Exif\x00\x00" {
			return true
		}
		s = s[6:]
		var order binary.ByteOrder = binary.BigEndian
		if s[0] == 'I' {
			order = binary.LittleEndian
		}
		at := int(order.Uint32(s[4:]))
		if at < 8 || at+2 > len(s) {
			return false
		}
		n := int(order.Uint16(s[at:]))
		for at += 2; n > 0 && at+12 <= len(s); n, at = n-1, at+12 {
			if order.Uint16(s[at:]) == 0x0112 {
				if v := int(order.Uint16(s[at+8:])); v >= 1 && v <= 8 {
					o = v
				}
			}
		}
		return false
	})
	return o
}

// headOrientation reads only the start of a file, where cameras put it.
func headOrientation(r io.Reader) int {
	b, _ := io.ReadAll(io.LimitReader(r, 256<<10))
	return orientation(b)
}

// upright undoes the way the camera was held.
func upright(im image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return im
	}
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(src, src.Rect, im, b.Min, draw.Src)
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			sx, sy := x, y
			if o >= 5 {
				sx, sy = y, x
			}
			if o == 2 || o == 3 || o == 7 || o == 8 {
				sx = w - 1 - sx
			}
			if o == 3 || o == 4 || o == 6 || o == 7 {
				sy = h - 1 - sy
			}
			copy(dst.Pix[dst.PixOffset(x, y):][:4], src.Pix[src.PixOffset(sx, sy):][:4])
		}
	}
	return dst
}

// CleanJPEG is a JPEG as it may be sent to people: upright, and without what
// the camera wrote into it, such as the place. The picture itself is not
// compressed again unless it has to be turned.
func CleanJPEG(path string) (data []byte, w, h int, err error) {
	defer guard(&err)
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, err
	}
	if o := orientation(b); o > 1 {
		im, err := Decode(path)
		if err != nil {
			return nil, 0, 0, err
		}
		var out bytes.Buffer
		err = jpeg.Encode(&out, im, &jpeg.Options{Quality: 92})
		return out.Bytes(), im.Bounds().Dx(), im.Bounds().Dy(), err
	}
	out := []byte{0xff, 0xd8}
	err = segments(b, func(marker byte, s []byte) bool {
		// 0: JFIF, 2: colour profile, 14: how colours are stored.
		if app := marker >= 0xe0 && marker <= 0xef; !(app && marker != 0xe0 && marker != 0xe2 && marker != 0xee) && marker != 0xfe {
			out = append(out, s...)
		}
		return true
	})
	if err != nil {
		return nil, 0, 0, err
	}
	out = append(out, 0xff, 0xd9)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	return out, cfg.Width, cfg.Height, err
}
