package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"sort"
	"strconv"
	"strings"
)

// A pet drawn as a real image over its cells, for terminals that support
// the Kitty graphics protocol or Sixel. The cells underneath stay blank
// background, so the frame's geometry never depends on the image.
type graphic struct {
	rect  Rect
	img   *image.RGBA
	proto string
	clear Rect  // area blanked first, so a moved pet leaves no ghost image
	bg    Color // background for the blanking
}

// blit draws img into rect as anti-aliased quadrant cells: each cell is
// 2x2 sub-pixels in its two dominant colours, area-averaged from the
// smooth image. This is the fallback where no graphics protocol exists.
func (c *Canvas) blit(r Rect, img *image.RGBA) {
	b := img.Bounds()
	sample := func(cx, cy int) (Color, float64) {
		x0, x1 := b.Min.X+cx*b.Dx()/(r.W*2), b.Min.X+(cx+1)*b.Dx()/(r.W*2)
		y0, y1 := b.Min.Y+cy*b.Dy()/(r.H*2), b.Min.Y+(cy+1)*b.Dy()/(r.H*2)
		var sr, sg, sb, sa, n float64
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				p := img.RGBAAt(x, y)
				a := float64(p.A) / 255
				sr, sg, sb, sa, n = sr+float64(p.R)*a, sg+float64(p.G)*a, sb+float64(p.B)*a, sa+a, n+1
			}
		}
		if n == 0 || sa/n < 0.3 {
			return 0, 0
		}
		return rgb(uint32(sr/sa)<<16 | uint32(sg/sa)<<8 | uint32(sb/sa)), sa / n
	}
	// Quadrant glyphs by bits: top-left, top-right, bottom-left, bottom-right.
	glyphs := [16]string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}
	for cy := 0; cy < r.H; cy++ {
		for cx := 0; cx < r.W; cx++ {
			cellBg := Color(0)
			if p := c.at(r.X+cx, r.Y+cy); p != nil {
				cellBg = p.st.BG
			}
			var sub [4]Color
			for i, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				col, a := sample(cx*2+d[0], cy*2+d[1])
				if col != 0 && cellBg != 0 {
					col = mix(cellBg, col, a)
				}
				if col == 0 {
					col = cellBg
				}
				sub[i] = col
			}
			// The two dominant colours (quantised so near shades merge).
			counts := map[Color]int{}
			for _, col := range sub {
				counts[col]++
			}
			// Deterministic: most frequent, ties by colour value.
			cols := make([]Color, 0, len(counts))
			for col := range counts {
				cols = append(cols, col)
			}
			sort.Slice(cols, func(i, j int) bool {
				if counts[cols[i]] != counts[cols[j]] {
					return counts[cols[i]] > counts[cols[j]]
				}
				return cols[i] < cols[j]
			})
			first := cols[0]
			var second Color
			if len(cols) > 1 {
				second = cols[1]
			}
			if second == 0 {
				if first != cellBg {
					c.put(r.X+cx, r.Y+cy, " ", 1, Style{BG: first})
				}
				continue
			}
			near := func(a, b Color) int {
				ar, ag, ab := a.parts()
				br, bg, bb := b.parts()
				return abs(ar-br) + abs(ag-bg) + abs(ab-bb)
			}
			bits := 0
			for i, col := range sub {
				if near(col, first) <= near(col, second) {
					bits |= 1 << i
				}
			}
			if bits == 15 {
				c.put(r.X+cx, r.Y+cy, " ", 1, Style{BG: first})
			} else if bits != 0 {
				c.put(r.X+cx, r.Y+cy, glyphs[bits], 1, Style{FG: first, BG: second})
			}
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (c *Canvas) graphic(r Rect, img *image.RGBA, proto string, clear Rect, bg Color) {
	c.graphics = append(c.graphics, graphic{r, img, proto, clear, bg})
}

// Sixel graphics are emitted INLINE, sliced into one band per text
// row, at the end of that row's line in the frame. This is the only
// architecture that survives Windows Terminal/ConPTY + Bubble Tea:
//
//   - A whole-image overlay after the frame (crab-v4/v5) makes the
//     terminal advance the cursor below the image; an image touching
//     the bottom rows scrolls the alt screen, Bubble Tea's repaint
//     then stacks footers and ConPTY re-emits image slices tall.
//   - DECSDM (?80) does not save us: Windows Terminal does not
//     implement it, and v5 sent it the wrong way (?80l is the
//     scrolling/reset sense).
//   - A one-row band advances the cursor exactly one row; ESC[A
//     puts it back on the same line, so the renderer's line count
//     and cursor model stay exact. Bands are never emitted on the
//     last row, so the advance can never scroll.
//   - Bubble Tea's standard renderer skips unchanged lines, so
//     static logos are emitted once, not every frame; a row whose
//     text changes repaints and re-emits its band, and text written
//     over old sixel cells erases them (no ghost, no cache needed).
func (c *Canvas) encodeRowBands(b *strings.Builder, y int) {
	for _, g := range c.graphics {
		if g.proto == "kitty" || y < g.rect.Y || y >= g.rect.Y+g.rect.H || y >= c.H-1 {
			continue
		}
		imgH := g.img.Bounds().Dy()
		bandH := imgH / max(1, g.rect.H) / 6 * 6
		if bandH < 6 {
			continue
		}
		top := g.img.Bounds().Min.Y + (y-g.rect.Y)*bandH
		band := g.img.SubImage(image.Rect(g.img.Bounds().Min.X, top, g.img.Bounds().Max.X, top+bandH))
		fmt.Fprintf(b, "\x1b[%dG", g.rect.X+1)
		b.WriteString(sixelImage(band.(*image.RGBA)))
		b.WriteString("\x1b[A")
	}
}

// encodeKitty appends Kitty-protocol images after the frame with
// C=1 (cursor does not move) and a stable id per rect, so a repaint
// replaces the placement instead of stacking a new one.
func (c *Canvas) encodeKitty(b *strings.Builder) {
	for _, g := range c.graphics {
		if g.proto != "kitty" {
			continue
		}
		fmt.Fprintf(b, "\x1b[%d;%dH", g.rect.Y+1, g.rect.X+1)
		b.WriteString(kittyImage(g.img, g.rect.W, g.rect.H, g.rect))
	}
}

func kittyImage(img *image.RGBA, cols, rows int, rects ...Rect) string {
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return ""
	}
	data := base64.StdEncoding.EncodeToString(buf.Bytes())
	var b strings.Builder
	for i := 0; i < len(data); i += 4096 {
		end := min(i+4096, len(data))
		more := 0
		if end < len(data) {
			more = 1
		}
		if i == 0 {
			id := 1
			if len(rects) > 0 {
				r := rects[0]
				id = 1 + (r.X*131+r.Y*17+r.W*7+r.H)%100000
			}
			fmt.Fprintf(&b, "\x1b_Ga=T,f=100,c=%d,r=%d,C=1,i=%d,m=%d;", cols, rows, id, more)
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;", more)
		}
		b.WriteString(data[i:end])
		b.WriteString("\x1b\\")
	}
	return b.String()
}

// sixelImage encodes img as a Sixel string. The crab sprite uses few
// colours (exact palette); smooth logo images have more than Sixel's
// 255, so those are median-cut quantised instead of overflowing.
// Translucent pixels are dropped.
func sixelImage(img *image.RGBA) string {
	b := img.Bounds()
	effH := b.Dy() / 6 * 6
	if effH < 6 {
		effH = b.Dy()
	}
	keys := make([]uint32, b.Dx()*b.Dy())
	seen := map[uint32]bool{}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			p := img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			if p.A < 128 {
				keys[y*b.Dx()+x] = 1 << 24 // transparent sentinel
				continue
			}
			key := uint32(p.R)<<16 | uint32(p.G)<<8 | uint32(p.B)
			keys[y*b.Dx()+x] = key
			seen[key] = true
		}
	}
	var colors []uint32
	palette := map[uint32]int{}
	if len(seen) <= 255 {
		for key := range seen {
			palette[key] = len(colors)
			colors = append(colors, key)
		}
	} else {
		colors = medianCut(seen, 255)
		for key := range seen {
			best, bestD := 0, 1<<30
			for i, c := range colors {
				dr := int(key>>16&255) - int(c>>16&255)
				dg := int(key>>8&255) - int(c>>8&255)
				db := int(key&255) - int(c&255)
				if d := dr*dr + dg*dg + db*db; d < bestD {
					best, bestD = i, d
				}
			}
			palette[key] = best
		}
	}
	idx := make([]int, len(keys))
	for i, key := range keys {
		if key == 1<<24 {
			idx[i] = -1
		} else {
			idx[i] = palette[key]
		}
	}
	var s strings.Builder
	// DCS ... q, raster attributes (pan/pad 1, exact pixel size), palette,
	// sixel bands, ST. This is the form Windows Terminal 1.22+ accepts.
	// P2=1: transparent background. P2=0 (plain "ESC P q") paints
	// opaque black behind the image — the black columns in crab-v4.
	s.WriteString("\x1bP0;1;0q")
	fmt.Fprintf(&s, "\"1;1;%d;%d", b.Dx(), effH)
	for i, key := range colors {
		fmt.Fprintf(&s, "#%d;2;%d;%d;%d", i, (key>>16&255)*100/255, (key>>8&255)*100/255, (key&255)*100/255)
	}
	for band := 0; band*6 < effH; band++ {
		for ci := range colors {
			s.WriteByte('#')
			s.WriteString(strconv.Itoa(ci))
			run, runCh := 0, byte(0)
			flush := func() {
				if run == 0 {
					return
				}
				if run > 3 {
					// Sixel repeat is !count<char>; omitting the char
					// made Windows Terminal render garbage.
					fmt.Fprintf(&s, "!%d%c", run, runCh)
				} else {
					s.WriteString(strings.Repeat(string(runCh), run))
				}
				run = 0
			}
			for x := 0; x < b.Dx(); x++ {
				bits := 0
				for dy := 0; dy < 6; dy++ {
					y := band*6 + dy
					if y < effH && idx[y*b.Dx()+x] == ci {
						bits |= 1 << dy
					}
				}
				ch := byte('?' + bits)
				if ch == runCh {
					run++
				} else {
					flush()
					run, runCh = 1, ch
				}
			}
			flush()
			s.WriteByte('$')
		}
		s.WriteByte('-')
	}
	s.WriteString("\x1b\\")
	return s.String()
}

// medianCut picks up to n representative colours from the set.
func medianCut(seen map[uint32]bool, n int) []uint32 {
	type box struct{ cols []uint32 }
	all := make([]uint32, 0, len(seen))
	for c := range seen {
		all = append(all, c)
	}
	boxes := []box{{all}}
	channel := func(c uint32, ch int) int { return int(c >> (16 - 8*ch) & 255) }
	for len(boxes) < n {
		// Split the box with the widest channel range.
		bi, bch, bspan := -1, 0, -1
		for i, bx := range boxes {
			if len(bx.cols) < 2 {
				continue
			}
			for ch := 0; ch < 3; ch++ {
				lo, hi := 255, 0
				for _, c := range bx.cols {
					v := channel(c, ch)
					lo, hi = min(lo, v), max(hi, v)
				}
				if hi-lo > bspan {
					bi, bch, bspan = i, ch, hi-lo
				}
			}
		}
		if bi < 0 {
			break
		}
		cols := boxes[bi].cols
		sort.Slice(cols, func(i, j int) bool { return channel(cols[i], bch) < channel(cols[j], bch) })
		mid := len(cols) / 2
		boxes = append(boxes[:bi], append([]box{{cols[:mid]}, {cols[mid:]}}, boxes[bi+1:]...)...)
	}
	out := make([]uint32, 0, len(boxes))
	for _, bx := range boxes {
		var r, g, b int
		for _, c := range bx.cols {
			r += int(c >> 16 & 255)
			g += int(c >> 8 & 255)
			b += int(c & 255)
		}
		m := len(bx.cols)
		out = append(out, uint32(r/m)<<16|uint32(g/m)<<8|uint32(b/m))
	}
	return out
}
