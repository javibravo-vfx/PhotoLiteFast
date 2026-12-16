//go:build windows

package main

import (
	"fmt"
	"math"
	"strings"
	"syscall"
)

var reviewToolbar, reviewProperties, reviewUtilities, reviewList, zoomPanel uintptr
var reviewListOffset int
var reviewListPath string
var panelHits = map[uintptr][]hit{}
var panelSizes = map[uintptr]rect{}
var panelVisible = map[uintptr]bool{}
var panelHover string
var hoveredPanel uintptr
var rvPanel = rgb(28, 28, 30)
var rvBorder = rgb(52, 52, 55)
var rvAccent = rgb(36, 199, 230)
var rvSelected = rgb(31, 57, 65)
var rvHover = rgb(43, 43, 46)
var reviewFontSize = 24
var reviewColorsExtra = []uint32{0x4040ff, 0x44dcff, 0x77e35a, 0xffc45a, 0xffffff, 0x202020, 0xe789cc, 0x8c8cff}

func initReviewPanels() {
	if hwnd==0||canvas==0||fullscreen {return}
	create:=func(p *uintptr){
		if *p==0 {
			*p=call(user,"CreateWindowExW",0,u("FotosReviewPanel"),u(""),0x44000000,0,0,1,1,hwnd,0,instance,0)
		}
	}
	if current!="" {create(&zoomPanel)}
	if reviewMode {
		for _,p:=range []*uintptr{&reviewToolbar,&reviewProperties,&reviewUtilities,&reviewList} {create(p)}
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
	initReviewPanels()
	if reviewToolbar==0&&zoomPanel==0 {return}
	top, bottom := chromeTopHeight(), chromeBottomHeight()
	if fullscreen {
		top, bottom = 0, 0
	}
	dock := reviewMode && !fullscreen
	// Left rail, right inspector; utilities float in the top edge of the canvas.
	toolW := S(36)
	toolH := S(426) // 15 tools × 28 + margins
	rightW := S(174)
	avail := height - top - bottom
	placePanel(reviewToolbar, R(S(6), top+S(6), toolW, toolH), dock)
	showProps := dock && reviewTool != "hand" && (reviewTool != "pan" || selectedIndex >= 0)
	ph := S(232)
	if reviewTool == "crop" {
		ph = S(135)
	} else if reviewTool == "eraser" {
		ph = S(100)
	} else if reviewTool == "text" || reviewTool == "pin" {
		ph = S(258)
	} else if _, m, ok := selectedMark(); len(selectedGroup) > 1 || ok && (m.Kind == "text" || m.Kind == "pin") {
		ph = S(258)
	}
	listH := max(S(50), avail-S(12))
	if showProps {
		listH = max(S(50), avail-ph-S(18))
		ph = min(ph, max(1, avail-listH-S(18)))
	}
	placePanel(reviewList, R(width-rightW-S(5), top+S(6), rightW, listH), dock)
	placePanel(reviewProperties, R(width-rightW-S(5), top+listH+S(12), rightW, ph), showProps)
	ux := S(48)
	right := width - S(184)
	uw := S(394)
	placePanel(reviewUtilities, R(ux+(right-ux-uw)/2, top+S(6), uw, S(34)), dock)
	// Zoom is common to every image; outside fullscreen keep the same position.
	zr := width - S(8)
	if dock {
		zr = right - S(8)
	}
	zw:=248;if canTurn(){zw+=64};if showTurnSave(){zw+=31}
	placePanel(zoomPanel, R(zr-S(zw), height-bottom-S(38), S(zw), S(32)), !fullscreen && current != "")
}
func invalidateReviewPanels() {
	for _, h := range []uintptr{reviewToolbar, reviewProperties, reviewUtilities, reviewList, zoomPanel} {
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
		roundFill(dc, r, rvSelected, 5)
		stroke(dc, r, rvAccent)
		c = rvAccent
	} else if hoveredPanel == h && panelHover == a {
		roundFill(dc, r, rvHover, 5)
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
	r := R(S(x), S(4), S(w), S(26))
	panelHits[h] = append(panelHits[h], hit{r, a, tip, en})
	c := accent
	if !en {
		c = muted
	}
	back := rgb(27, 34, 38)
	if hoveredPanel == h && panelHover == a && en {
		back = rvSelected
	}
	roundFill(dc, r, back, 5)
	stroke(dc, r, c)
	text(dc, r, label, c, smallFont, 1)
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
		tools := []struct{ k, i, tip, key string }{{"hand", "rvhand", "Hand / pan (Space or H)", "H"}, {"pan", "rvpan", "Selection / drag to select multiple (V)", "V"}, {"box", "rvbox", "Rectangle (R)", "R"}, {"ellipse", "rvellipse", "Ellipse (O)", "O"}, {"arrow", "rvarrow", "Arrow (A); drag middle handle to curve", "A"}, {"arrowdash", "rvarrowdash", "Dashed arrow (Shift+A); drag middle handle to curve", "Shift+A"}, {"line", "rvline", "Line (L)", "L"}, {"linedash", "rvlinedash", "Dashed line (Shift+L)", "Shift+L"}, {"pen", "rvpen", "Draw (B)", "B"}, {"smooth", "rvsmooth", "Smooth draw (S)", "S"}, {"smoothdash", "rvsmoothdash", "Smooth dashed draw (Shift+S)", "Shift+S"}, {"text", "rvtext", "Text (T)", "T"}, {"pin", "rvpin", "Numbered note (N)", "N"}, {"eraser", "rveraser", "Eraser (X); drag to erase", "X"}, {"crop", "rvcrop", "Crop export region (K)", "K"}}
		for i, t := range tools {
			x := S(3)
			y := S(3 + i*28)
			r := R(x, y, S(30), S(27))
			panelButton(h, dc, r, "rvtool:"+t.k, t.i, "", t.tip, en, reviewTool == t.k)
		}
	case reviewProperties:
		if reviewTool == "crop" {
			panelLabel(dc, 7, "Crop")
			text(dc, R(S(10),S(30),S(154),S(22)), cropSizeText(), fg, smallFont, 0)
			panelButton(h,dc,R(S(10),S(56),S(75),S(28)),"rvcropapply","","Apply","Apply crop (Enter)",en && !cropDraft.Empty(),false)
			panelButton(h,dc,R(S(89),S(56),S(75),S(28)),"rvcropcancel","","Cancel","Cancel crop (Esc)",true,false)
			panelButton(h,dc,R(S(10),S(90),S(154),S(28)),"rvcropreset","","Reset crop","Restore full image",!cropRegion().Empty(),false)
			break
		}
		if reviewTool == "eraser" {
			panelLabel(dc, 7, "Eraser mode")
			panelButton(h, dc, R(S(10), S(30), S(75), S(28)), "rveraseobject", "", "Object", "Erase whole annotations on release", en, !eraseSegments)
			panelButton(h, dc, R(S(89), S(30), S(75), S(28)), "rverasesegment", "", "Stroke", "Cut freehand strokes; erase other objects whole", en, eraseSegments)
			text(dc, R(S(10), S(63), S(154), S(24)), "Drag to erase · Esc cancels", muted, smallFont, 0)
			break
		}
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
			y := S(26 + (i/4)*27)
			r := R(x, y, S(30), S(24))
			a := fmt.Sprintf("rvcolor%d", i)
			panelButton(h, dc, r, a, "", "", "Stroke color", en, c == color)
			roundFill(dc, R(x+S(5), y+S(4), S(20), S(19)), uintptr(c), 5)
			if c == 0x202020 {
				stroke(dc, R(x+S(5), y+S(4), S(20), S(19)), rvBorder)
			}
		}
		panelLabel(dc, 80, "Stroke width")
		for i, v := range []int{2, 4, 8} {
			x := S(12 + i*51)
			r := R(x, S(101), S(47), S(30))
			panelButton(h, dc, r, fmt.Sprintf("rvw:%d", v), "", "", fmt.Sprintf("%d px", v), en, math.Abs(float64(w-v)) <= 1)
			roundFill(dc, R(x+S(10), S(116)-S(v)/2, S(27), S(v)), fg, v)
		}
		arrowProps := (toolKind(reviewTool) == "arrow" && !sel) || (sel && m.Kind == "arrow" && len(selectedGroup) < 2)
		if arrowProps {
			startTip, endTip := defaultStartTip, defaultEndTip
			if sel {
				startTip, endTip = tipStyle(m, true), tipStyle(m, false)
			}
			text(dc, R(S(12), S(135), S(72), S(20)), "Start", muted, smallFont, 0)
			text(dc, R(S(91), S(135), S(70), S(20)), "End", muted, smallFont, 0)
			for i, v := range []string{startTip, endTip} {
				x := 12 + i*79
				side := "start"
				if i == 1 {
					side = "end"
				}
				r := R(S(x), S(156), S(70), S(29))
				a := "rvpick:" + side + ":" + v
				panelButton(h, dc, r, a, "", "", "Choose "+side+" arrowhead", en, false)
				prefix := "rvtip_"
				if i == 0 {
					prefix = "rvstart_"
				}
				icon(dc, S(x+26), S(170), prefix+v, fg)
				icon(dc, S(x+56), S(170), "rvdown", muted)
			}
			panelButton(h, dc, R(S(12), S(193), S(47), S(31)), "rvreverse", "rvreverse", "", "Swap start and end arrowheads", en, false)
			panelButton(h, dc, R(S(63), S(193), S(47), S(31)), "rvstraight", "rvstraight", "", "Straighten curved arrow", sel && len(m.Points) == 3, false)
			panelButton(h, dc, R(S(114), S(193), S(47), S(31)), "rvremove", "delete", "", "Delete selected", sel, false)
		} else {
			textProps := reviewTool == "text" || reviewTool == "pin" || len(selectedGroup) > 1 || sel && (m.Kind == "text" || m.Kind == "pin")
			y := 145
			if textProps {
				fontStyle, pinStyle := reviewFontStyle, reviewPinStyle
				if sel {
					fontStyle, pinStyle = m.Font, m.PinStyle
				}
				if fontStyle == "" {
					fontStyle = "clean"
				}
				if pinStyle == "" {
					pinStyle = "ring"
				}
				panelLabel(dc, 130, "Text size")
				for i, v := range []int{16, 24, 36} {
					panelButton(h, dc, R(S(12+i*51), S(148), S(47), S(22)), fmt.Sprintf("rvf:%d", v), "", []string{"S", "M", "L"}[i], fmt.Sprintf("Text size %d px", v), en, math.Abs(float64(fs-v)) <= 2)
				}
				for i, v := range []string{"clean", "hand", "script"} {
					panelButton(h, dc, R(S(12+i*51), S(173), S(47), S(23)), "rvfont:"+v, "", []string{"Clean", "Hand", "Script"}[i], fontFamily(v), en, fontStyle == v)
				}
				if reviewTool == "pin" || sel && m.Kind == "pin" || len(selectedGroup) > 1 {
					panelButton(h, dc, R(S(12), S(199), S(47), S(23)), "rvpin:solid", "", "Solid", "Filled numbered marker", en, pinStyle == "solid")
					panelButton(h, dc, R(S(63), S(199), S(47), S(23)), "rvpin:ring", "", "Ring", "Outlined numbered marker", en, pinStyle == "ring")
					panelButton(h, dc, R(S(114), S(199), S(47), S(23)), "rvfillpick", "", "Fill…", "Choose independent badge fill color", en, false)
				}
				y = 224
			}
			if len(selectedGroup) > 1 {
				panelButton(h, dc, R(S(118), S(y), S(43), S(29)), "rvremove", "delete", "", "Delete selection", true, false)
				text(dc, R(S(12), S(y), S(100), S(29)), fmt.Sprintf("%d selected", len(selectedGroup)), fg, smallFont, 0)
			} else if sel {
				_, can := convertArrow(m)
				panelButton(h, dc, R(S(12), S(y), S(47), S(29)), "rvconvert", "rvconvert", "", "Convert line / arrow", can, false)
				panelButton(h, dc, R(S(63), S(y), S(47), S(29)), "rvedit", "rvedit", "", "Edit text (Enter)", m.Kind == "text" || m.Kind == "pin", false)
				panelButton(h, dc, R(S(114), S(y), S(47), S(29)), "rvremove", "delete", "", "Delete selected", true, false)
			}
		}

	case reviewUtilities:
		has := d != nil && len(d.Marks) > 0
		aa := []struct {
			a, i, t string
			e       bool
		}{{"rvundo", "rvundo", "Undo (Ctrl+Z)", d != nil && len(d.undo) > 0}, {"rvredo", "rvredo", "Redo (Ctrl+Shift+Z)", d != nil && len(d.redo) > 0}, {"rvclear", "delete", "Clear all (undoable)", has}, {"rvsave", "save", "Save notes (Ctrl+S)", d != nil && (d.dirty || d.emptySidecar)}, {"rvcopy", "rvcopy", "Copy annotated image", has && !reviewBusy && !copyBusy}}
		x := 4
		for _, v := range aa {
			bw := 27
			label := ""
			ico := v.i
			if v.a == "rvclear" {
				bw = 62
				label = "Clear all"
				ico = ""
			}
			panelButton(h, dc, R(S(x), S(4), S(bw), S(26)), v.a, ico, label, v.t, v.e, false)
			x += bw + 2
		}
		fill(dc, R(S(192), S(7), 1, S(20)), rvBorder)
		can := en && !reviewBusy && !copyBusy && reviewTool != "crop"
		exportPanelButton(h, dc, 200, 53, "rvexportpng", "PNG", "Export PNG - original resolution", can)
		exportPanelButton(h, dc, 258, 53, "rvexportjpg", "JPG", "Export JPG - original resolution", can)
		exportPanelButton(h, dc, 316, 73, "rvexport4k", "JPG 4K", "Export JPG - max 3840 × 2160", can)
	case reviewList:
		count := 0
		if d != nil {
			count = len(d.Marks)
		}
		text(dc, R(S(9), S(3), S(103), S(23)), fmt.Sprintf("Notes (%d)", count), fg, smallFont, 0)
		panelButton(h, dc, R(S(108), S(3), S(59), S(23)), "rvpresets", "", "Presets", "VFX markup presets", en, false)
		fill(dc, R(S(7), S(27), rc.w()-S(14), 1), rvBorder)
		if reviewListPath != current {
			reviewListPath = current
			reviewListOffset = 0
		}
		rows := max(0, (rc.h()-S(32))/S(27))
		reviewListOffset = max(0, min(reviewListOffset, max(0, count-rows)))
		if count == 0 {
			text(dc, R(S(9), S(29), S(156), S(22)), "No annotations", muted, smallFont, 0)
		}
		for j := 0; j < rows && j+reviewListOffset < count; j++ {
			i := j + reviewListOffset
			m := d.Marks[i]
			y := S(31 + j*27)
			r := R(S(6), y, rc.w()-S(12), S(25))
			active := false
			for _, k := range selectionIndices() {
				if k == i {
					active = true
				}
			}
			panelButton(h, dc, r, fmt.Sprintf("rvselect:%d", i), "", "", "Select annotation (double-click to edit text)", true, active)
			roundFill(dc, R(S(12), y+S(8), S(9), S(9)), uintptr(m.Color), 3)
			title := strings.TrimSpace(strings.ReplaceAll(m.Text, "\n", " "))
			if title == "" {
				title = map[string]string{"pen": "Brush", "box": "Rectangle", "ellipse": "Ellipse", "arrow": "Arrow", "line": "Line", "text": "Text", "pin": "Numbered note"}[m.Kind]
				if m.Kind == "pen" && m.Smooth {
					title = "Smooth brush"
				}
				if m.Dash {
					title = "Dashed " + strings.ToLower(title)
				}
			}
			if m.Kind == "pin" {
				title = fmt.Sprintf("%d · %s", m.Number, title)
			}
			text(dc, R(S(29), y, rc.w()-S(41), S(25)), title, fg, smallFont, 0)
		}
	case zoomPanel:
		p := currentPixels()
		labels := []string{"", "", "Fit", "Fill", "1:1", "—"}
		icons := []string{"minus", "plus", "", "", "", ""}
		actions := []string{"minus", "plus", "fit", "fill", "actual", "actual"}
		if p != nil {
			labels[5] = fmt.Sprintf("%.1f%%", scale(p)*100)
		}
		x := 3
		if canTurn(){
			offset:=0
			if showTurnSave(){
				panelButton(h,dc,R(S(3),S(3),S(28),S(26)),"saveturn","save","","Save transform — overwrite original (Num Enter)",p!=nil&&!reviewBusy&&!copyBusy,false)
				offset=31;x+=offset
			}
			panelButton(h,dc,R(S(3+offset),S(3),S(27),S(26)),"turnleft","turnleft","","Rotate 90° counterclockwise (Num 7 / Ctrl+Shift+R)",p!=nil,false)
			panelButton(h,dc,R(S(32+offset),S(3),S(27),S(26)),"turnright","turnright","","Rotate 90° clockwise (Num 9 / Ctrl+R)",p!=nil,false)
			fill(dc,R(S(62+offset),S(8),1,S(16)),lineColor)
			x+=64
		}
		for i, w := range []int{29, 29, 36, 36, 37, 66} {
			active := i == 2 && fitEnabled && !hdrFillEnabled && !actualEnabled || i == 3 && hdrFillEnabled && !actualEnabled || i == 4 && actualEnabled
			panelButton(h, dc, R(S(x), S(3), S(w), S(26)), actions[i], icons[i], labels[i], "Zoom / Fit / Fill / actual size", p != nil, active)
			x += w + 2
		}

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
				if b.action == "rvfillpick" {
					choosePinFill()
				} else if b.action == "rvpresets" {
					choosePreset()
				} else if strings.HasPrefix(b.action, "rvpick:") {
					parts := strings.Split(b.action, ":")
					if len(parts) == 3 {
						chooseArrowTip(h, parts[1], parts[2])
					}
				} else {
					if strings.HasPrefix(b.action, "rvselect:") {
						var i int
						if _, e := fmt.Sscanf(b.action, "rvselect:%d", &i); e == nil {
							if d := activeDoc(); d != nil && i >= 0 && i < len(d.Marks) {
								cancelMark()
								selectIndices([]int{i})
								reviewTool = "pan"
								redraw()
								call(user, "SetFocus", canvas)
							}
						}
					} else {
						action(b.action)
						if h == zoomPanel && inlineEdit == 0 {
							call(user, "SetFocus", canvas)
						}
					}
				}
				break
			}
		}
		return 0
	case 0x203:
		if h == reviewList {
			for _, b := range panelHits[h] {
				if b.r.inside(xy(l)) && strings.HasPrefix(b.action, "rvselect:") {
					var i int
					if _, e := fmt.Sscanf(b.action, "rvselect:%d", &i); e == nil {
						if d := activeDoc(); d != nil && i >= 0 && i < len(d.Marks) {
							selectIndices([]int{i})
							editSelected()
							redraw()
						}
					}
					break
				}
			}
		}
		return 0
	case 0x20a:
		if h == reviewList {
			reviewListOffset = max(0, reviewListOffset-int(int16(w>>16))/120*3)
			call(user, "InvalidateRect", h, 0, 0)
			return 0
		}
		if navigateWheel(w){return 0}
		p := xy(l)
		call(user, "ScreenToClient", canvas, ptr(&p))
		zoomAt(relativeZoom(currentPixels())*math.Pow(1.18, float64(int16(w>>16))/120), p)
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
	inlineFont = call(gdi, "CreateFontW", n(-sz), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, u(fontFamily(m.Font)))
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

func choosePreset() {
	menu := call(user, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer call(user, "DestroyMenu", menu)
	for i, p := range markupPresets {
		call(user, "AppendMenuW", menu, 0, uintptr(i+1), u(p.Name))
	}
	var pt point
	call(user, "GetCursorPos", ptr(&pt))
	choice := call(user, "TrackPopupMenu", menu, 0x100|0x80|2, n(int(pt.X)), n(int(pt.Y)), 0, hwnd, 0)
	if choice > 0 && choice <= uintptr(len(markupPresets)) {
		reviewAction(fmt.Sprintf("rvpreset:%d", choice-1))
	}
}

func choosePinFill() {
	menu := call(user, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer call(user, "DestroyMenu", menu)
	// Values encode COLORREF+1.
	values := []uint32{0, 0x171717 + 1, 0xffffff + 1, 0x4040ff + 1, 0x44dcff + 1, 0x77e35a + 1, 0xffc45a + 1}
	names := []string{"Auto", "Charcoal", "White", "Red", "Yellow", "Green", "Cyan"}
	active := reviewPinFill
	if _, m, ok := selectedMark(); ok {
		active = m.PinFill
	}
	for i, p := range names {
		flags := uintptr(0)
		if active == values[i] {
			flags = 8
		}
		call(user, "AppendMenuW", menu, flags, uintptr(i+1), u(p))
	}
	var pt point
	call(user, "GetCursorPos", ptr(&pt))
	choice := call(user, "TrackPopupMenu", menu, 0x100|0x80|2, n(int(pt.X)), n(int(pt.Y)), 0, hwnd, 0)
	if choice > 0 && choice <= uintptr(len(values)) {
		reviewAction(fmt.Sprintf("rvpinfill:%d", values[choice-1]))
	}
}
