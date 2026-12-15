//go:build windows

package main

import (
	"fmt"
	"strings"
	"unsafe"
)

func viewerGeometry() viewerLayout {
	return makeViewerLayout(width*96/max(96, dpi), isHDR(current), inspectColor && current != "", canOpenPanorama(), canOpenContact())
}
func chromeTopHeight() int    { return S(viewerGeometry().topH) }
func chromeBottomHeight() int { return S(viewerGeometry().bottomH) }

var inputOptions = []string{"Auto", "ACEScg", "ACES2065-1", "Linear sRGB", adx10Space}
var viewOptions = []string{"Auto", "ACES sRGB", "ACES Rec.709", "sRGB", "Rec.709", "Filmic", "Raw"}
var hdrNames = []string{"hdrev", "hdrgamma", "hdrsat"}
var hdrDrag = -1
var hdrPending colorLook
var hdrPendingDirty bool

const hdrDragTimer = 4

func hdrRect(b hdrBox) rect  { return R(S(b.x), S(b.y), S(b.x+b.w)-S(b.x), S(b.y+b.h)-S(b.y)) }
func hdrGeometry() hdrLayout { return viewerGeometry().hdrLayout }
func hdrImage() *pixels {
	p := currentPixels()
	if p == nil {
		_, p = oldPreview(current)
	}
	if p==nil && panoramaActive() {
		p=pano.uploaded
		if p==nil {p=pano.preview}
	}
	return p
}
func hdrDrop(dc uintptr, b hdrBox, a, label, tip string, en bool) {
	r := hdrRect(b)
	c := rgb(32, 32, 35)
	if hover == a && en {
		c = rgb(46, 46, 50)
	}
	roundFill(dc, r, c, 5)
	border := rgb(56, 56, 59)
	if a == "hdrchannel" && ((isHDR(current) && look.Channel != "RGB") || (!isHDR(current) && sdrChannel != "RGB")) {
		border = accent
	}
	stroke(dc, r, border)
	fgc := fg
	if !en {
		fgc = muted
	}
	ft := smallFont
	text(dc, R(int(r.L)+S(8), int(r.T), r.w()-S(26), r.h()), label, fgc, ft, 0)
	icon(dc, int(r.R)-S(12), int(r.T)+r.h()/2, "rvdown", muted)
	buttons = append(buttons, hit{r, a, tip, en})
}
func hdrButton(dc uintptr, b hdrBox, a, ico, label, tip string, en bool) {
	r := hdrRect(b)
	roundFill(dc, r, rgb(34, 34, 36), 5)
	button(dc, r, a, ico, label, tip, en)
}
func hdrTrack(b hdrBox) rect { return hdrRect(hdrBox{b.x + 4, b.y + 19, b.w - 8, 14}) }
func hdrValue(k colorLook, i int) int {
	switch i {
	case 0:
		return k.EV
	case 1:
		return k.Gamma
	default:
		return k.Sat
	}
}
func drawHDRTop(dc uintptr) {
	l := hdrGeometry()
	p := hdrImage()
	enabled := current != ""
	hdr := isHDR(current)
	fill(dc, R(0, 0, width, chromeTopHeight()), rgb(27, 27, 29))
	fill(dc, R(0, chromeTopHeight()-1, width, 1), lineColor)
	hdrButton(dc, l.open, "open", "open", "", "Open (Ctrl+O)", true)
	channel := look.Channel
	if !hdr {
		channel = sdrChannel
	}
	hdrDrop(dc, l.channel, "hdrchannel", "Channels: "+channel, "Solo R/G/B/A; C returns to RGB", enabled)
	if hdr {
		layer := "RGB"
		if p != nil && p.linear != nil && p.linear.Layer != "" {
			layer = p.linear.Layer
		}
		hdrDrop(dc, l.layer, "hdrlayer", "AOV: "+layer, "Select EXR layer", p != nil && p.linear != nil && len(p.linear.Layers) > 1)
		if canOpenContact() {
			tip:="View AOV contact sheet"
			if contactActive() {tip="Return to 2D view (Esc)"}
			hdrButton(dc,l.contact,"hdrcontact","contactsheet","",tip,true)
		}
	}
	hdrButton(dc, l.review, "rvreview", "rvpen", "", "Review (M)", enabled)
	hdrButton(dc, l.inspect, "hdrinspect", "crosshair", "", "Pixel inspector: source RGBA", enabled && !panoramaActive() && !contactActive())
	if inspectColor && enabled && !panoramaActive() && !contactActive() {
		stroke(dc, hdrRect(l.inspect), accent)
	}
	hdrButton(dc, l.full, "full", "full", "", "Fullscreen (F11)", enabled)
	if !hdr {
		if isPDF(current) {
			x:=l.inspect.x+l.inspect.w+6
			if canOpenContact() {x+=35}
			b:=hdrBox{x,8,29,28}
			hdrButton(dc,b,"wheelnav","wheelnav","","Mouse wheel: previous / next page; Ctrl+wheel to zoom",true)
		}
		if isPDF(current) && canOpenContact() {
			b:=hdrBox{l.inspect.x+l.inspect.w+6,8,29,28}
			tip:="PDF page contact sheet";if contactActive() {tip="Return to PDF page"}
			hdrButton(dc,b,"hdrcontact","contactsheet","",tip,true)
			if contactActive() {stroke(dc,hdrRect(b),accent)}
		}
		return
	}
	hdrButton(dc, l.reset, "hdrreset", "rvundo", "", "Reset color settings", enabled)
	if canOpenPanorama() {
		tip:="View HDRI 360°"
		if panoramaActive() {tip="Return to 2D view (Esc)"}
		hdrButton(dc,l.panorama,"hdrpanorama","panorama","",tip,true)
	}
	hdrDrop(dc, l.display, "hdrview", "Display: "+displayViewForPath(current, look.View), "Display / Viewer Process (Auto: format default)", enabled)
	k := look
	if hdrDrag >= 0 && hdrPendingDirty {
		k = hdrPending
	}
	labels := []string{fmt.Sprintf("Exposure: %+.1f EV", float64(k.EV)/10), fmt.Sprintf("Gamma: %.2f", float64(k.Gamma)/100), fmt.Sprintf("Saturation: %.2f", float64(k.Sat)/100)}
	for i, b := range l.sliders {
		lab := hdrRect(hdrBox{b.x, b.y, b.w, 18})
		labelColor := fg
		_, neutral, _ := hdrSliderBounds(i)
		if hdrValue(k, i) != neutral {
			labelColor = accent
		}
		labelFont := smallFont
		if b.w < 150 {
			labelFont = smallFont
			if i == 2 && b.w < 130 {
				labels[i] = fmt.Sprintf("Sat: %.2f", float64(k.Sat)/100)
			}
		}
		text(dc, lab, labels[i], labelColor, labelFont, 1)
		buttons = append(buttons, hit{lab, fmt.Sprintf("hdrlabel%d", i), "Double-click to reset", true})
		r := hdrTrack(b)
		mid := int(r.T) + r.h()/2
		left := int(r.L)
		ww := max(1, r.w()-1)
		for tick := 0; tick <= 24; tick++ {
			x := left + ww*tick/24
			h := S(5)
			if tick%6 == 0 {
				h = S(9)
			}
			c := rgb(113, 113, 118)
			if tick == 12 {
				h = S(10)
				c = rgb(173, 173, 177)
			}
			fill(dc, R(x, mid-h/2, max(1, S(1)), h), c)
		}
		x := left + int(float64(ww)*hdrSliderPosition(i, hdrValue(k, i))+.5)
		fill(dc, R(x-S(1), mid-S(7), max(2, S(2)), S(12)), accent)
		buttons = append(buttons, hit{r, fmt.Sprintf("hdrdrag%d", i), "Drag to adjust; double-click to reset", true})
	}
}
func hdrSource(p *pixels) (label, source, detail string) {
	label = look.Input
	source = "Waiting"
	detail = "Waiting for metadata"
	if p != nil && p.linear != nil {
		l := p.linear
		detail = l.ColorSource
		if look.Input == "Auto" {
			label = l.Space
			label = strings.TrimSuffix(label, " (assumed)")
			switch {
			case strings.HasPrefix(l.Space, "Unknown"):
				label = "Linear sRGB"
				detail += " | Linear sRGB fallback"
				source = "Unknown"
			case strings.Contains(strings.ToLower(detail), "conflict"):
				source = "Conflict"
			case strings.Contains(strings.ToLower(detail), "assumed"), strings.Contains(strings.ToLower(l.Space), "assumed"):
				source = "Assumed"
			default:
				source = "Detected"
			}
		} else {
			source = "Manual"
			detail = "Manual input | file: " + l.Space + " | " + detail
		}
	} else if look.Input != "Auto" {
		source = "Manual"
	}
	return
}
// Measure actual GDI glyph widths so metadata fields can use independent
// subdued separators without changing the rest of the chrome typography.
func measureChromeText(dc uintptr, value string, ft uintptr) int {
	call(gdi,"SelectObject",dc,ft)
	r := R(0,0,0,0)
	call(user,"DrawTextW",dc,u(value),n(-1),ptr(&r),0x400|0x20|0x800)
	return r.w()
}

func drawBottomMetadata(dc uintptr,r rect,value string) {
	parts := strings.Split(value," | ")
	x,end := int(r.L),int(r.R)
	gap := S(8)
	for i,s := range parts {
		if x>=end { break }
		w := measureChromeText(dc,s,smallFont)
		if w>end-x {
			text(dc,R(x,int(r.T),end-x,r.h()),s,rgb(188,188,192),smallFont,0)
			break
		}
		text(dc,R(x,int(r.T),min(end-x,w+S(2)),r.h()),s,rgb(188,188,192),smallFont,0)
		x += w
		if i+1<len(parts) && x+2*gap+1<end {
			x+=gap
			fill(dc,R(x,int(r.T)+(r.h()-S(13))/2,1,S(13)),rgb(75,75,80))
			x+=gap+1
		}
	}
}

func drawHDRBottom(dc uintptr) {
	v := viewerGeometry()
	l := v.hdrLayout
	p := hdrImage()
	hdr := isHDR(current)
	fill(dc, R(0, 0, width, chromeBottomHeight()), rgb(27, 27, 29))
	fill(dc, R(0, 0, width, 1), lineColor)
	if inspectColor && current != "" {
		drawPixelRow(dc)
	}
	typ := strings.ToUpper(strings.TrimPrefix(filepathExtHDR(current), "."))
	meta := ""
	count := ""
	if current != "" {
		meta = typ + " | Loading…"
		count = fmt.Sprintf("%d / %d", index+1, len(files))
	}
	if isPDF(current) {count="—";if pdfPageCount>0 {count=fmt.Sprintf("%d / %d",pdfPage+1,pdfPageCount)}}
	if p != nil {
		meta = fmt.Sprintf("%s | %d × %d", typ, p.origW, p.origH)
		if p.linear != nil {
			if p.linear.DataWindow.valid() {
				f := p.linear.DisplayWindow
				meta = fmt.Sprintf("EXR | %d × %d", f.W, f.H)
			}
			meta += " | " + p.linear.Codec
		}
		if p.fileSize >= 0 {
			meta += " | " + formatSize(p.fileSize)
		}
		if p.rawPreview {
			meta += " | RAW preview"
		}
		if annotationsVisible() {
			meta += " | Review"
		}
	} else if current != "" && bad[req(current, false)] {
		meta = "Could not open image"
		if isPDF(current) {meta="Could not open PDF page"}
	}
	if isPDF(current) && pendingPDFPage>=0 {meta=fmt.Sprintf("Opening page %d…",pendingPDFPage+1)}
	if copyStatus != "" {
		meta = copyStatus
	} else if panelTip != "" {
		meta = panelTip
	} else if hover != "" {
		for _, b := range topHits {
			if b.action == hover {
				meta = b.tip
				break
			}
		}
	}
	if !panoramaActive() && !contactActive() && p != nil && wantFull(p) && cache[req(current, true)] == nil && copyStatus == "" {
		if bad[req(current, true)] {
			meta += " | Preview only"
		} else {
			meta += " | Loading 1:1…"
		}
	}
	if panoramaActive() {
		meta += " | 360°"
	}
	if contactActive() {meta += " | Contact sheet"}
	if isEXR(current) && !panoramaActive() && !contactActive() {
		bw := 88
		b := hdrBox{l.meta.x+l.meta.w-bw, l.previous.y, bw, l.previous.h}
		l.meta.w -= bw+4
		label := "Overscan"
		if showEXROverscan && !reviewMode { label = "Overscan ON" }
		tip := "Show pixels outside Display Window (O); disabled in Review"
		if p != nil && p.linear != nil { tip += " | " + strings.ReplaceAll(exrWindowInfo(p.linear), "\n", " | ") }
		hdrButton(dc, b, "hdroverscan", "", label, tip, !reviewMode && p != nil)
		if showEXROverscan && !reviewMode { stroke(dc, hdrRect(b), accent) }
	}
	drawBottomMetadata(dc,hdrRect(l.meta),meta)
	prev,next:=index>0,index>=0&&index<len(files)-1
	if isPDF(current) {prev,next=pdfNavBounds()}
	hdrButton(dc, l.previous, "prev", "prev", "", "Previous (Left)", prev)
	text(dc, hdrRect(l.count), count, muted, smallFont, 1)
	hdrButton(dc, l.next, "next", "next", "", "Next (Right)", next)
	if !hdr {
		return
	}
	label, source, detail := hdrSource(p)
	hdrDrop(dc, l.input, "hdrinput", "Input: "+label, detail, true)
	r := hdrRect(l.source)
	c := accent
	if source == "Assumed" || source == "Conflict" || source == "Unknown" {
		c = rgb(235, 188, 74)
	} else if source == "Waiting" {
		c = muted
	}
	roundFill(dc, r, rgb(36, 35, 32), 6)
	text(dc, r, source, c, smallFont, 1)
	buttons = append(buttons, hit{r, "hdrsource", detail, true})
}
func filepathExtHDR(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i:]
	}
	return "HDR"
}
func updateHDRDrag(pt point) {
	if hdrDrag < 0 {
		return
	}
	r := hdrTrack(hdrGeometry().sliders[hdrDrag])
	v := hdrSliderValue(hdrDrag, float64(int(pt.X)-int(r.L))/float64(max(1, r.w()-1)))
	k := look
	if hdrPendingDirty {
		k = hdrPending
	}
	switch hdrDrag {
	case 0:
		k.EV = v
	case 1:
		k.Gamma = v
	case 2:
		k.Sat = v
	}
	hdrPending = k
	hdrPendingDirty = true
	invalidateArea(hwnd, topBand())
}
func startHDRDrag(a string, pt point) bool {
	if !isHDR(current) || !strings.HasPrefix(a, "hdrdrag") {
		return false
	}
	i := int(a[len(a)-1] - '0')
	if i < 0 || i > 2 {
		return false
	}
	finishInline(true)
	hdrDrag = i
	hdrPending = look
	hdrPendingDirty = false
	call(user, "SetCapture", hwnd)
	call(user, "SetTimer", hwnd, hdrDragTimer, 55, 0)
	updateHDRDrag(pt)
	return true
}
func flushHDRDrag() {
	if hdrPendingDirty {
		hdrPendingDirty = false
		changeLook(hdrPending)
	}
}
func endHDRDrag() {
	if hdrDrag < 0 {
		return
	}
	hdrDrag = -1
	call(user, "KillTimer", hwnd, hdrDragTimer)
	flushHDRDrag()
	if call(user, "GetCapture") == hwnd {
		call(user, "ReleaseCapture")
	}
}
func hdrAction(a string) bool {
	if !isHDR(current) && a != "hdrinspect" && a != "hdrchannel" && !(isPDF(current) && a=="hdrcontact") {
		return false
	}
	k := look
	if !isHDR(current) {
		k.Channel = sdrChannel
	}
	switch a {
	case "hdrlabel0", "hdrlabel1", "hdrlabel2":
		return true // keep label available for double-click to reset
	case "hdrevminus":
		k.EV = max(-100, k.EV-5)
	case "hdrevplus":
		k.EV = min(100, k.EV+5)
	case "hdrreset":
		k = autoViewerLook()
	case "hdrcontact":
		toggleContact()
		return true
	case "hdrpanorama":
		openPanorama()
		return true
	case "hdroverscan":
		toggleEXROverscan()
		return true
	case "hdrsource":
		_, _, detail := hdrSource(hdrImage())
		call(user, "MessageBoxW", hwnd, u(detail), u("Input color space"), 0)
		return true
	case "hdrinspect":
		if !panoramaActive() && !contactActive() {toggleInspector()}
		return true
	default:
		var labels []string
		var values []string
		var selected string
		switch a {
		case "hdrview":
			labels = viewOptions
			selected = k.View
		case "hdrinput":
			labels = inputOptions
			selected = k.Input
		case "hdrchannel":
			labels = []string{"RGB", "R", "G", "B", "A"}
			selected = k.Channel
		case "hdrlayer":
			if p := hdrImage(); p != nil && p.linear != nil {
				labels = p.linear.Layers
				selected = p.linear.Layer
			}
		case "hdrev":
			for _, n := range []int{-100, -80, -60, -40, -30, -20, -10, -5, 0, 5, 10, 20, 30, 40, 60, 80, 100} {
				labels = append(labels, fmt.Sprintf("%+.1f EV", float64(n)/10))
				values = append(values, fmt.Sprint(n))
			}
			selected = fmt.Sprintf("%+.1f EV", float64(k.EV)/10)
		case "hdrsat":
			for _, n := range []int{0, 25, 50, 75, 100, 125, 150, 175, 200} {
				labels = append(labels, fmt.Sprintf("%.2f", float64(n)/100))
				values = append(values, fmt.Sprint(n))
			}
			selected = fmt.Sprintf("%.2f", float64(k.Sat)/100)
		case "hdrgamma":
			for _, n := range []int{50, 80, 100, 120, 150, 180, 220, 240, 250} {
				labels = append(labels, fmt.Sprintf("%.2f", float64(n)/100))
				values = append(values, fmt.Sprint(n))
			}
			selected = fmt.Sprintf("%.2f", float64(k.Gamma)/100)
		default:
			return false
		}
		if len(labels) == 0 {
			return true
		}
		m := call(user, "CreatePopupMenu")
		if m == 0 {
			return true
		}
		defer call(user, "DestroyMenu", m)
		for i, v := range labels {
			flags := uintptr(0)
			if v == selected {
				flags = 8
			}
			call(user, "AppendMenuW", m, flags, uintptr(i+1), u(v))
		}
		var p point
		call(user, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
		n := int(call(user, "TrackPopupMenu", m, 0x100|0x80|2, n(int(p.X)), n(int(p.Y)), 0, hwnd, 0)) - 1
		if n < 0 || n >= len(labels) {
			return true
		}
		v := labels[n]
		switch a {
		case "hdrview":
			k.View = v
		case "hdrinput":
			k.Input = v
		case "hdrchannel":
			k.Channel = v
		case "hdrlayer":
			if contactActive() {closeContact();defer func(){schedule();redraw()}()}
			k.Layer = v
		case "hdrev":
			fmt.Sscan(values[n], &k.EV)
		case "hdrgamma":
			fmt.Sscan(values[n], &k.Gamma)
		case "hdrsat":
			fmt.Sscan(values[n], &k.Sat)
		}
	}
	if !isHDR(current) {
		changeSDRChannel(k.Channel)
	} else {
		changeLook(k)
	}
	return true
}

// WM_LBUTTONDBLCLK on either the scale or its label resets just that control.
func resetHDRAt(pt point) bool {
	if !isHDR(current) || fullscreen {
		return false
	}
	for i, b := range hdrGeometry().sliders {
		if hdrRect(b).inside(pt) {
			hdrDrag = -1
			hdrPendingDirty = false
			call(user, "KillTimer", hwnd, hdrDragTimer)
			if call(user, "GetCapture") == hwnd {
				call(user, "ReleaseCapture")
			}
			changeLook(resetSlider(look, i))
			invalidateArea(hwnd, topBand())
			return true
		}
	}
	return false
}

// Nuke-inspired source pixel readout: independent RGB/A fields on a dark strip.
func drawPixelRow(dc uintptr) {
	v := viewerGeometry()
	x, w, y := v.pixelX, v.pixelW, 0
	if v.pixelInline {
		y = 4
	}
	if w <= 0 {
		return
	}
	fill(dc, hdrRect(hdrBox{x, y, w, 26}), rgb(24, 24, 26))
	p := inspectSample
	xy := "X: —  Y: —"
	if p.Valid {
		xy = fmt.Sprintf("X: %d  Y: %d", p.X, p.Y)
	}
	coordW := 125
	statusW := 64
	gap := 4
	cell := (w - coordW - statusW - 6*gap) / 4
	text(dc, hdrRect(hdrBox{x + 6, y, coordW - 6, 26}), xy, fg, smallFont, 0)
	colors := [4]uintptr{rgb(255, 102, 102), rgb(112, 224, 127), rgb(101, 168, 255), rgb(245, 245, 245)}
	for i := 0; i < 4; i++ {
		b := hdrBox{x + coordW + gap + i*(cell+gap), y + 3, cell, 20}
		r := hdrRect(b)
		roundFill(dc, r, rgb(35, 35, 38), 4)
		label := string("RGBA"[i]) + " —"
		if p.Valid {
			label = string("RGBA"[i]) + " " + pixelValue(p.RGBA[i])
		}
		text(dc, r, label, colors[i], smallFont, 1)
	}
	state := "Source"
	c := muted
	if p.Preview {
		state = "Preview"
		c = rgb(235, 188, 74)
	}
	text(dc, hdrRect(hdrBox{x + w - statusW, y, statusW, 26}), state, c, smallFont, 1)
}
