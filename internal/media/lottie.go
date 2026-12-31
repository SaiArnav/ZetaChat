package media

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"strings"
	"time"

	"golang.org/x/image/vector"
)

// Moving stickers of Telegram (.tgs) and WhatsApp (.was) are Lottie: shapes
// with keyframes in JSON. This draws the part of it that stickers use: shape,
// solid and nested layers, fills, gradients, strokes, trimmed paths, masks and
// mattes. Text, pictures, effects and expressions are left out.
//
// The files come from strangers, so everything has a limit: size, depth, the
// number of shapes and the time.

const (
	maxLottie      = 4 << 20  // unpacked
	maxNested      = 48 << 20 // every byte times the brackets around it: each of them reads it again
	maxLottieDepth = 12
	maxLottieTime  = 6 * time.Second
)

type lottie struct {
	W      float64       `json:"w"`
	H      float64       `json:"h"`
	FR     float64       `json:"fr"`
	IP     float64       `json:"ip"`
	OP     float64       `json:"op"`
	Layers []lottieLayer `json:"layers"`
	Assets []struct {
		ID     string        `json:"id"`
		Layers []lottieLayer `json:"layers"`
	} `json:"assets"`

	comps map[string][]lottieLayer
	until time.Time
	size  image.Point
}

type lottieLayer struct {
	Ty     int           `json:"ty"`
	Ind    *int          `json:"ind"`
	Parent *int          `json:"parent"`
	IP     float64       `json:"ip"`
	OP     float64       `json:"op"`
	ST     float64       `json:"st"`
	SR     float64       `json:"sr"`
	KS     lottieMove    `json:"ks"`
	Shapes []lottieShape `json:"shapes"`
	RefID  string        `json:"refId"`
	TM     *prop         `json:"tm"`
	TT     int           `json:"tt"`
	TP     *int          `json:"tp"`
	TD     int           `json:"td"`
	Hidden bool          `json:"hd"`
	SC     string        `json:"sc"`
	SW     float64       `json:"sw"`
	SH     float64       `json:"sh"`
	Masks  []struct {
		Mode string `json:"mode"`
		Inv  bool   `json:"inv"`
		PT   *prop  `json:"pt"`
		O    *prop  `json:"o"`
	} `json:"masksProperties"`
}

type lottieMove struct {
	A, P, S, R, O, SK, SA *prop
}

func (m *lottieMove) UnmarshalJSON(b []byte) error {
	var v struct {
		A  *prop `json:"a"`
		P  *prop `json:"p"`
		S  *prop `json:"s"`
		R  *prop `json:"r"`
		RZ *prop `json:"rz"`
		O  *prop `json:"o"`
		SK *prop `json:"sk"`
		SA *prop `json:"sa"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.R == nil {
		v.R = v.RZ
	}
	*m = lottieMove{v.A, v.P, v.S, v.R, v.O, v.SK, v.SA}
	return nil
}

type lottieShape struct {
	Ty     string
	Hidden bool
	Items  []lottieShape
	Move   lottieMove
	KS     *prop // a path
	P, S   *prop // middle and size; start of a gradient
	R      *prop // corners
	C, O   *prop
	W      *prop
	E      *prop
	TO     *prop // offset of what is trimmed
	Each   bool
	Cap    int
	Radial bool
	Stops  int
	G      *prop
}

func (s *lottieShape) UnmarshalJSON(b []byte) error {
	var head struct {
		Ty string `json:"ty"`
		HD bool   `json:"hd"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return err
	}
	s.Ty, s.Hidden = head.Ty, head.HD
	switch s.Ty {
	case "tr":
		return json.Unmarshal(b, &s.Move)
	case "gr":
		var v struct {
			It []lottieShape `json:"it"`
		}
		err := json.Unmarshal(b, &v)
		s.Items = v.It
		return err
	case "sh":
		var v struct {
			KS *prop `json:"ks"`
		}
		err := json.Unmarshal(b, &v)
		s.KS = v.KS
		return err
	case "rc", "el":
		var v struct {
			P *prop `json:"p"`
			S *prop `json:"s"`
			R *prop `json:"r"`
		}
		err := json.Unmarshal(b, &v)
		s.P, s.S, s.R = v.P, v.S, v.R
		return err
	case "tm":
		var v struct {
			S *prop `json:"s"`
			E *prop `json:"e"`
			O *prop `json:"o"`
			M int   `json:"m"`
		}
		err := json.Unmarshal(b, &v)
		s.S, s.E, s.TO, s.Each = v.S, v.E, v.O, v.M != 2
		return err
	case "fl", "st", "gf", "gs":
		var v struct {
			C  *prop `json:"c"`
			O  *prop `json:"o"`
			W  *prop `json:"w"`
			S  *prop `json:"s"`
			E  *prop `json:"e"`
			LC int   `json:"lc"`
			T  int   `json:"t"`
			G  struct {
				P int   `json:"p"`
				K *prop `json:"k"`
			} `json:"g"`
		}
		err := json.Unmarshal(b, &v)
		s.C, s.O, s.W, s.P, s.E, s.Cap, s.Radial, s.Stops, s.G = v.C, v.O, v.W, v.S, v.E, v.LC, v.T == 2, v.G.P, v.G.K
		return err
	}
	return nil
}

// prop is a value that may change with time. A path is kept as one row of
// numbers too: its points, then the two handles of each.
type prop struct {
	keys   []lottieKey
	closed bool
	x, y   *prop // a position in two parts
}

type lottieKey struct {
	t      float64
	v, end []float64
	hold   bool
	ease   [4]float64
	to, ti []float64
}

func numbers(b json.RawMessage, closed *bool) []float64 {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil
	}
	switch b[0] {
	case '[':
		var v []float64
		if json.Unmarshal(b, &v) == nil {
			return v
		}
		var in []json.RawMessage // a path in a row of one
		if json.Unmarshal(b, &in) == nil && len(in) > 0 && len(in[0]) > 0 && in[0][0] == '{' {
			return numbers(in[0], closed)
		}
	case '{':
		var p struct {
			V, I, O [][2]float64
			C       bool
		}
		if json.Unmarshal(b, &p) != nil || len(p.I) != len(p.V) || len(p.O) != len(p.V) {
			return nil
		}
		*closed = p.C
		out := make([]float64, 0, 6*len(p.V))
		for _, part := range [][][2]float64{p.V, p.I, p.O} {
			for _, q := range part {
				out = append(out, q[0], q[1])
			}
		}
		return out
	default:
		var f float64
		if json.Unmarshal(b, &f) == nil {
			return []float64{f}
		}
	}
	return nil
}

func (p *prop) UnmarshalJSON(b []byte) error {
	var v struct {
		K    json.RawMessage `json:"k"`
		S    json.RawMessage `json:"s"`
		X, Y *prop
	}
	if b = bytes.TrimSpace(b); len(b) == 0 || b[0] != '{' {
		p.keys = []lottieKey{{v: numbers(b, &p.closed)}}
		return nil
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.K == nil && v.X != nil && v.Y != nil {
		p.x, p.y = v.X, v.Y
		return nil
	}
	var keys []struct {
		T float64         `json:"t"`
		S json.RawMessage `json:"s"`
		E json.RawMessage `json:"e"`
		H json.RawMessage `json:"h"`
		I *lottieHandle   `json:"i"`
		O *lottieHandle   `json:"o"`
		// Where the way from here to the next one bends.
		TO []float64 `json:"to"`
		TI []float64 `json:"ti"`
	}
	k := bytes.TrimSpace(v.K)
	if len(k) > 1 && k[0] == '[' && bytes.TrimSpace(k[1:])[0] == '{' && json.Unmarshal(k, &keys) == nil && len(keys) > 0 && (keys[0].S != nil || len(keys) > 1) {
		for _, q := range keys {
			f := lottieKey{t: q.T, v: numbers(q.S, &p.closed), end: numbers(q.E, &p.closed), hold: string(q.H) == "1" || string(q.H) == "true", ease: [4]float64{0, 0, 1, 1}, to: q.TO, ti: q.TI}
			if q.I != nil && q.O != nil {
				f.ease = [4]float64{q.O.x, q.O.y, q.I.x, q.I.y}
			}
			p.keys = append(p.keys, f)
		}
		return nil
	}
	p.keys = []lottieKey{{v: numbers(v.K, &p.closed)}}
	return nil
}

type lottieHandle struct{ x, y float64 }

func (h *lottieHandle) UnmarshalJSON(b []byte) error {
	var v struct{ X, Y json.RawMessage }
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	var no bool
	if n := numbers(v.X, &no); len(n) > 0 {
		h.x = n[0]
	}
	if n := numbers(v.Y, &no); len(n) > 0 {
		h.y = n[0]
	}
	return nil
}

// at is the value at frame t; the answer must not be changed.
func (p *prop) at(t float64) []float64 {
	if p == nil {
		return nil
	}
	if p.x != nil {
		return []float64{p.x.num(t, 0), p.y.num(t, 0)}
	}
	n := len(p.keys)
	i := 0
	for i+1 < n && p.keys[i+1].t <= t {
		i++
	}
	if n == 0 {
		return nil
	}
	k := &p.keys[i]
	if k.v == nil && i > 0 { // the last one of an older kind of file is empty
		return p.keys[i-1].last(nil)
	}
	if t <= k.t || i+1 >= n || k.hold {
		return k.v
	}
	to := k.last(p.keys[i+1].v)
	if len(to) != len(k.v) || p.keys[i+1].t <= k.t {
		return k.v
	}
	f := ease(k.ease, (t-k.t)/(p.keys[i+1].t-k.t))
	out := make([]float64, len(k.v))
	bent := len(k.to) >= 2 && len(k.ti) >= 2 && len(out) >= 2 && len(out) <= 3
	for d := range out {
		a, b := k.v[d], to[d]
		if bent && d < len(k.to) && d < len(k.ti) {
			out[d] = cubic(a, a+k.to[d], b+k.ti[d], b, f)
		} else {
			out[d] = a + (b-a)*f
		}
	}
	return out
}

func (k *lottieKey) last(next []float64) []float64 {
	if k.end != nil {
		return k.end
	}
	if next != nil {
		return next
	}
	return k.v
}

func (p *prop) num(t, none float64) float64 {
	if v := p.at(t); len(v) > 0 {
		return v[0]
	}
	return none
}

func (p *prop) two(t, none float64) (float64, float64) {
	if v := p.at(t); len(v) > 1 {
		return v[0], v[1]
	}
	return none, none
}

func cubic(a, b, c, d, t float64) float64 {
	u := 1 - t
	return u*u*u*a + 3*u*u*t*b + 3*u*t*t*c + t*t*t*d
}

func ease(e [4]float64, x float64) float64 {
	lo, hi := 0.0, 1.0
	for range 20 {
		m := (lo + hi) / 2
		if cubic(0, e[0], e[2], 1, m) < x {
			lo = m
		} else {
			hi = m
		}
	}
	return cubic(0, e[1], e[3], 1, lo)
}

// affine is x' = a*x + c*y + e, y' = b*x + d*y + f.
type affine [6]float64

var unmoved = affine{1, 0, 0, 1, 0, 0}

// then: first n, then m.
func (m affine) then(n affine) affine {
	return affine{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

type spot struct{ x, y float64 }

func (m affine) on(p spot) spot {
	return spot{m[0]*p.x + m[2]*p.y + m[4], m[1]*p.x + m[3]*p.y + m[5]}
}

func (m affine) scale() float64 { return math.Sqrt(math.Abs(m[0]*m[3] - m[1]*m[2])) }

func (v *lottieMove) at(t float64) affine {
	px, py := v.P.two(t, 0)
	ax, ay := v.A.two(t, 0)
	sx, sy := v.S.two(t, 100)
	s, c := math.Sincos(v.R.num(t, 0) * math.Pi / 180)
	m := affine{1, 0, 0, 1, px, py}.then(affine{c, s, -s, c, 0, 0})
	if k := v.SK.num(t, 0); k != 0 {
		s, c := math.Sincos(v.SA.num(t, 0) * math.Pi / 180)
		m = m.then(affine{c, s, -s, c, 0, 0}).then(affine{1, 0, math.Tan(-k * math.Pi / 180), 1, 0, 0}).then(affine{c, -s, s, c, 0, 0})
	}
	return m.then(affine{sx / 100, 0, 0, sy / 100, 0, 0}).then(affine{1, 0, 0, 1, -ax, -ay})
}

// trail is a path as short straight lines.
type trail struct {
	ps     []spot
	closed bool
}

func pathOf(v []float64, closed bool) trail {
	n := len(v) / 6
	at := func(part, i int) spot { return spot{v[2*(part*n+i)], v[2*(part*n+i)+1]} }
	out := trail{closed: closed}
	if n == 0 {
		return out
	}
	out.ps = append(out.ps, at(0, 0))
	last := n - 1
	if closed {
		last = n
	}
	for i := range last {
		j := (i + 1) % n
		a, b, o, in := at(0, i), at(0, j), at(2, i), at(1, j)
		if o == (spot{}) && in == (spot{}) {
			out.ps = append(out.ps, b)
			continue
		}
		for s := 1; s <= 10; s++ {
			f := float64(s) / 10
			out.ps = append(out.ps, spot{cubic(a.x, a.x+o.x, b.x+in.x, b.x, f), cubic(a.y, a.y+o.y, b.y+in.y, b.y, f)})
		}
	}
	return out
}

func rounded(cx, cy, w, h, r float64) trail {
	w, h = math.Abs(w)/2, math.Abs(h)/2
	r = max(0, min(r, w, h))
	out := trail{closed: true}
	for q, c := range [4]spot{{cx + w - r, cy - h + r}, {cx + w - r, cy + h - r}, {cx - w + r, cy + h - r}, {cx - w + r, cy - h + r}} {
		n := 8
		if r == 0 {
			n = 0
		}
		for i := 0; i <= n; i++ {
			s, co := math.Sincos((float64(q-1) + float64(i)/8) * math.Pi / 2)
			out.ps = append(out.ps, spot{c.x + r*co, c.y + r*s})
		}
	}
	out.ps = append(out.ps, out.ps[0])
	return out
}

func oval(cx, cy, w, h float64) trail {
	out := trail{closed: true}
	for i := 0; i <= 40; i++ {
		s, c := math.Sincos((float64(i)/40 - .25) * 2 * math.Pi)
		out.ps = append(out.ps, spot{cx + w/2*c, cy + h/2*s})
	}
	return out
}

func (t trail) long() float64 {
	n := 0.0
	for i := 1; i < len(t.ps); i++ {
		n += math.Hypot(t.ps[i].x-t.ps[i-1].x, t.ps[i].y-t.ps[i-1].y)
	}
	return n
}

// between is the part from a to b, measured along the way.
func (t trail) between(a, b float64) trail {
	var out trail
	at := 0.0
	for i := 1; i < len(t.ps); i++ {
		p, q := t.ps[i-1], t.ps[i]
		l := math.Hypot(q.x-p.x, q.y-p.y)
		if l > 0 && at+l > a && at < b {
			part := func(d float64) spot { f := (d - at) / l; return spot{p.x + (q.x-p.x)*f, p.y + (q.y-p.y)*f} }
			if len(out.ps) == 0 {
				out.ps = append(out.ps, part(max(a, at)))
			}
			out.ps = append(out.ps, part(min(b, at+l)))
		}
		at += l
	}
	return out
}

func trimmed(in []trail, from, to, off float64, each bool) []trail {
	if from > to {
		from, to = to, from
	}
	if to-from >= 1 {
		return in
	}
	from, to = from+off, to+off
	n := math.Floor(from)
	from, to = from-n, to-n
	total := 0.0
	for _, t := range in {
		total += t.long()
	}
	var out []trail
	start := 0.0
	for _, t := range in {
		l := t.long()
		whole, at := total, start
		if each {
			whole, at = l, 0
		}
		for _, r := range [][2]float64{{from, min(1, to)}, {0, to - 1}} {
			if p := t.between(r[0]*whole-at, r[1]*whole-at); r[1] > r[0] && len(p.ps) > 1 {
				out = append(out, p)
			}
		}
		start += l
	}
	return out
}

type stroke struct {
	shape *lottieShape
	paths []trail
	m     affine
	alpha float64
}

func (l *lottie) late() bool { return time.Now().After(l.until) }

// shapes gathers what is to be drawn, the lowest last.
func (l *lottie) shapes(in []lottieShape, t float64, m affine, alpha float64, depth int) (paths []trail, ops []stroke) {
	if depth > maxLottieDepth || l.late() {
		return nil, nil
	}
	for i := range in {
		if in[i].Ty == "tr" {
			m = m.then(in[i].Move.at(t))
			alpha *= in[i].Move.O.num(t, 100) / 100
		}
	}
	add := func(p trail) {
		for i := range p.ps {
			p.ps[i] = m.on(p.ps[i])
		}
		paths = append(paths, p)
	}
	for i := range in {
		s := &in[i]
		if s.Hidden {
			continue
		}
		switch s.Ty {
		case "gr":
			p, o := l.shapes(s.Items, t, m, alpha, depth+1)
			paths, ops = append(paths, p...), append(ops, o...)
		case "sh":
			if s.KS != nil {
				add(pathOf(s.KS.at(t), s.KS.closed))
			}
		case "rc":
			x, y := s.P.two(t, 0)
			w, h := s.S.two(t, 0)
			add(rounded(x, y, w, h, s.R.num(t, 0)))
		case "el":
			x, y := s.P.two(t, 0)
			w, h := s.S.two(t, 0)
			add(oval(x, y, w, h))
		case "tm":
			paths = trimmed(paths, s.S.num(t, 0)/100, s.E.num(t, 100)/100, s.TO.num(t, 0)/360, s.Each)
		case "fl", "gf", "st", "gs":
			ops = append(ops, stroke{s, paths[:len(paths):len(paths)], m, alpha * s.O.num(t, 100) / 100})
		}
	}
	return paths, ops
}

func unit(f float64) float64 {
	if !(f > 0) {
		return 0
	}
	return min(1, f)
}

func premul(r, g, b, a float64) color.RGBA {
	a = unit(a)
	return color.RGBA{uint8(unit(r)*a*255 + .5), uint8(unit(g)*a*255 + .5), uint8(unit(b)*a*255 + .5), uint8(a*255 + .5)}
}

func (l *lottie) paint(im *image.RGBA, s stroke, t float64) {
	z := vector.NewRasterizer(im.Rect.Dx(), im.Rect.Dy())
	drawn := false
	line := func(ps []spot, turn bool) {
		if len(ps) < 3 {
			return
		}
		area := 0.0
		for i, p := range ps {
			q := ps[(i+1)%len(ps)]
			area += p.x*q.y - q.x*p.y
		}
		for i := range ps {
			p := ps[i]
			if turn && area < 0 { // pieces of a line must all turn the same way
				p = ps[len(ps)-1-i]
			}
			x, y := safe(p.x), safe(p.y)
			if i == 0 {
				z.MoveTo(x, y)
			} else {
				z.LineTo(x, y)
			}
		}
		z.ClosePath()
		drawn = true
	}
	if s.shape.Ty == "fl" || s.shape.Ty == "gf" {
		for _, p := range s.paths {
			line(p.ps, false)
		}
	} else {
		w := s.shape.W.num(t, 1) * s.m.scale() / 2
		if !(w > 0) {
			return
		}
		dot := func(p spot) {
			ps := make([]spot, 12)
			for i := range ps {
				si, c := math.Sincos(float64(i) / 12 * 2 * math.Pi)
				ps[i] = spot{p.x + w*c, p.y + w*si}
			}
			line(ps, true)
		}
		for _, p := range s.paths {
			for i := 1; i < len(p.ps); i++ {
				a, b := p.ps[i-1], p.ps[i]
				d := math.Hypot(b.x-a.x, b.y-a.y)
				if d == 0 {
					continue
				}
				nx, ny := (b.y-a.y)/d*w, (a.x-b.x)/d*w
				line([]spot{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}}, true)
				if i > 1 && w > .6 {
					dot(a)
				}
			}
			if n := len(p.ps); n > 0 && (s.shape.Cap == 2 || p.closed) {
				dot(p.ps[0])
				dot(p.ps[n-1])
			}
		}
	}
	if !drawn {
		return
	}
	z.Draw(im, im.Rect, l.ink(s, t), image.Point{})
}

func safe(f float64) float32 {
	if !(math.Abs(f) < 4000) {
		if f > 0 {
			return 4000
		} else if f < 0 {
			return -4000
		}
		return 0
	}
	return float32(f)
}

func (l *lottie) ink(s stroke, t float64) image.Image {
	if s.shape.Ty == "fl" || s.shape.Ty == "st" {
		c := s.shape.C.at(t)
		if len(c) < 3 {
			return image.Transparent
		}
		return image.NewUniform(premul(c[0], c[1], c[2], s.alpha))
	}
	g := &shade{r: image.Rectangle{Max: l.size}, radial: s.shape.Radial}
	k, n := s.shape.G.at(t), s.shape.Stops
	if n < 1 || len(k) < 4*n {
		return image.Transparent
	}
	ax, ay := s.shape.P.two(t, 0)
	bx, by := s.shape.E.two(t, 0)
	g.a, g.b = s.m.on(spot{ax, ay}), s.m.on(spot{bx, by})
	clear := k[4*n:]
	for i := range g.ramp {
		f := float64(i) / float64(len(g.ramp)-1)
		c := between(k[:4*n], 4, f)
		a := 1.0
		if len(clear) >= 2 {
			a = between(clear[:len(clear)/2*2], 2, f)[0]
		}
		g.ramp[i] = premul(c[0], c[1], c[2], a*s.alpha)
	}
	return g
}

// between looks up f in rows of a place and values.
func between(k []float64, w int, f float64) []float64 {
	n := len(k) / w
	for i := range n {
		at := k[i*w]
		if f > at && i+1 < n {
			next := k[(i+1)*w]
			if f >= next {
				continue
			}
			out := make([]float64, w-1)
			for d := range out {
				a, b := k[i*w+1+d], k[(i+1)*w+1+d]
				out[d] = a + (b-a)*(f-at)/(next-at)
			}
			return out
		}
		return k[i*w+1 : (i+1)*w]
	}
	return k[(n-1)*w+1:]
}

type shade struct {
	r      image.Rectangle
	a, b   spot
	radial bool
	ramp   [64]color.RGBA
}

func (g *shade) ColorModel() color.Model { return color.RGBAModel }
func (g *shade) Bounds() image.Rectangle { return g.r }
func (g *shade) At(x, y int) color.Color {
	dx, dy := g.b.x-g.a.x, g.b.y-g.a.y
	px, py := float64(x)+.5-g.a.x, float64(y)+.5-g.a.y
	f := 0.0
	if q := dx*dx + dy*dy; q > 0 {
		if g.radial {
			f = math.Sqrt((px*px + py*py) / q)
		} else {
			f = (px*dx + py*dy) / q
		}
	}
	return g.ramp[int(unit(f)*float64(len(g.ramp)-1)+.5)]
}

// comp draws layers at frame t; the first one is on top.
func (l *lottie) comp(im *image.RGBA, layers []lottieLayer, t float64, m affine, depth int) {
	if depth > maxLottieDepth {
		return
	}
	byInd := map[int]*lottieLayer{}
	for i := range layers {
		if layers[i].Ind != nil {
			byInd[*layers[i].Ind] = &layers[i]
		}
	}
	for i := len(layers) - 1; i >= 0; i-- {
		y := &layers[i]
		if y.TD != 0 || y.Hidden || t < y.IP || t >= y.OP || l.late() {
			continue
		}
		var matte *lottieLayer
		if y.TT != 0 {
			if y.TP != nil {
				matte = byInd[*y.TP]
			} else if i > 0 {
				matte = &layers[i-1]
			}
		}
		alpha := unit(y.KS.O.num(t, 100) / 100)
		if alpha == 0 {
			continue
		}
		if matte == nil && len(y.Masks) == 0 && (alpha == 1 || y.Ty != 0) {
			l.layer(im, y, byInd, t, m, alpha, depth)
			continue
		}
		own := image.NewRGBA(im.Rect)
		l.layer(own, y, byInd, t, m, 1, depth)
		if len(y.Masks) > 0 {
			l.mask(own, y, t, m.then(place(y, byInd, t)))
		}
		if matte != nil {
			over := image.NewRGBA(im.Rect)
			if t >= matte.IP && t < matte.OP {
				l.layer(over, matte, byInd, t, m, unit(matte.KS.O.num(t, 100)/100), depth)
			}
			for p := 0; p < len(own.Pix); p += 4 {
				a := uint32(over.Pix[p+3])
				if y.TT >= 3 {
					a = (uint32(over.Pix[p])*299 + uint32(over.Pix[p+1])*587 + uint32(over.Pix[p+2])*114) / 1000
				}
				if y.TT%2 == 0 {
					a = 255 - a
				}
				fade(own.Pix[p:p+4], a)
			}
		}
		if alpha < 1 {
			for p := 0; p < len(own.Pix); p += 4 {
				fade(own.Pix[p:p+4], uint32(alpha*255))
			}
		}
		draw.Draw(im, im.Rect, own, image.Point{}, draw.Over)
	}
}

func fade(p []uint8, a uint32) {
	for k := range p {
		p[k] = uint8(uint32(p[k]) * a / 255)
	}
}

// place is where a layer is, with those it hangs on.
func place(y *lottieLayer, byInd map[int]*lottieLayer, t float64) affine {
	m := y.KS.at(t)
	for n := 0; y.Parent != nil && n < 50; n++ {
		if y = byInd[*y.Parent]; y == nil {
			break
		}
		m = y.KS.at(t).then(m)
	}
	return m
}

func (l *lottie) layer(im *image.RGBA, y *lottieLayer, byInd map[int]*lottieLayer, t float64, m affine, alpha float64, depth int) {
	m = m.then(place(y, byInd, t))
	switch y.Ty {
	case 0:
		sr := y.SR
		if sr == 0 {
			sr = 1
		}
		in := (t - y.ST) / sr
		if y.TM != nil {
			in = y.TM.num(t, 0) * l.FR
		}
		l.comp(im, l.comps[y.RefID], in, m, depth+1)
	case 1:
		c := strings.TrimPrefix(y.SC, "#")
		var v [3]float64
		for i := range v {
			if len(c) >= 6 {
				v[i] = float64(hexByte(c[2*i:2*i+2])) / 255
			}
		}
		p := rounded(y.SW/2, y.SH/2, y.SW, y.SH, 0)
		for i := range p.ps {
			p.ps[i] = m.on(p.ps[i])
		}
		l.paint(im, stroke{&lottieShape{Ty: "fl", C: &prop{keys: []lottieKey{{v: v[:]}}}}, []trail{p}, m, alpha}, t)
	case 4:
		_, ops := l.shapes(y.Shapes, t, m, alpha, 0)
		for i := len(ops) - 1; i >= 0 && !l.late(); i-- {
			l.paint(im, ops[i], t)
		}
	}
}

func hexByte(s string) (n int) {
	for _, r := range strings.ToLower(s) {
		n = n*16 + max(0, strings.IndexRune("0123456789abcdef", r))
	}
	return n
}

func (l *lottie) mask(im *image.RGBA, y *lottieLayer, t float64, m affine) {
	keep := image.NewAlpha(im.Rect)
	first := true
	for _, k := range y.Masks {
		if k.PT == nil || k.Mode == "n" {
			continue
		}
		p := pathOf(k.PT.at(t), true)
		z := vector.NewRasterizer(im.Rect.Dx(), im.Rect.Dy())
		for i, q := range p.ps {
			q = m.on(q)
			if i == 0 {
				z.MoveTo(safe(q.x), safe(q.y))
			} else {
				z.LineTo(safe(q.x), safe(q.y))
			}
		}
		z.ClosePath()
		one := image.NewAlpha(im.Rect)
		z.Draw(one, one.Rect, image.Opaque, image.Point{})
		o := uint32(unit(k.O.num(t, 100)/100) * 255)
		for i := range keep.Pix {
			a := uint32(one.Pix[i])
			if k.Inv {
				a = 255 - a
			}
			a = a * o / 255
			had := uint32(keep.Pix[i])
			switch k.Mode {
			case "s":
				if first {
					had = 255
				}
				keep.Pix[i] = uint8(had * (255 - a) / 255)
			case "i":
				if first {
					had = 255
				}
				keep.Pix[i] = uint8(had * a / 255)
			default:
				keep.Pix[i] = uint8(had + a - had*a/255)
			}
		}
		first = false
	}
	if first {
		return
	}
	for i := range keep.Pix {
		fade(im.Pix[4*i:4*i+4], uint32(keep.Pix[i]))
	}
}

// unpack takes the JSON out of a .tgs (gzip) or a .was (zip).
func unpack(b []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(b, []byte{0x1f, 0x8b}):
		r, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		return upTo(r)
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, err
		}
		for _, want := range []string{"animation/animation.json", "animation.json", ""} {
			for _, f := range z.File {
				if f.Name != want && (want != "" || !strings.HasPrefix(f.Name, "animation") || !strings.HasSuffix(f.Name, ".json")) {
					continue
				}
				r, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer r.Close()
				return upTo(r)
			}
		}
		return nil, ErrStill
	}
	return b, nil
}

func upTo(r io.Reader) ([]byte, error) {
	out, err := io.ReadAll(io.LimitReader(r, maxLottie+1))
	if err == nil && len(out) > maxLottie {
		err = image.ErrFormat
	}
	return out, err
}

// nested is what it costs to read a JSON text whose parts are read again by
// all that is around them.
func nested(b []byte) int {
	n, sum, text := 0, 0, false
	for i := 0; i < len(b); i++ {
		sum += n
		switch c := b[i]; {
		case text && c == '\\':
			i++
		case c == '"':
			text = !text
		case text:
		case c == '{' || c == '[':
			n++
		case c == '}' || c == ']':
			n--
		}
	}
	return sum
}

func lottieClip(b []byte, size, most int) (c *Clip, err error) {
	if b, err = unpack(b); err != nil {
		return nil, err
	}
	if b = bytes.TrimSpace(b); len(b) == 0 || b[0] != '{' {
		return nil, ErrStill
	}
	if nested(b) > maxNested {
		return nil, ErrStill
	}
	defer func() { // a file no one expected must not end the program
		if recover() != nil {
			c, err = nil, image.ErrFormat
		}
	}()
	l := &lottie{comps: map[string][]lottieLayer{}, until: time.Now().Add(maxLottieTime)}
	if err := json.Unmarshal(b, l); err != nil {
		return nil, err
	}
	if !(l.W >= 1 && l.H >= 1 && l.W <= 8192 && l.H <= 8192 && l.FR > 0 && l.FR <= 240 && l.OP > l.IP) || len(l.Layers) == 0 {
		return nil, ErrStill
	}
	for _, a := range l.Assets {
		l.comps[a.ID] = a.Layers
	}
	l.size.X, l.size.Y = Fit(int(l.W), int(l.H), size)
	total := min(maxClipTime, time.Duration((l.OP-l.IP)/l.FR*float64(time.Second)))
	c = &Clip{Step: max(clipStep, total/time.Duration(most))}
	k := float64(l.size.X) / l.W
	for at := time.Duration(0); at < total && len(c.Frames) < most; at += c.Step {
		im := image.NewRGBA(image.Rectangle{Max: l.size})
		l.comp(im, l.Layers, l.IP+at.Seconds()*l.FR, affine{k, 0, 0, k, 0, 0}, 0)
		if l.late() { // the frame may be half drawn
			break
		}
		c.Frames = append(c.Frames, im)
	}
	if len(c.Frames) == 0 {
		return nil, ErrStill
	}
	return c, nil
}
