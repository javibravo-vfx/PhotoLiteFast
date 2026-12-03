//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// No graphics context, panorama buffers, timer or worker is created in the
// normal viewer. This process is started only from an explicit menu command.
var panoramaChild atomic.Bool

func canOpenPanorama() bool {
	if !isHDR(current) || reviewMode { return false }
	p := currentPixels()
	if p == nil || p.linear == nil { return false }
	w,h:=p.origW,p.origH
	if f:=p.linear.DisplayWindow; f.valid() {w,h=f.W,f.H}
	return panoramaAspect(w,h)
}

func openPanorama() {
	if !canOpenPanorama() { return }
	if !panoramaChild.CompareAndSwap(false,true) {
		setCopyStatus("A 360° viewer is already open",true)
		return
	}
	exe,err:=os.Executable()
	if err!=nil {panoramaChild.Store(false);setCopyStatus("Could not locate the portable executable",true);return}
	k:=req(current,false).look
	k.Channel="RGB"
	b,err:=json.Marshal(k)
	if err!=nil {panoramaChild.Store(false);return}
	cmd:=exec.Command(exe,"--hdri360",current,string(b))
	cmd.SysProcAttr=&syscall.SysProcAttr{CreationFlags:0x4000} // BELOW_NORMAL_PRIORITY_CLASS
	if err=cmd.Start();err!=nil {
		panoramaChild.Store(false)
		setCopyStatus("Could not launch 360° viewer: "+err.Error(),true)
		return
	}
	go func(){ _=cmd.Wait(); panoramaChild.Store(false) }()
}

type panoramaPFD struct {
	Size, Version uint16
	Flags uint32
	PixelType, ColorBits, RedBits, RedShift, GreenBits, GreenShift, BlueBits, BlueShift, AlphaBits, AlphaShift uint8
	AccumBits, AccumRedBits, AccumGreenBits, AccumBlueBits, AccumAlphaBits, DepthBits, StencilBits, AuxBuffers, LayerType, Reserved uint8
	LayerMask, VisibleMask, DamageMask uint32
}

const panoramaReadyMsg=0x8000+137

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
	path string
	loaded chan *pixels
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
	return nil
}

func (p *panoramaWindow) closeGL() {
	if p.rc!=0 {
		if p.texture!=0 {call(p.gl,"glDeleteTextures",1,ptr(&p.texture))}
		call(p.gl,"wglMakeCurrent",0,0)
		call(p.gl,"wglDeleteContext",p.rc)
		p.rc=0
	}
	if p.dc!=0 {call(user,"ReleaseDC",p.h,p.dc);p.dc=0}
}

func (p *panoramaWindow) install(im *pixels) error {
	if im==nil || !panoramaAspect(im.origW,im.origH) {return fmt.Errorf("could not decode a 2:1 HDRI")}
	var limit int32
	call(p.gl,"glGetIntegerv",0x0d33,ptr(&limit)) // GL_MAX_TEXTURE_SIZE
	w:=panoramaTextureWidth(im.w,int(limit))
	if w<2 {return fmt.Errorf("OpenGL texture size unavailable")}
	h:=w/2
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
	call(p.gl,"glGenTextures",1,ptr(&p.texture))
	if p.texture==0 {return fmt.Errorf("OpenGL texture allocation failed")}
	call(p.gl,"glBindTexture",0x0de1,uintptr(p.texture))
	call(p.gl,"glTexParameteri",0x0de1,0x2801,0x2601) // min: linear
	call(p.gl,"glTexParameteri",0x0de1,0x2800,0x2601) // mag: linear
	call(p.gl,"glTexParameteri",0x0de1,0x2802,0x2901) // repeat across longitude seam
	call(p.gl,"glTexParameteri",0x0de1,0x2803,0x2900) // clamp latitude
	call(p.gl,"glTexImage2D",0x0de1,0,4,uintptr(w),uintptr(h),0,0x1908,0x1401,uintptr(unsafe.Pointer(&buf[0])))
	runtime.KeepAlive(buf)
	if e:=call(p.gl,"glGetError");e!=0 {return fmt.Errorf("OpenGL texture error 0x%x",e)}
	p.vertices,p.indices=panoramaMesh(128,64,h)
	return nil
}

func (p *panoramaWindow) paint() {
	if p.rc==0 || p.w<=0 || p.height<=0 {return}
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
	case panoramaReadyMsg:
		im:=<-p.loaded
		if err:=p.install(im);err!=nil {
			call(user,"MessageBoxW",h,u(err.Error()),u("HDRI 360°"),0x10)
			call(user,"DestroyWindow",h);return 0
		}
		call(user,"SetWindowTextW",h,u("HDRI 360° — "+filepath.Base(p.path)))
		p.invalidate();return 0
	case 0x201,0x204,0x207:
		if p.drag==0 {p.drag=m;p.last=xy(l);call(user,"SetCapture",h)}
		return 0
	case 0x202,0x205,0x208:
		if p.drag!=0 && m==p.drag+1 {p.drag=0;call(user,"ReleaseCapture")}
		return 0
	case 0x203,0x209:
		p.drag=0;call(user,"ReleaseCapture");p.reset();return 0
	case 0x215,0x1f:
		p.drag=0;return 0
	case 0x200:
		if p.drag!=0 {
			q:=xy(l)
			s:=p.fov/float64(max(1,p.height))
			p.yaw=math.Remainder(p.yaw-float64(q.X-p.last.X)*s,360)
			p.pitch=clamp(p.pitch+float64(q.Y-p.last.Y)*s,-89.9,89.9)
			p.last=q;p.invalidate()
		}
		return 0
	case 0x20a:
		p.fov=clamp(p.fov*math.Pow(.85,float64(int16(w>>16))/120),20,110)
		p.invalidate();return 0
	case 0x100:
		switch w {
		case 0x1b:call(user,"DestroyWindow",h)
		case 0x24,0x46:p.reset()
		case 0x25:p.yaw-=5;p.invalidate()
		case 0x27:p.yaw+=5;p.invalidate()
		case 0x26:p.pitch=clamp(p.pitch+5,-89.9,89.9);p.invalidate()
		case 0x28:p.pitch=clamp(p.pitch-5,-89.9,89.9);p.invalidate()
		}
		return 0
	case 0x10:call(user,"DestroyWindow",h);return 0
	case 2:p.closeGL();call(user,"PostQuitMessage",0);return 0
	}
	return call(user,"DefWindowProcW",h,m,w,l)
}

func runPanorama(path,lookJSON string) {
	if !isHDR(path) {return}
	k:=resolvedLookForPath(path,autoViewerLook())
	_ = json.Unmarshal([]byte(lookJSON),&k)
	k.Channel="RGB"
	if proc:=user.NewProc("SetProcessDpiAwarenessContext");proc.Find()==nil {proc.Call(n(-4))}
	instance=call(kernel,"GetModuleHandleW",0)
	dpi=max(96,int(call(user,"GetDpiForSystem")))
	pano=panoramaWindow{path:path,fov:75,loaded:make(chan *pixels,1)}
	wc:=wndClass{Style:0x28,Proc:syscall.NewCallback(panoramaProc),Instance:instance,Cursor:call(user,"LoadCursorW",0,32512),Icon:call(user,"LoadIconW",instance,1),ClassName:u("PhotoLiteFastPanorama")}
	wc.Size=uint32(unsafe.Sizeof(wc))
	if call(user,"RegisterClassExW",ptr(&wc))==0 {return}
	pano.h=call(user,"CreateWindowExW",0,u("PhotoLiteFastPanorama"),u("HDRI 360° — Loading "+filepath.Base(path)),0x02cf0000,n(-2147483648),n(-2147483648),n(S(1080)),n(S(720)),0,0,instance,0)
	if pano.h==0 {return}
	dark:=int32(1)
	call(syscall.NewLazyDLL("dwmapi.dll"),"DwmSetWindowAttribute",pano.h,20,ptr(&dark),4)
	if err:=pano.initGL();err!=nil {
		call(user,"MessageBoxW",pano.h,u(err.Error()),u("HDRI 360°"),0x10)
		call(user,"DestroyWindow",pano.h);return
	}
	var r rect
	call(user,"GetClientRect",pano.h,ptr(&r))
	pano.w,pano.height=r.w(),r.h()
	call(user,"ShowWindow",pano.h,5)
	h:=pano.h
	go func(){
		pano.loaded<-decodeColor(request{path:path,look:k},4096,0,0)
		call(user,"PostMessageW",h,panoramaReadyMsg,0,0)
	}()
	var m msg
	for int32(call(user,"GetMessageW",ptr(&m),0,0,0))>0 {
		call(user,"TranslateMessage",ptr(&m))
		call(user,"DispatchMessageW",ptr(&m))
	}
}
