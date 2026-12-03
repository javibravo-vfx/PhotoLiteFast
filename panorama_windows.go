//go:build windows

package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// The OpenGL child canvas is created only when requested. The ordinary
// Direct2D canvas never receives an OpenGL pixel format.
var panoramaRegistered bool

func panoramaActive() bool { return pano.h != 0 && pano.rc != 0 }

func canOpenPanorama() bool {
	if panoramaActive() { return true }
	if !isHDR(current) || reviewMode || pendingDeletes[docKey(current)] { return false }
	p := hdrImage()
	if p == nil || p.linear == nil { return false }
	w,h:=p.origW,p.origH
	if f:=p.linear.DisplayWindow; f.valid() {w,h=f.W,f.H}
	return panoramaAspect(w,h)
}

func openPanorama() {
	if panoramaActive() { closePanorama(); schedule(); redraw(); return }
	if !canOpenPanorama() { return }
	if contactActive() {closeContact()}
	if !panoramaRegistered {
		wc:=wndClass{Style:0x28,Proc:syscall.NewCallback(panoramaProc),Instance:instance,Cursor:call(user,"LoadCursorW",0,32512),ClassName:u("PhotoLiteFastPanorama")}
		wc.Size=uint32(unsafe.Sizeof(wc))
		if call(user,"RegisterClassExW",ptr(&wc))==0 {
			setCopyStatus("Could not create 360° canvas",true)
			return
		}
		panoramaRegistered=true
	}
	// The cached planar preview is available immediately, unless it contains
	// overscan. Higher-resolution color pixels arrive through the normal worker.
	var preview *pixels
	if p:=currentPixels(); p!=nil && p.linear!=nil && p.linear.ViewWindow==p.linear.DisplayWindow { preview=p }
	pano=panoramaWindow{fov:75,preview:preview}
	pano.h=call(user,"CreateWindowExW",0,u("PhotoLiteFastPanorama"),u(""),0x46000000,0,0,uintptr(cw),uintptr(ch),canvas,0,instance,0)
	if pano.h==0 {setCopyStatus("Could not create 360° canvas",true);pano=panoramaWindow{};return}
	if err:=pano.initGL();err!=nil {
		pano.closeGL()
		call(user,"DestroyWindow",pano.h)
		pano=panoramaWindow{}
		setCopyStatus(err.Error(),true)
		return
	}
	pano.w,pano.height=cw,ch
	inspectSample=pixelReadout{}
	call(shell,"DragAcceptFiles",pano.h,1)
	call(user,"ShowWindow",pano.h,5)
	call(user,"SetFocus",pano.h)
	schedule()
	redraw()
}

func closePanorama() {
	if pano.h==0 {return}
	h:=pano.h
	pano.closeGL()
	call(user,"DestroyWindow",h)
	pano=panoramaWindow{}
	for q:=range cache { if q.panorama {remove(q)} }
	for q:=range jobs { if q.panorama {discardedJobs[q]=true} }
	for q:=range bad { if q.panorama {delete(bad,q)} }
	if !shutting {
		call(user,"SetFocus",canvas)
		call(user,"InvalidateRect",canvas,0,0)
	}
}

func resizePanorama() {
	if panoramaActive() {call(user,"MoveWindow",pano.h,0,0,uintptr(cw),uintptr(ch),1)}
}

func panoramaKey(v,l uintptr) bool {
	if !panoramaActive() {return false}
	if call(user,"GetKeyState",0x11)&0x8000!=0 {return false}
	switch v {
	case 0x1b:
		closePanorama();schedule();redraw()
	case 0x24,0x46,0x48,0x30,0x60:
		pano.reset()
	case 0x25:pano.yaw=math.Remainder(pano.yaw-5,360);pano.invalidate()
	case 0x27:pano.yaw=math.Remainder(pano.yaw+5,360);pano.invalidate()
	case 0x26:pano.pitch=clamp(pano.pitch+5,-89.9,89.9);pano.invalidate()
	case 0x28:pano.pitch=clamp(pano.pitch-5,-89.9,89.9);pano.invalidate()
	case 0x6b,0xbb:pano.zoom(1)
	case 0x6d,0xbd:pano.zoom(-1)
	case 0x4f,0x31,0x61: // planar overscan and 1:1 are not meaningful here
	default:return false
	}
	return true
}

type panoramaPFD struct {
	Size, Version uint16
	Flags uint32
	PixelType, ColorBits, RedBits, RedShift, GreenBits, GreenShift, BlueBits, BlueShift, AlphaBits, AlphaShift uint8
	AccumBits, AccumRedBits, AccumGreenBits, AccumBlueBits, AccumAlphaBits, DepthBits, StencilBits, AuxBuffers, LayerType, Reserved uint8
	LayerMask, VisibleMask, DamageMask uint32
}

type panoramaWindow struct {
	gl *syscall.LazyDLL
	h,dc,rc uintptr
	texture uint32
	vertices []panoramaVertex
	indices []uint16
	w,height int
	yaw,pitch,fov float64
	drag uintptr
	last point
	preview,uploaded *pixels
	failed *pixels
	texW,texH int
	textureLimit int
	noBGRA bool
	rightStart point
	rightMoved bool
}

var pano panoramaWindow

func systemOpenGL() (*syscall.LazyDLL,error) {
	var b [32768]uint16
	l:=int(call(kernel,"GetSystemDirectoryW",ptr(&b[0]),uintptr(len(b))))
	if l<=0 || l>=len(b) {return nil,fmt.Errorf("could not find Windows system directory")}
	d:=syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(b[:l]),"opengl32.dll"))
	if e:=d.Load();e!=nil {return nil,e}
	return d,nil
}

func (p *panoramaWindow) initGL() error {
	var e error
	p.gl,e=systemOpenGL()
	if e!=nil {return e}
	p.dc=call(user,"GetDC",p.h)
	if p.dc==0 {return fmt.Errorf("could not create a window device context")}
	d:=panoramaPFD{Size:uint16(unsafe.Sizeof(panoramaPFD{})),Version:1,Flags:0x25,ColorBits:32,DepthBits:16}
	f:=call(gdi,"ChoosePixelFormat",p.dc,ptr(&d))
	if f==0 || call(gdi,"SetPixelFormat",p.dc,f,ptr(&d))==0 {return fmt.Errorf("OpenGL pixel format unavailable")}
	p.rc=call(p.gl,"wglCreateContext",p.dc)
	if p.rc==0 || call(p.gl,"wglMakeCurrent",p.dc,p.rc)==0 {return fmt.Errorf("OpenGL context unavailable")}
	call(p.gl,"glEnable",0x0de1) // GL_TEXTURE_2D
	call(p.gl,"glEnableClientState",0x8074) // vertex array
	call(p.gl,"glEnableClientState",0x8078) // texture coordinate array
	var limit int32
	call(p.gl,"glGetIntegerv",0x0d33,ptr(&limit))
	p.textureLimit=int(limit)
	return nil
}

func (p *panoramaWindow) closeGL() {
	if p.rc!=0 {
		if p.texture!=0 && call(p.gl,"wglMakeCurrent",p.dc,p.rc)!=0 {call(p.gl,"glDeleteTextures",1,ptr(&p.texture))}
		call(p.gl,"wglMakeCurrent",0,0)
		call(p.gl,"wglDeleteContext",p.rc)
		p.rc=0
	}
	if p.dc!=0 {call(user,"ReleaseDC",p.h,p.dc);p.dc=0}
}

func (p *panoramaWindow) install(im *pixels) error {
	if im==nil || !panoramaAspect(im.origW,im.origH) {return fmt.Errorf("could not decode a 2:1 HDRI")}
	w:=panoramaTextureWidth(im.w,p.textureLimit)
	if w<2 {return fmt.Errorf("OpenGL texture size unavailable")}
	h:=w/2
	if p.texture==0 {
		call(p.gl,"glGenTextures",1,ptr(&p.texture))
		if p.texture==0 {return fmt.Errorf("OpenGL texture allocation failed")}
		call(p.gl,"glBindTexture",0x0de1,uintptr(p.texture))
		call(p.gl,"glTexParameteri",0x0de1,0x2801,0x2601)
		call(p.gl,"glTexParameteri",0x0de1,0x2800,0x2601)
		call(p.gl,"glTexParameteri",0x0de1,0x2802,0x2901)
		call(p.gl,"glTexParameteri",0x0de1,0x2803,0x2900)
	}
	call(p.gl,"glBindTexture",0x0de1,uintptr(p.texture))
	// Most GPU drivers accept the viewer's BGRA directly, with no CPU copy.
	// Fall back to RGBA on the Windows OpenGL 1.1 software implementation.
	upload:=func(data []byte,format uintptr) uintptr {
		if p.texW==w && p.texH==h {
			call(p.gl,"glTexSubImage2D",0x0de1,0,0,0,uintptr(w),uintptr(h),format,0x1401,uintptr(unsafe.Pointer(&data[0])))
		} else {
			call(p.gl,"glTexImage2D",0x0de1,0,4,uintptr(w),uintptr(h),0,format,0x1401,uintptr(unsafe.Pointer(&data[0])))
		}
		runtime.KeepAlive(data)
		return call(p.gl,"glGetError")
	}
	ok:=false
	if im.w==w && im.h==h && !p.noBGRA {
		if err:=upload(im.data,0x80e1);err==0 {ok=true} else {p.noBGRA=true}
	}
	if !ok {
		// OpenGL 1.1 supports RGBA and power-of-two textures even on older drivers.
		// Reformat once; do not reproject or transform the image during navigation.
		buf:=make([]byte,w*h*4)
		for y:=0;y<h;y++ {
			sy:=y*im.h/h
			for x:=0;x<w;x++ {
				i:=(sy*im.w+x*im.w/w)*4;j:=(y*w+x)*4
				buf[j],buf[j+1],buf[j+2],buf[j+3]=im.data[i+2],im.data[i+1],im.data[i],255
			}
		}
		if e:=upload(buf,0x1908);e!=0 {return fmt.Errorf("OpenGL texture error 0x%x",e)}
	}
	if p.texW!=w || p.texH!=h {
		p.vertices,p.indices=panoramaMesh(128,64,h)
		p.texW,p.texH=w,h
	}
	return nil
}

func (p *panoramaWindow) paint() {
	if p.rc==0 || p.w<=0 || p.height<=0 {return}
	if call(p.gl,"wglMakeCurrent",p.dc,p.rc)==0 {return}
	im:=cache[req(current,false)]
	if im==nil && p.uploaded==nil {im=p.preview}
	if im!=nil && im!=p.uploaded && im!=p.failed {
		if err:=p.install(im);err==nil {
			p.uploaded=im;p.preview=nil;p.failed=nil
		} else {
			p.failed=im
			setCopyStatus(err.Error(),true)
		}
	}
	call(p.gl,"glViewport",0,0,uintptr(p.w),uintptr(p.height))
	call(p.gl,"glClear",0x4000)
	if p.texture!=0 && len(p.vertices)>0 && len(p.indices)>0 {
		proj:=panoramaProjection(p.fov,float64(p.w)/float64(p.height))
		view:=panoramaView(p.yaw,p.pitch)
		call(p.gl,"glMatrixMode",0x1701)
		call(p.gl,"glLoadMatrixf",ptr(&proj[0]))
		call(p.gl,"glMatrixMode",0x1700)
		call(p.gl,"glLoadMatrixf",ptr(&view[0]))
		call(p.gl,"glBindTexture",0x0de1,uintptr(p.texture))
		stride:=unsafe.Sizeof(p.vertices[0])
		call(p.gl,"glVertexPointer",3,0x1406,stride,uintptr(unsafe.Pointer(&p.vertices[0].X)))
		call(p.gl,"glTexCoordPointer",2,0x1406,stride,uintptr(unsafe.Pointer(&p.vertices[0].U)))
		call(p.gl,"glDrawElements",4,uintptr(len(p.indices)),0x1403,uintptr(unsafe.Pointer(&p.indices[0])))
		runtime.KeepAlive(p.vertices)
		runtime.KeepAlive(p.indices)
	}
	call(gdi,"SwapBuffers",p.dc)
}

func (p *panoramaWindow) invalidate() {if p.h!=0 {call(user,"InvalidateRect",p.h,0,0)}}
func (p *panoramaWindow) reset() {p.yaw,p.pitch,p.fov=0,0,75;p.invalidate()}
func (p *panoramaWindow) zoom(delta float64) {p.fov=clamp(p.fov*math.Pow(.85,delta),20,110);p.invalidate()}

func panoramaProc(h,m,w,l uintptr) uintptr {
	p:=&pano
	switch m {
	case 0x14: return 1 // no white erase between frames
	case 5:
		p.w,p.height=int(l&65535),int(l>>16&65535)
		p.invalidate();return 0
	case 0x0f:
		var ps paintStruct
		dc:=call(user,"BeginPaint",h,ptr(&ps))
		if p.rc!=0 {p.paint()} else {fill(dc,R(0,0,p.w,p.height),rgb(19,19,19))}
		call(user,"EndPaint",h,ptr(&ps))
		return 0

	case 0x201,0x204,0x207:
		if p.drag==0 {
			call(user,"SetFocus",h)
			p.drag=m;p.last=xy(l);p.rightStart=p.last;p.rightMoved=false
			call(user,"SetCapture",h)
		}
		return 0
	case 0x202,0x205,0x208:
		if p.drag!=0 && m==p.drag+1 {
			click:=m==0x205 && !p.rightMoved && !rightPanPassedThreshold(p.rightStart,xy(l),S(4))
			p.drag=0;call(user,"ReleaseCapture")
			if click {
				q:=xy(l)
				call(user,"ClientToScreen",h,ptr(&q))
				contextMenu(uintptr(uint16(q.X))|uintptr(uint16(q.Y))<<16)
			}
		}
		return 0
	case 0x203,0x209:
		p.drag=0;call(user,"ReleaseCapture");p.reset();return 0
	case 0x215,0x1f:
		p.drag=0;return 0
	case 0x200:
		if p.drag!=0 {
			q:=xy(l)
			if p.drag==0x204 && !p.rightMoved {
				if !rightPanPassedThreshold(p.rightStart,q,S(4)) {return 0}
				p.rightMoved=true
			}
			s:=p.fov/float64(max(1,p.height))
			p.yaw=math.Remainder(p.yaw-float64(q.X-p.last.X)*s,360)
			p.pitch=clamp(p.pitch+float64(q.Y-p.last.Y)*s,-89.9,89.9)
			p.last=q;p.invalidate()
		}
		return 0
	case 0x20a:
		p.zoom(float64(int16(w>>16))/120);return 0
	case 0x100:
		key(w,l);return 0
	case 0x233:
		drop(w);return 0
	case 2:
		p.closeGL();return 0 // never quit the main message loop
	}
	return call(user,"DefWindowProcW",h,m,w,l)
}
