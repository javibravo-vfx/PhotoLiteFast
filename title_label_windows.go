//go:build windows

package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

// A tiny, owned, click-through layered label. The native caption, including
// its real text "Photo Lite Fast", icon, buttons, and activation state,
// remains entirely Windows-owned. No timer, extra process or worker.
const titleLabelMsg = 0x8002

var titleLabelPending, titleLabelVisible bool
var titleLabelWindow uintptr
var titleLabelDWM = syscall.NewLazyDLL("dwmapi.dll")
var titleLabelProc = syscall.NewCallback(func(h, m, w, l uintptr) uintptr {
	if m == 0x84 {
		return ^uintptr(0)
	} // HTTRANSPARENT
	if m == 0x21 {
		return 3
	} // MA_NOACTIVATE
	return call(user, "DefWindowProcW", h, m, w, l)
})
var titleLabelCache struct {
	r      rect
	d      int
	active bool
	name   string
}

func requestTitleLabel() {
	if hwnd == 0 || titleLabelPending || shutting {
		return
	}
	if call(user, "PostMessageW", hwnd, titleLabelMsg, 0, 0) != 0 {
		titleLabelPending = true
	}
}
func hideTitleLabel() {
	if titleLabelWindow != 0 && titleLabelVisible {
		call(user, "ShowWindow", titleLabelWindow, 0)
	}
	titleLabelVisible = false
}
func destroyTitleLabel() {
	if titleLabelWindow != 0 {
		call(user, "DestroyWindow", titleLabelWindow)
		titleLabelWindow = 0
	}
	titleLabelVisible = false
}
func createTitleLabel() uintptr {
	const name = "PLFIntegratedTitleLabel"
	wc := wndClass{Proc: titleLabelProc, Instance: instance, ClassName: u(name)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if call(user, "RegisterClassExW", ptr(&wc)) == 0 {
		return 0
	}
	return call(user, "CreateWindowExW", 0x080800a0, u(name), u(""), 0x80000000, 0, 0, 0, 0, hwnd, 0, instance, 0)
}
func labelAttr(attr uintptr, r *rect) bool {
	return int32(call(titleLabelDWM, "DwmGetWindowAttribute", hwnd, attr, ptr(r), 16)) >= 0
}
func labelScale(v, d int) int { return (v*d + 48) / 96 }
func labelGeometry() (rect, int, bool) {
	var wr, vis, buttons rect
	if call(user, "GetWindowRect", hwnd, ptr(&wr)) == 0 {
		return rect{}, 96, false
	}
	d := dpi
	if p := user.NewProc("GetDpiForWindow"); p.Find() == nil {
		if v, _, _ := p.Call(hwnd); v != 0 {
			d = int(v)
		}
	}
	if d <= 0 {
		d = 96
	}
	vis = wr
	if !labelAttr(9, &vis) || vis.w() <= 0 {
		vis = wr
	}
	var client point
	if call(user, "ClientToScreen", hwnd, ptr(&client)) == 0 {
		return rect{}, d, false
	}
	hh := int(client.Y - vis.T)
	if hh < labelScale(15, d) || hh > labelScale(55, d) {
		return rect{}, d, false
	}
	center := (int(vis.L) + int(vis.R)) / 2
	// Leave room for both the native application label and caption buttons.
	left := int(vis.L) + labelScale(160, d)
	right := int(vis.R) - labelScale(150, d)
	if labelAttr(5, &buttons) && buttons.w() > 0 && buttons.L > 0 && int(buttons.R) <= wr.w()+labelScale(12, d) {
		right = int(wr.L+buttons.L) - labelScale(8, d)
	}
	half := min(center-left, right-center)
	if half < labelScale(20, d) {
		return rect{}, d, false
	}
	return R(center-half, int(vis.T), half*2, hh), d, true
}
func labelFont(d int) uintptr {
	var metrics [126]uint32
	metrics[0] = 504
	if p := user.NewProc("SystemParametersInfoForDpi"); p.Find() == nil {
		if ok, _, _ := p.Call(0x29, 504, ptr(&metrics), 0, uintptr(d)); ok != 0 {
			lf := (*[92]byte)(unsafe.Pointer(&metrics[6]))
			lf[26] = 4 // grayscale antialiasing
			if f := call(gdi, "CreateFontIndirectW", ptr(&metrics[6])); f != 0 {
				return f
			}
		}
	}
	return call(gdi, "CreateFontW", n(-labelScale(12, d)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0, u("Segoe UI"))
}

type titleLabelDIB struct {
	Size                   uint32
	W, H                   int32
	Planes, Bits           uint16
	Compression, ImageSize uint32
	XP, YP                 int32
	Used, Important        uint32
}
type titleLabelBlend struct{ Op, Flags, Alpha, Format byte }

func paintTitleLabel(h uintptr, r rect, d int, name string, active bool) bool {
	w, hh := r.w(), r.h()
	if w <= 0 || hh <= 0 || w > 20000 || hh > 200 {
		return false
	}
	dc := call(user, "GetDC", 0)
	if dc == 0 {
		return false
	}
	defer call(user, "ReleaseDC", 0, dc)
	mem := call(gdi, "CreateCompatibleDC", dc)
	if mem == 0 {
		return false
	}
	defer call(gdi, "DeleteDC", mem)
	bi := titleLabelDIB{Size: 40, W: int32(w), H: -int32(hh), Planes: 1, Bits: 32}
	var bits uintptr
	bm := call(gdi, "CreateDIBSection", dc, ptr(&bi), 0, ptr(&bits), 0, 0)
	if bm == 0 || bits == 0 {
		if bm != 0 {
			call(gdi, "DeleteObject", bm)
		}
		return false
	}
	defer call(gdi, "DeleteObject", bm)
	old := call(gdi, "SelectObject", mem, bm)
	if old == 0 || old == ^uintptr(0) {
		return false
	}
	defer call(gdi, "SelectObject", mem, old)
	pixels := unsafe.Slice((*uint32)(unsafe.Pointer(bits)), w*hh)
	clear(pixels)
	ft := labelFont(d)
	if ft == 0 {
		return false
	}
	defer call(gdi, "DeleteObject", ft)
	prev := call(gdi, "SelectObject", mem, ft)
	if prev == 0 || prev == ^uintptr(0) {
		return false
	}
	defer call(gdi, "SelectObject", mem, prev)
	call(gdi, "SetTextColor", mem, 0xffffff)
	call(gdi, "SetBkMode", mem, 1)
	tr := R(0, 0, w, hh)
	call(user, "DrawTextW", mem, u(name), n(-1), ptr(&tr), 0x1|0x4|0x20|0x800|0x8000)
	call(gdi, "GdiFlush")
	col := uint32(235)
	if !active {
		col = 155
	}
	nonempty := false
	for i, v := range pixels {
		a := ((v & 255) + ((v >> 8) & 255) + ((v >> 16) & 255)) / 3
		if a != 0 {
			nonempty = true
		}
		c := (a*col + 127) / 255
		pixels[i] = (a << 24) | (c << 16) | (c << 8) | c
	}
	if !nonempty {
		return false
	}
	dst := point{r.L, r.T}
	size := point{int32(w), int32(hh)}
	src := point{}
	bf := titleLabelBlend{Alpha: 255, Format: 1}
	return call(user, "UpdateLayeredWindow", h, dc, ptr(&dst), ptr(&size), mem, ptr(&src), 0, ptr(&bf), 2) != 0
}
func refreshTitleLabel() {
	if hwnd == 0 || shutting || current == "" || fullscreen || call(user, "IsIconic", hwnd) != 0 || call(user, "IsWindowVisible", hwnd) == 0 {
		hideTitleLabel()
		return
	}
	r, d, ok := labelGeometry()
	if !ok {
		hideTitleLabel()
		return
	}
	name := filepath.Base(current)
	active := call(user, "GetForegroundWindow") == hwnd
	if titleLabelWindow == 0 {
		titleLabelWindow = createTitleLabel()
		if titleLabelWindow == 0 {
			return
		}
	}
	cache := titleLabelCache
	// Moving the window with unchanged text/size doesn't require rasterizing it.
	sameImage := titleLabelVisible && cache.name == name && cache.d == d && cache.active == active && cache.r.w() == r.w() && cache.r.h() == r.h()
	if sameImage {
		if cache.r != r {
			if call(user, "SetWindowPos", titleLabelWindow, 0, n(int(r.L)), n(int(r.T)), 0, 0, 0x1|0x4|0x10) == 0 {
				hideTitleLabel()
				return
			}
		}
	} else if !paintTitleLabel(titleLabelWindow, r, d, name, active) {
		hideTitleLabel()
		return
	}
	titleLabelCache.r = r
	titleLabelCache.d = d
	titleLabelCache.active = active
	titleLabelCache.name = name
	if !titleLabelVisible {
		call(user, "ShowWindow", titleLabelWindow, 4)
		titleLabelVisible = true
	}
}
