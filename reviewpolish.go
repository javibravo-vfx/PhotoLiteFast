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
