//go:build !windows

package graphics

import (
	"os"

	"golang.org/x/sys/unix"
)

// cellSize is for terminals that do not answer: some tell the system.
func cellSize(f *os.File) (int, int) {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0
	}
	return cellFrom(int(ws.Col), int(ws.Row), int(ws.Xpixel), int(ws.Ypixel))
}

func cellFrom(cols, rows, w, h int) (int, int) {
	if cols < 1 || rows < 1 || w/cols < 4 || h/rows < 6 {
		return 0, 0
	}
	return w / cols, h / rows
}
