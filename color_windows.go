//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"unsafe"
)

var look = autoViewerLook()
// Independent session state for Radiance HDR and EXR.
var formatLooks = [2]colorLook{autoViewerLook(), autoViewerLook()}

func lookForPath(path string) colorLook {
	return formatLooks[formatLookIndex(path)]
}
var showEXROverscan bool
func isEXR(path string) bool { return strings.HasSuffix(strings.ToLower(path), ".exr") }
func toggleEXROverscan() {
	if !isEXR(current) || reviewMode { return }
	showEXROverscan = !showEXROverscan
	inspectSample = pixelReadout{}
	clearTiles()
	displayed = ""
	resetZoom()
}
func exrWindowInfo(l *linearImage) string {
	if l == nil || !l.DataWindow.valid() { return "" }
	d, f := l.DataWindow, l.DisplayWindow
	return fmt.Sprintf("Display Window: %d × %d (%d, %d)\nData Window: %d × %d (%d, %d)", f.W, f.H, f.X, f.Y, d.W, d.H, d.X, d.Y)
}
func exrFrame(p *pixels, d rectF) (rectF, bool) {
	if p == nil || p.linear == nil { return rectF{}, false }
	v, f := p.linear.ViewWindow, p.linear.DisplayWindow
	if !v.valid() || !f.valid() || v == f { return rectF{}, false }
	sx, sy := (d.R-d.L)/float32(v.W), (d.B-d.T)/float32(v.H)
	return rectF{d.L+float32(f.X-v.X)*sx, d.T+float32(f.Y-v.Y)*sy, d.L+float32(f.X-v.X+f.W)*sx, d.T+float32(f.Y-v.Y+f.H)*sy}, true
}
func drawEXRFrameGPU(p *pixels, d rectF) {
	r, ok := exrFrame(p, d)
	if !ok { return }
	c := rgba(uint32(rgb(36,199,230)), 1)
	var b uintptr
	if failed(com(target, 8, ptr(&c), 0, ptr(&b))) || b == 0 { return }
	defer com(b, 2)
	com(target, 16, ptr(&r), b, f32(1.5), 0)
}
func drawEXRFrameCPU(dc uintptr, p *pixels, d rectF) {
	r, ok := exrFrame(p, d)
	if ok { stroke(dc, R(int(r.L), int(r.T), int(r.R-r.L), int(r.B-r.T)), rgb(36,199,230)) }
}
var inspectColor bool
var sdrChannel = "RGB"

func changeSDRChannel(v string) {
	if v == sdrChannel {
		return
	}
	sdrChannel = v
	inspectSample = pixelReadout{}
	clearTiles()
	schedule()
	redraw()
}
func sdrPixels(q request, p *pixels) *pixels {
	if p != nil && q.look.Channel != "" && q.look.Channel != "RGB" {
		p.source = p.data
		p.data = soloBGRA(p.data, q.look.Channel)
	}
	return p
}

// Reuse the immutable decoded bytes when switching SDR channels. No second WIC decode.
func cachedSDR(q request) *pixels {
	for k, p := range cache {
		if k.path == q.path && k.full == q.full && p != nil && p.linear == nil {
			v := *p
			if v.source != nil {
				v.data = v.source
			}
			v.source = nil
			return &v
		}
	}
	return nil
}

var inspectSample pixelReadout

func req(path string, full bool) request {
	r := request{path: path, full: full}
	if isHDR(path) {
		r.look = resolvedLookForPath(path, lookForPath(path))
		r.overscan = isEXR(path) && showEXROverscan && !reviewMode
	} else if sdrChannel != "RGB" {
		r.look.Channel = sdrChannel
	}
	return r
}
func linearPixels(q request, l *linearImage) *pixels {
	st, _ := os.Stat(q.path)
	size := int64(-1)
	if st != nil {
		size = st.Size()
	}
	return &pixels{w: l.W, h: l.H, origW: l.OW, origH: l.OH, data: displayLinear(l, q.look), fileSize: size, info: st, linear: l}
}
func decodeColor(q request, limit, maxW, maxH int) *pixels {
	if q.full {
		limit = 0
	}
	var l *linearImage
	var e error
	if strings.HasSuffix(strings.ToLower(q.path), ".exr") {
		l, e = readEXR(q.path, limit, maxW, maxH, q.look.Layer, q.overscan)
		if e != nil {
			l, e = readEXRCore(q.path, limit, maxW, maxH, q.look.Layer, q.overscan)
		}
	} else {
		l, e = readHDR(q.path, limit, maxW, maxH)
	}
	if e != nil || l == nil {
		return nil
	}
	return linearPixels(q, l)
}
func rawPixels(q request, limit, mw, mh int) *pixels {
	im, e := rawPreview(q.path)
	if e != nil {
		return nil
	}
	b := im.Bounds()
	ow, oh := b.Dx(), b.Dy()
	w, h := ow, oh
	if mw > 0 && mh > 0 {
		w, h = fitExport(w, h, mw, mh)
	} else if !q.full && limit > 0 {
		w, h = fitExport(w, h, limit, limit)
	}
	if int64(w)*int64(h) > maxFullPixels {
		return nil
	}
	d := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b1, a := im.At(b.Min.X+x*ow/w, b.Min.Y+y*oh/h).RGBA()
			i := (y*w + x) * 4
			d[i], d[i+1], d[i+2], d[i+3] = byte(b1>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	st, _ := os.Stat(q.path)
	size := int64(-1)
	if st != nil {
		size = st.Size()
	}
	return &pixels{w: w, h: h, origW: ow, origH: oh, data: d, fileSize: size, info: st, rawPreview: true}
}
func changeLook(v colorLook) {
	if v == look {
		return
	}
	look = v
	formatLooks[formatLookIndex(current)] = v
	inspectSample = pixelReadout{}
	clearTiles()
	schedule()
	redraw()
}
func colorKey(v uintptr) bool {
	if current == "" || call(user, "GetKeyState", 0x11)&0x8000 != 0 || inlineEdit != 0 {
		return false
	}
	k := look
	if !isHDR(current) {
		k.Channel = sdrChannel
	}
	if !reviewMode && call(user, "GetKeyState", 0x12)&0x8000 == 0 && call(user, "GetKeyState", 0x10)&0x8000 == 0 {
		if next, ok := channelShortcut(k, v); ok {
			if isHDR(current) {
				changeLook(next)
			} else {
				changeSDRChannel(next.Channel)
			}
			return true
		}
	}
	if !isHDR(current) {
		return false
	}
	switch v {
	case 0xdb:
		k.EV = max(-100, k.EV-5)
	case 0xdd:
		k.EV = min(100, k.EV+5)
	case 0xdc:
		k.EV = 0
		k.Gamma = 100
		k.Sat = 100
	default:
		return false
	}
	changeLook(k)
	return true
}
func colorMenu() {
	if !isHDR(current) {
		return
	}
	m := call(user, "CreatePopupMenu")
	if m == 0 {
		return
	}
	defer call(user, "DestroyMenu", m)
	commands := map[uintptr]func(){}
	id := uintptr(200)
	add := func(parent uintptr, label string, checked bool, fn func()) {
		id++
		commands[id] = fn
		flags := uintptr(0)
		if checked {
			flags = 8
		}
		call(user, "AppendMenuW", parent, flags, id, u(label))
	}
	sub := func(label string) uintptr {
		s := call(user, "CreatePopupMenu")
		call(user, "AppendMenuW", m, 0x10, s, u(label))
		return s
	}
	a := sub("Input Color Space")
	for _, v := range []string{"Auto", "ACEScg", "ACES2065-1", "Linear sRGB"} {
		v := v
		add(a, v, look.Input == v, func() { k := look; k.Input = v; changeLook(k) })
	}
	a = sub("Viewer Process")
	for _, v := range viewOptions {
		v := v
		name := v
		if v == "Filmic" {
			name = "Filmic (simple tone map)"
		}
		add(a, name, look.View == v, func() { k := look; k.View = v; changeLook(k) })
	}
	a = sub("Exposure")
	for _, ev := range []int{-80, -60, -40, -30, -20, -10, -5, 0, 5, 10, 20, 30, 40, 60, 80} {
		ev := ev
		add(a, fmt.Sprintf("%+.1f EV", float64(ev)/10), look.EV == ev, func() { k := look; k.EV = ev; changeLook(k) })
	}
	a = sub("Gamma")
	for _, g := range []int{50, 80, 100, 120, 150, 180, 220, 250} {
		g := g
		add(a, fmt.Sprintf("%.2f", float64(g)/100), look.Gamma == g, func() { k := look; k.Gamma = g; changeLook(k) })
	}
	a = sub("Saturation")
	for _, s := range []int{0, 50, 75, 100, 125, 150, 200} {
		s := s
		add(a, fmt.Sprintf("%.2f", float64(s)/100), look.Sat == s, func() { k := look; k.Sat = s; changeLook(k) })
	}
	a = sub("Channel")
	for _, v := range []string{"RGB", "R", "G", "B", "A"} {
		v := v
		add(a, v, look.Channel == v, func() { k := look; k.Channel = v; changeLook(k) })
	}
	if p := currentPixels(); p != nil && p.linear != nil && len(p.linear.Layers) > 1 {
		a = sub("AOV / Layer")
		for _, v := range p.linear.Layers {
			v := v
			add(a, v, p.linear.Layer == v, func() { k := look; k.Layer = v; changeLook(k) })
		}
	}
	if isEXR(current) {
		if !reviewMode { add(m, "Overscan (O)", showEXROverscan, toggleEXROverscan) }
		add(m, "EXR window metadata", false, func() {
			if p := hdrImage(); p != nil && p.linear != nil {
				call(user, "MessageBoxW", hwnd, u(exrWindowInfo(p.linear)), u("EXR windows"), 0)
			}
		})
	}
	add(m, "Pixel inspector (source values)", inspectColor, toggleInspector)
	add(m, "Reset color settings", false, func() { changeLook(autoViewerLook()) })
	add(m, "ACES license / reference", false, func() { call(user, "MessageBoxW", hwnd, u(acesLicense), u("ACES 1.x reference implementation"), 0) })
	var p point
	call(user, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	sel := call(user, "TrackPopupMenu", m, 0x100|0x80|2, n(int(p.X)), n(int(p.Y)), 0, hwnd, 0)
	if f := commands[sel]; f != nil {
		f()
	}
}
func toggleInspector() {
	inspectColor = !inspectColor
	inspectSample = pixelReadout{}
	resizeCanvas()
}
func clearInspector() {
	if inspectSample.Valid {
		inspectSample = pixelReadout{}
		invalidatePixelRow()
	}
}
func invalidatePixelRow() {
	if inspectColor && current != "" && !fullscreen {
		r := bottomBand()
		v := viewerGeometry()
		y := 0
		if v.pixelInline {
			y = 4
		}
		invalidateArea(hwnd, R(S(v.pixelX), int(r.T)+S(y), S(v.pixelW), S(26)))
	}
}
func inspectAt(pt point) {
	if !inspectColor || current == "" || fullscreen {
		return
	}
	p := currentPixels()
	sample := pixelReadout{}
	if p != nil {
		if f := cache[req(current, true)]; f != nil {
			p = f
		}
		r := imageRect(p)
		if r.R > r.L && r.B > r.T {
			x := (float64(pt.X) - float64(r.L)) / float64(r.R-r.L)
			y := (float64(pt.Y) - float64(r.T)) / float64(r.B-r.T)
			if p.linear != nil {
				sample = sampleSource(p.linear, x, y)
			} else {
				data := p.data
				if p.source != nil {
					data = p.source
				}
				sample = sampleBGRA(data, p.w, p.h, p.origW, p.origH, x, y)
			}
		}
	}
	if sample != inspectSample {
		inspectSample = sample
		invalidatePixelRow()
	}
	runtime.KeepAlive(p)
}
func colorMeta(p *pixels) string {
	if p == nil {
		return ""
	}
	if p.rawPreview {
		return " | RAW embedded preview"
	}
	if p.linear == nil {
		return ""
	}
	l := p.linear
	s := fmt.Sprintf(" | %s | %s", chooseInput(l, look), l.Codec)
	if look.EV != 0 {
		s += fmt.Sprintf(" | %+.1f EV", float64(look.EV)/10)
	}
	return s
}
func pBytes(p *pixels) int64 {
	if p == nil {
		return 0
	}
	n := int64(len(p.data) + len(p.source))
	if p.linear != nil {
		n += int64(len(p.linear.Data)) * 4
	}
	return n
}
func cachedLinear(q request) *linearImage {
	for k, p := range cache {
		if k.path == q.path && k.full == q.full && p.linear != nil && k.look.Layer == q.look.Layer && k.overscan == q.overscan {
			return p.linear
		}
	}
	return nil
}
func oldPreview(path string) (request, *pixels) {
	var q request
	var best uint64
	for k, p := range cache {
		if k.path == path && !k.full && k.overscan == req(path, false).overscan && p != nil && touched[k] >= best {
			q = k
			best = touched[k]
		}
	}
	return q, cache[q]
}

// Don't repeatedly decode/evict oversized HDR neighbours when the cache is full.
func canPrefetch(path string, p *pixels) bool {
	if !isHDR(path) && p.linear == nil {
		return true
	}
	var total int64
	for _, v := range cache {
		total += pBytes(v)
	}
	estimate := int64(min(previewLimit, 2560)) * int64(min(previewLimit, 2560)) * 20
	if p.linear != nil {
		estimate = pBytes(p)
	}
	return total+estimate <= ramBudget
}
