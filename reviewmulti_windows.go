//go:build windows

package main

import "math"

var selectedGroup []int
var marqueeActive, groupMoving bool
var marqueeStart, marqueeEnd point
var marqueeBase []int
var groupStart reviewPoint
var groupPreview []mark

func selectionIndices() []int {
	if len(selectedGroup) > 1 {
		return selectedGroup
	}
	if selectedIndex >= 0 {
		return []int{selectedIndex}
	}
	return nil
}
func allIndices(n int) []int {
	v := make([]int, n)
	for i := range v {
		v[i] = i
	}
	return v
}
func selectIndices(v []int) {
	selectedIndex = -1
	selectedGroup = nil
	if len(v) > 0 {
		selectedIndex = v[0]
	}
	if len(v) > 1 {
		selectedGroup = append([]int(nil), v...)
	}
}
func mergeIndices(a, b []int) []int {
	v := append([]int(nil), a...)
	for _, i := range b {
		found := false
		for _, j := range v {
			if i == j {
				found = true
				break
			}
		}
		if !found {
			v = append(v, i)
		}
	}
	return v
}
func rawMark(pt point) reviewPoint {
	p := currentPixels()
	if p == nil {
		return reviewPoint{}
	}
	r := imageRect(p)
	s := scale(p)
	return reviewPoint{(float64(pt.X) - float64(r.L)) / s, (float64(pt.Y) - float64(r.T)) / s}
}
func startMarquee(pt point) {
	marqueeBase = nil
	if call(user, "GetKeyState", 0x10)&0x8000 != 0 {
		marqueeBase = append([]int(nil), selectionIndices()...)
	}
	selectIndices(marqueeBase)
	marqueeStart = pt
	marqueeEnd = pt
	marqueeActive = true
	call(user, "SetCapture", canvas)
	redraw()
}
func groupBounds(marks []mark, indices []int) (l, t, r, b float64) {
	l, t, r, b = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, i := range indices {
		if i < 0 || i >= len(marks) {
			continue
		}
		a, c, e, f := markBounds(marks[i])
		l = math.Min(l, a)
		t = math.Min(t, c)
		r = math.Max(r, e)
		b = math.Max(b, f)
	}
	return
}
func multiBegin(d *reviewDoc, a reviewPoint, pt point, s float64) bool {
	if call(user, "GetKeyState", 0x10)&0x8000 != 0 {
		for i := len(d.Marks) - 1; i >= 0; i-- {
			if hitMark(d.Marks[i], a, 8/s) {
				v := append([]int(nil), selectionIndices()...)
				for j, k := range v {
					if k == i {
						selectIndices(append(v[:j], v[j+1:]...))
						redraw()
						return true
					}
				}
				selectIndices(append(v, i))
				redraw()
				return true
			}
		}
		startMarquee(pt)
		return true
	}
	if len(selectedGroup) < 2 {
		return false
	}
	l, t, r, b := groupBounds(d.Marks, selectedGroup)
	pad := 8 / s
	if a.X >= l-pad && a.X <= r+pad && a.Y >= t-pad && a.Y <= b+pad {
		groupMoving = true
		groupStart = a
		groupPreview = nil
		call(user, "SetCapture", canvas)
		return true
	}
	selectIndices(nil)
	return false
}
func moveMultiDrag(pt point) {
	d := activeDoc()
	if d == nil {
		return
	}
	if marqueeActive {
		marqueeEnd = pt
		selectIndices(mergeIndices(marqueeBase, intersectedMarks(d.Marks, rawMark(marqueeStart), rawMark(pt))))
	} else if groupMoving {
		a := rawMark(pt)
		groupPreview = translateMarks(d.Marks, selectedGroup, a.X-groupStart.X, a.Y-groupStart.Y)
	}
	call(user, "InvalidateRect", canvas, 0, 0)
}
func endMultiDrag(pt point) {
	moveMultiDrag(pt)
	if groupMoving && groupPreview != nil {
		a := rawMark(pt)
		if p := currentPixels(); p != nil && math.Hypot(a.X-groupStart.X, a.Y-groupStart.Y)*scale(p) >= 1 {
			if d := activeDoc(); d != nil {
				d.change(groupPreview)
			}
		}
	}
	marqueeActive = false
	groupMoving = false
	groupPreview = nil
	marqueeBase = nil
	call(user, "ReleaseCapture")
	redraw()
}
func cancelMultiDrag() {
	if marqueeActive {
		selectIndices(marqueeBase)
	}
	marqueeActive = false
	groupMoving = false
	groupPreview = nil
	marqueeBase = nil
	call(user, "ReleaseCapture")
	redraw()
}
func applySelection(fn func(*mark)) {
	d := activeDoc()
	if d == nil || currentPixels() == nil || len(selectionIndices()) == 0 {
		return
	}
	a := snapshot(d.Marks)
	for _, i := range selectionIndices() {
		if i >= 0 && i < len(a) {
			fn(&a[i])
		}
	}
	d.change(a)
}
func multiRects(r rectF, p *pixels) (group, marquee rectF, hasGroup, hasMarquee bool) {
	if reviewTool != "pan" || inlineEdit != 0 {
		return
	}
	if d := activeDoc(); d != nil && len(selectedGroup) > 1 {
		marks := d.Marks
		if groupMoving && groupPreview != nil {
			marks = groupPreview
		}
		l, t, rr, b := groupBounds(marks, selectedGroup)
		s := scale(p)
		pad := float32(S(5))
		group = rectF{r.L + float32(l*s) - pad, r.T + float32(t*s) - pad, r.L + float32(rr*s) + pad, r.T + float32(b*s) + pad}
		hasGroup = true
	}
	if marqueeActive {
		l, t, rr, b := bounds(reviewPoint{float64(marqueeStart.X), float64(marqueeStart.Y)}, reviewPoint{float64(marqueeEnd.X), float64(marqueeEnd.Y)})
		marquee = rectF{float32(l), float32(t), float32(rr), float32(b)}
		hasMarquee = true
	}
	return
}
func drawMultiGPU(r rectF, p *pixels) {
	g, m, hg, hm := multiRects(r, p)
	if !hg && !hm {
		return
	}
	c := rgba(0xffaeb8, 1)
	var b uintptr
	if failed(com(target, 8, ptr(&c[0]), 0, ptr(&b))) || b == 0 {
		return
	}
	defer com(b, 2)
	if hm {
		v := rgba(0xffaeb8, .13)
		com(b, 8, ptr(&v[0]))
		com(target, 17, ptr(&m), b)
		com(b, 8, ptr(&c[0]))
		com(target, 16, ptr(&m), b, f32(1.2), 0)
	}
	if hg {
		com(target, 16, ptr(&g), b, f32(1.4), 0)
	}
}
func drawMultiCPU(dc uintptr, r rectF, p *pixels) {
	g, m, hg, hm := multiRects(r, p)
	draw := func(q rectF) { stroke(dc, R(int(q.L), int(q.T), max(1, int(q.R-q.L)), max(1, int(q.B-q.T))), rvAccent) }
	if hm {
		draw(m)
	}
	if hg {
		draw(g)
	}
}
