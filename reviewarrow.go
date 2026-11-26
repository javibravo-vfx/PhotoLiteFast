package main

import "math"

// Old files omit both tips: the end defaults to an open arrow, the start to none.
var tipStyles = []string{"none", "arrow", "triangle", "triangle_outline", "dot", "circle", "bar", "diamond"}
var tipNames = []string{"None", "Arrow", "Triangle", "Open triangle", "Dot", "Circle", "Bar", "Diamond"}

func tipStyle(m mark, start bool) string {
	if start {
		if m.StartTip == "" {
			return "none"
		}
		return m.StartTip
	}
	if m.EndTip == "" {
		return "arrow"
	}
	return m.EndTip
}
func validTip(s string) bool {
	if s == "" {
		return true
	}
	for _, t := range tipStyles {
		if t == s {
			return true
		}
	}
	return false
}
func swapTips(m mark) mark {
	a, b := tipStyle(m, true), tipStyle(m, false)
	m.StartTip = b
	m.EndTip = a
	return m
}
func midPoint(a, b reviewPoint) reviewPoint { return reviewPoint{(a.X + b.X) / 2, (a.Y + b.Y) / 2} }
func arrowHandles(m mark) []reviewPoint {
	if len(m.Points) == 2 && m.Kind == "arrow" {
		return []reviewPoint{m.Points[0], midPoint(m.Points[0], m.Points[1]), m.Points[1]}
	}
	return m.Points
}

// A quadratic passing through the middle handle at t=.5. This allows the handle
// to sit on the actual curve rather than float outside the visible arrow.
func arrowControl(p []reviewPoint) reviewPoint {
	a, b, c := p[0], p[1], p[2]
	return reviewPoint{2*b.X - (a.X+c.X)/2, 2*b.Y - (a.Y+c.Y)/2}
}
func arrowBezier(p []reviewPoint) curveSegment {
	a, b, c := p[0], arrowControl(p), p[2]
	return curveSegment{reviewPoint{a.X + (b.X-a.X)*2/3, a.Y + (b.Y-a.Y)*2/3}, reviewPoint{c.X + (b.X-c.X)*2/3, c.Y + (b.Y-c.Y)*2/3}, c}
}
func arrowPath(m mark) []reviewPoint {
	p := m.Points
	if len(p) != 3 {
		return p
	}
	a, c, b := p[0], arrowControl(p), p[2]
	out := make([]reviewPoint, 65)
	for i := range out {
		t := float64(i) / 64
		u := 1 - t
		out[i] = reviewPoint{u*u*a.X + 2*u*t*c.X + t*t*b.X, u*u*a.Y + 2*u*t*c.Y + t*t*b.Y}
	}
	return out
}

type tipGeometry struct {
	Points       []reviewPoint
	Closed, Fill bool
	Center       reviewPoint
	Radius       float64
}

func arrowTips(m mark) []tipGeometry {
	if m.Kind != "arrow" || len(m.Points) < 2 {
		return nil
	}
	p := m.Points
	a, b := p[0], p[len(p)-1]
	fromStart, fromEnd := b, a
	if len(p) == 3 {
		fromStart = arrowControl(p)
		fromEnd = fromStart
	}
	length := math.Hypot(b.X-a.X, b.Y-a.Y)
	if len(p) == 3 {
		length = math.Hypot(p[1].X-a.X, p[1].Y-a.Y) + math.Hypot(b.X-p[1].X, b.Y-p[1].Y)
	}
	out := []tipGeometry{}
	for _, v := range []struct {
		style              string
		from, to, fallback reviewPoint
	}{{tipStyle(m, true), fromStart, a, b}, {tipStyle(m, false), fromEnd, b, a}} {
		if v.style == "none" {
			continue
		}
		dx, dy := v.to.X-v.from.X, v.to.Y-v.from.Y
		d := math.Hypot(dx, dy)
		if d < 1e-8 {
			dx, dy = v.to.X-v.fallback.X, v.to.Y-v.fallback.Y
			d = math.Hypot(dx, dy)
		}
		if d < 1e-8 {
			continue
		}
		dx /= d
		dy /= d
		h := math.Min(length*.42, m.Width*4.5)
		if h <= 0 {
			continue
		}
		at := func(back, side float64) reviewPoint {
			return reviewPoint{v.to.X - dx*back - dy*side, v.to.Y - dy*back + dx*side}
		}
		g := tipGeometry{}
		switch v.style {
		case "arrow":
			g.Points = []reviewPoint{at(h*.87, h*.5), v.to, at(h*.87, -h*.5)}
		case "triangle", "triangle_outline":
			g.Points = []reviewPoint{v.to, at(h, h*.5), at(h, -h*.5)}
			g.Closed = true
			g.Fill = v.style == "triangle"
		case "dot", "circle":
			g.Center = v.to
			g.Radius = h * .38
			g.Fill = v.style == "dot"
		case "bar":
			g.Points = []reviewPoint{at(0, h*.55), at(0, -h*.55)}
		case "diamond":
			g.Points = []reviewPoint{v.to, at(h*.5, h*.4), at(h, 0), at(h*.5, -h*.4)}
			g.Closed = true
		}
		out = append(out, g)
	}
	return out
}
