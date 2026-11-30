//go:build windows

package main

import "unsafe"

// Compose complete control surfaces offscreen, then publish in one blit.
// Only small UI bands/panels are buffered, not the Direct2D image canvas.
func bufferedPaint(dc uintptr, r rect, draw func(uintptr)) {
	if dc == 0 || r.w() <= 0 || r.h() <= 0 {
		return
	}
	mem := call(gdi, "CreateCompatibleDC", dc)
	if mem != 0 {
		bm := call(gdi, "CreateCompatibleBitmap", dc, n(r.w()), n(r.h()))
		if bm != 0 {
			old := call(gdi, "SelectObject", mem, bm)
			if old != 0 && old != ^uintptr(0) {
				draw(mem)
				ok := call(gdi, "BitBlt", dc, n(int(r.L)), n(int(r.T)), n(r.w()), n(r.h()), mem, 0, 0, 0x00cc0020)
				call(gdi, "SelectObject", mem, old)
				call(gdi, "DeleteObject", bm)
				call(gdi, "DeleteDC", mem)
				if ok != 0 {
					return
				}
			} else {
				call(gdi, "DeleteObject", bm)
				call(gdi, "DeleteDC", mem)
			}
		} else {
			call(gdi, "DeleteDC", mem)
		}
	}
	// Resource-allocation failure: still render controls, preserving coordinates.
	saved := call(gdi, "SaveDC", dc)
	if saved != 0 {
		call(gdi, "SetViewportOrgEx", dc, n(int(r.L)), n(int(r.T)), 0)
		draw(dc)
		call(gdi, "RestoreDC", dc, saved)
	}
}

var topHits, bottomHits []hit

func overlaps(a, b rect) bool {
	r := intersect(a, b)
	return r.w() > 0 && r.h() > 0
}
func topBand() rect    { return R(0, 0, width, chromeTopHeight()) }
func bottomBand() rect { return R(0, height-chromeBottomHeight(), width, chromeBottomHeight()) }

func paintChrome(dc uintptr, dirty rect) {
	if fullscreen || width <= 0 || height <= 0 {
		buttons, topHits, bottomHits = nil, nil, nil
		return
	}
	if reviewMode {
		// Only the dock background is painted directly; never clear the buffered chrome.
		top, bottom := chromeTopHeight(), height-chromeBottomHeight()
		for _, r := range []rect{R(0, top, S(48), max(0, bottom-top)), R(width-S(184), top, S(184), max(0, bottom-top)), R(S(48), top, max(0, width-S(48)-S(184)), S(42))} {
			if overlaps(r, dirty) {
				fill(dc, intersect(r, dirty), bg)
			}
		}
	}
	if r := topBand(); overlaps(r, dirty) {
		bufferedPaint(dc, r, func(mem uintptr) {
			buttons = nil
			chromeTop(mem)
			topHits = buttons
		})
	}
	if r := bottomBand(); overlaps(r, dirty) {
		bufferedPaint(dc, r, func(mem uintptr) {
			buttons = nil
			chromeBottom(mem)
			for i := range buttons {
				buttons[i].r.T += r.T
				buttons[i].r.B += r.T
			}
			bottomHits = buttons
		})
	}
	buttons = append(append([]hit(nil), topHits...), bottomHits...)
}
func invalidateArea(h uintptr, r rect) {
	if h != 0 && r.w() > 0 && r.h() > 0 {
		call(user, "InvalidateRect", h, ptr(&r), 0)
	}
}
func invalidateChrome() {
	if !fullscreen {
		invalidateArea(hwnd, topBand())
		invalidateArea(hwnd, bottomBand())
	}
}
func invalidateHoverTip() {
	if !fullscreen && copyStatus == "" {
		invalidateArea(hwnd, bottomBand())
	}
}
func setChromeHover(a string) {
	if a == hover {
		return
	}
	old := hover
	hover = a
	for _, b := range buttons {
		if b.action == old || b.action == a {
			invalidateArea(hwnd, b.r)
		}
	}
	invalidateHoverTip()
}
func setPanelHover(h uintptr, a, tip string) {
	if a == "" {
		h = 0
		tip = ""
	}
	if h == hoveredPanel && a == panelHover && tip == panelTip {
		return
	}
	oldH, oldTip := hoveredPanel, panelTip
	hoveredPanel, panelHover, panelTip = h, a, tip
	if oldH != 0 && panelVisible[oldH] {
		call(user, "InvalidateRect", oldH, 0, 0)
	}
	if h != 0 && h != oldH && panelVisible[h] {
		call(user, "InvalidateRect", h, 0, 0)
	}
	if oldTip != tip {
		invalidateHoverTip()
	}
}

// Request WM_MOUSELEAVE once per entry instead of restarting it at each move.
var mouseTracking = map[uintptr]bool{}

type trackMouse struct {
	Size, Flags uint32
	Wnd         uintptr
	Time        uint32
}

func trackMouseLeave(h uintptr) {
	if mouseTracking[h] {
		return
	}
	t := trackMouse{Flags: 2, Wnd: h}
	t.Size = uint32(unsafe.Sizeof(t))
	if call(user, "TrackMouseEvent", ptr(&t)) != 0 {
		mouseTracking[h] = true
	}
}
func cancelMouseLeave(h uintptr) {
	if !mouseTracking[h] {
		return
	}
	t := trackMouse{Flags: 0x80000002, Wnd: h}
	t.Size = uint32(unsafe.Sizeof(t))
	call(user, "TrackMouseEvent", ptr(&t))
	delete(mouseTracking, h)
}
