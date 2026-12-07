package main

import "math"

// Stable semantic styles keep the sidecar portable across Windows computers.
func fontFamily(style string) string {
	switch style {
	case "hand":
		return "Segoe Print"
	case "script":
		return "Segoe Script"
	default:
		return "Segoe UI"
	}
}
func validFont(style string) bool {
	return style == "" || style == "clean" || style == "hand" || style == "script"
}
func validPin(style string) bool { return style == "" || style == "ring" || style == "solid" }
func pinRadius(m mark) float64   { return m.FontSize * .72 }
func pinNumberSize(m mark) float64 {
	n := lenInt(m.Number)
	return m.FontSize * math.Min(.88, 1.78/float64(n))
}
func lenInt(v int) int {
	n := 1
	for v >= 10 || v <= -10 {
		v /= 10
		n++
	}
	if v < 0 {
		n++
	}
	return n
}
func pinTextColor(c uint32) uint32 {
	// Contrast on saturated badge colors; COLORREF is BGR.
	linear := func(v uint32) float64 {
		x := float64(v&255) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	l := .2126*linear(c) + .7152*linear(c>>8) + .0722*linear(c>>16)
	if l > .179 {
		return 0x151515
	}
	return 0xffffff
}

// Remove only near-collinear intermediate input samples; preserve endpoints,
// small corners and the distance cadence used by the simulated pressure model.
func simplifyInk(p []reviewPoint, w float64) []reviewPoint {
	if len(p) < 3 {
		return p
	}
	q := make([]reviewPoint, 0, len(p))
	q = append(q, p[0])
	tol := w * .045
	for i := 1; i < len(p)-1; i++ {
		a, b, c := q[len(q)-1], p[i], p[i+1]
		if segmentDistance(b, a, c) <= tol && math.Hypot(c.X-a.X, c.Y-a.Y) < w*1.6 && (b.X-a.X)*(c.X-b.X)+(b.Y-a.Y)*(c.Y-b.Y) >= 0 {
			continue
		}
		q = append(q, b)
	}
	return append(q, p[len(p)-1])
}
func distanceBetweenSegments(a, b, c, d reviewPoint) float64 {
	cross := func(a, b, c reviewPoint) float64 { return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X) }
	x, y, z, v := cross(a, b, c), cross(a, b, d), cross(c, d, a), cross(c, d, b)
	if (x < 0 && y > 0 || x > 0 && y < 0) && (z < 0 && v > 0 || z > 0 && v < 0) {
		return 0
	}
	return math.Min(math.Min(segmentDistance(a, c, d), segmentDistance(b, c, d)), math.Min(segmentDistance(c, a, b), segmentDistance(d, a, b)))
}
func sweepNear(m mark, a, b reviewPoint, tol float64) bool {
	l, t, r, bt := markBounds(m)
	x, y, z, v := bounds(a, b)
	pad := tol + m.Width*.6
	return x <= r+pad && z >= l-pad && y <= bt+pad && v >= t-pad
}
func sweepHits(m mark, a, b reviewPoint, tol float64) bool {
	if !sweepNear(m, a, b, tol) {
		return false
	}
	if m.Kind == "pen" || m.Kind == "line" {
		if len(m.Points) == 1 {
			return segmentDistance(m.Points[0], a, b) <= tol+m.Width/2
		}
		for i := 1; i < len(m.Points); i++ {
			if distanceBetweenSegments(a, b, m.Points[i-1], m.Points[i]) <= tol+m.Width/2 {
				return true
			}
		}
		return false
	}
	steps := max(1, min(4096, int(math.Ceil(math.Hypot(b.X-a.X, b.Y-a.Y)/math.Max(tol*.45, .001)))))
	for i := 0; i <= steps; i++ {
		q := float64(i) / float64(steps)
		if hitMark(m, reviewPoint{a.X + (b.X-a.X)*q, a.Y + (b.Y-a.Y)*q}, tol) {
			return true
		}
	}
	return false
}

// Split only freehand paths. Shapes, arrows and text remain atomic objects.
// A straight segment intersects a convex capsule in at most one interval.
func cutPen(m mark, a, b reviewPoint, tol float64) []mark {
	if !sweepHits(m, a, b, tol) {
		return []mark{m}
	}
	if len(m.Points) < 2 {
		return nil
	}
	radius := tol + m.Width*.5
	inside := func(p reviewPoint) bool { return segmentDistance(p, a, b) <= radius }
	var result []mark
	var run []reviewPoint
	appendPoint := func(p reviewPoint) {
		if len(run) == 0 || run[len(run)-1] != p {
			run = append(run, p)
		}
	}
	flush := func() {
		if len(run) > 0 {
			v := m
			v.Points = run
			v.ink = nil
			result = append(result, v)
			run = nil
		}
	}
	for i := 1; i < len(m.Points); i++ {
		p, q := m.Points[i-1], m.Points[i]
		if distanceBetweenSegments(p, q, a, b) > radius {
			appendPoint(p)
			appendPoint(q)
			continue
		}
		at := func(t float64) reviewPoint { return reviewPoint{p.X + (q.X-p.X)*t, p.Y + (q.Y-p.Y)*t} }
		// Convex distance: ternary search for nearest point, then bisect both edges.
		lo, hi := 0.0, 1.0
		for j := 0; j < 32; j++ {
			x, y := (2*lo+hi)/3, (lo+2*hi)/3
			if segmentDistance(at(x), a, b) < segmentDistance(at(y), a, b) {
				hi = y
			} else {
				lo = x
			}
		}
		mid := (lo + hi) / 2
		if !inside(at(mid)) {
			appendPoint(p)
			appendPoint(q)
			continue
		}
		if !inside(p) {
			lo, hi = 0, mid
			for j := 0; j < 24; j++ {
				x := (lo + hi) / 2
				if inside(at(x)) {
					hi = x
				} else {
					lo = x
				}
			}
			appendPoint(p)
			appendPoint(at(lo))
		}
		flush()
		if !inside(q) {
			lo, hi = mid, 1
			for j := 0; j < 24; j++ {
				x := (lo + hi) / 2
				if inside(at(x)) {
					lo = x
				} else {
					hi = x
				}
			}
			appendPoint(at(hi))
			appendPoint(q)
		}
	}
	flush()
	return result
}

type markupPreset struct {
	Name        string
	Color       uint32
	Width, Size int
	Font, Tool  string
}

var markupPresets = []markupPreset{{"Comp note", 0x44dcff, 4, 24, "hand", "arrow"}, {"Paint note", 0xffc45a, 4, 24, "hand", "arrow"}, {"Tracking note", 0x77e35a, 4, 24, "clean", "pin"}, {"Cleanup note", 0x4040ff, 4, 24, "hand", "arrow"}, {"Extend note", 0xe789cc, 4, 24, "hand", "pen"}}

func pinStyleKey(s string) string {
	if s == "solid" {
		return "solid"
	}
	return "ring"
}
func pinFillColor(m mark) (bg, fg uint32, opacity float32) {
	if m.PinFill > 0 {
		bg = m.PinFill - 1
		return bg, pinTextColor(bg), 1
	}
	if m.PinStyle == "solid" {
		return m.Color, pinTextColor(m.Color), 1
	}
	return 0x171717, pinTextColor(0x171717), .92
}

// Toolbar tools that create a variant of a base annotation kind. The variant
// is stored as flags on the mark, so selection, editing, erasing and export
// keep working exactly as for the base kind.
func toolMark(tool string) (kind string, dash, smooth bool) {
	switch tool {
	case "arrowdash":
		return "arrow", true, false
	case "linedash":
		return "line", true, false
	case "smooth":
		return "pen", false, true
	case "smoothdash":
		return "pen", true, true
	}
	return tool, false, false
}
func toolKind(tool string) string { k, _, _ := toolMark(tool); return k }

// Dash pattern in stroke widths. Dashes use round caps, which add one stroke
// width to every dash: visible dashes are 2.6 widths long with 2.2-width gaps.
var reviewDashPattern = [2]float32{1.6, 3.2}

// steadyInk is a "lazy brush" stabilizer: the ink trails the cursor on a
// string of the given length, so hand jitter shorter than the string never
// reaches the stroke.
func steadyInk(ink, cursor reviewPoint, radius float64) (reviewPoint, bool) {
	dx, dy := cursor.X-ink.X, cursor.Y-ink.Y
	l := math.Hypot(dx, dy)
	if l <= radius || l == 0 {
		return ink, false
	}
	k := (l - radius) / l
	return reviewPoint{ink.X + dx*k, ink.Y + dy*k}, true
}

// smoothInk turns a freehand stroke into a clean curve: resample at an even
// spacing, low-pass it with a few binomial passes (endpoints stay fixed) and
// drop points that no longer add shape. step is the minimum spacing in image
// units (about two screen pixels).
func smoothInk(p []reviewPoint, w, step float64) []reviewPoint {
	if len(p) < 3 {
		return p
	}
	step = math.Max(step, w*.5)
	if step <= 0 {
		return p
	}
	// Even resampling along the polyline.
	q := []reviewPoint{p[0]}
	carry := 0.0
	for i := 1; i < len(p); i++ {
		a, b := p[i-1], p[i]
		seg := math.Hypot(b.X-a.X, b.Y-a.Y)
		for seg > 0 && carry+seg >= step {
			t := (step - carry) / seg
			a = reviewPoint{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t}
			q = append(q, a)
			seg = math.Hypot(b.X-a.X, b.Y-a.Y)
			carry = 0
		}
		carry += seg
	}
	if last := p[len(p)-1]; q[len(q)-1] != last {
		q = append(q, last)
	}
	if len(q) < 3 {
		return q
	}
	// Binomial low-pass; more passes on longer strokes, bounded for speed.
	passes := min(8, max(2, len(q)/6))
	tmp := make([]reviewPoint, len(q))
	for n := 0; n < passes; n++ {
		tmp[0], tmp[len(q)-1] = q[0], q[len(q)-1]
		for i := 1; i < len(q)-1; i++ {
			tmp[i] = reviewPoint{(q[i-1].X + 2*q[i].X + q[i+1].X) / 4, (q[i-1].Y + 2*q[i].Y + q[i+1].Y) / 4}
		}
		q, tmp = tmp, q
	}
	// Ramer–Douglas–Peucker with a sub-pixel tolerance keeps curves round.
	tol := math.Max(step*.12, w*.04)
	keep := make([]bool, len(q))
	keep[0], keep[len(q)-1] = true, true
	var rdp func(a, b int)
	rdp = func(a, b int) {
		far, best := -1, tol
		for i := a + 1; i < b; i++ {
			if d := segmentDistance(q[i], q[a], q[b]); d > best {
				far, best = i, d
			}
		}
		if far >= 0 {
			keep[far] = true
			rdp(a, far)
			rdp(far, b)
		}
	}
	rdp(0, len(q)-1)
	out := make([]reviewPoint, 0, len(q))
	for i, v := range q {
		if keep[i] {
			out = append(out, v)
		}
	}
	return out
}

// fitDash stretches reviewDashPattern slightly so a dashed line or arrow
// shaft of the given length both starts and ends with a dash (never a gap
// next to the arrowhead). Values are in stroke widths, as Direct2D expects.
func fitDash(length, w float64) [2]float32 {
	d, g := float64(reviewDashPattern[0]), float64(reviewDashPattern[1])
	if w <= 0 || length <= 0 {
		return reviewDashPattern
	}
	units := length / w
	n := math.Round((units - d) / (d + g))
	if n < 1 {
		return reviewDashPattern
	}
	k := units / (n*(d+g) + d)
	return [2]float32{float32(d * k), float32(g * k)}
}

// shaftLength is the drawn length of a line or arrow shaft (curved arrows
// are measured along their Bézier).
func shaftLength(m mark) float64 {
	if len(m.Points) < 2 {
		return 0
	}
	if m.Kind == "arrow" && len(m.Points) == 3 {
		q := arrowBezier(m.Points)
		p0 := m.Points[0]
		at := func(t float64) reviewPoint {
			u := 1 - t
			return reviewPoint{u*u*u*p0.X + 3*u*u*t*q.C1.X + 3*u*t*t*q.C2.X + t*t*t*q.End.X, u*u*u*p0.Y + 3*u*u*t*q.C1.Y + 3*u*t*t*q.C2.Y + t*t*t*q.End.Y}
		}
		l, prev := 0.0, p0
		for i := 1; i <= 48; i++ {
			p := at(float64(i) / 48)
			l += math.Hypot(p.X-prev.X, p.Y-prev.Y)
			prev = p
		}
		return l
	}
	a, b := m.Points[0], m.Points[len(m.Points)-1]
	return math.Hypot(b.X-a.X, b.Y-a.Y)
}
