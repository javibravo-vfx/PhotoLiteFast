//go:build windows

package main

import (
	"context"
	"time"
	"fmt"
	"runtime"
	"unsafe"
)

// Independent, page-sized linear thumbnail cache. Nothing is allocated or
// decoded until the contact-sheet button is pressed. Only one batch is in flight.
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
	cancel chan struct{}
	batchTried bool
	preferCore bool
	pdfCount int
}
type sheetResult struct {
	path string
	generation uint64
	index int
	tile sheetThumb
	page <-chan struct{}
	batch []*linearImage
	isBatch bool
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
func canOpenContact() bool {
	if isPDF(current) {return !reviewMode && pdfPageCount>1}
	return len(contactLayers())>1
}
func (s *sheetState) count() int {if s.pdfCount>0 {return s.pdfCount};return len(s.layers)}

func toggleContact() {
	if contactActive() {closeContact();schedule();redraw();return}
	if !canOpenContact() {return}
	layers:=contactLayers()
	if panoramaActive() {closePanorama()}
	preferCore:=false
	if p:=hdrImage();p!=nil&&p.linear!=nil {preferCore=p.linear.fromCore}
	sheet=&sheetState{path:current,layers:append([]string(nil),layers...),preferCore:preferCore}
	if isPDF(current) {sheet.pdfCount=pdfPageCount}
	if sheetResults==nil {sheetResults=make(chan sheetResult,1)}
	inspectSample=pixelReadout{}
	initial:=0
	if sheet.pdfCount>0 {initial=pdfPage/contactPageSize}
	contactPage(initial)
	call(user,"SetFocus",canvas)
	redraw()
}
func closeContact() {
	if sheet==nil {return}
	if sheet.cancel!=nil {close(sheet.cancel)}
	sheet=nil
	sheetSerial++
	// Cancel cooperatively between chunks; never wait for a storage read.
	if !shutting {call(user,"InvalidateRect",canvas,0,0)}
}
func contactPage(page int) {
	if sheet==nil {return}
	page=max(0,min(contactPageCount(sheet.count())-1,page))
	if sheet.cancel!=nil {close(sheet.cancel)}
	sheet.cancel=make(chan struct{})
	sheet.batchTried=false
	sheet.page=page
	first,last:=contactPageBounds(sheet.count(),page)
	sheet.tiles=make([]sheetThumb,last-first)
	for i:=range sheet.tiles {
		if sheet.pdfCount>0 {sheet.tiles[i].layer=fmt.Sprintf("Page %d",first+i+1)} else {sheet.tiles[i].layer=sheet.layers[first+i]}
	}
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
// Use the decoder that already opened the displayed image. If it cannot
// handle the requested page, retain the alternative decoder as a fallback.
func decodeContactBatch(path string,layers []string,preferCore bool,done <-chan struct{}) ([]*linearImage,error) {
	var out []*linearImage
	var err error
	if preferCore {
		out,err=readEXRCoreBatch(path,contactThumbLimit,layers,done)
		if err==nil||exrBatchCancelled(done){return out,err}
		return readEXRBatch(path,contactThumbLimit,0,0,layers,done)
	}
	return readEXRAutoBatch(path,contactThumbLimit,0,0,layers,done)
}
func nextContactTile() {
	if sheet==nil || sheetBusy || shutting {return}
	path,k,g,h:=sheet.path,sheet.look,sheet.generation,hwnd
	page,preferCore,ch:=sheet.cancel,sheet.preferCore,sheetResults
	if sheet.pdfCount>0 {
		session:=activePDF
		for i,t:=range sheet.tiles {
			if t.done {continue}
			pageIndex:=sheet.page*contactPageSize+i
			sheetBusy=true
			go func(i,pageIndex int,t sheetThumb){
				ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second)
				defer cancel()
				go func(){select{case <-page:cancel();case <-ctx.Done():}}()
				if p,_:=session.decode(ctx,request{path:path,pdfPage:pageIndex},contactThumbLimit,0,0);p!=nil {
					t.w,t.h,t.bgra=p.w,p.h,p.data
				} else {t.failed=true}
				t.done=true
				ch<-sheetResult{path:path,generation:g,index:i,tile:t,page:page}
				call(user,"PostMessageW",h,sheetDoneMsg,0,0)
			}(i,pageIndex,t)
			return
		}
		return
	}
	if !sheet.batchTried {
		sheet.batchTried=true
		layers:=make([]string,len(sheet.tiles))
		for i,t:=range sheet.tiles {layers[i]=t.layer}
		sheetBusy=true
		go func(){
			out,_:=decodeContactBatch(path,layers,preferCore,page)
			ch<-sheetResult{path:path,generation:g,page:page,batch:out,isBatch:true}
			call(user,"PostMessageW",h,sheetDoneMsg,0,0)
		}()
		return
	}
	for i,t:=range sheet.tiles {
		if t.done {continue}
		sheetBusy=true
		k.Layer=t.layer
		go func(i int,t sheetThumb) {
			if t.linear==nil&&!exrBatchCancelled(page) {
				// A malformed, unsupported or memory-heavy batch may still
				// contain individual AOVs the previous decoder can display.
				out,e:=decodeContactBatch(path,[]string{t.layer},preferCore,page)
				if e==nil&&len(out)==1&&out[0].Layer==t.layer {t.linear=out[0]}
			}
			if t.linear!=nil&&!exrBatchCancelled(page) {
				t.w,t.h=t.linear.W,t.linear.H
				t.bgra=displayLinear(t.linear,k)
			} else {t.failed=true}
			t.done=true
			ch<-sheetResult{path:path,generation:g,index:i,tile:t,page:page}
			call(user,"PostMessageW",h,sheetDoneMsg,0,0)
		}(i,t)
		return
	}
}
func receiveContactTile() {
	select {
	case r:=<-sheetResults:
		sheetBusy=false
		if sheet!=nil && sheet.path==r.path && sheet.cancel==r.page {
			if r.isBatch {
				// A look adjustment during decoding does not invalidate
				// the immutable float data. A page change does.
				for i,l:=range r.batch {
					if i<len(sheet.tiles)&&l!=nil&&l.Layer==sheet.tiles[i].layer {sheet.tiles[i].linear=l}
				}
			} else if r.index>=0 && r.index<len(sheet.tiles) {
				if r.generation==sheet.generation {
					sheet.tiles[r.index]=r.tile
				} else if r.tile.linear!=nil && sheet.tiles[r.index].layer==r.tile.layer {
					sheet.tiles[r.index].linear=r.tile.linear
				}
			}
			call(user,"InvalidateRect",canvas,0,0)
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
	kind:="passes";if sheet.pdfCount>0 {kind="pages"}
	label:=fmt.Sprintf("Contact sheet   |   %d %s   |   Sheet %d / %d",sheet.count(),kind,sheet.page+1,contactPageCount(sheet.count()))
	text(dc,R(S(14),0,max(1,cw-S(95)),S(40)),label,rgb(190,190,195),smallFont,0)
	prev,next:=contactArrows()
	for i,r:=range []rect{prev,next} {
		enabled:=(i==0 && sheet.page>0)||(i==1 && sheet.page+1<contactPageCount(sheet.count()))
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
		if (sheet.pdfCount==0 && t.layer==look.Layer) || (sheet.pdfCount>0 && sheet.page*contactPageSize+i==pdfPage) {colour=accent}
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
	if next.inside(pt) {if sheet.page+1<contactPageCount(sheet.count()) {contactPage(sheet.page+1)};return}
	for i,b:=range contactBoxes() {
		if R(b.X,b.Y,b.W,b.H).inside(pt) {
			if sheet.pdfCount>0 {
				page:=sheet.page*contactPageSize+i
				closeContact()
				setPDFPage(page);schedule();redraw();return
			}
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
		if sheet.page+1<contactPageCount(sheet.count()) {contactPage(sheet.page+1)}
	case 0x24:
		contactPage(0)
	case 0x23:
		contactPage(contactPageCount(sheet.count())-1)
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
	if delta<0 && page+1<contactPageCount(sheet.count()) {contactPage(page+1)}
}
func contactContextMenu(l uintptr) {
	if sheet==nil {return}
	p:=xy(l)
	if int32(l)==-1 {p=center();call(user,"ClientToScreen",canvas,ptr(&p))}
	m:=call(user,"CreatePopupMenu")
	if m==0 {return}
	defer call(user,"DestroyMenu",m)
	call(user,"AppendMenuW",m,0,1,u("Return to 2D view"))
	fl:=uintptr(0);if sheet.page==0 {fl=1}
	call(user,"AppendMenuW",m,fl,2,u("Previous page"))
	fl=0;if sheet.page+1>=contactPageCount(sheet.count()) {fl=1}
	call(user,"AppendMenuW",m,fl,3,u("Next page"))
	switch call(user,"TrackPopupMenu",m,0x100|0x80|2,n(int(p.X)),n(int(p.Y)),0,hwnd,0) {
	case 1:toggleContact()
	case 2:if sheet!=nil && sheet.page>0 {contactPage(sheet.page-1)}
	case 3:if sheet!=nil && sheet.page+1<contactPageCount(sheet.count()) {contactPage(sheet.page+1)}
	}
}
