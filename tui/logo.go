package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/SaiArnav/ZetaChat/core"
)

// Platform logos are drawn as vector shapes sampled onto a pixel grid
// and rendered with half-blocks (▀): each terminal cell carries two
// vertical pixels (foreground = top, background = bottom), so a
// 28x14-cell logo is a true 28x28-pixel image. Shapes scale cleanly
// to any card size and stay recognizable — unlike the old full-block
// blobs with an emoji phone in the middle.
//
// Coordinates are in unit space [0,1]x[0,1], y down.

type pt struct{ x, y float64 }

// logoPixel returns the colour of one pixel of platform p's logo.
func logoPixel(p core.Platform, x, y float64) string {
	switch p {
	case core.PlatformTelegram:
		return telegramPixel(x, y)
	case core.PlatformWhatsApp:
		return whatsAppPixel(x, y)
	case core.PlatformLocal:
		return localPixel(x, y)
	default:
		return inboxPixel(x, y)
	}
}

// Telegram: white paper plane on a blue disc.
func telegramPixel(x, y float64) string {
	if dist(x, y, 0.5, 0.5) > 0.49 {
		return colBg
	}
	plane := []pt{
		{0.88, 0.13}, // nose
		{0.11, 0.49}, // left wing tip
		{0.39, 0.59}, // inner notch
		{0.33, 0.87}, // bottom tail tip
		{0.52, 0.68}, // fold
		{0.71, 0.83}, // lower wing tip
	}
	if inPolygon(x, y, plane) {
		// Fold crease: a blue slit from the notch toward the nose.
		if distToSegment(x, y, pt{0.39, 0.59}, pt{0.80, 0.21}) < 0.022 {
			return colTelegram
		}
		return "#FFFFFF"
	}
	return colTelegram
}

// WhatsApp: white speech-bubble outline with a phone handset inside,
// on a green disc.
func whatsAppPixel(x, y float64) string {
	if dist(x, y, 0.5, 0.5) > 0.49 {
		return colBg
	}
	// Bubble tail (bottom-left), drawn first so the ring overlaps it.
	tail := []pt{{0.30, 0.66}, {0.22, 0.90}, {0.50, 0.76}}
	if inPolygon(x, y, tail) {
		inner := []pt{{0.335, 0.695}, {0.29, 0.845}, {0.46, 0.745}}
		if inPolygon(x, y, inner) {
			return colWhatsApp
		}
		return "#FFFFFF"
	}
	// Bubble ring.
	d := dist(x, y, 0.5, 0.46)
	if d <= 0.335 && d >= 0.265 {
		return "#FFFFFF"
	}
	// Handset: a thick arc (the receiver curve) with rounded earpiece
	// caps, tilted like the real glyph.
	if handset(x, y) {
		return "#FFFFFF"
	}
	return colWhatsApp
}

// handset reports whether (x,y) is inside the phone-receiver
// silhouette: earpieces at upper-left and lower-right joined by the
// curved body, scaled to sit clear of the bubble ring.
func handset(x, y float64) bool {
	raw := []pt{
		{0.35, 0.27}, {0.46, 0.26}, {0.50, 0.35}, {0.45, 0.42},
		{0.56, 0.53}, {0.65, 0.49}, {0.71, 0.58}, {0.64, 0.68},
		{0.52, 0.66}, {0.38, 0.53}, {0.30, 0.39},
	}
	poly := make([]pt, len(raw))
	for i, q := range raw {
		poly[i] = pt{0.5 + (q.x-0.5)*0.78, 0.47 + (q.y-0.47)*0.78}
	}
	return inPolygon(x, y, poly)
}

// Local: white house with a signal dot, on an amber rounded square.
func localPixel(x, y float64) string {
	if !inRoundedRect(x, y, 0.03, 0.05, 0.97, 0.95, 0.14) {
		return colBg
	}
	// Roof: thick chevron.
	if distToSegment(x, y, pt{0.16, 0.52}, pt{0.5, 0.18}) < 0.055 ||
		distToSegment(x, y, pt{0.5, 0.18}, pt{0.84, 0.52}) < 0.055 {
		return "#FFFFFF"
	}
	// Walls.
	if (x > 0.24 && x < 0.31 || x > 0.69 && x < 0.76) && y > 0.46 && y < 0.84 {
		return "#FFFFFF"
	}
	if y > 0.77 && y < 0.84 && x > 0.24 && x < 0.76 {
		return "#FFFFFF"
	}
	// Signal dot + arc inside.
	if dist(x, y, 0.5, 0.68) < 0.055 {
		return "#FFFFFF"
	}
	d := dist(x, y, 0.5, 0.68)
	if d > 0.12 && d < 0.165 && y < 0.68 {
		return "#FFFFFF"
	}
	return colLocal
}

// Inbox: white envelope on an ember rounded square.
func inboxPixel(x, y float64) string {
	if !inRoundedRect(x, y, 0.03, 0.05, 0.97, 0.95, 0.14) {
		return colBg
	}
	// Envelope body outline.
	const ex0, ey0, ex1, ey1, t = 0.15, 0.27, 0.85, 0.75, 0.055
	if x >= ex0 && x <= ex1 && y >= ey0 && y <= ey1 {
		border := x < ex0+t || x > ex1-t || y < ey0+t || y > ey1-t
		// Flap: two diagonals from the top corners to the centre.
		flap := distToSegment(x, y, pt{ex0, ey0}, pt{0.5, 0.58}) < 0.030 ||
			distToSegment(x, y, pt{ex1, ey0}, pt{0.5, 0.58}) < 0.030
		if border || flap {
			return "#FFFFFF"
		}
		return colAccent
	}
	return colAccent
}

// platformLogo renders p's logo at w cells wide and rows cells tall
// (w x 2*rows pixels) using half-blocks.
func platformLogo(p core.Platform, w, rows int) string {
	if w < 4 {
		w = 4
	}
	if rows < 2 {
		rows = 2
	}
	hPx := rows * 2
	var b strings.Builder
	for row := 0; row < rows; row++ {
		for col := 0; col < w; col++ {
			x := (float64(col) + 0.5) / float64(w)
			yTop := (float64(row*2) + 0.5) / float64(hPx)
			yBot := (float64(row*2+1) + 0.5) / float64(hPx)
			top := logoPixel(p, x, yTop)
			bot := logoPixel(p, x, yBot)
			style := lipgloss.NewStyle().
				Foreground(lipgloss.Color(top)).
				Background(lipgloss.Color(bot))
			b.WriteString(style.Render("▀"))
		}
		if row < rows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func dist(x, y, cx, cy float64) float64 {
	return math.Hypot(x-cx, y-cy)
}

func inPolygon(x, y float64, poly []pt) bool {
	inside := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		xi, yi, xj, yj := poly[i].x, poly[i].y, poly[j].x, poly[j].y
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside
}

func distToSegment(x, y float64, a, b pt) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = ((x-a.x)*dx + (y-a.y)*dy) / l2
		t = math.Max(0, math.Min(1, t))
	}
	return dist(x, y, a.x+t*dx, a.y+t*dy)
}

func inRoundedRect(x, y, x0, y0, x1, y1, r float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	cx := math.Max(x0+r, math.Min(x, x1-r))
	cy := math.Max(y0+r, math.Min(y, y1-r))
	return dist(x, y, cx, cy) <= r
}
