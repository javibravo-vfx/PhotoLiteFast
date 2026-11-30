//go:build windows

package main

import (
	"path/filepath"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Only change the native title string. Never paint the non-client area,
// extend the DWM frame, change styles, or handle caption input.
var lastNativeFilenameTitle = appTitle

func updateNativeFilenameTitle() {
	if hwnd == 0 { return }
	title := appTitle
	if current != "" {
		title = filepath.Base(current)
		if !fullscreen && call(user, "IsIconic", hwnd) == 0 {
			title = paddedNativeTitle(title)
		}
	}
	if title != lastNativeFilenameTitle {
		if call(user, "SetWindowTextW", hwnd, u(title)) != 0 {
			lastNativeFilenameTitle = title
		}
	}
}

func paddedNativeTitle(name string) string {
	var wr rect
	if call(user, "GetWindowRect", hwnd, ptr(&wr)) == 0 || wr.w() <= 0 { return name }

	// Start with safe caption bounds even if DWM or TITLEBARINFO
	// is unavailable. The icon and controls remain Windows-owned.
	left := int(wr.L)+S(30)
	right := int(wr.R)-S(150)
	var ti struct {
		Size uint32
		Bar rect
		State [6]uint32
	}
	ti.Size = uint32(unsafe.Sizeof(ti))
	if call(user, "GetTitleBarInfo", hwnd, ptr(&ti)) != 0 &&
		ti.Bar.L >= wr.L && int(ti.Bar.L-wr.L) < S(70) {
		left = max(left,int(ti.Bar.L)+S(4))
	}
	var buttons rect
	dwm := syscall.NewLazyDLL("dwmapi.dll")
	if int32(call(dwm,"DwmGetWindowAttribute",hwnd,5,ptr(&buttons),16)) >= 0 &&
		buttons.w() > 0 && buttons.L > 0 && int(buttons.R) <= wr.w()+S(8) {
		right = int(wr.L+buttons.L)-S(6)
	}

	// NONCLIENTMETRICSW (Vista and later): lfCaptionFont is at
	// byte offset 24; total size 504. Query per-window DPI if possible.
	var metrics [126]uint32
	metrics[0] = uint32(unsafe.Sizeof(metrics))
	var ft uintptr
	p := user.NewProc("SystemParametersInfoForDpi")
	if p.Find() == nil {
		ok, _, _ := p.Call(0x29, uintptr(metrics[0]), ptr(&metrics), 0, uintptr(max(96,dpi)))
		if ok != 0 { ft = call(gdi,"CreateFontIndirectW",ptr(&metrics[6])) }
	}
	if ft != 0 { defer call(gdi,"DeleteObject",ft) } else { ft = font }
	// Keep centering available even when the caption font or DC
	// cannot be queried (e.g. on older Windows builds).
	fallback := func() string {
		return nativeTitlePadding(name, int(wr.L)+wr.w()/2, left,right,
			len([]rune(name))*max(1,S(7)),max(1,S(9)))
	}
	dc := call(user,"GetDC",hwnd)
	if dc == 0 || ft == 0 { 
		if dc != 0 { call(user,"ReleaseDC",hwnd,dc) }
		return fallback()
	}
	defer call(user,"ReleaseDC",hwnd,dc)
	prev := call(gdi,"SelectObject",dc,ft)
	if prev == 0 || prev == ^uintptr(0) { return fallback() }
	defer call(gdi,"SelectObject",dc,prev)
	measure := func(s string) int {
		var size point
		if call(gdi,"GetTextExtentPoint32W",dc,u(s),uintptr(len(utf16.Encode([]rune(s)))),ptr(&size)) == 0 { return 0 }
		return int(size.X)
	}
	nameWidth, blankWidth := measure(name), measure(nativeTitleBlank)
	if nameWidth <= 0 || blankWidth <= 0 { return fallback() }
	return nativeTitlePadding(name, int(wr.L)+wr.w()/2,left,right,nameWidth,blankWidth)
}
