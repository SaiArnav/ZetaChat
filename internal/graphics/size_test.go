//go:build !windows

package graphics

import "testing"

func TestCellSizeFromWindow(t *testing.T) {
	for _, c := range []struct{ cols, rows, w, h, cw, ch int }{
		{120, 35, 1080, 665, 9, 19}, {120, 35, 0, 0, 0, 0}, {0, 0, 1080, 665, 0, 0}, {120, 35, 130, 40, 0, 0},
	} {
		if w, h := cellFrom(c.cols, c.rows, c.w, c.h); w != c.cw || h != c.ch {
			t.Errorf("%+v: %d %d", c, w, h)
		}
	}
}
