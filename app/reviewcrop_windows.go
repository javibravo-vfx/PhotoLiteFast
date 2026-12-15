//go:build windows

package main

import (
	"fmt"
	"image"
	"math"
)

// A crop is an export region in original display-window pixels. It never
// mutates the source or annotation coordinates. Crops are session-local.
var reviewCrops = map[string]image.Rectangle{}
var cropDraft, cropBefore image.Rectangle
var cropAnchor reviewPoint
var cropDragging bool
var cropHandleX, cropHandleY int
var cropMoving bool

func appliedCrop() image.Rectangle {
	p := currentPixels()
	if p == nil || req(current, false).overscan { return image.Rectangle{} }
	return cropForPixels(p)
}
func cropForPixels(p *pixels) image.Rectangle {
	if p == nil || (p.linear != nil && p.linear.ViewWindow != p.linear.DisplayWindow) { return image.Rectangle{} }
	return reviewCrops[docKey(currentReviewPath())].Intersect(image.Rect(0,0,p.origW,p.origH))
}
func visibleCrop(p *pixels) image.Rectangle {
	if reviewMode && reviewTool == "crop" || (showEXROverscan && isEXR(current) && !reviewMode) { return image.Rectangle{} }
	return cropForPixels(p)
}
func viewAnchorSize(p *pixels) (int,int) {
	if r:=visibleCrop(p); !r.Empty() { return r.Dx(),r.Dy() }
	if p.linear != nil && p.linear.DisplayWindow.valid() { f:=p.linear.DisplayWindow; return f.W,f.H }
	return p.origW,p.origH
}
func viewAnchorOffset(p *pixels) (int,int) {
	if r:=visibleCrop(p); !r.Empty() { return r.Min.X,r.Min.Y }
	if p.linear != nil && p.linear.DisplayWindow.valid() { f,v:=p.linear.DisplayWindow,p.linear.ViewWindow; return f.X-v.X,f.Y-v.Y }
	return 0,0
}
func appliedCropScreen(p *pixels,d rectF) (rectF,bool) {
	r:=visibleCrop(p)
	if r.Empty() { return rectF{},false }
	return rectF{d.L+float32(r.Min.X)*(d.R-d.L)/float32(p.origW),d.T+float32(r.Min.Y)*(d.B-d.T)/float32(p.origH),d.L+float32(r.Max.X)*(d.R-d.L)/float32(p.origW),d.T+float32(r.Max.Y)*(d.B-d.T)/float32(p.origH)},true
}
func cropRegion() image.Rectangle {
	if reviewMode && reviewTool == "crop" && !cropDraft.Empty() { return cropDraft }
	return appliedCrop()
}
func enterCrop() {
	cropDraft = appliedCrop()
	reviewTool = "crop"
	resetZoom()
}
func cancelCropDrag() {
	if cropDragging {
		cropDragging = false
		cropDraft = cropBefore
		call(user, "ReleaseCapture")
	}
}
func finishCrop(apply bool) {
	cancelCropDrag()
	if apply && !cropDraft.Empty() {
		reviewCrops[docKey(currentReviewPath())] = cropDraft
	}
	cropDraft = image.Rectangle{}
	reviewTool = "pan"
	resetZoom()
}
func resetCrop() {
	cancelCropDrag()
	delete(reviewCrops, docKey(currentReviewPath()))
	cropDraft = image.Rectangle{}
	redraw()
}
func cropBegin(pt point) bool {
	if !reviewMode || reviewTool != "crop" || dragging || call(user, "GetKeyState", 0x20)&0x8000 != 0 { return false }
	a, ok := screenToMark(pt, false)
	if !ok { return true }
	cropAnchor = a
	cropBefore = cropDraft
	cropHandleX, cropHandleY, cropMoving = 0, 0, false
	r := cropDraft
	if !r.Empty() {
		tol := float64(S(8))/scale(currentPixels())
		if a.Y >= float64(r.Min.Y)-tol && a.Y <= float64(r.Max.Y)+tol {
			if math.Abs(a.X-float64(r.Min.X)) <= tol { cropHandleX = -1 } else if math.Abs(a.X-float64(r.Max.X)) <= tol { cropHandleX = 1 }
		}
		if a.X >= float64(r.Min.X)-tol && a.X <= float64(r.Max.X)+tol {
			if math.Abs(a.Y-float64(r.Min.Y)) <= tol { cropHandleY = -1 } else if math.Abs(a.Y-float64(r.Max.Y)) <= tol { cropHandleY = 1 }
		}
		cropMoving = cropHandleX == 0 && cropHandleY == 0 && image.Pt(int(a.X), int(a.Y)).In(r)
	}
	cropDragging = true
	call(user, "SetCapture", canvas)
	return true
}
func cropMove(pt point) {
	if !cropDragging { return }
	p := currentPixels()
	a, ok := screenToMark(pt, true)
	if !ok || p == nil { return }
	x, y := int(math.Round(a.X)), int(math.Round(a.Y))
	dx, dy := int(math.Round(a.X-cropAnchor.X)), int(math.Round(a.Y-cropAnchor.Y))
	r := cropBefore
	if cropMoving {
		dx = max(-r.Min.X, min(p.origW-r.Max.X, dx))
		dy = max(-r.Min.Y, min(p.origH-r.Max.Y, dy))
		r = r.Add(image.Pt(dx, dy))
	} else if cropHandleX != 0 || cropHandleY != 0 {
		if cropHandleX < 0 { r.Min.X = min(r.Max.X-1, max(0, r.Min.X+dx)) }
		if cropHandleX > 0 { r.Max.X = max(r.Min.X+1, min(p.origW, r.Max.X+dx)) }
		if cropHandleY < 0 { r.Min.Y = min(r.Max.Y-1, max(0, r.Min.Y+dy)) }
		if cropHandleY > 0 { r.Max.Y = max(r.Min.Y+1, min(p.origH, r.Max.Y+dy)) }
	} else {
		x0, y0 := int(math.Round(cropAnchor.X)), int(math.Round(cropAnchor.Y))
		r = image.Rect(x0, y0, x, y)
	}
	r = r.Intersect(image.Rect(0, 0, p.origW, p.origH))
	if r == cropDraft { return }
	cropDraft = r
	// Do not lay out or repaint the entire window at mouse-move frequency.
	call(user,"InvalidateRect",canvas,0,0)
	invalidateArea(reviewProperties,R(S(10),S(30),S(154),S(22)))
}
func cropEnd(pt point) {
	cropMove(pt)
	cropDragging = false
	if cropDraft.Empty() { cropDraft = cropBefore }
	call(user, "ReleaseCapture")
	redraw()
}
func cropSizeText() string {
	r := cropRegion()
	if r.Empty() { return "Drag a crop rectangle" }
	return fmt.Sprintf("%d × %d px", r.Dx(), r.Dy())
}
func cropScreen(p *pixels, d rectF) (rectF, bool) {
	if !reviewMode || reviewTool != "crop" || p == nil || p.origW <= 0 || p.origH <= 0 { return rectF{}, false }
	r := cropRegion()
	if r.Empty() { return rectF{}, false }
	sx, sy := (d.R-d.L)/float32(p.origW), (d.B-d.T)/float32(p.origH)
	return rectF{d.L+float32(r.Min.X)*sx, d.T+float32(r.Min.Y)*sy, d.L+float32(r.Max.X)*sx, d.T+float32(r.Max.Y)*sy}, true
}
func cropOutside(d, r rectF) []rectF {
	return []rectF{{d.L,d.T,d.R,r.T},{d.L,r.B,d.R,d.B},{d.L,r.T,r.L,r.B},{r.R,r.T,d.R,r.B}}
}
func cropHandles(r rectF) []rectF {
	s := float32(S(4))
	var out []rectF
	for i, x := range []float32{r.L,(r.L+r.R)/2,r.R} {
		for j, y := range []float32{r.T,(r.T+r.B)/2,r.B} {
			if i == 1 && j == 1 { continue }
			out = append(out, rectF{x-s,y-s,x+s,y+s})
		}
	}
	return out
}
func drawCropGPU(p *pixels, d rectF) {
	r, ok := cropScreen(p,d)
	if !ok { return }
	c := rgba(0, .58)
	var b uintptr
	if failed(com(target, 8, ptr(&c), 0, ptr(&b))) || b == 0 { return }
	defer com(b,2)
	for _, v := range cropOutside(d,r) { if v.R>v.L && v.B>v.T { com(target,17,ptr(&v),b) } }
	c = rgba(uint32(rgb(36,199,230)),1)
	com(b,8,ptr(&c))
	com(target,16,ptr(&r),b,f32(1.5),0)
	if reviewTool == "crop" { for _, v := range cropHandles(r) { com(target,17,ptr(&v),b) } }
}
func drawCropCPU(dc uintptr,p *pixels,d rectF) {
	r,ok := cropScreen(p,d)
	if !ok { return }
	rr := func(v rectF) rect { return R(int(v.L),int(v.T),max(0,int(v.R-v.L)),max(0,int(v.B-v.T))) }
	for _,v := range cropOutside(d,r) { if v.R>v.L && v.B>v.T { fill(dc,rr(v),rgb(24,24,26)) } }
	stroke(dc,rr(r),rgb(36,199,230))
	if reviewTool == "crop" { for _,v := range cropHandles(r) { fill(dc,rr(v),rgb(36,199,230)) } }
}
// Composite first, then crop, so existing marks remain aligned. Cropped 4K
// exports fit the cropped image rather than resizing the uncropped canvas.
func cropExportPixels(p *pixels,r image.Rectangle, bounded bool) *pixels {
	if p == nil || p.w != p.origW || p.h != p.origH { return nil }
	r = r.Intersect(image.Rect(0,0,p.w,p.h))
	if r.Empty() { return nil }
	w,h := r.Dx(),r.Dy()
	tw,th := w,h
	if bounded { tw,th = fitExport(w,h,3840,2160) }
	out := &pixels{w:tw,h:th,origW:tw,origH:th,data:make([]byte,tw*th*4)}
	if tw == w && th == h {
		for y:=0;y<h;y++ { i:=((r.Min.Y+y)*p.w+r.Min.X)*4; copy(out.data[y*w*4:(y+1)*w*4],p.data[i:i+w*4]) }
		return out
	}
	parallelRange(th,tw*th,func(start,end int) {
		for y:=start;y<end;y++ {
			sy:=math.Max(0,math.Min(float64(h-1),(float64(y)+.5)*float64(h)/float64(th)-.5))
			y0:=int(sy); y1:=min(h-1,y0+1); fy:=sy-float64(y0)
			for x:=0;x<tw;x++ {
				sx:=math.Max(0,math.Min(float64(w-1),(float64(x)+.5)*float64(w)/float64(tw)-.5))
				x0:=int(sx); x1:=min(w-1,x0+1); fx:=sx-float64(x0)
				a:=((r.Min.Y+y0)*p.w+r.Min.X+x0)*4; b:=((r.Min.Y+y0)*p.w+r.Min.X+x1)*4
				c:=((r.Min.Y+y1)*p.w+r.Min.X+x0)*4; d:=((r.Min.Y+y1)*p.w+r.Min.X+x1)*4
				i:=(y*tw+x)*4
				for k:=0;k<4;k++ { out.data[i+k]=byte(math.Round((float64(p.data[a+k])*(1-fx)+float64(p.data[b+k])*fx)*(1-fy)+(float64(p.data[c+k])*(1-fx)+float64(p.data[d+k])*fx)*fy)) }
			}
		}
	})
	return out
}
