package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const windowStateTimer = 3

var windowStatePath string
var latestWindowState, persistedWindowState windowState
var windowStateReady, windowRestoring bool

type monitorInfoEx struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
	Device        [32]uint16
}

func getWindowMonitor(mon uintptr) (monitorInfoEx, bool) {
	mi := monitorInfoEx{Size: uint32(unsafe.Sizeof(monitorInfoEx{}))}
	ok := mon != 0 && call(user, "GetMonitorInfoW", mon, ptr(&mi)) != 0
	return mi, ok
}
func monitorName(mi monitorInfoEx) string { return syscall.UTF16ToString(mi.Device[:]) }
func findStateMonitor(s windowState) (uintptr, monitorInfoEx, bool) {
	var chosen, primary uintptr
	var target, primaryInfo monitorInfoEx
	cb := syscall.NewCallback(func(mon, dc, r, data uintptr) uintptr {
		if mi, ok := getWindowMonitor(mon); ok {
			if mi.Flags&1 != 0 {
				primary, primaryInfo = mon, mi
			}
			if strings.EqualFold(monitorName(mi), s.Monitor) {
				chosen, target = mon, mi
			}
		}
		return 1
	})
	call(user, "EnumDisplayMonitors", 0, 0, cb, 0)
	if chosen != 0 {
		return chosen, target, true
	}
	return primary, primaryInfo, false
}
func monitorStateDPI(mon uintptr) int {
	var x, y uint32
	proc := syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
	if proc.Find() == nil {
		hr, _, _ := proc.Call(mon, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
		if !failed(hr) && x >= 48 && x <= 960 {
			return int(x)
		}
	}
	d := int(call(user, "GetDpiForSystem"))
	if d < 48 || d > 960 {
		return 96
	}
	return d
}
func captureWindowState(h uintptr) {
	if h == 0 || !windowStateReady || windowRestoring || fullscreen || call(user, "IsIconic", h) != 0 {
		return
	}
	mon := call(user, "MonitorFromWindow", h, 2)
	mi, ok := getWindowMonitor(mon)
	if !ok {
		return
	}
	var r rect
	maximized := call(user, "IsZoomed", h) != 0
	if maximized {
		p := windowPlacement{Len: uint32(unsafe.Sizeof(windowPlacement{}))}
		if call(user, "GetWindowPlacement", h, ptr(&p)) == 0 {
			return
		}
		// WINDOWPLACEMENT uses workspace coordinates for our ordinary top-level window.
		r = p.Normal
		dx, dy := mi.Work.L-mi.Monitor.L, mi.Work.T-mi.Monitor.T
		r.L += dx
		r.R += dx
		r.T += dy
		r.B += dy
	} else if call(user, "GetWindowRect", h, ptr(&r)) == 0 {
		return
	}
	d := int(call(user, "GetDpiForWindow", h))
	if d < 48 || d > 960 {
		d = monitorStateDPI(mon)
	}
	s := windowState{Version: 1, Monitor: monitorName(mi), WorkX: int(mi.Work.L), WorkY: int(mi.Work.T), WorkWidth: mi.Work.w(), WorkHeight: mi.Work.h(), X: int(r.L - mi.Work.L), Y: int(r.T - mi.Work.T), Width: r.w(), Height: r.h(), DPI: d, Maximized: maximized, WheelNavigate: wheelNavigate}
	if s.valid() {
		latestWindowState = s
	}
}
func queueWindowState(h uintptr) {
	if !windowStateReady || windowRestoring || fullscreen || windowStatePath == "" {
		return
	}
	captureWindowState(h)
	if latestWindowState.valid() && latestWindowState != persistedWindowState {
		// Reset the same timer; no file writes on each move/resize message.
		call(user, "SetTimer", h, windowStateTimer, 650, 0)
	}
}
func flushWindowState(h uintptr) {
	call(user, "KillTimer", h, windowStateTimer)
	captureWindowState(h)
	if latestWindowState.valid() && latestWindowState != persistedWindowState && writeWindowState(windowStatePath, latestWindowState) {
		persistedWindowState = latestWindowState
	}
}
func restoreInitialWindow(h uintptr) int {
	if exe, e := os.Executable(); e == nil {
		windowStatePath = filepath.Join(filepath.Dir(exe), "PhotoLiteFast.window.json")
	}
	saved := loadWindowState(windowStatePath)
	if !saved.valid() {
		return 5
	}
	wheelNavigate = saved.WheelNavigate
	mon, mi, same := findStateMonitor(saved)
	if mon == 0 || mi.Work.w() <= 0 || mi.Work.h() <= 0 {
		return 5
	}
	r := restoreStateRect(saved, stateRect{int(mi.Work.L), int(mi.Work.T), mi.Work.w(), mi.Work.h()}, monitorStateDPI(mon), same)
	windowRestoring = true
	ok := call(user, "SetWindowPos", h, 0, n(r.X), n(r.Y), n(r.W), n(r.H), 0x4|0x10) != 0
	windowRestoring = false
	if !ok {
		return 5
	}
	persistedWindowState = saved
	latestWindowState = saved
	if saved.Maximized {
		return 3
	}
	return 5
}
