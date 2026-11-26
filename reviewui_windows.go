//go:build windows

package main

import (
	"fmt"
	"math"
	"strings"
	"syscall"
)

var reviewToolbar, reviewProperties, reviewUtilities uintptr
var panelHits = map[uintptr][]hit{}
var panelSizes = map[uintptr]rect{}
var panelVisible = map[uintptr]bool{}
var panelHover string
var hoveredPanel uintptr
var rvPanel = rgb(35, 35, 43)
var rvBorder = rgb(69, 69, 83)
var rvAccent = rgb(184, 174, 255)
var rvSelected = rgb(70, 65, 105)
var rvHover = rgb(52, 50, 67)
var reviewFontSize = 24
var reviewColorsExtra = []uint32{0x4040ff, 0x44dcff, 0x77e35a, 0xffc45a, 0xffffff, 0x202020, 0xe789cc, 0x8c8cff}

func initReviewPanels() {
	for _, p := range []*uintptr{&reviewToolbar, &reviewProperties, &reviewUtilities} {
		*p = call(user, "CreateWindowExW", 0, u("FotosReviewPanel"), u(""), 0x44000000, 0, 0, 1, 1, hwnd, 0, instance, 0)
	}
}
func placePanel(h uintptr, r rect, show bool) {
	if h == 0 {
		return
	}
	if !show {
		if panelVisible[h] {
			call(user, "ShowWindow", h, 0)
			panelVisible[h] = false
			cancelMouseLeave(h)
			if hoveredPanel == h {
				setPanelHover(0, "", "")
			}
		}
		return
	}
	if panelSizes[h] != r {
		panelSizes[h] = r
		region := call(gdi, "CreateRoundRectRgn", 0, 0, n(r.w()+1), n(r.h()+1), n(S(14)), n(S(14)))
		if region != 0 && call(user, "SetWindowRgn", h, region, 1) == 0 {
			call(gdi, "DeleteObject", region)
		}
		call(user, "SetWindowPos", h, 0, n(int(r.L)), n(int(r.T)), n(r.w()), n(r.h()), 0x10|0x40)
	} else if !panelVisible[h] {
		call(user, "SetWindowPos", h, 0, 0, 0, 0, 0, 1|2|0x10|0x40)
	}
	panelVisible[h] = true
}
func layoutReviewPanels() {
	if reviewToolbar == 0 {
		return
	}
	top := S(48)
	bottom := S(44)
	if fullscreen {
		top = 0
		bottom = 0
	}
	// Centered toolbar and independent left/right floating panels, over the image.
	tw := S(432)
	th := S(48)
	y := top + S(12)
	placePanel(reviewToolbar, R((width-tw)/2, y, tw, th), reviewMode)
	pw := S(174)
	ph := S(264)
	py := y + th + S(10)
	showProps := reviewMode && (reviewTool != "hand" && reviewTool != "eraser" && (reviewTool != "pan" || selectedIndex >= 0))
	// Avoid covering the entire frame on very small windows.
	ph = min(ph, max(S(80), height-bottom-py-S(10)))
	placePanel(reviewProperties, R(S(12), py, pw, ph), showProps)
	uw := S(498)
	uh := S(44)
	placePanel(reviewUtilities, R(width-uw-S(12), height-bottom-uh-S(12), uw, uh), reviewMode)
}
func invalidateReviewPanels() {
	for _, h := range []uintptr{reviewToolbar, reviewProperties, reviewUtilities} {
		if h != 0 && panelVisible[h] {
			call(user, "InvalidateRect", h, 0, 0)
		}
	}
}
func roundFill(dc uintptr, r rect, c uintptr, rad int) {
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	b := call(gdi, "CreateSolidBrush", c)
	reg := call(gdi, "CreateRoundRectRgn", n(int(r.L)), n(int(r.T)), n(int(r.R)+1), n(int(r.B)+1), n(S(rad)), n(S(rad)))
	if reg != 0 {
		call(gdi, "FillRgn", dc, reg, b)
		call(gdi, "DeleteObject", reg)
	}
	call(gdi, "DeleteObject", b)
}
func panelButton(h, dc uintptr, r rect, a, ico, label, tip string, en, active bool) {
	panelHits[h] = append(panelHits[h], hit{r, a, tip, en})
	c := fg
	if !en {
		c = rgb(105, 105, 118)
	} else if active {
		roundFill(dc, r, rvSelected, 9)
		c = rvAccent
	} else if hoveredPanel == h && panelHover == a {
		roundFill(dc, r, rvHover, 9)
	}
	if ico != "" {
		icon(dc, int(r.L)+r.w()/2, int(r.T)+r.h()/2, ico, c)
	}
	if label != "" {
		text(dc, r, label, c, smallFont, 1)
	}
}

// Direct export buttons: cyan outline and icon, white label, matching the approved mockup.
func exportPanelButton(h, dc uintptr, x, w int, a, label, tip string, en bool) {
	r := R(S(x), S(5), S(w), S(34))
	panelHits[h] = append(panelHits[h], hit{r, a, tip, en})
	outline, labelColor, back := rgb(22, 200, 236), fg, rgb(27, 32, 40)
	if !en {
		outline, labelColor, back = rgb(73, 85, 91), rgb(125, 125, 135), rvPanel
	} else if hoveredPanel == h && panelHover == a {
		back = rgb(32, 64, 76)
	}
	roundFill(dc, r, outline, 9)
	inset := max(1, S(1))
	roundFill(dc, R(int(r.L)+inset, int(r.T)+inset, r.w()-2*inset, r.h()-2*inset), back, 7)
	icon(dc, S(x+14), S(22), "rvexport", outline)
	text(dc, R(S(x+27), S(5), S(w-30), S(34)), label, labelColor, smallFont, 1)
}
func panelLabel(dc uintptr, y int, s string) {
	text(dc, R(S(12), S(y), S(150), S(20)), s, muted, smallFont, 0)
}
func paintPanel(h, dc uintptr) {
	var rc rect
	call(user, "GetClientRect", h, ptr(&rc))
	panelHits[h] = nil
	fill(dc, rc, rvBorder)
	roundFill(dc, R(1, 1, rc.w()-2, rc.h()-2), rvPanel, 13)
	en := currentPixels() != nil
	d, m, sel := selectedMark()
	if d == nil {
		d = activeDoc()
	}
	switch h {
	case reviewToolbar:
		tools := []struct{ k, i, tip, key string }{{"hand", "rvhand", "Hand / pan (Space or H)", "H"}, {"pan", "rvpan", "Selection / drag to select multiple (V)", "V"}, {"box", "rvbox", "Rectangle (R)", "R"}, {"ellipse", "rvellipse", "Ellipse (O)", "O"}, {"arrow", "rvarrow", "Arrow (A); drag middle handle to curve", "A"}, {"line", "rvline", "Line (L)", "L"}, {"pen", "rvpen", "Draw (B)", "B"}, {"text", "rvtext", "Text (T)", "T"}, {"pin", "rvpin", "Numbered note (N)", "N"}, {"eraser", "rveraser", "Eraser (X); drag to erase", "X"}}
		for i, t := range tools {
			x := S(6 + i*42)
			r := R(x, S(5), S(39), S(37))
			panelButton(h, dc, r, "rvtool:"+t.k, t.i, "", t.tip, en, reviewTool == t.k)
			text(dc, R(x+S(27), S(3), S(11), S(12)), t.key, muted, smallFont, 1)
		}
	case reviewProperties:
		color := reviewColor
		w := reviewWidth
		fs := reviewFontSize
		if sel && currentPixels() != nil {
			color = m.Color
			w = int(math.Round(m.Width * scale(currentPixels()) * 96 / float64(dpi)))
			fs = int(math.Round(m.FontSize * scale(currentPixels()) * 96 / float64(dpi)))
		}
		panelLabel(dc, 7, "Stroke")
		for i, c := range reviewColorsExtra {
			x := S(12 + (i%4)*38)
			y := S(32 + (i/4)*31)
			r := R(x, y, S(30), S(27))
			a := fmt.Sprintf("rvcolor%d", i)
			panelButton(h, dc, r, a, "", "", "Stroke color", en, c == color)
			roundFill(dc, R(x+S(5), y+S(4), S(20), S(19)), uintptr(c), 5)
			if c == 0x202020 {
				stroke(dc, R(x+S(5), y+S(4), S(20), S(19)), rvBorder)
			}
		}
		panelLabel(dc, 97, "Stroke width")
		for i, v := range []int{2, 4, 8} {
			x := S(12 + i*51)
			r := R(x, S(120), S(47), S(30))
			panelButton(h, dc, r, fmt.Sprintf("rvw:%d", v), "", "", fmt.Sprintf("%d px", v), en, math.Abs(float64(w-v)) <= 1)
			roundFill(dc, R(x+S(10), S(135)-S(v)/2, S(27), S(v)), fg, v)
		}
		arrowProps := (reviewTool == "arrow" && !sel) || (sel && m.Kind == "arrow" && len(selectedGroup) < 2)
		if arrowProps {
			startTip, endTip := defaultStartTip, defaultEndTip
			if sel {
				startTip, endTip = tipStyle(m, true), tipStyle(m, false)
			}
			text(dc, R(S(12), S(157), S(72), S(20)), "Start", muted, smallFont, 0)
			text(dc, R(S(91), S(157), S(70), S(20)), "End", muted, smallFont, 0)
			for i, v := range []string{startTip, endTip} {
				x := 12 + i*79
				side := "start"
				if i == 1 {
					side = "end"
				}
				r := R(S(x), S(180), S(70), S(29))
				a := "rvpick:" + side + ":" + v
				panelButton(h, dc, r, a, "", "", "Choose "+side+" arrowhead", en, false)
				prefix := "rvtip_"
				if i == 0 {
					prefix = "rvstart_"
				}
				icon(dc, S(x+26), S(194), prefix+v, fg)
				icon(dc, S(x+56), S(194), "rvdown", muted)
			}
			panelButton(h, dc, R(S(12), S(220), S(47), S(31)), "rvreverse", "rvreverse", "", "Swap start and end arrowheads", en, false)
			panelButton(h, dc, R(S(63), S(220), S(47), S(31)), "rvstraight", "rvstraight", "", "Straighten curved arrow", sel && len(m.Points) == 3, false)
			panelButton(h, dc, R(S(114), S(220), S(47), S(31)), "rvremove", "delete", "", "Delete selected", sel, false)
		} else {
			panelLabel(dc, 158, "Font size")
			for i, v := range []int{16, 24, 36} {
				panelButton(h, dc, R(S(12+i*51), S(181), S(47), S(29)), fmt.Sprintf("rvf:%d", v), "", []string{"S", "M", "L"}[i], fmt.Sprintf("Text size %d px", v), en, math.Abs(float64(fs-v)) <= 2)
			}
			if len(selectedGroup) > 1 {
				panelButton(h, dc, R(S(118), S(220), S(43), S(31)), "rvremove", "delete", "", "Delete selection", true, false)
				text(dc, R(S(12), S(220), S(100), S(31)), fmt.Sprintf("%d selected", len(selectedGroup)), fg, smallFont, 0)
			} else if sel {
				_, can := convertArrow(m)
				panelButton(h, dc, R(S(12), S(220), S(47), S(31)), "rvconvert", "rvconvert", "", "Convert line / arrow", can, false)
				panelButton(h, dc, R(S(63), S(220), S(47), S(31)), "rvedit", "rvedit", "", "Edit text (Enter)", m.Kind == "text" || m.Kind == "pin", false)
				panelButton(h, dc, R(S(114), S(220), S(47), S(31)), "rvremove", "delete", "", "Delete selected", true, false)
			}
		}

	case reviewUtilities:
		has := d != nil && len(d.Marks) > 0
		aa := []struct {
			a, i, t string
			e       bool
		}{{"rvundo", "rvundo", "Undo (Ctrl+Z)", d != nil && len(d.undo) > 0}, {"rvredo", "rvredo", "Redo (Ctrl+Shift+Z)", d != nil && len(d.redo) > 0}, {"rvclear", "delete", "Clear all (undoable)", has}, {"rvsave", "save", "Save notes (Ctrl+S)", d != nil && (d.dirty || d.emptySidecar)}, {"rvcopy", "rvcopy", "Copy annotated image", has && !reviewBusy && !copyBusy}}
		x := 5
		for _, v := range aa {
			if v.a == "rvclear" {
				r := R(S(x), S(5), S(91), S(34))
				panelButton(h, dc, r, v.a, "", "", v.t, v.e, false)
				c := fg
				if !v.e {
					c = muted
				}
				icon(dc, S(x+15), S(22), "delete", c)
				text(dc, R(S(x+27), S(5), S(61), S(34)), "Clear all", c, smallFont, 0)
				x += 94
			} else {
				panelButton(h, dc, R(S(x), S(5), S(37), S(34)), v.a, v.i, "", v.t, v.e, false)
				x += 40
			}
		}
		fill(dc, R(S(260), S(10), max(1, S(1)), S(24)), rvBorder)
		canExport := has && !reviewBusy && !copyBusy
		exportPanelButton(h, dc, 270, 64, "rvexportpng", "PNG", "Export PNG - original resolution, lossless", canExport)
		exportPanelButton(h, dc, 340, 64, "rvexportjpg", "JPG", "Export JPG - original resolution, quality 92", canExport)
		exportPanelButton(h, dc, 410, 82, "rvexport4k", "JPG 4K", "Export JPG - max 3840 x 2160", canExport)
	}
}
func reviewPanelProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x14:
		return 1
	case 0x0f:
		var ps paintStruct
		dc := call(user, "BeginPaint", h, ptr(&ps))
		r := R(0, 0, panelSizes[h].w(), panelSizes[h].h())
		// Use actual client dimensions in case Windows adjusted the requested size.
		call(user, "GetClientRect", h, ptr(&r))
		bufferedPaint(dc, r, func(mem uintptr) { paintPanel(h, mem) })
		call(user, "EndPaint", h, ptr(&ps))
		return 0
	case 0x201:
		for _, b := range panelHits[h] {
			if b.enabled && b.r.inside(xy(l)) {
				finishInline(true)
				if strings.HasPrefix(b.action, "rvpick:") {
					parts := strings.Split(b.action, ":")
					if len(parts) == 3 {
						chooseArrowTip(h, parts[1], parts[2])
					}
				} else {
					reviewAction(b.action)
				}
				break
			}
		}
		return 0
	case 0x200:
		a := ""
		tip := ""
		for _, b := range panelHits[h] {
			if b.enabled && b.r.inside(xy(l)) {
				a = b.action
				tip = b.tip
				break
			}
		}
		setPanelHover(h, a, tip)
		trackMouseLeave(h)
		return 0
	case 0x2a3:
		delete(mouseTracking, h)
		if hoveredPanel == h {
			setPanelHover(0, "", "")
		}
		return 0
	case 0x100:
		key(w, l)
		return 0
	}
	return call(user, "DefWindowProcW", h, m, w, l)
}

var panelTip string

// A real native edit control placed directly on the frame; Ctrl+Enter or focus loss commits.
var inlineEdit, inlineOldProc, inlineFont uintptr
var inlineMark mark
var inlineIndex = -1
var inlinePath string
var inlineClosing bool

func startInline(m mark, i int) {
	finishInline(true)
	p := currentPixels()
	if p == nil {
		return
	}
	sz := max(S(12), min(S(100), int(m.FontSize*scale(p))))
	selectedGroup = nil
	inlineMark = m
	inlineIndex = i
	inlinePath = current
	inlineEdit = call(user, "CreateWindowExW", 0, u("EDIT"), u(strings.ReplaceAll(m.Text, "\n", "\r\n")), 0x50010000|0x4|0x40|0x1000|0x80, n(-20000), n(-20000), n(10000), n(2000), hwnd, 0, instance, 0)
	if inlineEdit == 0 {
		return
	}
	inlineFont = call(gdi, "CreateFontW", n(-sz), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, u("Segoe UI"))
	call(user, "SendMessageW", inlineEdit, 0x30, inlineFont, 1)
	call(user, "SendMessageW", inlineEdit, 0xc5, 1500, 0)
	inlineOldProc = call(user, "SetWindowLongPtrW", inlineEdit, n(-4), syscall.NewCallback(inlineProc))
	call(user, "SetWindowPos", inlineEdit, 0, 0, 0, 0, 0, 1|2|0x10)
	call(user, "SetFocus", inlineEdit)
	call(user, "SendMessageW", inlineEdit, 0xb1, n(-1), n(-1))
	call(user, "HideCaret", inlineEdit)
	redraw()
}
func finishInline(commit bool) {
	if inlineEdit == 0 || inlineClosing {
		return
	}
	inlineClosing = true
	if inlineSelecting {
		inlineSelecting = false
		call(user, "ReleaseCapture")
	}
	h := inlineEdit
	m := inlineMark
	i := inlineIndex
	path := inlinePath
	m.Text = liveInlineMark().Text
	inlineEdit = 0
	inlineIndex = -1
	call(user, "DestroyWindow", h)
	if inlineFont != 0 {
		call(gdi, "DeleteObject", inlineFont)
		inlineFont = 0
	}
	if commit && path == current && m.Kind == "text" && strings.TrimSpace(m.Text) == "" && i >= 0 {
		if d := doc(); d != nil && i < len(d.Marks) {
			d.remove(i)
			selectIndices(nil)
		}
	}
	if commit && path == current && (m.Kind == "pin" || strings.TrimSpace(m.Text) != "") {
		if d := doc(); d != nil {
			if i >= 0 && i < len(d.Marks) {
				if m.Text != d.Marks[i].Text {
					d.replace(i, m)
				}
			} else {
				d.add(m)
				i = len(d.Marks) - 1
			}
			selectedIndex = i
			reviewTool = "pan"
		}
	}
	inlineClosing = false
	redraw()
}
func inlineProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x100:
		if w == 0x1b {
			finishInline(false)
			call(user, "SetFocus", canvas)
			return 0
		}
		if w == 0xd && call(user, "GetKeyState", 0x11)&0x8000 != 0 {
			finishInline(true)
			call(user, "SetFocus", canvas)
			return 0
		}
	case 8:
		old := inlineOldProc
		result := call(user, "CallWindowProcW", old, h, m, w, l)
		finishInline(true)
		return result
	}
	result := call(user, "CallWindowProcW", inlineOldProc, h, m, w, l)
	if inlineEdit == h && (m == 0x100 || m == 0x101 || m == 0x102 || m == 0x302 || m == 0x300 || m == 0x303 || m == 0x304 || m == 0x10f) {
		call(user, "InvalidateRect", canvas, 0, 0)
	}
	return result
}
