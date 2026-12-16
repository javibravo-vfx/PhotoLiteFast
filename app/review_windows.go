//go:build windows

package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var reviewMode bool
var reviewTool = "pen"
var reviewColor = uint32(0x4040ff) // COLORREF, red
var reviewWidth = 4
var reviewDocs = map[string]*reviewDoc{}
var draft *mark
var movingIndex = -1
var selectedIndex = -1
var editingPoint = -1
var resizingCorner = -1
var erasing bool
var eraseBase []mark
var erasePreview []mark
var eraseLast reviewPoint
var eraseStarted bool
var eraseSegments bool
var reviewFontStyle = "clean"
var reviewPinStyle = "solid"
var reviewPinFill uint32
var moveStart reviewPoint
var moveOriginal mark
var reviewPaths = map[string]string{}
var reviewBusy bool
var writeDLL = syscall.NewLazyDLL("dwrite.dll")
var uiWrite uintptr
var uiStroke uintptr
var reviewColors = reviewColorsExtra

func docKey(path string) string { return strings.ToLower(filepath.Clean(path)) }
func doc() *reviewDoc {
	if current == "" {
		return nil
	}
	k := docKey(current)
	if d := reviewDocs[k]; d != nil {
		return d
	}
	d := &reviewDoc{Version: 1}
	reviewDocs[k] = d
	reviewPaths[k] = current
	if saved, e := readNotes(current); e != nil {
		setCopyStatus("Could not read review notes", true)
	} else if saved != nil {
		*d = *saved
	}

	return d
}
func activeDoc() *reviewDoc { return reviewDocs[docKey(current)] }
func saveNotes() {
	d := doc()
	if d == nil {
		return
	}
	if e := writeNotes(current, d); e != nil {
		setCopyStatus("Could not save notes: "+e.Error(), true)
	} else if len(d.Marks) == 0 {
		setCopyStatus("Review removed — no annotations", true)
	} else {
		setCopyStatus("Review notes saved", true)
	}
}
func closeReviewOK() bool {
	dirty := false
	for _, d := range reviewDocs {
		dirty = dirty || d.dirty
	}
	if !dirty {
		return true
	}
	r := call(user, "MessageBoxW", hwnd, u("Save unsaved review notes before closing?\nYes saves editable .review.json files beside the original images."), u("Photo Lite Fast — Review"), 0x23|0x100)
	if r == 7 {
		return true
	}
	if r != 6 {
		return false
	}
	for path, d := range reviewDocs {
		if d.dirty {
			if e := writeNotes(reviewPaths[path], d); e != nil {
				call(user, "MessageBoxW", hwnd, u("Could not save notes: "+e.Error()), u("Review"), 0x10)
				return false
			}
		}
	}
	return true
}
func toggleReview() {
	if savingTurn!="" {return}
	if contactActive() {closeContact()}
	if panoramaActive() {closePanorama()}
	if pendingDeletes[docKey(current)] {
		setCopyStatus("Wait for the delete operation to finish", true)
		return
	}
	finishInline(true)
	if reviewTool == "crop" { finishCrop(false) }
	cancelMark()
	selectedIndex = -1
	selectedGroup = nil
	reviewMode = !reviewMode
	if reviewMode {
		// Review coordinates are relative to the Display Window, never overscan.
		showEXROverscan = false
		clearTiles()
		displayed = ""
		doc()
	} else {
		reviewView.hide()
	}
	resizeCanvas()
	call(user, "SetFocus", canvas)
}
func cancelMark() {
	cancelCropDrag()
	if marqueeActive || groupMoving {
		cancelMultiDrag()
	}
	if erasing {
		finishErase(false)
	}
	if draft != nil {
		draft = nil
		movingIndex = -1
		editingPoint = -1
		resizingCorner = -1
		call(user, "ReleaseCapture")
		redraw()
	}
}
func screenToMark(pt point, allowOutside bool) (reviewPoint, bool) {
	p := currentPixels()
	if p == nil || cache[req(current, false)] == nil {
		return reviewPoint{}, false
	}
	r := imageRect(p)
	s := scale(p)
	x, y := (float64(pt.X)-float64(r.L))/s, (float64(pt.Y)-float64(r.T))/s
	if r := visibleCrop(p); !r.Empty() {
		if !allowOutside && (x < float64(r.Min.X) || y < float64(r.Min.Y) || x > float64(r.Max.X) || y > float64(r.Max.Y)) { return reviewPoint{},false }
		x = clamp(x,float64(r.Min.X),float64(r.Max.X))
		y = clamp(y,float64(r.Min.Y),float64(r.Max.Y))
	}
	if !allowOutside && (x < 0 || y < 0 || x > float64(p.origW) || y > float64(p.origH)) {
		return reviewPoint{}, false
	}
	return reviewPoint{clamp(x, 0, float64(p.origW)), clamp(y, 0, float64(p.origH))}, true
}
func beginMark(pt point) bool {
	if !reviewMode {
		return false
	}
	if dragging {
		return true
	}
	if reviewTool == "hand" || call(user, "GetKeyState", 0x20)&0x8000 != 0 {
		return false
	}
	a, ok := screenToMark(pt, false)
	if !ok {
		if reviewTool == "pan" && currentPixels() != nil {
			startMarquee(pt)
			return true
		}
		return true
	}
	d := doc()
	if d == nil {
		return true
	}
	s := scale(currentPixels())
	if reviewTool == "pan" {
		if multiBegin(d, a, pt, s) {
			return true
		}
		pick := -1
		editingPoint = -1
		resizingCorner = -1
		if selectedIndex >= 0 && selectedIndex < len(d.Marks) {
			m := d.Marks[selectedIndex]
			if m.Kind == "line" || m.Kind == "arrow" {
				nearest := 9 / s
				for i, handle := range arrowHandles(m) {
					d := math.Hypot(a.X-handle.X, a.Y-handle.Y)
					if d <= nearest {
						nearest = d
						pick = selectedIndex
						editingPoint = i
					}
				}
			} else {
				for i, p := range cornerPoints(m) {
					if segmentDistance(a, p, p) <= 10/s {
						pick = selectedIndex
						resizingCorner = i
						break
					}
				}
			}
		}
		if pick < 0 && selectedIndex >= 0 && selectedIndex < len(d.Marks) {
			m := d.Marks[selectedIndex]
			if m.Kind != "line" && m.Kind != "arrow" {
				l, t, r, b := markBounds(m)
				if a.X >= l && a.X <= r && a.Y >= t && a.Y <= b {
					pick = selectedIndex
				}
			}
		}
		if pick < 0 {
			for i := len(d.Marks) - 1; i >= 0; i-- {
				if hitMark(d.Marks[i], a, 8/s) {
					pick = i
					break
				}
			}
		}
		selectedIndex = pick
		selectedGroup = nil
		if pick >= 0 {
			movingIndex = pick
			moveStart = a
			moveOriginal = d.Marks[pick]
			m := moveOriginal
			m.Points = append([]reviewPoint(nil), m.Points...)
			if m.Kind == "arrow" && len(m.Points) == 2 {
				if editingPoint == 1 {
					m.Points = arrowHandles(m)
				} else if editingPoint == 2 {
					editingPoint = 1
				}
			}
			m.ink = nil
			draft = &m
			call(user, "SetCapture", canvas)
			redraw()
			return true
		}
		startMarquee(pt)
		return true
	}
	selectedIndex = -1
	selectedGroup = nil
	if reviewTool == "eraser" {
		erasing = true
		eraseBase = snapshot(d.Marks)
		erasePreview = snapshot(d.Marks)
		eraseStarted = false
		call(user, "SetCapture", canvas)
		eraseAt(pt)
		return true
	}

	kind, dash, smooth := toolMark(reviewTool)
	m := mark{Kind: kind, Dash: dash, Smooth: smooth, Points: []reviewPoint{a}, Color: reviewColor, Width: float64(S(reviewWidth)) / s, FontSize: float64(S(reviewFontSize)) / s}
	if m.Kind == "text" || m.Kind == "pin" {
		m.Font = reviewFontStyle
	}
	if m.Kind == "pin" {
		m.PinStyle = reviewPinStyle
		m.PinFill = reviewPinFill
	}
	if m.Kind == "arrow" {
		m.StartTip = defaultStartTip
		m.EndTip = defaultEndTip
	}
	if reviewTool == "text" || reviewTool == "pin" {
		if reviewTool == "pin" {
			m.Number = d.nextNumber()
		}
		startInline(m, -1)
		return true
	}
	if m.Kind != "pen" {
		m.Points = append(m.Points, a)
	}
	draft = &m
	call(user, "SetCapture", canvas)
	redraw()
	return true
}
func moveMark(pt point) {
	if draft == nil {
		return
	}
	a, ok := screenToMark(pt, true)
	if !ok {
		return
	}
	if movingIndex >= 0 && resizingCorner >= 0 {
		c := cornerPoints(moveOriginal)[resizingCorner]
		*draft = resizeMark(moveOriginal, resizingCorner, reviewPoint{c.X + a.X - moveStart.X, c.Y + a.Y - moveStart.Y}, call(user, "GetKeyState", 0x10)&0x8000 != 0)
	} else if movingIndex >= 0 && editingPoint >= 0 {
		orig := moveOriginal.Points
		if len(orig) == 2 && len(draft.Points) == 3 {
			orig = arrowHandles(moveOriginal)
		}
		q := orig[editingPoint]
		a = reviewPoint{q.X + a.X - moveStart.X, q.Y + a.Y - moveStart.Y}
		if call(user, "GetKeyState", 0x10)&0x8000 != 0 && (draft.Kind == "arrow" || draft.Kind == "line") {
			if len(draft.Points) == 2 {
				other := draft.Points[1-editingPoint]
				a = snapLine(other, a)
			} else if editingPoint != 1 {
				a = snapLine(draft.Points[1], a)
			}
		}
		draft.Points[editingPoint] = a
	} else if movingIndex >= 0 {
		dx, dy := a.X-moveStart.X, a.Y-moveStart.Y
		for i, p := range moveOriginal.Points {
			draft.Points[i] = reviewPoint{p.X + dx, p.Y + dy}
		}
	} else if draft.Kind == "pen" {
		b := draft.Points[len(draft.Points)-1]
		if draft.Smooth {
			// Smoothed freehand: the ink trails the cursor (~6 screen px).
			var moved bool
			if a, moved = steadyInk(b, a, float64(S(6))/scale(currentPixels())); !moved {
				return
			}
		}
		if math.Hypot(a.X-b.X, a.Y-b.Y)*scale(currentPixels()) < .65 || len(draft.Points) >= 20000 {
			return
		}
		draft.Points = append(draft.Points, a)
	} else {
		if call(user, "GetKeyState", 0x10)&0x8000 != 0 && (draft.Kind == "arrow" || draft.Kind == "line") {
			a = snapLine(draft.Points[0], a)
		} else if call(user, "GetKeyState", 0x10)&0x8000 != 0 && (draft.Kind == "box" || draft.Kind == "ellipse") {
			o := draft.Points[0]
			v := math.Max(math.Abs(a.X-o.X), math.Abs(a.Y-o.Y))
			a = reviewPoint{o.X + math.Copysign(v, a.X-o.X), o.Y + math.Copysign(v, a.Y-o.Y)}
		}
		draft.Points[1] = a
	}
	call(user, "InvalidateRect", canvas, 0, 0)
}
func endMark(pt point) {
	if draft == nil {
		return
	}
	moveMark(pt)
	m := *draft
	if movingIndex < 0 && m.Kind == "pen" && m.Smooth {
		// Finish at the cursor, then turn the stabilized stroke into a clean curve.
		if a, ok := screenToMark(pt, true); ok && len(m.Points) > 1 {
			if b := m.Points[len(m.Points)-1]; math.Hypot(a.X-b.X, a.Y-b.Y)*scale(currentPixels()) >= 1 {
				m.Points = append(slices.Clone(m.Points), a)
			}
		}
		m.Points = smoothInk(m.Points, m.Width, 2/scale(currentPixels()))
	} else if movingIndex < 0 && m.Kind == "pen" {
		m.Points = simplifyInk(m.Points, m.Width)
	}
	mi := movingIndex
	rc := resizingCorner
	resizingCorner = -1
	editingPoint = -1
	movingIndex = -1
	draft = nil
	call(user, "ReleaseCapture")
	if d := doc(); d != nil {
		if mi >= 0 && mi < len(d.Marks) {
			changed := rc >= 0 && m.FontSize != moveOriginal.FontSize
			orig := moveOriginal.Points
			if len(m.Points) == 3 && len(orig) == 2 && m.Kind == "arrow" {
				orig = arrowHandles(moveOriginal)
			}
			for i, q := range m.Points {
				if i < len(orig) && math.Hypot(q.X-orig[i].X, q.Y-orig[i].Y)*scale(currentPixels()) >= 1 {
					changed = true
					break
				}
			}
			if changed {
				a := snapshot(d.Marks)
				a[mi] = m
				d.change(a)
			}
		} else if m.Kind == "pen" || segmentDistance(m.Points[0], m.Points[len(m.Points)-1], m.Points[len(m.Points)-1])*scale(currentPixels()) >= 2 {
			d.add(m)
			if m.Kind != "pen" {
				selectedIndex = len(d.Marks) - 1
				reviewTool = "pan"
			}
		}
	}
	redraw()
}
func shownMarks(d *reviewDoc) []mark {
	if erasing {
		return erasePreview
	}
	if groupMoving && groupPreview != nil {
		return groupPreview
	}
	i := movingIndex
	if inlineEdit != 0 && inlineIndex >= 0 {
		i = inlineIndex
	}
	a := d.Marks
	if i >= 0 && i < len(a) {
		a = withoutMarks(a, []int{i})
	}
	if inlineEdit != 0 {
		m := liveInlineMark()
		a = append(snapshot(a), m)
	}
	return a
}
func editMark(pt point) bool {
	if !reviewMode {
		return false
	}
	a, ok := screenToMark(pt, false)
	if !ok {
		return false
	}
	d := doc()
	if d == nil {
		return false
	}
	for i := len(d.Marks) - 1; i >= 0; i-- {
		m := d.Marks[i]
		if (m.Kind == "text" || m.Kind == "pin") && hitMark(m, a, 8/scale(currentPixels())) {
			reviewTool = "pan"
			selectedGroup = nil
			selectedIndex = i
			startInline(m, i)
			return true
		}
	}
	return false
}
func selectedMark() (*reviewDoc, mark, bool) {
	d := activeDoc()
	if d == nil || len(selectedGroup) > 1 || selectedIndex < 0 || selectedIndex >= len(d.Marks) {
		return d, mark{}, false
	}
	return d, d.Marks[selectedIndex], true
}
func editSelected() {
	d, m, ok := selectedMark()
	if !ok || (m.Kind != "text" && m.Kind != "pin") {
		return
	}
	_ = d
	startInline(m, selectedIndex)
}
func reviewKey(v, l uintptr) bool {
	ctrl := call(user, "GetKeyState", 0x11)&0x8000 != 0
	shift := call(user, "GetKeyState", 0x10)&0x8000 != 0
	if v == 0x4d && !ctrl {
		if l&(1<<30) == 0 {
			if shift {
				toggleNotesVisibility()
			} else {
				toggleReview()
			}
		}
		return true
	}
	if !reviewMode {
		if ctrl && annotationsVisible() {
			if v == 0x45 {
				exportReview(false)
				return true
			}
			if v == 0x43 && shift {
				exportReview(true)
				return true
			}
		}
		return false
	}
	if !ctrl && reviewTool == "crop" {
		if v == 0x0d { finishCrop(true); return true }
		if v == 0x1b { finishCrop(false); return true }
	}
	if !ctrl && v == 0x20 {
		return true
	}
	if v == 0x1b {
		if draft != nil || erasing || marqueeActive || groupMoving {
			cancelMark()
		} else if selectedIndex >= 0 {
			selectedIndex = -1
			selectedGroup = nil
			redraw()
		} else {
			toggleReview()
		}
		return true
	}
	if !ctrl && v == 0x2e {
		reviewAction("rvremove")
		return true
	}
	if !ctrl && v == 0x0d && selectedIndex >= 0 {
		reviewAction("rvedit")
		return true
	}
	if !ctrl && !shift && v == 0x41 && selectedIndex >= 0 {
		if _, m, ok := selectedMark(); ok {
			if _, yes := convertArrow(m); yes {
				reviewAction("rvconvert")
				return true
			}
		}
	}
	if ctrl {
		switch v {
		case 0x41:
			cancelMark()
			if d := activeDoc(); d != nil {
				selectIndices(allIndices(len(d.Marks)))
				reviewTool = "pan"
				redraw()
			}
			return true
		case 0x5a:
			if shift {
				reviewAction("rvredo")
			} else {
				reviewAction("rvundo")
			}
			return true
		case 0x59:
			reviewAction("rvredo")
			return true
		case 0x53:
			reviewAction("rvsave")
			return true
		case 0x45:
			reviewAction("rvexport")
			return true
		case 0x43:
			if shift {
				exportReview(true)
				return true
			}
		}
		return false
	}
	tools := map[uintptr]string{0x56: "pan", 0x48: "hand", 0x42: "pen", 0x41: "arrow", 0x4c: "line", 0x52: "box", 0x4f: "ellipse", 0x54: "text", 0x4e: "pin", 0x58: "eraser", 0x53: "smooth"}
	if shift {
		for k, t := range map[uintptr]string{0x41: "arrowdash", 0x4c: "linedash", 0x53: "smoothdash"} {
			tools[k] = t
		}
	}
	if !ctrl && v == 0x4b { reviewAction("rvtool:crop"); return true }
	if t, ok := tools[v]; ok {
		if reviewTool == "crop" { finishCrop(false) }
		cancelMark()
		selectedIndex = -1
		selectedGroup = nil
		reviewTool = t
		redraw()
		return true
	}
	return false
}
func reviewAction(a string) bool {
	if !strings.HasPrefix(a, "rv") {
		return false
	}
	switch a {
	case "rvcropapply":
		finishCrop(true)
	case "rvcropcancel":
		finishCrop(false)
	case "rvcropreset":
		resetCrop()
	case "rveraseobject":
		eraseSegments = false
	case "rverasesegment":
		eraseSegments = true
	case "rvreview":
		toggleReview()
	case "rvundo":
		cancelMark()
		selectedIndex = -1
		selectedGroup = nil
		if d := doc(); d != nil {
			d.back()
		}
	case "rvredo":
		cancelMark()
		selectedIndex = -1
		selectedGroup = nil
		if d := doc(); d != nil {
			d.forward()
		}
	case "rvclear":
		cancelMark()
		selectedIndex = -1
		selectedGroup = nil
		if d := doc(); d != nil {
			d.clear()
		}
		setCopyStatus("All annotations cleared (Ctrl+Z to undo)", true)
	case "rvremove":
		cancelMark()
		if d := activeDoc(); d != nil && len(selectionIndices()) > 0 {
			d.change(withoutMarks(d.Marks, selectionIndices()))
		}
		selectedIndex = -1
		selectedGroup = nil
	case "rvreverse":
		cancelMark()
		if d, m, ok := selectedMark(); ok && m.Kind == "arrow" {
			d.replace(selectedIndex, swapTips(m))
		} else if toolKind(reviewTool) == "arrow" {
			defaultStartTip, defaultEndTip = defaultEndTip, defaultStartTip
		}
	case "rvstraight":
		cancelMark()
		if d, m, ok := selectedMark(); ok && m.Kind == "arrow" && len(m.Points) == 3 {
			m.Points = []reviewPoint{m.Points[0], m.Points[2]}
			d.replace(selectedIndex, m)
		}
	case "rvconvert":
		cancelMark()
		if d, m, ok := selectedMark(); ok {
			if v, yes := convertArrow(m); yes {
				d.replace(selectedIndex, v)
			}
		}
	case "rvedit":
		cancelMark()
		editSelected()
	case "rvsave":
		saveNotes()
	case "rvexport":
		exportReview(false)
	case "rvexportpng":
		exportReviewFormat(false, exportPNG)
	case "rvexportjpg":
		exportReviewFormat(false, exportJPEG)
	case "rvexport4k":
		exportReviewFormat(false, exportJPEG4K)
	case "rvcopy":
		exportReview(true)
	case "rvwidth":
		switch reviewWidth {
		case 2:
			reviewWidth = 4
		case 4:
			reviewWidth = 8
		default:
			reviewWidth = 2
		}
		applySelection(func(m *mark) { m.Width = float64(S(reviewWidth)) / scale(currentPixels()); m.ink = nil })
	default:
		if strings.HasPrefix(a, "rvfont:") {
			style := strings.TrimPrefix(a, "rvfont:")
			if validFont(style) {
				reviewFontStyle = style
				applySelection(func(m *mark) {
					if m.Kind == "text" || m.Kind == "pin" {
						m.Font = style
					}
				})
			}
		} else if strings.HasPrefix(a, "rvpinfill:") {
			var v uint32
			if _, e := fmt.Sscanf(a, "rvpinfill:%d", &v); e == nil && v <= 0x1000000 {
				reviewPinFill = v
				applySelection(func(m *mark) {
					if m.Kind == "pin" {
						m.PinFill = v
					}
				})
			}
		} else if strings.HasPrefix(a, "rvpin:") {
			style := strings.TrimPrefix(a, "rvpin:")
			if validPin(style) {
				reviewPinStyle = style
				applySelection(func(m *mark) {
					if m.Kind == "pin" {
						m.PinStyle = style
					}
				})
			}
		} else if strings.HasPrefix(a, "rvpreset:") {
			var i int
			if _, e := fmt.Sscanf(a, "rvpreset:%d", &i); e == nil && i >= 0 && i < len(markupPresets) {
				p := markupPresets[i]
				cancelMark()
				selectIndices(nil)
				reviewColor = p.Color
				reviewWidth = p.Width
				reviewFontSize = p.Size
				reviewFontStyle = p.Font
				reviewTool = p.Tool
			}
		} else if strings.HasPrefix(a, "rvtip:") {
			parts := strings.Split(a, ":")
			if len(parts) == 3 && validTip(parts[2]) && parts[2] != "" {
				if parts[1] == "start" {
					defaultStartTip = parts[2]
				} else {
					defaultEndTip = parts[2]
				}
				applySelection(func(m *mark) {
					if m.Kind == "arrow" {
						if parts[1] == "start" {
							m.StartTip = parts[2]
						} else {
							m.EndTip = parts[2]
						}
					}
				})
			}
		} else if strings.HasPrefix(a, "rvw:") {
			var v int
			if _, e := fmt.Sscanf(a, "rvw:%d", &v); e == nil && (v == 2 || v == 4 || v == 8) {
				reviewWidth = v
				applySelection(func(m *mark) { m.Width = float64(S(v)) / scale(currentPixels()); m.ink = nil })
			}
		} else if strings.HasPrefix(a, "rvf:") {
			var v int
			if _, e := fmt.Sscanf(a, "rvf:%d", &v); e == nil && (v == 16 || v == 24 || v == 36) {
				reviewFontSize = v
				applySelection(func(m *mark) {
					if m.Kind == "text" || m.Kind == "pin" {
						m.FontSize = float64(S(v)) / scale(currentPixels())
					}
				})
			}
		} else if strings.HasPrefix(a, "rvcolor") {
			var i int
			if _, e := fmt.Sscanf(a, "rvcolor%d", &i); e == nil && i >= 0 && i < len(reviewColors) {
				reviewColor = reviewColors[i]
				applySelection(func(m *mark) { m.Color = reviewColor })
			}
		} else if strings.HasPrefix(a, "rvtool:") {
			if reviewTool == "crop" { finishCrop(false) }
			cancelMark()
			selectedIndex = -1
			selectedGroup = nil
			reviewTool = strings.TrimPrefix(a, "rvtool:")
			if reviewTool == "crop" { enterCrop() }
		}
	}
	redraw()
	if canvas != 0 {
		call(user, "SetFocus", canvas)
	}
	return true
}
func reviewActive(a string) bool {
	return a == "rvreview" && reviewMode || a == "rvtool:"+reviewTool && reviewMode
}

// Direct2D vector overlay: points and widths remain in original image coordinates.
func f32(v float64) uintptr { return uintptr(math.Float32bits(float32(v))) }
func packed(p reviewPoint) uintptr {
	return uintptr(uint64(math.Float32bits(float32(p.X))) | uint64(math.Float32bits(float32(p.Y)))<<32)
}
func rgba(c uint32, alpha float32) [4]float32 {
	return [4]float32{float32(c&255) / 255, float32(c>>8&255) / 255, float32(c>>16&255) / 255, alpha}
}
func newWrite() uintptr {
	iid := guid{0xb859ee5a, 0xd838, 0x4b5b, [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
	var w uintptr
	if failed(call(writeDLL, "DWriteCreateFactory", 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&w)))) {
		return 0
	}
	return w
}
func newStroke(f uintptr) uintptr { return newStrokeStyle(f, false) }

// Round caps and joins; dashed strokes use reviewDashPattern (custom dashes,
// in stroke widths) so dashes scale with the annotation width.
func newStrokeStyle(f uintptr, dashed bool) uintptr {
	if dashed {
		return newDashStroke(f, reviewDashPattern)
	}
	return newDashStroke(f, [2]float32{})
}
func newDashStroke(f uintptr, pattern [2]float32) uintptr {
	p := struct {
		Start, End, Dash, Join uint32
		Miter                  float32
		DashStyle              uint32
		Offset                 float32
	}{2, 2, 2, 2, 10, 0, 0}
	var dashes, count uintptr
	pat := new([2]float32) // heap: stays put while Direct2D reads it
	*pat = pattern
	if pattern[0] > 0 {
		p.DashStyle = 5 // D2D1_DASH_STYLE_CUSTOM
		dashes, count = uintptr(unsafe.Pointer(&pat[0])), 2
	}
	var s uintptr
	if failed(com(f, 11, uintptr(unsafe.Pointer(&p)), dashes, count, uintptr(unsafe.Pointer(&s)))) {
		return 0
	}
	runtime.KeepAlive(pat)
	return s
}
func drawMarks(rt, df, wf, style uintptr, marks []mark, extra *mark, sx, sy, tx, ty float64, iw, ih int) {
	if rt == 0 || len(marks) == 0 && extra == nil {
		return
	}
	matrix := [6]float32{float32(sx), 0, 0, float32(sy), float32(tx), float32(ty)}
	identity := viewMatrix{1,0,0,1,0,0}
	// Compose mark-to-image scaling with the target rotation. Export targets
	// are unrotated here; the completed composite is turned just once.
	com(rt,31,ptr(&identity))
	x,y:=identity.at(tx,ty)
	matrix=[6]float32{float32(sx)*identity[0],float32(sx)*identity[1],float32(sy)*identity[2],float32(sy)*identity[3],float32(x),float32(y)}
	com(rt, 32, 0) // per-primitive antialiasing
	com(rt, 34, 2) // grayscale text AA works on alpha/export targets
	com(rt, 30, uintptr(unsafe.Pointer(&matrix)))
	defer com(rt, 30, uintptr(unsafe.Pointer(&identity)))
	clip := rectF{0, 0, float32(iw), float32(ih)}
	com(rt, 45, uintptr(unsafe.Pointer(&clip)), 0)
	defer com(rt, 46)
	c := rgba(0xffffff, 1)
	var brush uintptr
	if failed(com(rt, 8, uintptr(unsafe.Pointer(&c)), 0, uintptr(unsafe.Pointer(&brush)))) || brush == 0 {
		return
	}
	defer com(brush, 2)
	set := func(c uint32, a float32) { v := rgba(c, a); com(brush, 8, uintptr(unsafe.Pointer(&v))) }
	cur := style
	line := func(a, b reviewPoint, w float64) { com(rt, 15, packed(a), packed(b), brush, f32(w), cur) }
	var dashStyle uintptr
	defer func() {
		if dashStyle != 0 {
			com(dashStyle, 2)
		}
	}()
	// Freehand dashes share one style; lines and arrow shafts get a pattern
	// fitted to their length so they start and end with a dash. Falls back
	// to solid if a style cannot be created.
	var fitted uintptr
	bodyStyle := func(m mark) uintptr {
		if fitted != 0 {
			com(fitted, 2)
			fitted = 0
		}
		if !m.Dash || df == 0 {
			return style
		}
		if m.Kind == "line" || m.Kind == "arrow" {
			if fitted = newDashStroke(df, fitDash(shaftLength(m), m.Width)); fitted != 0 {
				return fitted
			}
		}
		if dashStyle == 0 {
			dashStyle = newStrokeStyle(df, true)
		}
		if dashStyle == 0 {
			return style
		}
		return dashStyle
	}
	defer func() {
		if fitted != 0 {
			com(fitted, 2)
		}
	}()
	ellipse := func(x, y, rx, ry float64, fill bool, w float64) {
		v := [4]float32{float32(x), float32(y), float32(rx), float32(ry)}
		if fill {
			com(rt, 21, uintptr(unsafe.Pointer(&v)), brush)
		} else {
			com(rt, 20, uintptr(unsafe.Pointer(&v)), brush, f32(w), style)
		}
	}
	drawText := func(s string, x, y, sz float64, color uint32, shadow, center bool, font string, weight uintptr) {
		if wf == 0 || s == "" {
			return
		}
		layout, lw, lh := newReviewLayout(wf, s, sz, font, weight)
		if layout == 0 {
			return
		}
		defer com(layout, 2)
		if center {
			var over [4]float32
			if !failed(com(layout, 61, uintptr(unsafe.Pointer(&over[0])))) {
				x -= (lw + float64(over[2]) - float64(over[0])) / 2
				y -= (lh + float64(over[3]) - float64(over[1])) / 2
			} else {
				x -= sz * .3
				y -= sz * .6
			}
		}
		if shadow {
			set(0, .65)
			off := math.Max(.5, sz*.035)
			com(rt, 28, packed(reviewPoint{x + off, y + off}), layout, brush, 0)
		}
		set(color, 1)
		com(rt, 28, packed(reviewPoint{x, y}), layout, brush, 0)
	}

	render := func(m mark) {
		if len(m.Points) == 0 {
			return
		}
		a, b := m.Points[0], m.Points[len(m.Points)-1]
		w := m.Width
		if m.eraseGhost {
			com(brush, 4, f32(.22))
		} else {
			com(brush, 4, f32(1))
		}
		set(m.Color, 1)
		body := bodyStyle(m)
		switch m.Kind {
		case "pen":
			if len(m.Points) == 1 {
				ellipse(a.X, a.Y, w/2, w/2, true, w)
			} else if m.Dash {
				if !smoothPath(rt, df, brush, body, m.Points, w) {
					cur = body
					for i := 1; i < len(m.Points); i++ {
						line(m.Points[i-1], m.Points[i], w)
					}
					cur = style
				}
			} else {
				if !filledInk(rt, df, brush, cachedInk(m)) && !smoothPath(rt, df, brush, style, m.Points, w) {
					for i := 1; i < len(m.Points); i++ {
						line(m.Points[i-1], m.Points[i], w)
					}
				}
			}
		case "line":
			cur = body
			line(a, b, w)
			cur = style
		case "arrow":
			// Dashed shaft; arrowheads always stay solid.
			cur = body
			if len(m.Points) == 3 {
				if !drawArrowCurve(rt, df, brush, body, m) {
					pts := arrowPath(m)
					for i := 1; i < len(pts); i++ {
						line(pts[i-1], pts[i], w)
					}
				}
			} else {
				line(a, b, w)
			}
			cur = style
			for _, g := range arrowTips(m) {
				if g.Radius > 0 {
					ellipse(g.Center.X, g.Center.Y, g.Radius, g.Radius, g.Fill, w)
					continue
				}
				if g.Fill {
					if fillArrowPolygon(rt, df, brush, g.Points) {
						continue
					}
				}
				for i := 1; i < len(g.Points); i++ {
					line(g.Points[i-1], g.Points[i], w)
				}
				if g.Closed {
					line(g.Points[len(g.Points)-1], g.Points[0], w)
				}
			}
		case "box":
			l, t, r, bot := bounds(a, b)
			v := rectF{float32(l), float32(t), float32(r), float32(bot)}
			com(rt, 16, uintptr(unsafe.Pointer(&v)), brush, f32(w), style)
		case "ellipse":
			l, t, r, bot := bounds(a, b)
			ellipse((l+r)/2, (t+bot)/2, (r-l)/2, (bot-t)/2, false, w)
		case "text":
			drawText(m.Text, a.X, a.Y, m.FontSize, m.Color, true, false, m.Font, 400)
		case "pin":
			sz := m.FontSize
			radius := pinRadius(m)
			edge := math.Max(sz*.065, math.Min(w*.7, sz*.13))
			bg, numColor, opacity := pinFillColor(m)
			set(0, .45)
			ellipse(a.X+sz*.035, a.Y+sz*.055, radius+edge*.6, radius+edge*.6, true, w)
			set(bg, opacity)
			ellipse(a.X, a.Y, radius, radius, true, w)
			set(m.Color, 1)
			ellipse(a.X, a.Y, radius, radius, false, edge)
			drawText(fmt.Sprint(m.Number), a.X, a.Y, pinNumberSize(m), numColor, false, true, "clean", 600)
			drawText(m.Text, a.X+sz, a.Y-sz*.60, sz, m.Color, true, false, m.Font, 400)
		}
	}
	for _, m := range marks {
		render(m)
	}
	if extra != nil {
		render(*extra)
	}
	runtime.KeepAlive(matrix)
	runtime.KeepAlive(clip)
}
func overlay(p *pixels, d rectF) {
	if !annotationsVisible() {
		return
	}
	doc := activeDoc()
	if doc == nil {
		return
	}
	if len(doc.Marks) == 0 && draft == nil && inlineEdit == 0 && !marqueeActive && !erasing {
		return
	}
	if uiWrite == 0 {
		uiWrite = newWrite()
	}
	if uiStroke == 0 {
		uiStroke = newStroke(factory)
	}
	drawMarks(target, factory, uiWrite, uiStroke, shownMarks(doc), draft, float64(d.R-d.L)/float64(p.origW), float64(d.B-d.T)/float64(p.origH), float64(d.L), float64(d.T), p.origW, p.origH)
	if !reviewMode {
		return
	}
	if len(selectedGroup) < 2 && selectedIndex >= 0 && selectedIndex < len(doc.Marks) && reviewTool == "pan" && inlineEdit == 0 {
		m := doc.Marks[selectedIndex]
		if draft != nil && movingIndex == selectedIndex {
			m = *draft
		}
		drawSelection(m, d, p)
	}
	drawMultiGPU(d, p)
	drawInlineGPU(d, p)
}

// Keep the existing keyboard/context-menu format chooser, but each new button
// calls the exact format directly, skipping the chooser.
func exportReview(copyToClipboard bool) {
	if copyToClipboard {
		exportReviewFormat(true, exportPNG)
		return
	}
	if currentPixels() == nil || reviewBusy || copyBusy {
		return
	}
	if format, ok := chooseExportFormat(); ok {
		exportReviewFormat(false, format)
	}
}
func exportReviewFormat(copyToClipboard bool, format reviewExport) {
	if currentPixels() == nil || reviewBusy || copyBusy {
		return
	}
	path := current
	turn:=viewTurn
	mw,mh:=turnedSize(3840,2160,turn)
	crop := appliedCrop()
	var marks []mark
	if d := doc(); d != nil && !req(current, false).overscan {
		marks = snapshot(d.Marks)
	}
	dest := ""
	if !copyToClipboard {
		dest = exportDialog(path, format)
		if dest == "" {
			return
		}
		if strings.EqualFold(filepath.Clean(dest), filepath.Clean(path)) {
			setCopyStatus("Choose a different filename to protect the original", true)
			return
		}
		a, e := os.Stat(path)
		b, f := os.Stat(dest)
		if e == nil && f == nil && os.SameFile(a, b) {
			setCopyStatus("Choose a different filename to protect the original", true)
			return
		}
	}
	fullReq, previewReq := req(path, true), req(path, false)
	p := cache[fullReq]
	if p == nil {
		if v := cache[req(path, false)]; v != nil && v.w == v.origW && v.h == v.origH {
			p = v
		}
	}
	reviewBusy = true
	setCopyStatus("Rendering annotated image…", false)
	h := hwnd
	go func() {
		if !crop.Empty() {
			if p == nil || p.w != p.origW || p.h != p.origH { p = decode(fullReq, 0) }
		} else if format == exportJPEG4K {
			// Decode directly to exact bounded size using WIC Fant resampling.
			// Only reuse cached images when their dimensions match the requested export.
			if p == nil || p.w > mw || p.h > mh {
				p = decodeSized(previewReq, 0, mw, mh)
			}
		} else if p == nil {
			p = decode(fullReq, 0)
		}
		out := p
		if len(marks) > 0 { out = composite(p, marks) }
		if !crop.Empty() { out = cropExportPixels(out,crop,format == exportJPEG4K && turn==0) }
		out=turnRaster(out,turn)
		if turn!=0 && !crop.Empty() && format==exportJPEG4K && out!=nil {
			out=cropExportPixels(out,image.Rect(0,0,out.w,out.h),true)
		}
		if out!=nil && out==p && !copyToClipboard {v:=*p;v.data=slices.Clone(p.data);out=&v}
		r := result{review: true, reviewStatus: "Could not render review"}
		if out != nil {
			if copyToClipboard {
				r.clipboard = clipboardDIB(out)
				r.reviewStatus = "Could not copy annotated image"
			} else {
				if e := writeReview(dest, out, format); e != nil {
					r.reviewStatus = "Export failed: " + e.Error()
				} else {
					r.reviewStatus = fmt.Sprintf("Exported: %s (%d x %d)", filepath.Base(dest), out.w, out.h)
				}
			}
		}
		results <- r
		call(user, "PostMessageW", h, doneMsg, 0, 0)
	}()
}
func chooseExportFormat() (reviewExport, bool) {
	menu := call(user, "CreatePopupMenu")
	if menu == 0 {
		return exportPNG, false
	}
	defer call(user, "DestroyMenu", menu)
	for i, label := range []string{"PNG — Original resolution", "JPG — Original resolution", "JPG — Max 3840 x 2160"} {
		call(user, "AppendMenuW", menu, 0, uintptr(i+1), u(label))
	}
	var pt point
	call(user, "GetCursorPos", ptr(&pt))
	choice := call(user, "TrackPopupMenu", menu, 0x100|0x80|2, n(int(pt.X)), n(int(pt.Y)), 0, hwnd, 0)
	return reviewExport(choice - 1), choice >= 1 && choice <= 3
}
func exportDialog(path string, format reviewExport) string {
	suffix := "_review"
	if format == exportJPEG4K {
		suffix += "_4k"
	}
	name := strings.TrimSuffix(path, filepath.Ext(path)) + suffix + format.ext()
	buf := make([]uint16, 32768)
	copy(buf, utf16.Encode([]rune(name)))
	filterStr := "PNG image\x00*.png\x00\x00"
	if format != exportPNG {
		filterStr = "JPEG image\x00*.jpg;*.jpeg\x00\x00"
	}
	filter := utf16.Encode([]rune(filterStr))
	f := openFileName{Owner: hwnd, Filter: ptr(&filter[0]), FilterIndex: 1, File: ptr(&buf[0]), MaxFile: uint32(len(buf)), DefExt: u(format.ext()[1:]), Title: u("Export annotated image"), Flags: 0x80000 | 0x800 | 4 | 2 | 0x8000 | ofnDontAddToRecent}
	f.Size = uint32(unsafe.Sizeof(f))
	if call(dlg, "GetSaveFileNameW", ptr(&f)) == 0 {
		return ""
	}
	runtime.KeepAlive(filter)
	dest := syscall.UTF16ToString(buf)
	ext := strings.ToLower(filepath.Ext(dest))
	if ext != format.ext() && !(format != exportPNG && ext == ".jpeg") {
		setCopyStatus("Use the selected export format's file extension", true)
		return ""
	}
	return dest
}
func writeReview(path string, p *pixels, format reviewExport) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".review-export-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	e = encodeReview(f, p.data, p.w, p.h, format)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(tmp, path)
}

// Render in tiles, using a separate WIC/D2D software target on a worker OS thread.
// Tiling supports originals larger than a single GPU texture and bounds temporary RAM.
func composite(p *pixels, marks []mark) *pixels {
	if p == nil || p.w <= 0 || p.h <= 0 || p.origW <= 0 || p.origH <= 0 {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if failed(call(ole, "CoInitializeEx", 0, 0)) {
		return nil
	}
	defer call(ole, "CoUninitialize")
	cls := guid{0xcacaf262, 0x9370, 0x4615, [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
	wiid := guid{0xec5ec8a9, 0xc395, 0x4314, [8]byte{0x9c, 0x77, 0x54, 0xd7, 0xa9, 0x35, 0xff, 0x70}}
	diid := guid{0x06152247, 0x6f50, 0x465a, [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
	fmtID := guid{0x6fddc324, 0x4e03, 0x4bfe, [8]byte{0xb1, 0x85, 0x3d, 0x77, 0x76, 0x8d, 0xc9, 0x10}}
	var wf, df uintptr
	if failed(call(ole, "CoCreateInstance", uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&wiid)), uintptr(unsafe.Pointer(&wf)))) || wf == 0 {
		return nil
	}
	defer com(wf, 2)
	if failed(call(d2d, "D2D1CreateFactory", 0, uintptr(unsafe.Pointer(&diid)), 0, uintptr(unsafe.Pointer(&df)))) || df == 0 {
		return nil
	}
	defer com(df, 2)
	dw := newWrite()
	if dw != 0 {
		defer com(dw, 2)
	}
	style := newStroke(df)
	if style != 0 {
		defer com(style, 2)
	}
	for _, m := range marks {
		if (m.Kind == "text" || m.Kind == "pin") && dw == 0 {
			return nil
		}
	}
	out := &pixels{w: p.w, h: p.h, origW: p.origW, origH: p.origH, data: make([]byte, len(p.data)), fileSize: p.fileSize, info: p.info}
	const tile = 2048
	for y := 0; y < p.h; y += tile {
		for x := 0; x < p.w; x += tile {
			tw, th := min(tile, p.w-x), min(tile, p.h-y)
			if !renderReviewTile(p, out, x, y, tw, th, marks, wf, df, dw, style, &fmtID) {
				return nil
			}
		}
	}
	return out
}
func renderReviewTile(p, out *pixels, x, y, w, h int, marks []mark, wf, df, dw, style uintptr, fmtID *guid) bool {
	var wb, rt, bm uintptr
	if failed(com(wf, 17, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(fmtID)), 2, uintptr(unsafe.Pointer(&wb)))) || wb == 0 {
		return false
	}
	defer com(wb, 2)
	rp := renderProps{Kind: 1, Format: 87, Alpha: 1, DpiX: 96, DpiY: 96}
	if failed(com(df, 13, wb, uintptr(unsafe.Pointer(&rp)), uintptr(unsafe.Pointer(&rt)))) || rt == 0 {
		return false
	}
	defer com(rt, 2)
	bp := bitmapProps{Format: 87, Alpha: 1, DpiX: 96, DpiY: 96}
	off := (y*p.w + x) * 4
	// Copy tile rows into contiguous storage; source bitmap can't read past the last image row.
	src := make([]byte, w*h*4)
	for row := 0; row < h; row++ {
		copy(src[row*w*4:(row+1)*w*4], p.data[off+row*p.w*4:off+row*p.w*4+w*4])
	}
	if failed(com(rt, 4, sizeArg(w, h), uintptr(unsafe.Pointer(&src[0])), uintptr(w*4), uintptr(unsafe.Pointer(&bp)), uintptr(unsafe.Pointer(&bm)))) || bm == 0 {
		return false
	}
	defer com(bm, 2)
	com(rt, 48)
	clear := [4]float32{}
	com(rt, 47, uintptr(unsafe.Pointer(&clear)))
	r := rectF{0, 0, float32(w), float32(h)}
	com(rt, 26, bm, uintptr(unsafe.Pointer(&r)), f32(1), 0, 0)
	drawMarks(rt, df, dw, style, marks, nil, float64(p.w)/float64(p.origW), float64(p.h)/float64(p.origH), -float64(x), -float64(y), p.origW, p.origH)
	if failed(com(rt, 49, 0, 0)) {
		return false
	}
	if failed(com(wb, 7, 0, uintptr(w*4), uintptr(len(src)), uintptr(unsafe.Pointer(&src[0])))) {
		return false
	}
	for row := 0; row < h; row++ {
		copy(out.data[off+row*p.w*4:off+row*p.w*4+w*4], src[row*w*4:(row+1)*w*4])
	}
	runtime.KeepAlive(src)
	return true
}

// Rare GDI fallback, used only if the accelerated target cannot present.
func overlayCPU(dc uintptr, p *pixels, r rectF) {
	d := activeDoc()
	if d == nil {
		return
	}
	if overlayGDIPlus(dc, p, r, d) {
		return
	}
	state := call(gdi, "SaveDC", dc)
	if state != 0 {
		defer call(gdi, "RestoreDC", dc, state)
	}
	call(gdi, "IntersectClipRect", dc, n(int(r.L)), n(int(r.T)), n(int(r.R)), n(int(r.B)))
	s := scale(p)
	conv := func(p reviewPoint) point { return point{int32(float64(r.L) + p.X*s), int32(float64(r.T) + p.Y*s)} }
	render := func(m mark) {
		if len(m.Points) == 0 {
			return
		}
		a, b := m.Points[0], m.Points[len(m.Points)-1]
		pen := call(gdi, "CreatePen", 0, n(max(1, int(m.Width*s+.5))), uintptr(m.Color))
		old := call(gdi, "SelectObject", dc, pen)
		defer call(gdi, "DeleteObject", pen)
		defer call(gdi, "SelectObject", dc, old)
		br := call(gdi, "SelectObject", dc, call(gdi, "GetStockObject", 5))
		defer call(gdi, "SelectObject", dc, br)
		line := func(a, b reviewPoint) {
			a1, b1 := conv(a), conv(b)
			call(gdi, "MoveToEx", dc, n(int(a1.X)), n(int(a1.Y)), 0)
			call(gdi, "LineTo", dc, n(int(b1.X)), n(int(b1.Y)))
		}
		switch m.Kind {
		case "pen":
			if len(m.Points) == 1 {
				line(a, reviewPoint{a.X + 1/s, a.Y})
			}
			for i := 1; i < len(m.Points); i++ {
				line(m.Points[i-1], m.Points[i])
			}
		case "line":
			line(a, b)
		case "arrow":
			pts := arrowPath(m)
			for i := 1; i < len(pts); i++ {
				line(pts[i-1], pts[i])
			}
			for _, g := range arrowTips(m) {
				if g.Radius > 0 {
					q, z := conv(reviewPoint{g.Center.X - g.Radius, g.Center.Y - g.Radius}), conv(reviewPoint{g.Center.X + g.Radius, g.Center.Y + g.Radius})
					if g.Fill {
						brush := call(gdi, "CreateSolidBrush", uintptr(m.Color))
						old := call(gdi, "SelectObject", dc, brush)
						call(gdi, "Ellipse", dc, n(int(q.X)), n(int(q.Y)), n(int(z.X)), n(int(z.Y)))
						call(gdi, "SelectObject", dc, old)
						call(gdi, "DeleteObject", brush)
					} else {
						call(gdi, "Ellipse", dc, n(int(q.X)), n(int(q.Y)), n(int(z.X)), n(int(z.Y)))
					}
					continue
				}
				if g.Fill {
					ps := make([]point, len(g.Points))
					for i, p := range g.Points {
						ps[i] = conv(p)
					}
					brush := call(gdi, "CreateSolidBrush", uintptr(m.Color))
					old := call(gdi, "SelectObject", dc, brush)
					call(gdi, "Polygon", dc, ptr(&ps[0]), uintptr(len(ps)))
					call(gdi, "SelectObject", dc, old)
					call(gdi, "DeleteObject", brush)
					continue
				}
				for i := 1; i < len(g.Points); i++ {
					line(g.Points[i-1], g.Points[i])
				}
				if g.Closed {
					line(g.Points[len(g.Points)-1], g.Points[0])
				}
			}
		case "box", "ellipse":
			l, t, rr, bt := bounds(a, b)
			a, b := conv(reviewPoint{l, t}), conv(reviewPoint{rr, bt})
			fn := "Rectangle"
			if m.Kind == "ellipse" {
				fn = "Ellipse"
			}
			call(gdi, fn, dc, n(int(a.X)), n(int(a.Y)), n(int(b.X)), n(int(b.Y)))
		case "text", "pin":
			sz := max(1, int(m.FontSize*s))
			f := call(gdi, "CreateFontW", n(-sz), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, u(fontFamily(m.Font)))
			defer call(gdi, "DeleteObject", f)
			of := call(gdi, "SelectObject", dc, f)
			defer call(gdi, "SelectObject", dc, of)
			pt := conv(a)
			label := m.Text
			if m.Kind == "pin" {
				label = fmt.Sprintf("%d. %s", m.Number, label)
			}
			call(gdi, "SetBkMode", dc, 1)
			call(gdi, "SetTextColor", dc, uintptr(m.Color))
			rc := R(int(pt.X), int(pt.Y), max(1, cw-int(pt.X)), max(1, ch-int(pt.Y)))
			call(user, "DrawTextW", dc, u(label), n(-1), ptr(&rc), 0x800)
		}
	}
	for _, m := range shownMarks(d) {
		render(m)
	}
	if draft != nil {
		render(*draft)
	}
}

// One antialiased cubic path per freehand stroke, shared by viewport and export.
func smoothPath(rt, df, brush, style uintptr, points []reviewPoint, w float64) bool {
	if df == 0 || len(points) < 2 {
		return false
	}
	var path, sink uintptr
	if failed(com(df, 10, uintptr(unsafe.Pointer(&path)))) || path == 0 {
		return false
	}
	defer com(path, 2)
	if failed(com(path, 17, uintptr(unsafe.Pointer(&sink)))) || sink == 0 {
		return false
	}
	defer com(sink, 2)
	com(sink, 5, packed(points[0]), 1)
	segs := smoothSegments(points)
	type bezier struct{ X1, Y1, X2, Y2, X3, Y3 float32 }
	b := make([]bezier, len(segs))
	for i, s := range segs {
		b[i] = bezier{float32(s.C1.X), float32(s.C1.Y), float32(s.C2.X), float32(s.C2.Y), float32(s.End.X), float32(s.End.Y)}
	}
	com(sink, 7, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	com(sink, 8, 0)
	if failed(com(sink, 9)) {
		return false
	}
	com(rt, 22, path, brush, f32(w), style)
	runtime.KeepAlive(b)
	return true
}
func drawSelection(m mark, r rectF, p *pixels) {
	if len(m.Points) == 0 {
		return
	}
	sx, sy := float64(r.R-r.L)/float64(p.origW), float64(r.B-r.T)/float64(p.origH)
	conv := func(a reviewPoint) reviewPoint { return reviewPoint{float64(r.L) + a.X*sx, float64(r.T) + a.Y*sy} }
	color := rgba(0xe6c724, 1)
	var brush uintptr
	if failed(com(target, 8, uintptr(unsafe.Pointer(&color)), 0, uintptr(unsafe.Pointer(&brush)))) || brush == 0 {
		return
	}
	defer com(brush, 2)
	set := func(c uint32) { v := rgba(c, 1); com(brush, 8, uintptr(unsafe.Pointer(&v))) }
	l, t, rr, bb := markBounds(m)
	a, b := conv(reviewPoint{l, t}), conv(reviewPoint{rr, bb})
	pad := 0.0
	if m.Kind != "line" && m.Kind != "arrow" {
		v := rectF{float32(a.X - pad), float32(a.Y - pad), float32(b.X + pad), float32(b.Y + pad)}
		com(target, 16, uintptr(unsafe.Pointer(&v)), brush, f32(1.25), 0)
	}
	{
		pts := cornerPoints(m)
		if m.Kind == "line" || m.Kind == "arrow" {
			pts = arrowHandles(m)
		}
		for i, pt := range pts {
			q := conv(pt)
			sz := float64(S(3))
			if m.Kind == "arrow" && i == 1 {
				sz = float64(S(3))
				v := [4]float32{float32(q.X), float32(q.Y), float32(sz), float32(sz)}
				set(0x202020)
				com(target, 21, ptr(&v[0]), brush)
				set(0xe6c724)
				com(target, 20, ptr(&v[0]), brush, f32(1.5), 0)
				continue
			}
			v := rectF{float32(q.X - sz), float32(q.Y - sz), float32(q.X + sz), float32(q.Y + sz)}
			set(0x202020)
			com(target, 17, uintptr(unsafe.Pointer(&v)), brush)
			set(0xe6c724)
			com(target, 16, uintptr(unsafe.Pointer(&v)), brush, f32(1.5), 0)
		}
	}
}

func filledInk(rt, df, brush uintptr, p []reviewPoint) bool {
	if len(p) < 3 || df == 0 {
		return false
	}
	var path, sink uintptr
	if failed(com(df, 10, uintptr(unsafe.Pointer(&path)))) || path == 0 {
		return false
	}
	defer com(path, 2)
	if failed(com(path, 17, uintptr(unsafe.Pointer(&sink)))) || sink == 0 {
		return false
	}
	defer com(sink, 2)
	com(sink, 3, 1) // winding fill
	first, segs := inkCurves(p)
	com(sink, 5, packed(first), 0)
	a := make([][6]float32, len(segs))
	for i, q := range segs {
		a[i] = [6]float32{float32(q.C1.X), float32(q.C1.Y), float32(q.C2.X), float32(q.C2.Y), float32(q.End.X), float32(q.End.Y)}
	}
	com(sink, 7, uintptr(unsafe.Pointer(&a[0])), uintptr(len(a)))
	com(sink, 8, 1)
	if failed(com(sink, 9)) {
		return false
	}
	com(rt, 23, path, brush, 0)
	runtime.KeepAlive(a)
	return true
}

func eraseAt(pt point) {
	if !erasing {
		return
	}
	a, ok := screenToMark(pt, true)
	if !ok {
		return
	}
	if !eraseStarted {
		eraseLast = a
		eraseStarted = true
	}
	tol := float64(S(7)) / scale(currentPixels())
	out := make([]mark, 0, len(erasePreview))
	changed := false
	for _, m := range erasePreview {
		if m.eraseGhost || !sweepHits(m, eraseLast, a, tol) {
			out = append(out, m)
			continue
		}
		changed = true
		if eraseSegments && m.Kind == "pen" {
			for _, q := range cutPen(m, eraseLast, a, tol) {
				prepareInk(&q)
				out = append(out, q)
			}
		} else {
			m.eraseGhost = true
			out = append(out, m)
		}
	}
	eraseLast = a
	if changed {
		erasePreview = out
		call(user, "InvalidateRect", canvas, 0, 0)
	}
}
func finishErase(commit bool) {
	if !erasing {
		return
	}
	erasing = false
	if d := activeDoc(); d != nil && commit {
		out := make([]mark, 0, len(erasePreview))
		for _, m := range erasePreview {
			if !m.eraseGhost {
				out = append(out, m)
			}
		}
		if !sameMarks(eraseBase, out) {
			d.change(out)
		}
	}
	eraseBase = nil
	erasePreview = nil
	eraseStarted = false
	call(user, "ReleaseCapture")
	redraw()
}
