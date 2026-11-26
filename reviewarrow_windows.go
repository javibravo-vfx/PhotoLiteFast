//go:build windows

package main

var defaultStartTip = "none"
var defaultEndTip = "arrow"

func drawArrowCurve(rt, df, brush, style uintptr, m mark) bool {
	if df == 0 || len(m.Points) != 3 {
		return false
	}
	var path, sink uintptr
	if failed(com(df, 10, ptr(&path))) || path == 0 {
		return false
	}
	defer com(path, 2)
	if failed(com(path, 17, ptr(&sink))) || sink == 0 {
		return false
	}
	defer com(sink, 2)
	com(sink, 5, packed(m.Points[0]), 1)
	q := arrowBezier(m.Points)
	v := [6]float32{float32(q.C1.X), float32(q.C1.Y), float32(q.C2.X), float32(q.C2.Y), float32(q.End.X), float32(q.End.Y)}
	com(sink, 7, ptr(&v[0]), 1)
	com(sink, 8, 0)
	if failed(com(sink, 9)) {
		return false
	}
	com(rt, 22, path, brush, f32(m.Width), style)
	return true
}
func fillArrowPolygon(rt, df, brush uintptr, p []reviewPoint) bool {
	if df == 0 || len(p) < 3 {
		return false
	}
	var path, sink uintptr
	if failed(com(df, 10, ptr(&path))) || path == 0 {
		return false
	}
	defer com(path, 2)
	if failed(com(path, 17, ptr(&sink))) || sink == 0 {
		return false
	}
	defer com(sink, 2)
	com(sink, 5, packed(p[0]), 0)
	ps := make([][2]float32, len(p)-1)
	for i, q := range p[1:] {
		ps[i] = [2]float32{float32(q.X), float32(q.Y)}
	}
	com(sink, 6, ptr(&ps[0]), uintptr(len(ps)))
	com(sink, 8, 1)
	if failed(com(sink, 9)) {
		return false
	}
	com(rt, 23, path, brush, 0)
	return true
}

// DirectWrite's ink bounds provide geometric centering. A small optical
// correction for Segoe UI's asymmetric digit one brings its stem toward center.
func pinOpticalOffset(s string, sz float64) float64 {
	if s == "1" {
		return -.045 * sz
	}
	return 0
}

func chooseArrowTip(h uintptr, side string, current string) {
	menu := call(user, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer call(user, "DestroyMenu", menu)
	for i, t := range tipStyles {
		flags := uintptr(0)
		if t == current {
			flags = 8
		}
		call(user, "AppendMenuW", menu, flags, uintptr(i+1), u(tipNames[i]))
	}
	var pt point
	call(user, "GetCursorPos", ptr(&pt))
	choice := call(user, "TrackPopupMenu", menu, 0x100|0x80|2, n(int(pt.X)), n(int(pt.Y)), 0, hwnd, 0)
	if choice >= 1 && choice <= uintptr(len(tipStyles)) {
		reviewAction("rvtip:" + side + ":" + tipStyles[choice-1])
	}
}
