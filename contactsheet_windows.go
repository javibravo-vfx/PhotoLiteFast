//go:build windows

package main

import (
	"fmt"
	"runtime"
	"unsafe"
)

// Independent, page-sized thumbnail cache. Nothing is allocated or decoded
// until the contact-sheet button is pressed. Only one decode is in flight.
type sheetThumb struct {
	layer string
	linear *linearImage
	bgra []byte
	w,h int
	done,failed bool
}
type sheetState struct {
	path string
	layers []string
	page int
	generation uint64
	look colorLook
	tiles []sheetThumb
}
type sheetResult struct {
	path string
	generation uint64
	index int
	tile sheetThumb
}
var sheet *sheetState
var sheetSerial uint64
var sheetBusy bool
var sheetResults chan sheetResult
const sheetDoneMsg=0x8000+138

func contactActive() bool {return sheet!=nil}

func contactLayers() []string {
	if !isEXR(current) || reviewMode || pendingDeletes[docKey(current)] {return nil}
	if sheet!=nil {return sheet.layers}
	p:=hdrImage()
	if p==nil || p.linear==nil || len(p.linear.Layers)<2 {return nil}
	return p.linear.Layers
}
func canOpenContact() bool {return len(contactLayers())>1}

func toggleContact() {
	if contactActive() {closeContact();schedule();redraw();return}
	layers:=contactLayers()
	if len(layers)<2 {return}
	if panoramaActive() {closePanorama()}
	sheet=&sheetState{path:current,layers:append([]string(nil),layers...)}
	if sheetResults==nil {sheetResults=make(chan sheetResult,1)}
	inspectSample=pixelReadout{}
	contactPage(0)
	call(user,"SetFocus",canvas)
	redraw()
}
func closeContact() {
	if sheet==nil {return}
	sheet=nil
	sheetSerial++
	// The currently reading thumbnail may finish; no further I/O is started.
	if !shutting {call(user,"InvalidateRect",canvas,0,0)}
}
func contactPage(page int) {
	if sheet==nil {return}
	page=max(0,min(contactPageCount(len(sheet.layers))-1,page))
	sheet.page=page
	first,last:=contactPageBounds(len(sheet.layers),page)
	sheet.tiles=make([]sheetThumb,last-first)
	for i:=range sheet.tiles {sheet.tiles[i].layer=sheet.layers[first+i]}
	refreshContact()
}
func refreshContact() {
	if sheet==nil {return}
	sheetSerial++
	sheet.generation=sheetSerial
	sheet.look=resolvedLookForPath(sheet.path,look)
	for i:=range sheet.tiles {
		t:=&sheet.tiles[i]
		// Keep float thumbnails for color changes. No re-reading of the EXR
		// for exposure, gamma, saturation or display changes.
		t.done=false
		t.failed=false
	}
	nextContactTile()
	call(user,"InvalidateRect",canvas,0,0)
}
func nextContactTile() {
	if sheet==nil || sheetBusy || shutting {return}
	for i,t:=range sheet.tiles {
		if t.done {continue}
		sheetBusy=true
		path,k,g,h:=sheet.path,sheet.look,sheet.generation,hwnd
		k.Layer=t.layer
		ch:=sheetResults
		go func(i int,t sheetThumb) {
			if t.linear==nil {
				l,e:=readEXR(path,contactThumbLimit,0,0,t.layer)
				if e!=nil || l==nil || l.Layer!=t.layer {l,e=readEXRCore(path,contactThumbLimit,0,0,t.layer)}
				if e==nil && l!=nil && l.Layer==t.layer {t.linear=l}
			}
			if t.linear!=nil {
				t.w,t.h=t.linear.W,t.linear.H
				t.bgra=displayLinear(t.linear,k)
			} else {
				t.failed=true
			}
			t.done=true
			ch<-sheetResult{path,g,i,t}
			call(user,"PostMessageW",h,sheetDoneMsg,0,0)
		}(i,t)
		return
	}
}
func receiveContactTile() {
	select {
	case r:=<-sheetResults:
		sheetBusy=false
		if sheet!=nil && r.generation==sheet.generation && r.index>=0 && r.index<len(sheet.tiles) {
			sheet.tiles[r.index]=r.tile
			call(user,"InvalidateRect",canvas,0,0)
		} else if sheet!=nil && sheet.path==r.path && r.tile.linear!=nil && r.index>=0 && r.index<len(sheet.tiles) && sheet.tiles[r.index].layer==r.tile.layer {
			// A slider moved during decode. Preserve the source thumbnail,
			// but never display pixels transformed with an outdated look.
			sheet.tiles[r.index].linear=r.tile.linear
		}
		nextContactTile()
	default:
	}
}

func contactBoxes() []contactTileBox {
	if sheet==nil {return nil}
	b:=contactGrid(cw,ch-S(40),len(sheet.tiles),S(8))
	for i:=range b {b[i].Y+=S(40)}
	return b
}
func contactArrows() (rect,rect) {
	return R(cw-S(76),S(6),S(28),S(28)),R(cw-S(42),S(6),S(28),S(28))
}
func drawContact(dc uintptr) {
	if sheet==nil {return}
	fill(dc,R(0,0,cw,ch),rgb(19,19,19))
	label:=fmt.Sprintf("Contact sheet   |   %d passes   |   Page %d / %d",len(sheet.layers),sheet.page+1,contactPageCount(len(sheet.layers)))
	text(dc,R(S(14),0,max(1,cw-S(95)),S(40)),label,rgb(190,190,195),smallFont,0)
	prev,next:=contactArrows()
	for i,r:=range []rect{prev,next} {
		enabled:=(i==0 && sheet.page>0)||(i==1 && sheet.page+1<contactPageCount(len(sheet.layers)))
		col:=muted
		if enabled {col=fg}
		roundFill(dc,r,rgb(32,32,35),5)
		name:="prev";if i==1 {name="next"}
		icon(dc,int(r.L)+r.w()/2,int(r.T)+r.h()/2,name,col)
	}
	for i,b:=range contactBoxes() {
		t:=&sheet.tiles[i]
		r:=R(b.X,b.Y,b.W,b.H)
		fill(dc,r,rgb(27,27,29))
		stroke(dc,r,rgb(49,49,53))
		area:=R(b.X+S(5),b.Y+S(5),b.W-S(10),b.H-S(32))
		if len(t.bgra)>0 && area.w()>0 && area.h()>0 {
			var w,h int
			// fitExport never upscales; the sheet should fill the tile at large sizes.
			if float64(area.w())/float64(t.w)<float64(area.h())/float64(t.h) {
				w=area.w();h=max(1,t.h*w/t.w)
			} else {h=area.h();w=max(1,t.w*h/t.h)}
			x,y:=int(area.L)+(area.w()-w)/2,int(area.T)+(area.h()-h)/2
			bi:=bitmapInfo{Size:40,Width:int32(t.w),Height:-int32(t.h),Planes:1,BitCount:32}
			call(gdi,"SetStretchBltMode",dc,4)
			call(gdi,"StretchDIBits",dc,n(x),n(y),n(w),n(h),0,0,n(t.w),n(t.h),uintptr(unsafe.Pointer(&t.bgra[0])),ptr(&bi),0,0x00cc0020)
			runtime.KeepAlive(t.bgra)
		} else {
			label:="Loading…";if t.failed {label="Unavailable"}
			text(dc,area,label,muted,smallFont,1)
		}
		colour:=rgb(185,185,189)
		if t.layer==look.Layer {colour=accent}
		text(dc,R(b.X+S(7),b.Y+b.H-S(25),b.W-S(14),S(22)),t.layer,colour,smallFont,1)
	}
}

// Paint into a temporary compatible bitmap to avoid flashing while tiles arrive.
func paintContact(dc uintptr) {
	if cw<1 || ch<1 {return}
	mem:=call(gdi,"CreateCompatibleDC",dc)
	if mem==0 {drawContact(dc);return}
	defer call(gdi,"DeleteDC",mem)
	bmp:=call(gdi,"CreateCompatibleBitmap",dc,n(cw),n(ch))
	if bmp==0 {drawContact(dc);return}
	defer call(gdi,"DeleteObject",bmp)
	old:=call(gdi,"SelectObject",mem,bmp)
	defer call(gdi,"SelectObject",mem,old)
	drawContact(mem)
	call(gdi,"BitBlt",dc,0,0,n(cw),n(ch),mem,0,0,0x00cc0020)
}
func contactSelect(pt point) {
	if sheet==nil {return}
	prev,next:=contactArrows()
	if prev.inside(pt) {if sheet.page>0 {contactPage(sheet.page-1)};return}
	if next.inside(pt) {if sheet.page+1<contactPageCount(len(sheet.layers)) {contactPage(sheet.page+1)};return}
	for i,b:=range contactBoxes() {
		if R(b.X,b.Y,b.W,b.H).inside(pt) {
			layer:=sheet.tiles[i].layer
			closeContact()
			k:=look;k.Layer=layer
			changeLook(k)
			schedule();redraw()
			return
		}
	}
}
func contactKey(v,l uintptr) bool {
	if sheet==nil {return false}
	if call(user,"GetKeyState",0x11)&0x8000!=0 {
		return v==0x43 || v==0x45 // no ambiguous copy/export of the hidden 2D image
	}
	switch v {
	case 0x1b:
		closeContact();schedule();redraw()
	case 0x25,0x26,0x21:
		if sheet.page>0 {contactPage(sheet.page-1)}
	case 0x27,0x28,0x22,0x20:
		if sheet.page+1<contactPageCount(len(sheet.layers)) {contactPage(sheet.page+1)}
	case 0x24:
		contactPage(0)
	case 0x23:
		contactPage(contactPageCount(len(sheet.layers))-1)
	case 0x2e,0x4f,0x46,0x48,0x31,0x61,0x30,0x60,0x6b,0xbb,0x6d,0xbd:
	default:return false
	}
	return true
}

func contactWheel(w uintptr) {
	if sheet==nil {return}
	delta:=int(int16(w>>16))
	page:=sheet.page
	if delta>0 && page>0 {contactPage(page-1)}
	if delta<0 && page+1<contactPageCount(len(sheet.layers)) {contactPage(page+1)}
}
func contactContextMenu(l uintptr) {
	if sheet==nil {return}
	p:=xy(l)
	if int32(l)==-1 {p=center();call(user,"ClientToScreen",canvas,ptr(&p))}
	m:=call(user,"CreatePopupMenu")
	if m==0 {return}
	defer call(user,"DestroyMenu",m)
	call(user,"AppendMenuW",m,0,1,u("Return to 2D view (Esc)"))
	fl:=uintptr(0);if sheet.page==0 {fl=1}
	call(user,"AppendMenuW",m,fl,2,u("Previous page"))
	fl=0;if sheet.page+1>=contactPageCount(len(sheet.layers)) {fl=1}
	call(user,"AppendMenuW",m,fl,3,u("Next page"))
	switch call(user,"TrackPopupMenu",m,0x100|0x80|2,n(int(p.X)),n(int(p.Y)),0,hwnd,0) {
	case 1:toggleContact()
	case 2:if sheet!=nil && sheet.page>0 {contactPage(sheet.page-1)}
	case 3:if sheet!=nil && sheet.page+1<contactPageCount(len(sheet.layers)) {contactPage(sheet.page+1)}
	}
}
