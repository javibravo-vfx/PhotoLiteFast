//go:build windows

package main

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// Draw UI icons with native vector antialiasing, independent of the image renderer.
// The original GDI routine is kept as a fallback if GDI+ cannot initialize.
var gdip = syscall.NewLazyDLL("gdiplus.dll")
var gdipToken uintptr

func startIcons() {
	if gdip.Load() != nil {
		return
	}
	in := struct {
		Version            uint32
		Callback           uintptr
		NoThread, NoCodecs int32
	}{Version: 1}
	if call(gdip, "GdiplusStartup", uintptr(unsafe.Pointer(&gdipToken)), uintptr(unsafe.Pointer(&in)), 0) != 0 {
		gdipToken = 0
	}
}
func stopIcons() {
	if gdipToken != 0 {
		call(gdip, "GdiplusShutdown", gdipToken)
		gdipToken = 0
	}
}

type iconPoint struct{ X, Y float32 }

func vectorIcon(dc uintptr, x, y int, name string, c uintptr) bool {
	if gdipToken == 0 || name == "actual" || name == "plus" || name == "minus" {
		return false
	}
	var gr, pen uintptr
	if call(gdip, "GdipCreateFromHDC", dc, uintptr(unsafe.Pointer(&gr))) != 0 || gr == 0 {
		return false
	}
	defer call(gdip, "GdipDeleteGraphics", gr)
	call(gdip, "GdipSetSmoothingMode", gr, 4)
	call(gdip, "GdipSetPixelOffsetMode", gr, 4)
	argb := uintptr(0xff000000) | ((c & 255) << 16) | (c & 0xff00) | ((c >> 16) & 255)
	d := float64(dpi) / 96
	mirror := 1.0
	if strings.HasPrefix(name, "rvstart_") {
		name = "rvtip_" + strings.TrimPrefix(name, "rvstart_")
		mirror = -1
	}
	if call(gdip, "GdipCreatePen1", argb, f32(1.65*d), 2, uintptr(unsafe.Pointer(&pen))) != 0 || pen == 0 {
		return false
	}
	defer call(gdip, "GdipDeletePen", pen)
	call(gdip, "GdipSetPenLineJoin", pen, 2)
	call(gdip, "GdipSetPenStartCap", pen, 2)
	call(gdip, "GdipSetPenEndCap", pen, 2)
	line := func(v ...float64) {
		p := make([]iconPoint, len(v)/2)
		for i := range p {
			p[i] = iconPoint{float32(float64(x) + v[2*i]*d*mirror), float32(float64(y) + v[2*i+1]*d)}
		}
		call(gdip, "GdipDrawLines", gr, pen, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)))
		runtime.KeepAlive(p)
	}
	ellipse := func(a, b, w, h float64) {
		if mirror < 0 {
			a = -a - w
		}
		call(gdip, "GdipDrawEllipse", gr, pen, f32(float64(x)+a*d), f32(float64(y)+b*d), f32(w*d), f32(h*d))
	}
	box := func(a, b, w, h float64) { line(a, b, a+w, b, a+w, b+h, a, b+h, a, b) }
	solid := func(v ...float64) {
		ps := make([]iconPoint, len(v)/2)
		for i := range ps {
			ps[i] = iconPoint{float32(float64(x) + v[2*i]*d*mirror), float32(float64(y) + v[2*i+1]*d)}
		}
		var br uintptr
		if call(gdip, "GdipCreateSolidFill", argb, ptr(&br)) == 0 && br != 0 {
			call(gdip, "GdipFillPolygon", gr, br, ptr(&ps[0]), uintptr(len(ps)), 1)
			call(gdip, "GdipDeleteBrush", br)
		}
		runtime.KeepAlive(ps)
	}
	solidCircle := func(a, b, w, h float64) {
		if mirror < 0 {
			a = -a - w
		}
		var br uintptr
		if call(gdip, "GdipCreateSolidFill", argb, ptr(&br)) == 0 && br != 0 {
			call(gdip, "GdipFillEllipse", gr, br, f32(float64(x)+a*d), f32(float64(y)+b*d), f32(w*d), f32(h*d))
			call(gdip, "GdipDeleteBrush", br)
		}
	}

	switch name {
	case "wheelnav":
		call(gdip,"GdipSetPenWidth",pen,f32(1.55*d))
		line(-9,-3,-8.6,-5.3,-7.4,-7.2,-5.5,-8.5,-3.5,-8.8,-1.5,-8.5,.4,-7.2,1.6,-5.3,2,-3,2,3,1.6,5.3,.4,7.2,-1.5,8.5,-3.5,8.8,-5.5,8.5,-7.4,7.2,-8.6,5.3,-9,3,-9,-3)
		line(-3.5,-5,-3.5,-1.5)
		line(5,-3.5,7.5,-6,10,-3.5)
		line(5,3.5,7.5,6,10,3.5)
	case "contactsheet":
		// Four evenly spaced image cells, aligned on the same 18 DIP grid.
		call(gdip,"GdipSetPenWidth",pen,f32(1.5*d))
		for _, a := range []float64{-8.5,1.5} {
			for _, b := range []float64{-8.5,1.5} {
				box(a,b,7,7)
			}
		}
	case "panorama":
		// Antialiased globe in the same visual language as the other toolbar
		// icons. A smooth outline, one meridian and one equator stay legible
		// at 100% Windows scaling as well as on high-DPI displays.
		call(gdip, "GdipSetPenWidth", pen, f32(1.55*d))
		ellipse(-9, -9, 18, 18)
		call(gdip, "GdipSetPenWidth", pen, f32(1.25*d))
		ellipse(-4.1, -9, 8.2, 18)
		line(-8.8, 0, 8.8, 0)
	case "rvhand":
		// Rounded finger and palm contours, in the same 24-unit design grid.
		bez := func(x0, y0, x1, y1, x2, y2, x3, y3 float64) {
			call(gdip, "GdipDrawBezier", gr, pen, f32(float64(x)+x0*d), f32(float64(y)+y0*d), f32(float64(x)+x1*d), f32(float64(y)+y1*d), f32(float64(x)+x2*d), f32(float64(y)+y2*d), f32(float64(x)+x3*d), f32(float64(y)+y3*d))
		}
		line(-4, 1, -4, -6)
		bez(-4, -6, -4, -8, -1, -8, -1, -6)
		line(-1, -6, -1, 0)
		line(-1, -6, -1, -8)
		bez(-1, -8, -1, -10, 2, -10, 2, -8)
		line(2, -8, 2, 0)
		bez(2, -6, 2, -8, 5, -8, 5, -6)
		line(5, -6, 5, 0)
		bez(5, -4, 5, -6, 8, -6, 8, -4)
		line(8, -4, 8, 4)
		bez(8, 4, 8, 8, 5, 10, 1, 10)
		bez(1, 10, -3, 10, -5, 7, -7, 3)
		line(-7, 3, -9, 0)
		bez(-9, 0, -10, -2, -7, -3, -5, -1)
		line(-5, -1, -4, 1)
	case "rvpan":
		line(-6, -6, -2, 7, 1, 1, 7, -2, -6, -6)
		line(1, 1, 7, 7)
	case "rvpen":
		line(-7, 7, -7, 3, 4, -8, 8, -4, -3, 7, -7, 7)
		line(1, -5, 5, -1)
	case "rvarrow":
		line(-8, 0, 8, 0)
		line(3, -5, 8, 0, 3, 5)
	case "rvline", "rvstraight":
		line(-8, 0, 8, 0)
	case "rvarrowdash":
		line(-8, 0, -5.5, 0)
		line(-2.5, 0, 0, 0)
		line(3, 0, 8, 0)
		line(3, -5, 8, 0, 3, 5)
	case "rvlinedash":
		line(-8, 0, -5.5, 0)
		line(-1.25, 0, 1.25, 0)
		line(5.5, 0, 8, 0)
	case "rvsmooth", "rvsmoothdash":
		// Freehand wave; the dashed variant draws three pieces of the same wave.
		wave := func(t float64) (float64, float64) {
			u := 1 - t
			return u*u*u*-8 + 3*u*u*t*-3 + 3*u*t*t*3 + t*t*t*8, u*u*u*4 + 3*u*u*t*-9 + 3*u*t*t*9 + t*t*t*-4
		}
		piece := func(t0, t1 float64) {
			var v []float64
			for i := 0; i <= 12; i++ {
				px, py := wave(t0 + (t1-t0)*float64(i)/12)
				v = append(v, px, py)
			}
			line(v...)
		}
		if name == "rvsmoothdash" {
			piece(0, .24)
			piece(.38, .62)
			piece(.76, 1)
		} else {
			piece(0, 1)
		}
	case "rvreverse":
		line(-8, -3, 8, -3, 4, -7)
		line(8, 3, -8, 3, -4, 7)
	case "rvdown":
		line(-3, -2, 0, 2, 3, -2)
	case "rvtip_none":
		line(-8, 0, 8, 0)
	case "rvtip_arrow":
		line(-8, 0, 8, 0)
		line(3, -5, 8, 0, 3, 5)
	case "rvtip_triangle", "rvtip_triangle_outline":
		line(-8, 0, 2, 0)
		line(8, 0, 0, -5, 0, 5, 8, 0)
		if name == "rvtip_triangle" {
			solid(8, 0, 0, -5, 0, 5)
		}
	case "rvtip_dot", "rvtip_circle":
		line(-8, 0, 2, 0)
		ellipse(2, -4, 8, 8)
		if name == "rvtip_dot" {
			solidCircle(2, -4, 8, 8)
		}
	case "rvtip_bar":
		line(-8, 0, 7, 0)
		line(7, -5, 7, 5)
	case "rvtip_diamond":
		line(-8, 0, 0, 0)
		line(0, 0, 5, -5, 10, 0, 5, 5, 0, 0)
	case "rvconvert":
		line(-8, 7, 8, -7)
		line(0, -7, 8, -7, 8, 1)
		line(-8, -4, -3, -4)
		line(-5.5, -6.5, -5.5, -1.5)
	case "rvbox":
		line(-6, -8, 6, -8, 8, -6, 8, 6, 6, 8, -6, 8, -8, 6, -8, -6, -6, -8)
	case "rvellipse":
		ellipse(-8, -8, 16, 16)
	case "rvtext":
		line(-8, 8, -1, -8, 1, -8, 8, 8)
		line(-4, 2, 4, 2)
		line(-9, 8, -5, 8)
		line(5, 8, 9, 8)
	case "rvedit":
		line(-8, -7, 2, -7)
		line(-3, -7, -3, 7)
		line(-6, 7, 0, 7)
		line(1, 7, 3, 2, 7, -2, 10, 1, 6, 5, 1, 7)
	case "crosshair":
		ellipse(-6, -6, 12, 12)
		line(-10, 0, -3, 0)
		line(3, 0, 10, 0)
		line(0, -10, 0, -3)
		line(0, 3, 0, 10)
	case "rvpin":
		ellipse(-8, -8, 16, 16)
		line(-2, -3, 0, -5, 0, 5)
		line(-3, 5, 3, 5)
	case "rveraser":
		line(-8, 1, 1, -8, 8, -1, -1, 8, -8, 1)
		line(-4, -3, 3, 4)
		line(-1, 8, 8, 8)
	case "rvundo":
		line(-8, -2, -3, -7)
		line(-8, -2, -3, 3)
		line(-8, -2, 3, -2, 6, 0, 7, 3, 7, 7)
	case "rvredo":
		line(8, -2, 3, -7)
		line(8, -2, 3, 3)
		line(8, -2, -3, -2, -6, 0, -7, 3, -7, 7)
	case "rvexport":
		line(0, -9, 0, 4)
		line(-5, -1, 0, 4, 5, -1)
		line(-8, 4, -8, 8, 8, 8, 8, 4)
	case "rvcopy":
		box(-3, -3, 11, 12)
		line(-6, 5, -8, 5, -8, -8, 3, -8, 3, -5)
	case "open":
		line(-9, 7, -9, -7, -2, -7, 0, -4, 9, -4, 9, 7, -9, 7)
		line(-9, -1, 9, -1)
	case "prev":
		line(4, -7, -3, 0, 4, 7)
	case "next":
		line(-4, -7, 3, 0, -4, 7)
	case "delete":
		line(-8, -5, 8, -5)
		line(-3, -5, -3, -8, 3, -8, 3, -5)
		line(-6, -2, -5, 8, 5, 8, 6, -2)
		line(-2, -1, -2, 5)
		line(2, -1, 2, 5)
	case "full":
		line(-9, -2, -9, -9, -2, -9)
		line(2, -9, 9, -9, 9, -2)
		line(9, 2, 9, 9, 2, 9)
		line(-2, 9, -9, 9, -9, 2)
	case "fit":
		box(-9, -7, 18, 14)
		line(-5, -3, -5, 3, 5, 3, 5, -3, -5, -3)
	case "save":
		line(-8, -8, 5, -8, 8, -5, 8, 8, -8, 8, -8, -8)
		box(-4, -8, 8, 6)
		box(-5, 2, 10, 6)
	case "close":
		line(-6, -6, 6, 6)
		line(6, -6, -6, 6)
	default:
		return false
	}
	return true
}

// Antialiased review overlay if the Direct2D presentation target is unavailable.
func overlayGDIPlus(dc uintptr, p *pixels, r rectF, d *reviewDoc) bool {
	if gdipToken == 0 || d == nil {
		return false
	}
	var gr uintptr
	if call(gdip, "GdipCreateFromHDC", dc, uintptr(unsafe.Pointer(&gr))) != 0 || gr == 0 {
		return false
	}
	defer func() {
		if gr != 0 {
			call(gdip, "GdipDeleteGraphics", gr)
		}
	}()
	call(gdip, "GdipSetSmoothingMode", gr, 4)
	call(gdip, "GdipSetPixelOffsetMode", gr, 4)
	call(gdip, "GdipSetTextRenderingHint", gr, 3)
	call(gdip, "GdipSetClipRect", gr, f32(float64(r.L)), f32(float64(r.T)), f32(float64(r.R-r.L)), f32(float64(r.B-r.T)), 1)
	sx, sy := float64(r.R-r.L)/float64(p.origW), float64(r.B-r.T)/float64(p.origH)
	conv := func(q reviewPoint) iconPoint {
		return iconPoint{float32(float64(r.L) + q.X*sx), float32(float64(r.T) + q.Y*sy)}
	}

	draw := func(m mark) {
		if len(m.Points) == 0 {
			return
		}
		alpha := uintptr(255)
		if m.eraseGhost {
			alpha = 56
		}
		argb := func(c uint32) uintptr {
			return alpha<<24 | uintptr((c&255)<<16) | uintptr(c&0xff00) | uintptr((c>>16)&255)
		}
		var pen uintptr
		w := m.Width * sx
		if w < .3 {
			w = .3
		}
		if call(gdip, "GdipCreatePen1", argb(m.Color), f32(w), 2, uintptr(unsafe.Pointer(&pen))) != 0 || pen == 0 {
			return
		}
		defer call(gdip, "GdipDeletePen", pen)
		call(gdip, "GdipSetPenLineJoin", pen, 2)
		call(gdip, "GdipSetPenStartCap", pen, 2)
		call(gdip, "GdipSetPenEndCap", pen, 2)
		dash := func(on bool) {
			if !m.Dash {
				return
			}
			if on {
				pattern := new([2]float32)
				*pattern = reviewDashPattern
				if m.Kind == "line" || m.Kind == "arrow" {
					*pattern = fitDash(shaftLength(m), m.Width)
				}
				call(gdip, "GdipSetPenDashCap197819", pen, 2)
				call(gdip, "GdipSetPenDashArray", pen, uintptr(unsafe.Pointer(&pattern[0])), 2)
				runtime.KeepAlive(pattern)
			} else {
				call(gdip, "GdipSetPenDashStyle", pen, 0)
			}
		}
		line := func(ps ...reviewPoint) {
			a := make([]iconPoint, len(ps))
			for i, q := range ps {
				a[i] = conv(q)
			}
			call(gdip, "GdipDrawLines", gr, pen, uintptr(unsafe.Pointer(&a[0])), uintptr(len(a)))
			runtime.KeepAlive(a)
		}
		ellipse := func(x, y, rx, ry float64, solid bool, col uintptr) {
			q := conv(reviewPoint{x - rx, y - ry})
			if !solid {
				call(gdip, "GdipDrawEllipse", gr, pen, f32(float64(q.X)), f32(float64(q.Y)), f32(rx*2*sx), f32(ry*2*sy))
				return
			}
			var br uintptr
			if call(gdip, "GdipCreateSolidFill", col, uintptr(unsafe.Pointer(&br))) == 0 && br != 0 {
				call(gdip, "GdipFillEllipse", gr, br, f32(float64(q.X)), f32(float64(q.Y)), f32(rx*2*sx), f32(ry*2*sy))
				call(gdip, "GdipDeleteBrush", br)
			}
		}
		label := func(s string, x, y float64, shadow, center bool) {
			if s == "" {
				return
			}
			style := m.Font
			weight := uintptr(0)
			color := m.Color
			if center {
				style = "clean"
				weight = 1
				_, color, _ = pinFillColor(m)
			}
			var family uintptr
			call(gdip, "GdipCreateFontFamilyFromName", u(fontFamily(style)), 0, ptr(&family))
			if family == 0 {
				call(gdip, "GdipCreateFontFamilyFromName", u("Segoe UI"), 0, ptr(&family))
			}
			if family == 0 {
				return
			}
			defer call(gdip, "GdipDeleteFontFamily", family)
			var ft uintptr
			sz := m.FontSize * sx
			if sz < 1 {
				sz = 1
			}
			if call(gdip, "GdipCreateFont", family, f32(sz), weight, 2, uintptr(unsafe.Pointer(&ft))) != 0 || ft == 0 {
				return
			}
			defer call(gdip, "GdipDeleteFont", ft)
			q := conv(reviewPoint{x, y})
			ss, e := syscall.UTF16FromString(s)
			if e != nil {
				return
			}
			if center {
				var path, br uintptr
				if call(gdip, "GdipCreatePath", 1, ptr(&path)) == 0 && path != 0 {
					defer call(gdip, "GdipDeletePath", path)
					rc := [4]float32{0, 0, float32(sz * 10), float32(sz * 4)}
					if call(gdip, "GdipAddPathString", path, ptr(&ss[0]), uintptr(len(ss)-1), family, weight, f32(sz), ptr(&rc[0]), 0) == 0 {
						var b [4]float32
						if call(gdip, "GdipGetPathWorldBounds", path, ptr(&b[0]), 0, 0) == 0 && call(gdip, "GdipCreateSolidFill", argb(color), ptr(&br)) == 0 && br != 0 {
							defer call(gdip, "GdipDeleteBrush", br)
							var mx uintptr
							if call(gdip, "GdipCreateMatrix2", f32(1), 0, 0, f32(1), f32(float64(q.X-b[0]-b[2]/2)), f32(float64(q.Y-b[1]-b[3]/2)), ptr(&mx)) == 0 && mx != 0 {
								call(gdip, "GdipTransformPath", path, mx)
								call(gdip, "GdipDeleteMatrix", mx)
								call(gdip, "GdipFillPath", gr, br, path)
								runtime.KeepAlive(ss)
								return
							}
						}
					}
				}
			}
			put := func(dx, dy float32, col uintptr) {
				var br uintptr
				if call(gdip, "GdipCreateSolidFill", col, uintptr(unsafe.Pointer(&br))) != 0 || br == 0 {
					return
				}
				v := [4]float32{q.X + dx, q.Y + dy, float32(sz * 500), float32(sz * 100)}
				var format uintptr
				if center {
					v = [4]float32{q.X - float32(sz*2), q.Y - float32(sz*2), float32(sz * 4), float32(sz * 4)}
					call(gdip, "GdipCreateStringFormat", 0, 0, ptr(&format))
					if format != 0 {
						call(gdip, "GdipSetStringFormatAlign", format, 1)
						call(gdip, "GdipSetStringFormatLineAlign", format, 1)
						defer call(gdip, "GdipDeleteStringFormat", format)
					}
				}
				call(gdip, "GdipDrawString", gr, uintptr(unsafe.Pointer(&ss[0])), uintptr(len(ss)-1), ft, uintptr(unsafe.Pointer(&v)), format, br)
				call(gdip, "GdipDeleteBrush", br)
			}
			if shadow {
				off := float32(sz * .035)
				put(off, off, (alpha*166/255)<<24)
			}
			put(0, 0, argb(color))
			runtime.KeepAlive(ss)
		}
		a, b := m.Points[0], m.Points[len(m.Points)-1]
		switch m.Kind {
		case "pen":
			if len(m.Points) == 1 {
				ellipse(a.X, a.Y, m.Width/2, m.Width/2, true, argb(m.Color))
			} else if m.Dash {
				dash(true)
				bez := []iconPoint{conv(m.Points[0])}
				for _, q := range smoothSegments(m.Points) {
					bez = append(bez, conv(q.C1), conv(q.C2), conv(q.End))
				}
				call(gdip, "GdipDrawBeziers", gr, pen, ptr(&bez[0]), uintptr(len(bez)))
				runtime.KeepAlive(bez)
			} else {
				outline := cachedInk(m)
				if len(outline) > 2 {
					pts := make([]iconPoint, len(outline))
					for i, q := range outline {
						pts[i] = conv(q)
					}
					var br uintptr
					if call(gdip, "GdipCreateSolidFill", argb(m.Color), uintptr(unsafe.Pointer(&br))) == 0 && br != 0 {
						first, segs := inkCurves(outline)
						bez := []iconPoint{conv(first)}
						for _, q := range segs {
							bez = append(bez, conv(q.C1), conv(q.C2), conv(q.End))
						}
						var path uintptr
						if call(gdip, "GdipCreatePath", 1, ptr(&path)) == 0 && path != 0 {
							call(gdip, "GdipAddPathBeziers", path, ptr(&bez[0]), uintptr(len(bez)))
							call(gdip, "GdipClosePathFigure", path)
							call(gdip, "GdipFillPath", gr, br, path)
							call(gdip, "GdipDeletePath", path)
						} else {
							call(gdip, "GdipFillPolygon", gr, br, ptr(&pts[0]), uintptr(len(pts)), 1)
						}
						runtime.KeepAlive(bez)
						call(gdip, "GdipDeleteBrush", br)
					}
					runtime.KeepAlive(pts)
				} else {
					line(m.Points...)
				}
			}
		case "line":
			dash(true)
			line(a, b)
		case "arrow":
			dash(true)
			if len(m.Points) == 3 {
				q := arrowBezier(m.Points)
				pts := []iconPoint{conv(a), conv(q.C1), conv(q.C2), conv(q.End)}
				call(gdip, "GdipDrawBeziers", gr, pen, ptr(&pts[0]), 4)
				runtime.KeepAlive(pts)
			} else {
				line(a, b)
			}
			dash(false) // arrowheads stay solid
			for _, g := range arrowTips(m) {
				if g.Radius > 0 {
					ellipse(g.Center.X, g.Center.Y, g.Radius, g.Radius, g.Fill, argb(m.Color))
					continue
				}
				if g.Fill {
					pts := make([]iconPoint, len(g.Points))
					for i, q := range g.Points {
						pts[i] = conv(q)
					}
					var br uintptr
					if call(gdip, "GdipCreateSolidFill", argb(m.Color), ptr(&br)) == 0 && br != 0 {
						call(gdip, "GdipFillPolygon", gr, br, ptr(&pts[0]), uintptr(len(pts)), 1)
						call(gdip, "GdipDeleteBrush", br)
					}
					runtime.KeepAlive(pts)
				} else {
					line(g.Points...)
					if g.Closed {
						line(g.Points[len(g.Points)-1], g.Points[0])
					}
				}
			}
		case "box":
			l, t, rr, bt := bounds(a, b)
			line(reviewPoint{l, t}, reviewPoint{rr, t}, reviewPoint{rr, bt}, reviewPoint{l, bt}, reviewPoint{l, t})
		case "ellipse":
			l, t, rr, bt := bounds(a, b)
			ellipse((l+rr)/2, (t+bt)/2, (rr-l)/2, (bt-t)/2, false, 0)
		case "text":
			label(m.Text, a.X, a.Y, true, false)
		case "pin":
			sz := m.FontSize
			radius := pinRadius(m)
			edge := math.Max(sz*.065, math.Min(m.Width*.7, sz*.13))
			ellipse(a.X+sz*.035, a.Y+sz*.055, radius+edge*.6, radius+edge*.6, true, (alpha*115/255)<<24)
			bg, _, opacity := pinFillColor(m)
			col := argb(bg)&0xffffff | uintptr(float64(alpha)*float64(opacity))<<24
			ellipse(a.X, a.Y, radius, radius, true, col)
			call(gdip, "GdipSetPenWidth", pen, f32(edge*sx))
			ellipse(a.X, a.Y, radius, radius, false, 0)
			num := fmt.Sprint(m.Number)
			oldSize := m.FontSize
			m.FontSize = pinNumberSize(m)
			label(num, a.X, a.Y, false, true)
			m.FontSize = oldSize
			label(m.Text, a.X+sz, a.Y-sz*.6, true, false)
		}
	}
	for _, m := range shownMarks(d) {
		draw(m)
	}
	if draft != nil {
		draw(*draft)
	}
	call(gdip, "GdipDeleteGraphics", gr)
	gr = 0
	// Selection controls are screen-space and are never included in export.
	if inlineEdit == 0 && len(selectedGroup) < 2 && reviewTool == "pan" && selectedIndex >= 0 && selectedIndex < len(d.Marks) {
		m := d.Marks[selectedIndex]
		if draft != nil && movingIndex == selectedIndex {
			m = *draft
		}
		l, t, rr, bb := markBounds(m)
		a, b := conv(reviewPoint{l, t}), conv(reviewPoint{rr, bb})
		if m.Kind != "line" && m.Kind != "arrow" {
			pad := float32(0)
			stroke(dc, R(int(a.X-pad), int(a.Y-pad), max(1, int(b.X-a.X+pad*2)), max(1, int(b.Y-a.Y+pad*2))), accent)
		}
		{
			pts := cornerPoints(m)
			if m.Kind == "line" || m.Kind == "arrow" {
				pts = arrowHandles(m)
			}
			for _, pt := range pts {
				q := conv(pt)
				sz := S(3)
				rc := R(int(q.X)-sz, int(q.Y)-sz, sz*2, sz*2)
				fill(dc, rc, bar)
				stroke(dc, rc, accent)
			}
		}
	}
	return true
}
