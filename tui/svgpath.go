package tui

import (
	"math"
	"strconv"
	"strings"
)

// Actual brand logo outlines (Simple Icons, CC0; see
// THIRD_PARTY_LICENSES.md), rasterised smoothly like the pet image:
// a real image via Kitty/Sixel where supported, anti-aliased quadrant
// cells elsewhere. Not hand-drawn pixel marks.
const telegramPath = "M11.944 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.056 0zm4.962 7.224c.1-.002.321.023.465.14a.506.506 0 0 1 .171.325c.016.093.036.306.02.472-.18 1.898-.962 6.502-1.36 8.627-.168.9-.499 1.201-.82 1.23-.696.065-1.225-.46-1.9-.902-1.056-.693-1.653-1.124-2.678-1.8-1.185-.78-.417-1.21.258-1.91.177-.184 3.247-2.977 3.307-3.23.007-.032.014-.15-.056-.212s-.174-.041-.249-.024c-.106.024-1.793 1.14-5.061 3.345-.48.33-.913.49-1.302.48-.428-.008-1.252-.241-1.865-.44-.752-.245-1.349-.374-1.297-.789.027-.216.325-.437.893-.663 3.498-1.524 5.83-2.529 6.998-3.014 3.332-1.386 4.025-1.627 4.476-1.635z"

const whatsappPath = "M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413Z"

// svgShape flattens an SVG path (24x24 viewBox) into polygons and
// reports coverage by the nonzero winding rule.
type svgShape struct {
	polys [][][2]float64
	col   Color
}

func (s svgShape) contains(x, y float64) bool {
	wind := 0
	for _, poly := range s.polys {
		for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
			x1, y1, x2, y2 := poly[j][0], poly[j][1], poly[i][0], poly[i][1]
			if y1 <= y {
				if y2 > y && (x2-x1)*(y-y1)-(x-x1)*(y2-y1) > 0 {
					wind++
				}
			} else if y2 <= y && (x2-x1)*(y-y1)-(x-x1)*(y2-y1) < 0 {
				wind--
			}
		}
	}
	return wind != 0
}

func parseSVGPath(d string, col Color) svgShape {
	var polys [][][2]float64
	var cur [][2]float64
	var cx, cy, sx, sy, px, py float64
	var cmd byte
	nums := []float64{}
	i := 0
	next := func() (float64, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i >= len(d) || (d[i] >= 'A' && d[i] <= 'Z') || (d[i] >= 'a' && d[i] <= 'z') {
			return 0, false
		}
		j := i
		if d[j] == '-' || d[j] == '+' {
			j++
		}
		dot := false
		for j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.' && !dot) {
			if d[j] == '.' {
				dot = true
			}
			j++
		}
		v, _ := strconv.ParseFloat(d[i:j], 64)
		i = j
		return v, true
	}
	_ = nums
	nextFlag := func() bool {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i < len(d) && (d[i] == '0' || d[i] == '1') {
			v := d[i] == '1'
			i++
			return v
		}
		return false
	}
	line := func(x, y float64) { cur = append(cur, [2]float64{x, y}); cx, cy = x, y }
	cubic := func(x1, y1, x2, y2, x, y float64) {
		x0, y0 := cx, cy
		for k := 1; k <= 16; k++ {
			t := float64(k) / 16
			u := 1 - t
			line(u*u*u*x0+3*u*u*t*x1+3*u*t*t*x2+t*t*t*x,
				u*u*u*y0+3*u*u*t*y1+3*u*t*t*y2+t*t*t*y)
		}
		px, py = x2, y2
	}
	quad := func(x1, y1, x, y float64) {
		x0, y0 := cx, cy
		for k := 1; k <= 12; k++ {
			t := float64(k) / 12
			u := 1 - t
			line(u*u*x0+2*u*t*x1+t*t*x, u*u*y0+2*u*t*y1+t*t*y)
		}
		px, py = x1, y1
	}
	arc := func(rx, ry, rot float64, large, sweep bool, x, y float64) {
		// Endpoint to centre parametrisation (SVG 1.1 F.6.5), no rotation
		// in these icons beyond 0.
		x0, y0 := cx, cy
		dx, dy := (x0-x)/2, (y0-y)/2
		rx, ry = math.Abs(rx), math.Abs(ry)
		lam := dx*dx/(rx*rx) + dy*dy/(ry*ry)
		if lam > 1 {
			rx, ry = rx*math.Sqrt(lam), ry*math.Sqrt(lam)
		}
		num := rx*rx*ry*ry - rx*rx*dy*dy - ry*ry*dx*dx
		den := rx*rx*dy*dy + ry*ry*dx*dx
		co := 0.0
		if den > 0 {
			co = math.Sqrt(max(0.0, num/den))
		}
		if large == sweep {
			co = -co
		}
		ccx := co*rx*dy/ry + (x0+x)/2
		ccy := -co*ry*dx/rx + (y0+y)/2
		a1 := math.Atan2((y0-ccy)/ry, (x0-ccx)/rx)
		a2 := math.Atan2((y-ccy)/ry, (x-ccx)/rx)
		da := a2 - a1
		for da > math.Pi {
			da -= 2 * math.Pi
		}
		for da < -math.Pi {
			da += 2 * math.Pi
		}
		if sweep && da < 0 {
			da += 2 * math.Pi
		}
		if !sweep && da > 0 {
			da -= 2 * math.Pi
		}
		_ = rot
		for k := 1; k <= 24; k++ {
			a := a1 + da*float64(k)/24
			line(ccx+rx*math.Cos(a), ccy+ry*math.Sin(a))
		}
	}
	for i < len(d) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i >= len(d) {
			break
		}
		if (d[i] >= 'A' && d[i] <= 'Z') || (d[i] >= 'a' && d[i] <= 'z') {
			cmd = d[i]
			i++
			if cmd == 'Z' || cmd == 'z' {
				if len(cur) > 0 {
					polys = append(polys, cur)
					cur = nil
				}
				cx, cy = sx, sy
				continue
			}
		}
		rel := cmd >= 'a'
		up := cmd
		if rel {
			up = cmd - 32
		}
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = cx, cy
		}
		switch up {
		case 'M':
			x, _ := next()
			y, _ := next()
			if len(cur) > 0 {
				polys = append(polys, cur)
			}
			cur = nil
			cx, cy = x+ox, y+oy
			sx, sy = cx, cy
			cur = append(cur, [2]float64{cx, cy})
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			x, _ := next()
			y, _ := next()
			line(x+ox, y+oy)
		case 'H':
			x, _ := next()
			line(x+ox, cy)
		case 'V':
			y, _ := next()
			line(cx, y+oy)
		case 'C':
			x1, _ := next()
			y1, _ := next()
			x2, _ := next()
			y2, _ := next()
			x, _ := next()
			y, _ := next()
			cubic(x1+ox, y1+oy, x2+ox, y2+oy, x+ox, y+oy)
		case 'S':
			x2, _ := next()
			y2, _ := next()
			x, _ := next()
			y, _ := next()
			cubic(2*cx-px, 2*cy-py, x2+ox, y2+oy, x+ox, y+oy)
		case 'Q':
			x1, _ := next()
			y1, _ := next()
			x, _ := next()
			y, _ := next()
			quad(x1+ox, y1+oy, x+ox, y+oy)
		case 'T':
			x, _ := next()
			y, _ := next()
			quad(2*cx-px, 2*cy-py, x+ox, y+oy)
		case 'A':
			rx, _ := next()
			ry, _ := next()
			rot, _ := next()
			large := nextFlag()
			sweep := nextFlag()
			x, _ := next()
			y, _ := next()
			arc(rx, ry, rot, large, sweep, x+ox, y+oy)
		default:
			i++
		}
		if !strings.ContainsRune("CcSsQqTt", rune(cmd)) {
			px, py = cx, cy
		}
	}
	if len(cur) > 0 {
		polys = append(polys, cur)
	}
	return svgShape{polys, col}
}
