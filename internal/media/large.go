package media

import (
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"sync"
)

// A small file can unpack to gigabytes. What others send is looked at before
// it is unpacked; what the user picked only has to keep to maxPixels.
const (
	maxShown = 40_000_000
	maxBytes = 160_000_000 // once unpacked
	maxScans = 100         // of a JPEG; each goes over the whole picture again
	maxFile  = 64 << 20
	large    = 40_000_000 // bytes; of these one at a time
)

var (
	ErrTooLarge = errors.New("it is too large to show here")
	oneLarge    sync.Mutex
)

// unpacked is how much memory a picture takes at most.
func unpacked(cfg image.Config, kind string) int {
	per := 4
	switch cfg.ColorModel {
	case color.GrayModel:
		per = 1
	case color.Gray16Model:
		per = 2
	case color.RGBA64Model, color.NRGBA64Model:
		per = 8
	case color.YCbCrModel:
		if kind == "jpeg" {
			per = 3
		}
	}
	if _, ok := cfg.ColorModel.(color.Palette); ok {
		per = 1
	}
	return cfg.Width * cfg.Height * per
}

// fits looks at a picture that somebody else made.
func fits(f *os.File, cfg image.Config, kind string) error {
	if cfg.Width*cfg.Height > maxShown {
		return ErrTooLarge
	}
	size := unpacked(cfg, kind)
	if kind == "jpeg" {
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if st.Size() > maxFile {
			return ErrTooLarge
		}
		b, err := io.ReadAll(rewind(f))
		if err != nil {
			return err
		}
		n, gradual := scans(b)
		if n > maxScans {
			return ErrTooLarge
		}
		if gradual { // all of it is kept as numbers of 4 bytes until the last scan
			size *= 5
		}
	}
	if size > maxBytes {
		return ErrTooLarge
	}
	return nil
}

// scans counts the scans of a JPEG the way Go's decoder meets them: what
// stands between two parts is passed over.
func scans(b []byte) (n int, gradual bool) {
	for at := 2; at+3 < len(b); {
		if b[at] != 0xff || b[at+1] == 0xff || b[at+1] == 0 || b[at+1] >= 0xd0 && b[at+1] <= 0xd7 {
			at++
			continue
		}
		switch b[at+1] {
		case 0xd9:
			return n, gradual
		case 0xda:
			n++
		case 0xc2:
			gradual = true
		}
		at += 2 + int(b[at+2])<<8 + int(b[at+3])
	}
	return n, gradual
}

// alone waits until no other large picture is being unpacked.
func alone(size int) (done func()) {
	if size < large {
		return func() {}
	}
	oneLarge.Lock()
	return oneLarge.Unlock
}
