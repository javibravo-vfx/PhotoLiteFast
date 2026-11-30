//go:build windows

package main

import (
	"path/filepath"
	"strings"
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

	// TITLEBARINFO: excludes the system menu. Use it to estimate
	// the native text origin without touching the window frame.
	var ti struct {
		Size uint32
		Bar rect
		State [6]uint32
	}
	ti.Size = uint32(unsafe.Sizeof(ti))
	if call(user, "GetTitleBarInfo", hwnd, ptr(&ti)) == 0 || ti.Bar.w() <= 0 { return name }
	left := max(int(ti.Bar.L)+S(4), int(wr.L)+S(34))
	right := int(wr.R)-S(150)
	var buttons rect
	dwm := syscall.NewLazyDLL("dwmapi.dll")
	if int32(call(dwm,"DwmGetWindowAttribute",hwnd,5,ptr(&buttons),16)) >= 0 && buttons.w() > 0 {
		right = int(wr.L+buttons.L)-S(6)
	}
	if right <= left { return name }

	// NONCLIENTMETRICSW (Vista and later): lfCaptionFont is at
	// byte offset 24; total size 504. Query per-window DPI if possible.
	var metrics [126]uint32
	metrics[0] = uint32(unsafe.Sizeof(metrics))
	p := user.NewProc("SystemParametersInfoForDpi")
	if p.Find() != nil { return name }
	ok, _, _ := p.Call(0x29, uintptr(metrics[0]), ptr(&metrics), 0, uintptr(max(96,dpi)))
	if ok == 0 { return name }
	ft := call(gdi,"CreateFontIndirectW",ptr(&metrics[6]))
	if ft == 0 { return name }
	defer call(gdi,"DeleteObject",ft)
	dc := call(user,"GetDC",hwnd)
	if dc == 0 { return name }
	defer call(user,"ReleaseDC",hwnd,dc)
	prev := call(gdi,"SelectObject",dc,ft)
	if prev == 0 || prev == ^uintptr(0) { return name }
	defer call(gdi,"SelectObject",dc,prev)
	measure := func(s string) int {
		var size point
		if call(gdi,"GetTextExtentPoint32W",dc,u(s),uintptr(len(utf16.Encode([]rune(s)))),ptr(&size)) == 0 { return 0 }
		return int(size.X)
	}
	// Non-breaking spaces prevent leading whitespace from being trimmed.
	// This approximates alignment; Windows still lays out and draws the text.
	nameWidth, spaceWidth := measure(name), measure("\u00a0")
	if nameWidth <= 0 || spaceWidth <= 0 { return name }
	center := int(wr.L)+wr.w()/2
	target := min(center-nameWidth/2,right-nameWidth)
	if target <= left { return name }
	count := min(512,(target-left)/spaceWidth)
	return strings.Repeat("\u00a0",count)+name
}
