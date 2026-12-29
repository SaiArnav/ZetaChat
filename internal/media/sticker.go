package media

import "encoding/binary"

const stickerSize = 512

// isSticker knows the pictures that messengers use as stickers: WebP, 512 by
// 512 pixels and at most half a megabyte.
func isSticker(head []byte, size int64) bool {
	if len(head) < 30 || size > 512<<10 {
		return false
	}
	var w, h int
	switch b := head[20:]; string(head[12:16]) {
	case "VP8X":
		w, h = 1+int(b[4])+int(b[5])<<8+int(b[6])<<16, 1+int(b[7])+int(b[8])<<8+int(b[9])<<16
	case "VP8L":
		n := binary.LittleEndian.Uint32(b[1:])
		w, h = 1+int(n&0x3fff), 1+int(n>>14&0x3fff)
	case "VP8 ":
		w, h = int(binary.LittleEndian.Uint16(b[6:])&0x3fff), int(binary.LittleEndian.Uint16(b[8:])&0x3fff)
	}
	return w == stickerSize && h == stickerSize
}
