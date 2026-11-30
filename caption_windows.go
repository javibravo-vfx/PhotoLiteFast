//go:build windows

package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var captionDWM = syscall.NewLazyDLL("dwmapi.dll")
var customCaption bool
var lastCaptionMargin int32 = -1

// The row replaces the standard non-client caption rather than consuming
// more image space. Retain the native resize frame and DWM caption buttons.
func captionMetric(index int, fallback int) int {
	d := max(96, dpi)
	p := user.NewProc("GetSystemMetricsForDpi")
	if p.Find() == nil {
		v, _, _ := p.Call(uintptr(index), uintptr(d))
		if int(v) > 0 { return (int(v)*96+d/2)/d }
	}
	return fallback
}

func captionDIP() int {
	if !customCaption || fullscreen { return 0 }
	h := max(20, captionMetric(4, 23))
	// A restored window extends the client to the top edge, including
	// the original resize-frame inset. Keep the toolbar at its old height.
	if hwnd != 0 && call(user, "IsZoomed", hwnd) == 0 {
		h += captionMetric(33, 4) + captionMetric(92, 4)
	}
	return h
}

func captionPixels() int { return S(captionDIP()) }

func extendCaption(h uintptr, enable bool) bool {
	m := struct{ Left, Right, Top, Bottom int32 }{}
	if enable {
		// Use the same height for the DWM extension and client title.
		m.Top=int32(captionPixels())
	}
	if m.Top == lastCaptionMargin { return true }
	ok := int32(call(captionDWM,"DwmExtendFrameIntoClientArea",h,ptr(&m))) >= 0
	if ok { lastCaptionMargin = m.Top }
	return ok
}

func initWindowCaption(h uintptr) {
	var enabled int32
	if int32(call(captionDWM,"DwmIsCompositionEnabled",ptr(&enabled)))<0 || enabled==0 { return }
	customCaption=true
	if !extendCaption(h,true) {
		customCaption=false
		return
	}
	// Force a non-client recalculation with the existing outer bounds.
	call(user,"SetWindowPos",h,0,0,0,0,0,0x20|1|2|4|0x10)
}

func refreshWindowCaption(h uintptr) {
	if customCaption { extendCaption(h,!fullscreen) }
}

// The first RECT of NCCALCSIZE_PARAMS is the proposed window rectangle;
// the same RECT is supplied directly when wParam is zero. Let Windows
// calculate normal frame/work-area insets first, then reclaim only its
// title strip, preserving native borders and maximized taskbar clearance.
func calcWindowCaption(h,m,w,l uintptr) uintptr {
	if l==0 { return call(user,"DefWindowProcW",h,m,w,l) }
	r:=(*rect)(unsafe.Pointer(l))
	top:=r.T
	call(user,"DefWindowProcW",h,m,w,l)
	if call(user, "IsZoomed", h) != 0 {
		// The maximized resize frame lies outside the monitor work area.
		r.T = int32(max(int(top), int(r.T)-captionPixels()))
	} else {
		// Leave no opaque non-client strip across the native buttons.
		// DWM composes the top edge over the extended client.
		r.T = top
	}
	return 0
}

func nativeCaptionMessage(h,m,w,l uintptr) (uintptr,bool) {
	if !customCaption || fullscreen { return 0,false }
	switch m {
	case 0x83: // WM_NCCALCSIZE
		return calcWindowCaption(h,m,w,l),true
	case 0x84,0xa0,0xa1,0xa2,0xa3,0xa4,0xa5,0xa6,0x2a2:
		// DWM owns standard caption buttons, their hover/press state and
		// snap-layout behavior. Give it first refusal for non-client input.
		var result uintptr
		if call(captionDWM,"DwmDefWindowProc",h,m,w,l,ptr(&result))!=0 { return result,true }
		if m!=0x84 { return 0,false }
		def:=call(user,"DefWindowProcW",h,m,w,l)
		// Preserve native resize edges/corners and caption-button hits.
		switch def {
		case 8,9,10,11,12,13,14,15,16,17,20,21:
			return def,true
		}
		p:=xy(l)
		call(user,"ScreenToClient",h,ptr(&p))
		if p.Y>=0 && int(p.Y)<captionPixels() && p.X>=0 && int(p.X)<width {
			if int(p.X)<S(28) { return 3,true } // HTSYSMENU
			return 2,true // HTCAPTION: drag, double-click, right-click menu
		}
		return def,true
	}
	return 0,false
}

func drawWindowCaption(dc uintptr) {
	h:=captionPixels()
	if h<=0 || width<=0 { return }
	fill(dc,R(0,0,width,h),rgb(32,32,32))
	// DWM renders minimize/maximize/close itself. Reserve its actual
	// button bounds where available (relative to the outer window).
	right:=S(150)
	var bounds, wr rect
	if int32(call(captionDWM,"DwmGetWindowAttribute",hwnd,5,ptr(&bounds),16))>=0 &&
		bounds.w()>0 && call(user,"GetWindowRect",hwnd,ptr(&wr))!=0 {
		p:=point{wr.L+bounds.L,wr.T+bounds.T}
		call(user,"ScreenToClient",hwnd,ptr(&p))
		if p.X>0 && int(p.X)<width { right=max(right,width-int(p.X)+S(8)) }
	}
	// A black GDI background in the extended frame has zero alpha for
	// DWM composition. The native caption buttons must not be covered by
	// the opaque toolbar bitmap.
	fill(dc, R(max(0,width-right),0,min(width,right),h), rgb(0,0,0))
	ico:=call(user,"SendMessageW",hwnd,0x7f,0,0)
	if ico==0 { ico=call(user,"LoadIconW",instance,1) }
	if ico!=0 {
		z:=min(S(16),h)
		call(user,"DrawIconEx",dc,n(S(8)),n((h-z)/2),ico,n(z),n(z),0,0,3)
	}
	left:=S(120)
	label:="Photo Lite Fast"
	if current=="" { label=appTitle }
	text(dc,R(S(30),0,max(0,left-S(34)),h),label,muted,font,0)
	if current!="" {
		b:=centeredCaptionBox(width,h,left,right)
		r:=R(b.x,b.y,b.w,b.h)
		call(gdi,"SelectObject",dc,font)
		measure:=func(s string) int {
			m:=R(0,0,0,0)
			call(user,"DrawTextW",dc,u(s),n(-1),ptr(&m),0x400|0x20|0x800)
			return m.w()
		}
		name:=fitViewerFilename(filepath.Base(current),max(0,r.w()-S(8)),measure)
		text(dc,r,name,fg,font,1)
	}
}
