package main

import (
	"math"
	"slices"
	"strings"
)

type reviewPoint struct{ X, Y float64 }
type mark struct {
	Kind       string        `json:"kind"`
	Points     []reviewPoint `json:"points"`
	Color      uint32        `json:"color"`
	Width      float64       `json:"width"`
	Text       string        `json:"text,omitempty"`
	FontSize   float64       `json:"font_size,omitempty"`
	Font       string        `json:"font,omitempty"`
	PinStyle   string        `json:"pin_style,omitempty"`
	PinFill    uint32        `json:"pin_fill,omitempty"`
	eraseGhost bool
	Number     int    `json:"number,omitempty"`
	StartTip   string `json:"start_tip,omitempty"`
	EndTip     string `json:"end_tip,omitempty"`
	Dash       bool   `json:"dash,omitempty"`   // dashed stroke (line, arrow shaft, freehand)
	Smooth     bool   `json:"smooth,omitempty"` // freehand stroke drawn with smoothing
	ink        []reviewPoint
	inkWidth   float64
}
type reviewDoc struct {
	Version      int    `json:"version"`
	Marks        []mark `json:"marks"`
	undo, redo   [][]mark
	dirty        bool
	savedMarks   []mark // persisted annotation content, independent of undo history
	emptySidecar bool   // valid legacy empty JSON, removable on explicit Save
}

func snapshot(a []mark) []mark { return append([]mark(nil), a...) }

// Compare only serialized fields; nil and empty marks are equivalent.
func sameMarks(a, b []mark) bool {
	return slices.EqualFunc(a, b, func(x, y mark) bool {
		return x.Kind == y.Kind && x.Color == y.Color && x.Width == y.Width &&
			x.Text == y.Text && x.FontSize == y.FontSize && x.Number == y.Number && fontFamily(x.Font) == fontFamily(y.Font) && pinStyleKey(x.PinStyle) == pinStyleKey(y.PinStyle) && x.PinFill == y.PinFill &&
			x.StartTip == y.StartTip && x.EndTip == y.EndTip && x.Dash == y.Dash && x.Smooth == y.Smooth && slices.Equal(x.Points, y.Points)
	})
}
func (d *reviewDoc) updateDirty() { d.dirty = !sameMarks(d.Marks, d.savedMarks) }
func (d *reviewDoc) rememberSaved() {
	d.savedMarks = snapshot(d.Marks)
	for i := range d.savedMarks {
		m := &d.savedMarks[i]
		m.Points = slices.Clone(m.Points)
		m.ink = nil
		m.inkWidth = 0
	}
	d.dirty = false
}
func (d *reviewDoc) change(m []mark) {
	for i := range m {
		prepareInk(&m[i])
	}
	d.undo = append(d.undo, snapshot(d.Marks))
	if len(d.undo) > 80 {
		d.undo = d.undo[1:]
	}
	d.Marks = m
	d.redo = nil
	d.updateDirty()
}
func (d *reviewDoc) back() bool {
	if len(d.undo) == 0 {
		return false
	}
	d.redo = append(d.redo, snapshot(d.Marks))
	d.Marks = d.undo[len(d.undo)-1]
	d.undo = d.undo[:len(d.undo)-1]
	d.updateDirty()
	return true
}
func (d *reviewDoc) forward() bool {
	if len(d.redo) == 0 {
		return false
	}
	d.undo = append(d.undo, snapshot(d.Marks))
	d.Marks = d.redo[len(d.redo)-1]
	d.redo = d.redo[:len(d.redo)-1]
	d.updateDirty()
	return true
}
func (d *reviewDoc) add(m mark)   { d.change(append(snapshot(d.Marks), m)) }
func (d *reviewDoc) remove(i int) { a := snapshot(d.Marks); d.change(append(a[:i], a[i+1:]...)) }
func (d *reviewDoc) nextNumber() int {
	n := 0
	for _, m := range d.Marks {
		if m.Number > n {
			n = m.Number
		}
	}
	return n + 1
}
func segmentDistance(p, a, b reviewPoint) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l := dx*dx + dy*dy
	if l == 0 {
		return math.Hypot(p.X-a.X, p.Y-a.Y)
	}
	t := math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l))
	return math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy)
}
func bounds(a, b reviewPoint) (float64, float64, float64, float64) {
	return math.Min(a.X, b.X), math.Min(a.Y, b.Y), math.Max(a.X, b.X), math.Max(a.Y, b.Y)
}
func arrowHead(a, b reviewPoint, w float64) (reviewPoint, reviewPoint) {
	angle := math.Atan2(b.Y-a.Y, b.X-a.X)
	length := math.Min(math.Hypot(b.X-a.X, b.Y-a.Y)*.55, w*4.5)
	return reviewPoint{b.X - length*math.Cos(angle-.52), b.Y - length*math.Sin(angle-.52)}, reviewPoint{b.X - length*math.Cos(angle+.52), b.Y - length*math.Sin(angle+.52)}
}
func hitMark(m mark, p reviewPoint, tol float64) bool {
	if len(m.Points) == 0 {
		return false
	}
	a, b := m.Points[0], m.Points[len(m.Points)-1]
	t := tol + m.Width/2
	switch m.Kind {
	case "pen", "line", "arrow":
		if len(m.Points) == 1 {
			return segmentDistance(p, a, a) <= t
		}
		pts := m.Points
		if m.Kind == "arrow" {
			pts = arrowPath(m)
		}
		for i := 1; i < len(pts); i++ {
			if segmentDistance(p, pts[i-1], pts[i]) <= t {
				return true
			}
		}
		if m.Kind == "arrow" {
			for _, g := range arrowTips(m) {
				if g.Radius > 0 && math.Hypot(p.X-g.Center.X, p.Y-g.Center.Y) <= g.Radius+t {
					return true
				}
				for i := 1; i < len(g.Points); i++ {
					if segmentDistance(p, g.Points[i-1], g.Points[i]) <= t {
						return true
					}
				}
				if g.Closed && segmentDistance(p, g.Points[0], g.Points[len(g.Points)-1]) <= t {
					return true
				}
				if g.Fill && len(g.Points) > 2 && pointInPolygon(p, g.Points) {
					return true
				}
			}
		}
	case "box":
		l, top, r, bot := bounds(a, b)
		return p.X >= l-t && p.X <= r+t && p.Y >= top-t && p.Y <= bot+t && (math.Abs(p.X-l) <= t || math.Abs(p.X-r) <= t || math.Abs(p.Y-top) <= t || math.Abs(p.Y-bot) <= t)
	case "ellipse":
		l, top, r, bot := bounds(a, b)
		rx, ry := (r-l)/2, (bot-top)/2
		if rx < 1 || ry < 1 {
			return segmentDistance(p, a, b) <= t
		}
		q := math.Hypot((p.X-(l+r)/2)/rx, (p.Y-(top+bot)/2)/ry)
		return math.Abs(q-1)*math.Min(rx, ry) <= t
	case "text", "pin":
		l, top, r, bot := markBounds(m)
		return p.X >= l-t && p.X <= r+t && p.Y >= top-t && p.Y <= bot+t
	}
	return false
}
func validDoc(d *reviewDoc) bool {
	if d.Version != 1 || len(d.Marks) > 5000 {
		return false
	}
	count := 0
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) < 1e7 }
	for _, m := range d.Marks {
		count += len(m.Points)
		if count > 300000 || len(m.Points) == 0 || !finite(m.Width) || m.Width <= 0 || m.Color > 0xffffff || !finite(m.FontSize) || m.FontSize < 0 || len(m.Text) > 8192 || !validFont(m.Font) || !validPin(m.PinStyle) || m.PinFill > 0x1000000 {
			return false
		}
		switch m.Kind {
		case "arrow":
			if len(m.Points) < 2 || len(m.Points) > 3 || !validTip(m.StartTip) || !validTip(m.EndTip) {
				return false
			}
		case "pen", "line", "box", "ellipse":
		case "text", "pin":
			if m.FontSize <= 0 {
				return false
			}
		default:
			return false
		}
		for _, p := range m.Points {
			if !finite(p.X) || !finite(p.Y) {
				return false
			}
		}
	}
	return true
}

// Cubic interpolation with local, bounded control points. Each stroke is a
// single geometry, rather than a collection of overlapping line segments.
type curveSegment struct{ C1, C2, End reviewPoint }

func smoothSegments(p []reviewPoint) []curveSegment {
	if len(p) < 2 {
		return nil
	}
	out := make([]curveSegment, 0, len(p)-1)
	for i := 0; i < len(p)-1; i++ {
		a, b := p[i], p[i+1]
		prev, next := a, b
		if i > 0 {
			prev = p[i-1]
		}
		if i+2 < len(p) {
			next = p[i+2]
		}
		c1 := reviewPoint{a.X + (b.X-prev.X)/6, a.Y + (b.Y-prev.Y)/6}
		c2 := reviewPoint{b.X - (next.X-a.X)/6, b.Y - (next.Y-a.Y)/6}
		// Limit tangents to avoid large overshoots on abrupt direction changes.
		limit := math.Hypot(b.X-a.X, b.Y-a.Y) * .45
		capPoint := func(c, o reviewPoint) reviewPoint {
			dx, dy := c.X-o.X, c.Y-o.Y
			l := math.Hypot(dx, dy)
			if l > limit && l > 0 {
				return reviewPoint{o.X + dx*limit/l, o.Y + dy*limit/l}
			}
			return c
		}
		out = append(out, curveSegment{capPoint(c1, a), capPoint(c2, b), b})
	}
	return out
}
func snapLine(a, b reviewPoint) reviewPoint {
	dx, dy := b.X-a.X, b.Y-a.Y
	l := math.Hypot(dx, dy)
	ang := math.Round(math.Atan2(dy, dx)/(math.Pi/4)) * math.Pi / 4
	return reviewPoint{a.X + l*math.Cos(ang), a.Y + l*math.Sin(ang)}
}
func convertArrow(m mark) (mark, bool) {
	if (m.Kind != "line" && m.Kind != "arrow" && m.Kind != "pen") || len(m.Points) < 2 {
		return m, false
	}
	if m.Kind == "arrow" {
		m.Kind = "line"
	} else {
		m.Kind = "arrow"
	}
	m.Points = []reviewPoint{m.Points[0], m.Points[len(m.Points)-1]}
	m.ink = nil
	return m, true
}
func (d *reviewDoc) replace(i int, m mark) {
	if i >= 0 && i < len(d.Marks) {
		a := snapshot(d.Marks)
		a[i] = m
		d.change(a)
	}
}
func (d *reviewDoc) clear() {
	if len(d.Marks) > 0 {
		d.change(nil)
	}
}

var measureTextBounds func(string, float64, string) (float64, float64, bool)

func markBounds(m mark) (l, t, r, b float64) {
	if len(m.Points) == 0 {
		return
	}
	a := m.Points[0]
	l, t, r, b = a.X, a.Y, a.X, a.Y
	for _, p := range m.Points {
		l = math.Min(l, p.X)
		t = math.Min(t, p.Y)
		r = math.Max(r, p.X)
		b = math.Max(b, p.Y)
	}
	if m.Kind == "arrow" && len(m.Points) > 1 {
		extend := func(p reviewPoint) {
			l = math.Min(l, p.X)
			t = math.Min(t, p.Y)
			r = math.Max(r, p.X)
			b = math.Max(b, p.Y)
		}
		for _, p := range arrowPath(m) {
			extend(p)
		}
		// Include exact quadratic extrema for selection bounds.
		if len(m.Points) == 3 {
			a, c, z := m.Points[0], arrowControl(m.Points), m.Points[2]
			for _, v := range [][3]float64{{a.X, c.X, z.X}, {a.Y, c.Y, z.Y}} {
				den := v[0] - 2*v[1] + v[2]
				if den != 0 {
					q := (v[0] - v[1]) / den
					if q > 0 && q < 1 {
						u := 1 - q
						extend(reviewPoint{u*u*a.X + 2*u*q*c.X + q*q*z.X, u*u*a.Y + 2*u*q*c.Y + q*q*z.Y})
					}
				}
			}
		}
		for _, g := range arrowTips(m) {
			for _, p := range g.Points {
				extend(p)
			}
			if g.Radius > 0 {
				extend(reviewPoint{g.Center.X - g.Radius, g.Center.Y - g.Radius})
				extend(reviewPoint{g.Center.X + g.Radius, g.Center.Y + g.Radius})
			}
		}
	}

	if m.Kind == "text" || m.Kind == "pin" {
		lines := strings.Split(m.Text, "\n")
		longest := 0
		for _, s := range lines {
			if len([]rune(s)) > longest {
				longest = len([]rune(s))
			}
		}
		tw, th := float64(longest)*m.FontSize*.8, float64(len(lines))*m.FontSize*1.35
		if measureTextBounds != nil {
			if x, y, ok := measureTextBounds(m.Text, m.FontSize, m.Font); ok {
				tw, th = x, y
			}
		}
		r = a.X + tw
		b = a.Y + th
		if m.Kind == "pin" {
			l = a.X - pinRadius(m) - m.Width*.35
			t = a.Y - pinRadius(m) - m.Width*.35
			r = a.X + pinRadius(m) + m.Width*.35
			b = a.Y + pinRadius(m) + m.Width*.35
			if m.Text != "" {
				r = math.Max(r, a.X+m.FontSize+tw)
				b = math.Max(b, a.Y-m.FontSize*.6+th)
			}
		}

	}
	return
}

// Four independent handles in image coordinates. Text scales proportionally.
func cornerPoints(m mark) []reviewPoint {
	l, t, r, b := markBounds(m)
	return []reviewPoint{{l, t}, {r, t}, {r, b}, {l, b}}
}
func resizeMark(m mark, corner int, to reviewPoint, uniform bool) mark {
	if corner < 0 || corner > 3 || len(m.Points) == 0 {
		return m
	}
	corners := cornerPoints(m)
	a := corners[corner]
	fixed := corners[(corner+2)%4]
	dx, dy := a.X-fixed.X, a.Y-fixed.Y
	sx, sy := 1.0, 1.0
	if math.Abs(dx) > 1e-6 {
		sx = math.Max(.03, (to.X-fixed.X)/dx)
	}
	if math.Abs(dy) > 1e-6 {
		sy = math.Max(.03, (to.Y-fixed.Y)/dy)
	}
	if uniform || m.Kind == "text" || m.Kind == "pin" {
		v := sx
		if math.Abs(sy-1) > math.Abs(sx-1) {
			v = sy
		}
		sx, sy = v, v
	}
	m.Points = append([]reviewPoint(nil), m.Points...)
	m.ink = nil
	for i, p := range m.Points {
		m.Points[i] = reviewPoint{fixed.X + (p.X-fixed.X)*sx, fixed.Y + (p.Y-fixed.Y)*sy}
	}
	if m.Kind == "text" || m.Kind == "pin" {
		m.FontSize *= sx
	}
	return m
}

// Stabilized, velocity-sensitive ink outline. All measurements are in image
// pixels, so viewport and full resolution export use the exact same geometry.
func inkOutline(points []reviewPoint, width float64) []reviewPoint {
	if len(points) < 2 || width <= 0 {
		return nil
	}
	// Low-pass position filter, maintaining endpoints and suppressing tiny jitter.
	q := make([]reviewPoint, 1, len(points))
	q[0] = points[0]
	for i := 1; i < len(points)-1; i++ {
		a, b, c := points[i-1], points[i], points[i+1]
		d1, d2 := math.Hypot(b.X-a.X, b.Y-a.Y), math.Hypot(c.X-b.X, c.Y-b.Y)
		v := b
		if d1+d2 > 1e-9 && d1 > 0 && d2 > 0 {
			chord := reviewPoint{(a.X*d2 + c.X*d1) / (d1 + d2), (a.Y*d2 + c.Y*d1) / (d1 + d2)}
			blend := .42 * math.Min(1, width*2/math.Max(d1, d2))
			// Keep deliberate sharp corners, filter small hand tremors.
			dot := ((b.X-a.X)*(c.X-b.X) + (b.Y-a.Y)*(c.Y-b.Y)) / (d1 * d2)
			if dot < .2 {
				blend *= .35
			}
			v = reviewPoint{b.X + (chord.X-b.X)*blend, b.Y + (chord.Y-b.Y)*blend}
		}
		if math.Hypot(v.X-q[len(q)-1].X, v.Y-q[len(q)-1].Y) > width*.025 {
			q = append(q, v)
		}
	}
	q = append(q, points[len(points)-1])
	if len(q) < 2 {
		return nil
	}
	// Sample a smooth centerline. Bound subdivision for large artwork.
	segs := smoothSegments(q)
	center := []reviewPoint{q[0]}
	radii := []float64{width * .43}
	prev := q[0]
	radius := width * .43
	pressure := .5
	for i, b := range segs {
		a := q[i]
		dist := math.Hypot(b.End.X-a.X, b.End.Y-a.Y)
		steps := int(math.Ceil(dist / math.Max(.1, width*.42)))
		if steps < 1 {
			steps = 1
		}
		if steps > 24 {
			steps = 24
		}
		speed := math.Min(1, dist/math.Max(width*3, 1e-6))
		pressure += ((1 - speed) - pressure) * .20
		target := width * (.48 + .42*(pressure-.5))
		for j := 1; j <= steps; j++ {
			t := float64(j) / float64(steps)
			u := 1 - t
			v := reviewPoint{u*u*u*a.X + 3*u*u*t*b.C1.X + 3*u*t*t*b.C2.X + t*t*t*b.End.X, u*u*u*a.Y + 3*u*u*t*b.C1.Y + 3*u*t*t*b.C2.Y + t*t*t*b.End.Y}
			if math.Hypot(v.X-prev.X, v.Y-prev.Y) < 1e-8 {
				continue
			}
			radius += (target - radius) * (1 - math.Exp(-math.Max(dist/float64(steps), .00001)/math.Max(width*1.8, .00001)))
			center = append(center, v)
			radii = append(radii, radius)
			prev = v
		}
	}
	if len(center) < 2 {
		return nil
	}
	left, right := make([]reviewPoint, len(center)), make([]reviewPoint, len(center))
	angles := make([]float64, len(center))
	for i, p := range center {
		a, b := center[maxInk(0, i-1)], center[minInk(len(center)-1, i+1)]
		angle := math.Atan2(b.Y-a.Y, b.X-a.X)
		angles[i] = angle
		nx, ny := -math.Sin(angle)*radii[i], math.Cos(angle)*radii[i]
		left[i] = reviewPoint{p.X + nx, p.Y + ny}
		right[i] = reviewPoint{p.X - nx, p.Y - ny}
	}
	out := append([]reviewPoint(nil), left...)
	end := len(center) - 1
	capArc := func(i int, from float64) {
		for j := 1; j < 12; j++ {
			a := from - math.Pi*float64(j)/12
			out = append(out, reviewPoint{center[i].X + radii[i]*math.Cos(a), center[i].Y + radii[i]*math.Sin(a)})
		}
	}
	capArc(end, angles[end]+math.Pi/2)
	for i := end; i >= 0; i-- {
		out = append(out, right[i])
	}
	capArc(0, angles[0]-math.Pi/2)
	return out
}
func maxInk(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInk(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// History shares immutable ink geometry across snapshots. A live draft has no cache.
func prepareInk(m *mark) {
	if m.Kind == "pen" && !m.Dash && (m.ink == nil || m.inkWidth != m.Width) {
		m.ink = inkOutline(m.Points, m.Width)
		m.inkWidth = m.Width
	}
}
func cachedInk(m mark) []reviewPoint {
	if m.ink != nil && m.inkWidth == m.Width {
		return m.ink
	}
	return inkOutline(m.Points, m.Width)
}

// Inclusive geometric intersection, not whole-element containment.
func pointInPolygon(p reviewPoint, poly []reviewPoint) bool {
	inside := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
	}
	return inside
}
func segmentInRect(a, b reviewPoint, l, t, r, bot float64) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	lo, hi := 0.0, 1.0
	for _, v := range [][2]float64{{-dx, a.X - l}, {dx, r - a.X}, {-dy, a.Y - t}, {dy, bot - a.Y}} {
		p, q := v[0], v[1]
		if p == 0 {
			if q < 0 {
				return false
			}
			continue
		}
		k := q / p
		if p < 0 {
			lo = math.Max(lo, k)
		} else {
			hi = math.Min(hi, k)
		}
		if lo > hi {
			return false
		}
	}
	return true
}
func intersectedMarks(marks []mark, a, b reviewPoint) []int {
	l, t, r, bot := bounds(a, b)
	out := []int{}
	for i, m := range marks {
		if len(m.Points) == 0 {
			continue
		}
		x, y, z, w := markBounds(m)
		pad := m.Width / 2
		if m.Kind == "pen" {
			pad = m.Width
		}
		if m.Kind == "text" || m.Kind == "pin" {
			pad = 0
		}
		if x-pad > r || y-pad > bot || z+pad < l || w+pad < t {
			continue
		}
		L, T, R, B := l-pad, t-pad, r+pad, bot+pad
		poly := func(p []reviewPoint, closed, filled bool) bool {
			if len(p) == 0 {
				return false
			}
			if len(p) == 1 {
				return segmentInRect(p[0], p[0], L, T, R, B)
			}
			for j := 1; j < len(p); j++ {
				if segmentInRect(p[j-1], p[j], L, T, R, B) {
					return true
				}
			}
			if closed && segmentInRect(p[len(p)-1], p[0], L, T, R, B) {
				return true
			}
			return filled && pointInPolygon(reviewPoint{(L + R) / 2, (T + B) / 2}, p)
		}
		hit := false
		switch m.Kind {
		case "text", "pin":
			hit = true
		case "line":
			hit = poly(m.Points, false, false)
		case "arrow":
			hit = poly(arrowPath(m), false, false)
			for _, g := range arrowTips(m) {
				if g.Radius > 0 {
					dx := math.Max(L-g.Center.X, math.Max(0, g.Center.X-R))
					dy := math.Max(T-g.Center.Y, math.Max(0, g.Center.Y-B))
					hit = hit || math.Hypot(dx, dy) <= g.Radius
				} else {
					hit = hit || poly(g.Points, g.Closed, g.Fill)
				}
			}
		case "pen":
			ink := cachedInk(m)
			if len(ink) > 2 {
				L, T, R, B = l, t, r, bot
				hit = poly(ink, true, true)
			} else {
				hit = poly(m.Points, false, false)
			}
		case "box":
			hit = poly([]reviewPoint{{x, y}, {z, y}, {z, w}, {x, w}}, true, false)
		case "ellipse":
			cx, cy, rx, ry := (x+z)/2, (y+w)/2, (z-x)/2, (w-y)/2
			if rx <= 0 || ry <= 0 {
				hit = segmentInRect(m.Points[0], m.Points[len(m.Points)-1], L, T, R, B)
			} else {
				near := math.Hypot(math.Max(L-cx, math.Max(0, cx-R))/rx, math.Max(T-cy, math.Max(0, cy-B))/ry)
				far := math.Hypot(math.Max(math.Abs(L-cx), math.Abs(R-cx))/rx, math.Max(math.Abs(T-cy), math.Abs(B-cy))/ry)
				hit = near <= 1 && far >= 1
			}
		}
		if hit {
			out = append(out, i)
		}
	}
	return out
}
func translateMarks(marks []mark, indices []int, dx, dy float64) []mark {
	out := snapshot(marks)
	for _, i := range indices {
		if i < 0 || i >= len(out) {
			continue
		}
		m := out[i]
		m.Points = append([]reviewPoint(nil), m.Points...)
		for j, p := range m.Points {
			m.Points[j] = reviewPoint{p.X + dx, p.Y + dy}
		}
		if m.ink != nil {
			m.ink = append([]reviewPoint(nil), m.ink...)
			for j, q := range m.ink {
				m.ink[j] = reviewPoint{q.X + dx, q.Y + dy}
			}
		}
		out[i] = m
	}
	return out
}
func withoutMarks(marks []mark, indices []int) []mark {
	skip := map[int]bool{}
	for _, i := range indices {
		skip[i] = true
	}
	out := make([]mark, 0, len(marks))
	for i, m := range marks {
		if !skip[i] {
			out = append(out, m)
		}
	}
	return out
}

// A closed, midpoint-quadratic outline, expressed as cubic segments for D2D.
func inkCurves(p []reviewPoint) (reviewPoint, []curveSegment) {
	if len(p) < 3 {
		return reviewPoint{}, nil
	}
	mid := func(a, b reviewPoint) reviewPoint { return reviewPoint{(a.X + b.X) / 2, (a.Y + b.Y) / 2} }
	start := mid(p[len(p)-1], p[0])
	a := start
	out := make([]curveSegment, 0, len(p))
	for i, q := range p {
		b := mid(q, p[(i+1)%len(p)])
		out = append(out, curveSegment{reviewPoint{a.X + (q.X-a.X)*2/3, a.Y + (q.Y-a.Y)*2/3}, reviewPoint{b.X + (q.X-b.X)*2/3, b.Y + (q.Y-b.Y)*2/3}, b})
		a = b
	}
	return start, out
}
