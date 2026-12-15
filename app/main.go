//go:build windows

package main

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user                            = syscall.NewLazyDLL("user32.dll")
	gdi                             = syscall.NewLazyDLL("gdi32.dll")
	kernel                          = syscall.NewLazyDLL("kernel32.dll")
	shell                           = syscall.NewLazyDLL("shell32.dll")
	dlg                             = syscall.NewLazyDLL("comdlg32.dll")
	ole                             = syscall.NewLazyDLL("ole32.dll")
	d2d                             = syscall.NewLazyDLL("d2d1.dll")
	hwnd, canvas, instance          uintptr
	dpi                             = 96
	font, smallFont, titleFont      uintptr
	width, height, cw, ch           int
	current                         string
	files                           []string
	index                           = -1
	fullscreen                      bool
	oldStyle                        uintptr
	oldPlacement                    windowPlacement
	zoom                            = 1.0
	panX, panY                      float64
	dragging                        bool
	dragButton                      uintptr
	freePan                         = true
	rightPanMoved                   bool
	rightPanStart                   point
	fitEnabled, hdrFillEnabled      bool
	actualEnabled                   bool
	savedZoom, savedPanX, savedPanY float64
	copyBusy                        bool
	copyStatus                      string
	last                            point
	hover                           string
	buttons                         []hit
)
var procCache sync.Map

//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, a ...uintptr) uintptr {
	k := d.Name + "!" + name
	v, ok := procCache.Load(k)
	if !ok {
		v, _ = procCache.LoadOrStore(k, d.NewProc(name))
	}
	r, _, _ := v.(*syscall.LazyProc).Call(a...)
	return r
}
func u(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return ptr(p) }

// Only UI small structs/strings use ptr. Worker uses direct pointer arguments.
var retained [256]unsafe.Pointer
var ri uint8

//go:noinline
func ptr[T any](p *T) uintptr {
	retained[ri] = unsafe.Pointer(p)
	ri++
	return uintptr(unsafe.Pointer(p))
}
func n(v int) uintptr         { return uintptr(int64(v)) }
func rgb(r, g, b int) uintptr { return uintptr(r | g<<8 | b<<16) }
func S(v int) int             { return (v*dpi + 48) / 96 }
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }

func R(x, y, w, h int) rect        { return rect{int32(x), int32(y), int32(x + w), int32(y + h)} }
func (r rect) w() int              { return int(r.R - r.L) }
func (r rect) h() int              { return int(r.B - r.T) }
func (r rect) inside(p point) bool { return p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B }
func intersect(a, b rect) rect {
	return rect{int32(max(int(a.L), int(b.L))), int32(max(int(a.T), int(b.T))), int32(min(int(a.R), int(b.R))), int32(min(int(a.B), int(b.B)))}
}
func xy(l uintptr) point { return point{int32(int16(l & 65535)), int32(int16((l >> 16) & 65535))} }

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

//go:uintptrescapes
func com(obj uintptr, i int, args ...uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	v := *(*uintptr)(unsafe.Pointer(obj))
	f := *(*uintptr)(unsafe.Pointer(v + uintptr(i)*unsafe.Sizeof(uintptr(0))))
	a := append([]uintptr{obj}, args...)
	r, _, _ := syscall.SyscallN(f, a...)
	return r
}
func failed(v uintptr) bool { return int32(v) < 0 }

var ext = map[string]bool{".pdf": true, ".exr": true, ".hdr": true, ".hdri": true, ".rgbe": true, ".pic": true, ".nrw": true, ".srf": true, ".sr2": true, ".pef": true, ".srw": true, ".rwl": true, ".3fr": true, ".iiq": true, ".erf": true, ".mrw": true, ".kdc": true, ".mos": true, ".x3f": true, ".jpg": true, ".jpeg": true, ".jpe": true, ".jfif": true, ".png": true, ".bmp": true, ".dib": true, ".gif": true, ".tif": true, ".tiff": true, ".ico": true, ".webp": true, ".heic": true, ".heif": true, ".avif": true, ".wdp": true, ".jxr": true, ".tga": true, ".psd": true, ".psb": true, ".dds": true, ".dpx": true, ".cin": true, ".dng": true, ".cr2": true, ".cr3": true, ".nef": true, ".arw": true, ".raf": true, ".orf": true, ".rw2": true}

func natural(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if a[i] >= '0' && a[i] <= '9' && b[j] >= '0' && b[j] <= '9' {
			k, l := i, j
			for k < len(a) && a[k] >= '0' && a[k] <= '9' {
				k++
			}
			for l < len(b) && b[l] >= '0' && b[l] <= '9' {
				l++
			}
			x, y := strings.TrimLeft(a[i:k], "0"), strings.TrimLeft(b[j:l], "0")
			if len(x) != len(y) {
				return len(x) < len(y)
			}
			if x != y {
				return x < y
			}
			if k-i != l-j {
				return k-i < l-j
			}
			i, j = k, l
		} else {
			if a[i] != b[j] {
				return a[i] < b[j]
			}
			i++
			j++
		}
	}
	return len(a) < len(b)
}

type hit struct {
	r           rect
	action, tip string
	enabled     bool
}

var bg = rgb(24, 24, 24)
var bar = rgb(32, 32, 32)
var lineColor = rgb(58, 58, 58)
var fg = rgb(242, 242, 242)
var muted = rgb(164, 164, 164)
var accent = rgb(36, 199, 230)

// Initial background only: use the existing chrome and Direct2D clear colors.
// The registered class brushes live for the lifetime of the process.
var startupChromeBrush, startupCanvasBrush uintptr
var startupPainting = true

func paintStartupBackground(h, dc, brush uintptr) {
	if !startupPainting || dc == 0 || brush == 0 {
		return
	}
	var r rect
	if call(user, "GetClientRect", h, ptr(&r)) != 0 {
		call(user, "FillRect", dc, ptr(&r), brush)
	}
}

func fill(dc uintptr, r rect, c uintptr) {
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	b := call(gdi, "CreateSolidBrush", c)
	call(user, "FillRect", dc, ptr(&r), b)
	call(gdi, "DeleteObject", b)
}
func stroke(dc uintptr, r rect, c uintptr) {
	b := call(gdi, "CreateSolidBrush", c)
	call(user, "FrameRect", dc, ptr(&r), b)
	call(gdi, "DeleteObject", b)
}
func text(dc uintptr, r rect, s string, c, ft uintptr, align uintptr) {
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	call(gdi, "SelectObject", dc, ft)
	call(gdi, "SetTextColor", dc, c)
	call(gdi, "SetBkMode", dc, 1)
	call(user, "DrawTextW", dc, u(s), n(-1), ptr(&r), align|0x20|4|0x8000|0x800)
}
func penLine(dc uintptr, c uintptr, th int, ps ...point) {
	if len(ps) < 2 {
		return
	}
	pen := call(gdi, "CreatePen", 0, n(max(1, S(th))), c)
	old := call(gdi, "SelectObject", dc, pen)
	call(gdi, "MoveToEx", dc, n(int(ps[0].X)), n(int(ps[0].Y)), 0)
	for _, p := range ps[1:] {
		call(gdi, "LineTo", dc, n(int(p.X)), n(int(p.Y)))
	}
	call(gdi, "SelectObject", dc, old)
	call(gdi, "DeleteObject", pen)
}
func icon(dc uintptr, x, y int, name string, c uintptr) {
	if vectorIcon(dc, x, y, name, c) {
		return
	}
	p := func(a, b int) point { return point{int32(x + S(a)), int32(y + S(b))} }
	l := func(v ...point) { penLine(dc, c, 1, v...) }
	box := func(a, b, w, h int) { stroke(dc, R(x+S(a), y+S(b), S(w), S(h)), c) }
	switch name {
	case "wheelnav":
		l(p(-9,-4),p(-6,-9),p(-1,-9),p(2,-4),p(2,4),p(-1,9),p(-6,9),p(-9,4),p(-9,-4))
		l(p(-4,-5),p(-4,-1));l(p(5,-3),p(7,-6),p(10,-3));l(p(5,3),p(7,6),p(10,3))
	case "contactsheet":
		box(-9,-9,7,7);box(2,-9,7,7);box(-9,2,7,7);box(2,2,7,7)
	case "panorama":
		// Fine globe outline with a meridian and equator.
		for _, rx := range []float64{9,4} {
			var pts []point
			for i:=0;i<=32;i++ {
				a:=float64(i)*2*math.Pi/32
				pts=append(pts,point{int32(x+int(math.Round(rx*float64(dpi)/96*math.Cos(a)))),int32(y+int(math.Round(float64(S(9))*math.Sin(a))))})
			}
			penLine(dc,c,1,pts...)
		}
		l(p(-9,0),p(9,0))
	case "rvpen":
		l(p(-8, 8), p(-6, 2), p(5, -9), p(9, -5), p(-2, 6), p(-8, 8))
		l(p(2, -6), p(6, -2))
	case "rvhand":
		l(p(-5, 0), p(-5, -6), p(-2, -6), p(-2, 0), p(-2, -9), p(1, -9), p(1, 0), p(1, -6), p(4, -6), p(4, 0), p(4, -4), p(7, -4), p(7, 4), p(3, 8), p(-3, 8), p(-8, 2), p(-5, 0))
	case "rvpan":
		l(p(-5, 7), p(-9, 0), p(-6, -2), p(-3, 2), p(-3, -8), p(0, -9), p(1, -3), p(3, -7), p(5, -6), p(5, -1), p(8, -4), p(9, -2), p(8, 5), p(4, 9), p(-3, 9), p(-5, 7))
	case "rvarrow":
		l(p(-8, 7), p(8, -7))
		l(p(0, -7), p(8, -7), p(8, 1))
	case "rvline":
		l(p(-8, 7), p(8, -7))
	case "rvconvert":
		l(p(-8, 7), p(8, -7))
		l(p(0, -7), p(8, -7), p(8, 1))
		l(p(-8, -4), p(-3, -4))
		l(p(-5, -6), p(-5, -2))
	case "rvedit":
		l(p(-8, -7), p(2, -7))
		l(p(-3, -7), p(-3, 7))
		l(p(-6, 7), p(0, 7))
		l(p(1, 7), p(3, 2), p(7, -2), p(10, 1), p(6, 5), p(1, 7))
	case "rvcrop":
		l(p(-5,-9), p(-5,5), p(9,5))
		l(p(-9,-5), p(5,-5), p(5,9))
	case "rvbox":
		box(-8, -7, 16, 14)
	case "rvellipse":
		l(p(-9, 0), p(-7, -5), p(-3, -7), p(3, -7), p(7, -5), p(9, 0), p(7, 5), p(3, 7), p(-3, 7), p(-7, 5), p(-9, 0))
	case "rvtext":
		l(p(-7, -7), p(7, -7))
		l(p(0, -7), p(0, 8))
		l(p(-4, 8), p(4, 8))
	case "rvpin":
		l(p(-7, -3), p(-5, -8), p(5, -8), p(7, -3), p(5, 3), p(0, 9), p(-5, 3), p(-7, -3))
		l(p(-1, -4), p(1, -6), p(1, 1))
	case "rveraser":
		l(p(-8, 1), p(1, -8), p(8, -1), p(-1, 8), p(-8, 1))
		l(p(-4, -3), p(3, 4))
		l(p(-1, 8), p(9, 8))
	case "rvundo":
		l(p(-8, -2), p(-3, -7))
		l(p(-8, -2), p(-3, 3))
		l(p(-8, -2), p(3, -2), p(7, 2), p(7, 7))
	case "rvredo":
		l(p(8, -2), p(3, -7))
		l(p(8, -2), p(3, 3))
		l(p(8, -2), p(-3, -2), p(-7, 2), p(-7, 7))
	case "rvexport":
		l(p(0, -9), p(0, 4))
		l(p(-5, -1), p(0, 4), p(5, -1))
		l(p(-8, 4), p(-8, 8), p(8, 8), p(8, 4))
	case "rvcopy":
		box(-4, -4, 12, 13)
		l(p(-7, 5), p(-9, 5), p(-9, -9), p(3, -9), p(3, -6))
	case "open":
		l(p(-10, -6), p(-2, -6), p(0, -3), p(10, -3), p(8, 7), p(-10, 7), p(-10, -6))
		l(p(-10, -1), p(8, -1))
	case "prev":
		l(p(4, -8), p(-4, 0), p(4, 8))
	case "next":
		l(p(-4, -8), p(4, 0), p(-4, 8))
	case "rotate":
		l(p(-6, -5), p(-3, -8), p(4, -8), p(8, -4), p(8, 3), p(4, 7), p(-3, 7), p(-7, 3))
		l(p(-7, -9), p(-7, -3), p(-1, -3))
	case "crop":
		l(p(-5, -10), p(-5, 5), p(10, 5))
		l(p(-10, -5), p(5, -5), p(5, 10))
	case "flip":
		l(p(0, -10), p(0, 10))
		l(p(-3, -7), p(-9, 6), p(-3, 6), p(-3, -7))
		l(p(3, -7), p(9, 6), p(3, 6), p(3, -7))
	case "delete":
		l(p(-9, -6), p(9, -6))
		l(p(-3, -9), p(3, -9))
		l(p(-6, -5), p(-5, 8), p(5, 8), p(6, -5))
		l(p(-2, -3), p(-2, 5))
		l(p(2, -3), p(2, 5))
	case "info":
		box(-8, -8, 16, 16)
		l(p(0, -1), p(0, 5))
		l(p(0, -5), p(0, -4))
	case "play":
		l(p(-5, -8), p(8, 0), p(-5, 8), p(-5, -8))
	case "pause":
		l(p(-4, -7), p(-4, 7))
		l(p(4, -7), p(4, 7))
	case "full":
		l(p(-9, -2), p(-9, -9), p(-2, -9))
		l(p(2, -9), p(9, -9), p(9, -2))
		l(p(9, 2), p(9, 9), p(2, 9))
		l(p(-2, 9), p(-9, 9), p(-9, 2))
	case "strip":
		box(-9, -7, 18, 14)
		l(p(-9, 2), p(9, 2))
		l(p(-3, 2), p(-3, 7))
		l(p(3, 2), p(3, 7))
	case "minus", "plus":
		// Filled, pixel-aligned rectangles: perfectly centered, identical arm lengths.
		r := S(6)
		t := max(1, S(1))
		fill(dc, R(x-r, y-t/2, 2*r+1, t), c)
		if name == "plus" {
			fill(dc, R(x-t/2, y-r, t, 2*r+1), c)
		}
	case "actual":
		text(dc, R(x-S(17), y-S(12), S(34), S(24)), "1:1", c, font, 1)
	case "fit":
		box(-9, -7, 18, 14)
		l(p(-5, -3), p(5, -3), p(5, 3), p(-5, 3), p(-5, -3))
	case "more":
		for _, a := range []int{-6, 0, 6} {
			fill(dc, R(x+S(a)-S(1), y-S(1), S(3), S(3)), c)
		}
	case "save":
		box(-8, -8, 16, 16)
		box(-4, -8, 8, 6)
		box(-5, 2, 10, 6)
	case "close":
		l(p(-6, -6), p(6, 6))
		l(p(6, -6), p(-6, 6))
	case "check":
		l(p(-7, 0), p(-2, 5), p(8, -5))
	}
}
func button(dc uintptr, r rect, act, ico, label, tip string, en bool) {
	buttons = append(buttons, hit{r, act, tip, en})
	active := en && ((act == "hdrcontact" && contactActive()) || (act == "hdrpanorama" && panoramaActive()) || (act == "wheelnav" && wheelNavigate) || reviewActive(act) || (act == "fit" && fitEnabled && !actualEnabled && !hdrFillEnabled) || (act == "fill" && hdrFillEnabled && !actualEnabled) || (act == "actual" && actualEnabled))
	if active {
		roundFill(dc, r, rgb(31, 57, 65), 5)
		stroke(dc, r, accent)
	} else if en && hover == act {
		roundFill(dc, r, rgb(43, 43, 46), 5)
	}
	c := fg
	if active {
		c = accent
	}
	if !en {
		c = rgb(100, 100, 100)
	}
	x := int(r.L) + r.w()/2
	if label != "" && ico == "" {
		text(dc, r, label, c, font, 1)
	} else if label != "" {
		x = int(r.L) + S(18)
		text(dc, R(int(r.L)+S(34), int(r.T), r.w()-S(36), r.h()), label, c, font, 0)
	}
	icon(dc, x, int(r.T)+r.h()/2, ico, c)
}

// OFN_DONTADDTORECENT: do not add selected files to Windows Recent Documents.
const ofnDontAddToRecent uint32 = 0x02000000

type openFileName struct {
	Size                                         uint32
	Owner, Instance, Filter, Custom              uintptr
	MaxCustom, FilterIndex                       uint32
	File                                         uintptr
	MaxFile                                      uint32
	FileTitle                                    uintptr
	MaxFileTitle                                 uint32
	InitialDir, Title                            uintptr
	Flags                                        uint32
	FileOffset, FileExtension                    uint16
	DefExt, CustomData, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx                           uint32
}

func fonts() {
	for _, f := range []uintptr{font, smallFont, titleFont} {
		if f != 0 {
			call(gdi, "DeleteObject", f)
		}
	}
	makeF := func(h, w int) uintptr {
		return call(gdi, "CreateFontW", n(-S(h)), 0, 0, 0, n(w), 0, 0, 0, 1, 0, 0, 5, 0, u("Segoe UI"))
	}
	font = makeF(12, 400)
	smallFont = makeF(12, 400)
	titleFont = makeF(20, 600)
}

type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type wndClass struct {
	Size, Style                                                    uint32
	Proc                                                           uintptr
	ClsExtra, WndExtra                                             int32
	Instance, Icon, Cursor, Background, Menu, ClassName, IconSmall uintptr
}
type msg struct {
	Wnd     uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type windowPlacement struct {
	Len, Flags, Show uint32
	Min, Max         point
	Normal           rect
}

// Windows Imaging Component: all decoding happens on background OS threads.
type pixels struct {
	w, h, origW, origH int
	data               []byte
	source             []byte
	fileSize           int64
	info               os.FileInfo
	linear             *linearImage
	rawPreview         bool
	pdfCount           int
}
type request struct {
	path string
	full bool
	look colorLook
	overscan bool
	panorama bool
	pdfPage int
}
type result struct {
	req          request
	p            *pixels
	paths        []string
	exrInfo      map[string]os.FileInfo
	folder       bool
	epoch        int
	copy         bool
	clipboard    uintptr
	review       bool
	reviewStatus string
	notes        *notesResult
	deletion     *deleteResult
	startupDirectory bool
	pdfError string
}

var results = make(chan result, 16)
var jobs = map[request]bool{}
var cache = map[request]*pixels{}
var touched = map[request]uint64{}
var bad = map[request]bool{}
var clock uint64
var epoch int
var direction = 1
var idleFull bool
var previewLimit = 2560
var factory, target uintptr
var textures = map[request]uintptr{}
var gpuBytes = map[request]int64{}
var displayed string
var targetW, targetH int
var shutting bool

const doneMsg = 0x8001
const maxFullPixels = 100000000
const ramBudget = int64(512 << 20)
const gpuBudget = int64(192 << 20)

func decode(q request, limit int) *pixels {
	return decodeSized(q, limit, 0, 0)
}

func decodeSized(q request, limit, maxW, maxH int) *pixels {
	if isPDF(q.path) {return pdfDecode(q,limit,maxW,maxH)}
	if isHDR(q.path) {
		return decodeColor(q, limit, maxW, maxH)
	}
	var p *pixels
	if isOwnSDR(q.path) {
		p = decodeOwnSDR(q, limit, maxW, maxH)
	}
	if p == nil {
		p = decodeWIC(q, limit, maxW, maxH)
	}
	if p == nil && isRaw(q.path) {
		p = rawPixels(q, limit, maxW, maxH)
	}
	return sdrPixels(q, p)
}
func decodeWIC(q request, limit, maxW, maxH int) *pixels {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr := call(ole, "CoInitializeEx", 0, 0)
	if failed(hr) {
		return nil
	}
	defer call(ole, "CoUninitialize")
	cls := guid{0xcacaf262, 0x9370, 0x4615, [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
	iid := guid{0xec5ec8a9, 0xc395, 0x4314, [8]byte{0x9c, 0x77, 0x54, 0xd7, 0xa9, 0x35, 0xff, 0x70}}
	var f, dec, src, meta, rot, scaler, conv uintptr
	if failed(call(ole, "CoCreateInstance", uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&f)))) || f == 0 {
		return nil
	}
	defer com(f, 2)
	path, e := syscall.UTF16PtrFromString(q.path)
	if e != nil {
		return nil
	}
	if failed(com(f, 3, uintptr(unsafe.Pointer(path)), 0, 0x80000000, 0, uintptr(unsafe.Pointer(&dec)))) || dec == 0 {
		return nil
	}
	defer com(dec, 2)
	if failed(com(dec, 13, 0, uintptr(unsafe.Pointer(&src)))) || src == 0 {
		return nil
	}
	defer com(src, 2)
	source := src
	// EXIF orientation from JPEG/TIFF and other common WIC metadata paths.
	if !failed(com(src, 8, uintptr(unsafe.Pointer(&meta)))) && meta != 0 {
		orientation := 0
		for _, name := range []string{"/app1/ifd/{ushort=274}", "/ifd/{ushort=274}", "/eXIf/ifd/{ushort=274}"} {
			key, _ := syscall.UTF16PtrFromString(name)
			var val [24]byte
			if !failed(com(meta, 5, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&val[0])))) {
				vt := *(*uint16)(unsafe.Pointer(&val[0]))
				if vt == 18 || vt == 2 || vt == 19 || vt == 3 {
					orientation = int(*(*uint16)(unsafe.Pointer(&val[8])))
				}
				call(ole, "PropVariantClear", uintptr(unsafe.Pointer(&val[0])))
				if orientation > 0 {
					break
				}
			}
		}
		com(meta, 2)
		modes := map[int]uintptr{2: 8, 3: 2, 4: 16, 5: 9, 6: 1, 7: 17, 8: 3}
		if mode, ok := modes[orientation]; ok && !failed(com(f, 13, uintptr(unsafe.Pointer(&rot)))) && rot != 0 {
			defer com(rot, 2)
			if !failed(com(rot, 8, source, mode)) {
				source = rot
			}
		}
	}
	var ow, oh uint32
	if failed(com(source, 3, uintptr(unsafe.Pointer(&ow)), uintptr(unsafe.Pointer(&oh)))) || ow == 0 || oh == 0 {
		return nil
	}
	w, h := int(ow), int(oh)
	if maxW > 0 && maxH > 0 {
		w, h = fitExport(w, h, maxW, maxH)
	} else if !q.full && max(w, h) > limit {
		r := float64(limit) / float64(max(w, h))
		w, h = max(1, int(float64(w)*r+.5)), max(1, int(float64(h)*r+.5))
	}
	if w != int(ow) || h != int(oh) {
		if failed(com(f, 11, uintptr(unsafe.Pointer(&scaler)))) || scaler == 0 {
			return nil
		}
		defer com(scaler, 2)
		if failed(com(scaler, 8, source, uintptr(w), uintptr(h), 3)) {
			return nil
		}
		source = scaler
	}
	if int64(w)*int64(h) > maxFullPixels {
		return nil
	}
	if failed(com(f, 10, uintptr(unsafe.Pointer(&conv)))) || conv == 0 {
		return nil
	}
	defer com(conv, 2)
	format := guid{0x6fddc324, 0x4e03, 0x4bfe, [8]byte{0xb1, 0x85, 0x3d, 0x77, 0x76, 0x8d, 0xc9, 0x10}}
	if failed(com(conv, 8, source, uintptr(unsafe.Pointer(&format)), 0, 0, 0, 0)) {
		return nil
	}
	data := make([]byte, w*h*4)
	if failed(com(conv, 7, 0, uintptr(w*4), uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])))) {
		return nil
	}
	runtime.KeepAlive(data)
	var fileSize int64 = -1
	st, err := os.Lstat(q.path)
	if err == nil {
		fileSize = st.Size()
	}
	return &pixels{w: w, h: h, origW: int(ow), origH: int(oh), data: data, fileSize: fileSize, info: st}
}
func launch(q request) {
	if q.path == "" || pendingDeletes[docKey(q.path)] || bad[q] {return}
	if cache[q]!=nil {
		if q.path==current {touch(q)}
		return
	}
	if jobs[q] || len(jobs)>=2 {return}
	sourceKey, linear := cachedLinear(q)
	if linear!=nil && isEXR(q.path) {
		// Selecting the explicit name of the default AOV (e.g. RGB)
		// should not rerender or upload the same pixels.
		oldLook,newLook:=sourceKey.look,q.look
		oldLook.Layer="";newLook.Layer=""
		if oldLook==newLook {
			cache[q]=linear
			if t:=textures[sourceKey];t!=0 {
				textures[q]=t;gpuBytes[q]=gpuBytes[sourceKey]
				delete(textures,sourceKey);delete(gpuBytes,sourceKey)
			}
			delete(cache,sourceKey);delete(touched,sourceKey)
			touch(q)
			return
		}
	}
	var sdr *pixels
	if !isHDR(q.path) {
		sdr = cachedSDR(q)
	}
	if isHDR(q.path) && linear == nil {
		for k := range jobs {
			if k.path == q.path && k.full == q.full && k.look.Layer == q.look.Layer && k.overscan == q.overscan && k.panorama == q.panorama {
				return
			}
		}
	}
	jobs[q] = true
	if isPDF(q.path) && sdr==nil {
		ctx,done:=pdfJobContext(q)
		h,lim:=hwnd,previewLimit
		session:=activePDF
		// Separate PDFium processes: consecutive pages can decode concurrently.
		if q.pdfPage%2==1 && activePDF!=nil {
			if parallelPDF==nil {parallelPDF=newPDFSession(q.path);parallelPDF.wanted.Store(int32(pdfTarget()))}
			session=parallelPDF
		}
		w,hBound:=pdfPreviewBounds(q.full,lim,cw,ch)
		go func(){
			p,detail:=session.decodeInternal(ctx,q,lim,w,hBound,true)
			done()
			results<-result{req:q,p:p,pdfError:detail}
			call(user,"PostMessageW",h,doneMsg,0,0)
		}()
		return
	}
	h := hwnd
	lim := previewLimit
	if isHDR(q.path) {
		lim = min(lim, max(1920, min(2560, max(cw, ch))))
	}
	if q.panorama { lim = 4096 }
	go func() {
		var p *pixels
		if linear != nil {
			if isEXR(q.path) {p=linearPixelsCached(q,linear)} else {p=linearPixels(q,linear.linear)}
		} else if sdr != nil {
			p = sdrPixels(q, sdr)
		} else {
			p = decode(q, lim)
		}
		results <- result{req: q, p: p}
		call(user, "PostMessageW", h, doneMsg, 0, 0)
	}()
}
func touch(q request) { clock++; touched[q] = clock }
func dropTexture(q request) {
	if t := textures[q]; t != 0 {
		com(t, 2)
	}
	delete(textures, q)
	delete(gpuBytes, q)
}
func remove(q request) { dropTexture(q); delete(cache, q); delete(touched, q) }
func trimCache() {
	for cacheMemory(cache) > ramBudget || len(cache) > 15 {
		var oldest request
		age := ^uint64(0)
		for q := range cache {
			if (q.path == current || q.path == displayed) && q == req(q.path, q.full) {
				continue
			}
			if touched[q] < age {
				oldest = q
				age = touched[q]
			}
		}
		if oldest.path == "" {
			break
		}
		remove(oldest)
	}
}
func currentPixels() *pixels {
	if p := cache[req(current, false)]; p != nil {
		return p
	}
	return cache[req(current, true)]
}
func fit(p *pixels) float64 {
	if p == nil {
		return 1
	}
	w,h := viewAnchorSize(p)
	if hdrFillEnabled {
		return fillScale(cw, ch, w, h)
	}
	return fitScale(cw, ch, w, h, fitEnabled)
}
func scale(p *pixels) float64 {
	if actualEnabled {
		return 1
	}
	return fit(p) * zoom
}
func wantFull(p *pixels) bool {
	return p != nil && needsOriginal(p.w, p.h, p.origW, p.origH, scale(p))
}
func schedule() {
	if shutting || current == "" || contactActive() {
		return
	}
	q := req(current, false)
	if isPDF(current) && pendingPDFPage>=0 {
		target:=q;target.pdfPage=pendingPDFPage
		if cache[target]==nil && !bad[target] {launch(target);return}
		pendingPDFPage=-1
		setPDFPage(target.pdfPage)
		return
	}
	launch(q)
	// Initial command-line decode owns the foreground. Defer neighbour and
	// original-resolution work until after the first window paint.
	if startupPainting || panoramaActive() { return }
	p := currentPixels()
	if p != nil && wantFull(p) {
		launch(req(current, true))
	}
	if p == nil {return}
	if isPDF(current) {
		// Alternate workers by page parity. Never queue speculative work
		// behind a busy worker or repeatedly evict pages under RAM pressure.
		if activePDF==nil || wantFull(p) && cache[req(current,true)]==nil {return}
		for _,d:=range []int{1,2,-1,3,4} {
			if len(jobs)>=2 {break}
			page:=pdfPage+d*pdfDirection
			if page<0||page>=pdfPageCount {continue}
			near:=q;near.pdfPage=page
			if cache[near]!=nil||bad[near] {continue}
			busy:=false
			for k:=range jobs {if k.path==current && k.pdfPage%2==page%2 {busy=true}}
			if busy {continue}
			w,h:=pdfPreviewBounds(false,previewLimit,cw,ch)
			cost:=int64(w)*int64(h)*4
			if near.look.Channel!="" {cost*=2}
			if cacheMemory(cache)+int64(len(jobs)+1)*cost>ramBudget {break}
			launch(near)
		}
		return
	}
	for _, d := range []int{direction, -direction, 2 * direction, 3 * direction} {
		j := index + d
		if j >= 0 && j < len(files) && len(jobs) == 0 && canPrefetch(files[j], p) {
			launch(req(files[j], false))
		}
	}
	// Keep one worker free for an immediate foreground request.
	if idleFull && !isHDR(current) && len(jobs) == 0 && p.w != p.origW && int64(p.origW)*int64(p.origH) <= 32000000 {
		launch(req(current, true))
	}
}
func handleResults() {
	for {
		select {
		case r := <-results:
			if r.deletion != nil {
				receiveDeletion(r.deletion)
				continue
			}
			if r.notes != nil {
				receiveNotes(*r.notes)
				continue
			}
			if r.review {
				reviewBusy = false
				if r.clipboard != 0 && putClipboard(r.clipboard) {
					r.reviewStatus = "Annotated image copied"
				}
				setCopyStatus(r.reviewStatus, true)
				continue
			}
			if r.copy {
				copyBusy = false
				if r.clipboard != 0 && putClipboard(r.clipboard) {
					setCopyStatus("Image copied", true)
				} else {
					setCopyStatus("Could not copy image", true)
				}
				continue
			}
			if r.folder {
				if r.epoch == epoch {
					for path,info:=range r.exrInfo {invalidateEXRRevision(path,info)}
					folderScanPending = false
					files = filterDeletedPaths(r.paths, scanExcluded, pendingDeletes)
					scanExcluded = map[string]bool{}
					index = -1
					for i, p := range files {
						if strings.EqualFold(p, current) {
							index = i
							break
						}
					}
					if index < 0 && current != "" {
						files = append(files, current)
						index = len(files) - 1
					} else if current == "" && len(files) > 0 && scanAnchor != "" {
						i := sort.Search(len(files), func(i int) bool { return !natural(filepath.Base(files[i]), filepath.Base(scanAnchor)) })
						if i >= len(files) {
							i = len(files) - 1
						}
						showPath(files[i])
					}
					scanAnchor = ""
				}
				continue
			}
			delete(jobs, r.req)
			startNextDelete()
			if discardedJobs[r.req] {
				delete(discardedJobs, r.req)
				continue
			}
			if r.startupDirectory {
				// A directory may have an image extension. Preserve the normal folder-open behavior.
				if strings.EqualFold(current,r.req.path) {openPath(r.req.path)}
				continue
			}
			if r.pdfError==errPDFSuperseded.Error() {continue}
			if isPDF(current) && r.req==req(current,false) {pdfErrorDetail=r.pdfError}
			if r.p == nil {
				bad[r.req] = true
			} else {
				if isEXR(r.req.path) {invalidateEXRRevision(r.req.path,r.p.info)}
				cache[r.req] = r.p
				touch(r.req)
			}
			if r.req.path == current && r.req == req(current, r.req.full) && r.p != nil {
				displayed = current
				if isPDF(current) {pdfPageCount=r.p.pdfCount}
				startupMark("first_decode_ready")
				if isHDR(current) {
					for k := range cache {
						if k.path == current && k.full == r.req.full && k != r.req && (k.look.Layer == r.req.look.Layer || (isEXR(current) && cache[k].linear!=nil && cache[k].linear==r.p.linear)) && k.overscan == r.req.overscan && k.panorama == r.req.panorama {
							remove(k)
						}
					}
				}
			}
		default:
			trimCache()
			schedule()
			redraw()
			return
		}
	}
}
func openPath(path string) {openPathWithDropGrace(path,false)}
func openPathWithDropGrace(path string,dropped bool) {
	path = strings.Trim(path, "\"")
	if a, e := filepath.Abs(path); e == nil {
		path = a
	}
	fi, statErr := os.Stat(path)
	if statErr == nil && fi.IsDir() {
		entries, _ := os.ReadDir(path)
		names := []string{}
		for _, f := range entries {
			if !f.IsDir() && ext[strings.ToLower(filepath.Ext(f.Name()))] {
				names = append(names, f.Name())
			}
		}
		sort.Slice(names, func(i, j int) bool { return natural(names[i], names[j]) })
		if len(names) == 0 {
			return
		}
		path = filepath.Join(path, names[0])
		fi=nil // metadata belongs to the directory, not the selected file
	}
	warm:=dropped && current=="" && !reviewMode && !contactActive() && !panoramaActive()
	if warm {armDropLoadingGrace(path)}
	openResolvedPath(path,fi,statErr)
	if warm && current!="" {ensureTarget()}
}

func openResolvedPath(path string,fi os.FileInfo,statErr error) {
	changed:=false
	if isEXR(path)&&statErr==nil&&fi!=nil {changed=invalidateEXRRevision(path,fi)}
	if pendingDeletes[docKey(path)] || current != "" && strings.EqualFold(current, path) {
		if changed {schedule();redraw()}
		if isPDF(path)&&bad[req(current,false)] {delete(bad,req(current,false));pdfErrorDetail="";schedule();redraw()}
		return
	}
	if current == "" || !strings.EqualFold(folderDir, filepath.Dir(path)) {
		epoch++
		folderScanPending = true
		folderDir = filepath.Dir(path)
		scanAnchor = ""
		scanExcluded = map[string]bool{}
		for k := range pendingDeletes {
			scanExcluded[k] = true
		}
		e := epoch
		h := hwnd
		files = []string{path}
		index = 0
		dir := filepath.Dir(path)
		// Directory entries on Windows already contain size and timestamp;
		// Info() returns those fields without another network file lookup.
		watch:=make(map[string]bool)
		for q:=range cache {if isEXR(q.path)&&strings.EqualFold(filepath.Dir(q.path),dir){watch[docKey(q.path)]=true}}
		go func() {
			entries, _ := os.ReadDir(dir)
			a := []string{}
			observed:=make(map[string]os.FileInfo)
			for _, f := range entries {
				if !f.IsDir() && (ext[strings.ToLower(filepath.Ext(f.Name()))] || strings.EqualFold(f.Name(), filepath.Base(path))) {
					p:=filepath.Join(dir,f.Name())
					a=append(a,p)
					if watch[docKey(p)] {
						if info,err:=f.Info();err==nil {observed[p]=info}
					}
				}
			}
			sort.Slice(a, func(i, j int) bool { return natural(filepath.Base(a[i]), filepath.Base(a[j])) })
			results <- result{folder: true, paths: a, exrInfo:observed, epoch: e}
			call(user, "PostMessageW", h, doneMsg, 0, 0)
		}()
	}
	showPath(path)
}

func showPath(path string) {
	if pendingDeletes[docKey(path)] {
		return
	}
	if contactActive() {closeContact()}
	if panoramaActive() {closePanorama()}
	if reviewTool == "crop" { finishCrop(false) }
	finishInline(true)
	cancelMark()
	selectedIndex = -1
	selectedGroup = nil
	wasHDR := isHDR(current)
	if isPDF(current) || isPDF(path) {
		cancelPDFJobs()
		pdfPage,pdfPageCount=0,0
		pdfErrorDetail=""
		if isPDF(path) {
			for q:=range cache {if q.path==path {remove(q)}}
			for q:=range bad {if q.path==path {delete(bad,q)}}
		}
	}
	wasEmpty := current == ""
	endHDRDrag()
	current = path
	if isHDR(current) {
		look = lookForPath(current)
	}
	inspectSample = pixelReadout{}
	index = -1
	for i, f := range files {
		if strings.EqualFold(f, path) {
			index = i
			current = f
			break
		}
	}
	if index < 0 {
		files = append(files, current)
		index = len(files) - 1
	}
	if isPDF(current) {activePDF=newPDFSession(current);pdfDirection=1}
	reviewView.open()
	if reviewMode {
		doc()
	} else {
		requestNotes()
	}
	clearTiles()
	idleFull = false
	call(user, "SetTimer", hwnd, 1, 450, 0)
	zoom = 1
	actualEnabled = false
	panX = 0
	panY = 0
	delete(bad, req(current, false))
	if currentPixels() != nil {
		displayed = current
		touch(req(current, false))
	}
	refreshTitleLabel()
	if wasEmpty || wasHDR != isHDR(current) {
		resizeCanvas()
	}
	schedule()
	redraw()
}
func step(d int) {
	if isPDF(current) {setPDFPage(pdfTarget()+d);return}
	j := index + d
	if j >= 0 && j < len(files) {
		if d>0 {direction=1} else {direction=-1}
		showPath(files[j])
	}
}
func redraw() {
	layoutReviewPanels()
	invalidateReviewPanels()
	invalidateChrome()
	if panoramaActive() {pano.invalidate();return}
	if canvas != 0 {
		call(user, "InvalidateRect", canvas, 0, 0)
	}
}

// Direct2D HWND render target, GPU by default. CPU fallback only if unavailable.
type sizeU struct{ W, H uint32 }
type rectF struct{ L, T, R, B float32 }
type renderProps struct {
	Kind, Format, Alpha uint32
	DpiX, DpiY          float32
	Usage, Level        uint32
}
type hwndProps struct {
	Wnd     uintptr
	Size    sizeU
	Options uint32
}
type bitmapProps struct {
	Format, Alpha uint32
	DpiX, DpiY    float32
}

func sizeArg(w, h int) uintptr { return uintptr(uint64(uint32(w)) | uint64(uint32(h))<<32) }
func releaseTarget() {
	clearTiles()
	for q := range textures {
		dropTexture(q)
	}
	if target != 0 {
		com(target, 2)
		target = 0
	}
	targetW, targetH = 0, 0
}
func ensureTarget() bool {
	if cw < 1 || ch < 1 {
		return false
	}
	if factory == 0 {
		iid := guid{0x06152247, 0x6f50, 0x465a, [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
		if failed(call(d2d, "D2D1CreateFactory", 0, ptr(&iid), 0, ptr(&factory))) || factory == 0 {
			return false
		}
	}
	if target == 0 {
		rp := renderProps{Kind: 0, DpiX: 96, DpiY: 96}
		hp := hwndProps{Wnd: canvas, Size: sizeU{uint32(cw), uint32(ch)}, Options: 2}
		if failed(com(factory, 14, ptr(&rp), ptr(&hp), ptr(&target))) || target == 0 {
			return false
		}
		targetW, targetH = cw, ch
	}
	if targetW != cw || targetH != ch {
		sz := sizeU{uint32(cw), uint32(ch)}
		if failed(com(target, 58, ptr(&sz))) {
			releaseTarget()
			return false
		}
		targetW, targetH = cw, ch
	}
	return true
}
func upload(q request, p *pixels) uintptr {
	if t := textures[q]; t != 0 {
		touch(q)
		return t
	}
	if target == 0 || p == nil {
		return 0
	}
	maxSize := int(com(target, 55))
	if p.w > maxSize || p.h > maxSize {
		return 0
	}
	size := int64(len(p.data))
	if size > gpuBudget || (q.full && !isHDR(q.path) && size > 32<<20) {
		return 0
	}
	var total int64
	for _, v := range gpuBytes {
		total += v
	}
	for total+size > gpuBudget && len(textures) > 0 {
		var oldest request
		age := ^uint64(0)
		for k := range textures {
			if k.path == current && !k.full && k==req(current,false) {
				continue
			}
			if touched[k] < age {
				oldest = k
				age = touched[k]
			}
		}
		if oldest.path == "" {
			break
		}
		total -= gpuBytes[oldest]
		dropTexture(oldest)
	}
	// Avoid a giant texture; large originals are rendered by clipped tiles.
	if total+size > gpuBudget {
		return 0
	}
	props := bitmapProps{87, 1, 96, 96}
	var t uintptr
	if failed(com(target, 4, sizeArg(p.w, p.h), uintptr(unsafe.Pointer(&p.data[0])), uintptr(p.w*4), ptr(&props), ptr(&t))) || t == 0 {
		return 0
	}
	runtime.KeepAlive(p)
	textures[q] = t
	gpuBytes[q] = size
	touch(q)
	return t
}
func imageRect(p *pixels) rectF {
	s := scale(p)
	w, h := float64(p.origW)*s, float64(p.origH)*s
	aw,ah := viewAnchorSize(p)
	ox,oy := viewAnchorOffset(p)
	x, y := (float64(cw)-float64(aw)*s)/2+panX-float64(ox)*s, (float64(ch)-float64(ah)*s)/2+panY-float64(oy)*s
	if math.Abs(s-1) < 1e-9 {
		x = math.Round(x)
		y = math.Round(y)
	}
	return rectF{float32(x), float32(y), float32(x + w), float32(y + h)}
}
func drawBitmap(t uintptr, d *rectF) { com(target, 26, t, ptr(d), uintptr(math.Float32bits(1)), 1, 0) }

// Render only visible 1024-pixel tiles for originals exceeding GPU texture/budget limits.
type tileKey struct {
	q    request
	x, y int
}

var tileTextures = map[tileKey]uintptr{}
var tilePath string

func clearTiles() {
	for k, t := range tileTextures {
		com(t, 2)
		delete(tileTextures, k)
	}
	tilePath = ""
}
func drawTiles(q request, p *pixels, d rectF) bool {
	if tilePath != q.path {
		clearTiles()
		tilePath = q.path
	}
	sx := float64(d.R-d.L) / float64(p.w)
	sy := float64(d.B-d.T) / float64(p.h)
	if sx <= 0 || sy <= 0 {
		return false
	}
	const ts = 1024
	x0 := max(0, int(math.Floor(-float64(d.L)/sx/ts))*ts)
	y0 := max(0, int(math.Floor(-float64(d.T)/sy/ts))*ts)
	x1 := min(p.w, int(math.Ceil((float64(cw)-float64(d.L))/sx)))
	y1 := min(p.h, int(math.Ceil((float64(ch)-float64(d.T))/sy)))
	if x1 <= x0 || y1 <= y0 {
		return true
	}
	if (x1-x0+ts-1)/ts*((y1-y0+ts-1)/ts) > 40 {
		return false
	}
	for k, t := range tileTextures {
		if k.q != q || k.x < x0 || k.y < y0 || k.x >= x1 || k.y >= y1 {
			com(t, 2)
			delete(tileTextures, k)
		}
	}
	atX := func(x int) float32 { return float32(float64(d.L) + float64(x)*sx) }
	atY := func(y int) float32 { return float32(float64(d.T) + float64(y)*sy) }
	for y := y0; y < y1; y += ts {
		for x := x0; x < x1; x += ts {
			k := tileKey{q, x, y}
			t := tileTextures[k]
			w, h := min(ts, p.w-x), min(ts, p.h-y)
			region := paddedTile(x, y, w, h, p.w, p.h)
			if t == 0 {
				props := bitmapProps{87, 1, 96, 96}
				tile := tilePixels(p.data, p.w, region)
				if failed(com(target, 4, sizeArg(region.w, region.h), uintptr(unsafe.Pointer(&tile[0])), uintptr(region.w*4), ptr(&props), ptr(&t))) || t == 0 {
					return false
				}
				runtime.KeepAlive(tile)
				tileTextures[k] = t
			}
			// Shared rounded clip boundaries avoid blending into the background at seams.
			// The bitmap itself extends across that boundary for correct linear sampling.
			clip := rectF{float32(math.Round(float64(atX(x)))), float32(math.Round(float64(atY(y)))), float32(math.Round(float64(atX(x + w)))), float32(math.Round(float64(atY(y + h))))}
			r := rectF{atX(region.x), atY(region.y), atX(region.x + region.w), atY(region.y + region.h)}
			com(target, 45, ptr(&clip), 1) // D2D1_ANTIALIAS_MODE_ALIASED
			drawBitmap(t, &r)
			com(target, 46)
		}
	}
	return true
}
func visible() (request, *pixels) {
	q := req(current, false)
	p := cache[q]
	if p == nil && !isPDF(current) && !isPDF(displayed) && !bad[q] && displayed != "" {
		q, p = oldPreview(current)
		if p == nil {
			q, p = oldPreview(displayed)
		}
	}
	if p == nil {
		return q, nil
	}
	return q, p
}
func renderGPU() bool {
	q, p := visible()
	// Empty and loading states have always used the same GDI fallback.
	// Avoid loading Direct2D and creating a GPU target just to clear it.
	if p==nil || !ensureTarget() {return false}
	drew := false
	fullFailed := false
	com(target, 48)
	color := [4]float32{.075, .075, .075, 1}
	com(target, 47, ptr(&color[0]))
	if p != nil {
		d := imageRect(p)
		clip, cropped := appliedCropScreen(p,d)
		if cropped && q.path == current { com(target,45,ptr(&clip),1) }
		if q == req(current, false) && wantFull(p) {
			fq := req(current, true)
			if full := cache[fq]; full != nil {
				if t := upload(fq, full); t != 0 {
					if len(tileTextures) > 0 {
						clearTiles()
					}
					drawBitmap(t, &d)
					drew = true
				} else {
					drew = drawTiles(fq, full, d)
					fullFailed = !drew
				}
			}
		} else if len(tileTextures) > 0 {
			clearTiles()
		}
		if !drew && !fullFailed {
			if t := upload(q, p); t != 0 {
				drawBitmap(t, &d)
				drew = true
			}
		}
		if drew && q.path == current {
			if q.overscan { drawEXRFrameGPU(p, d) } else if !isEXR(current) || !showEXROverscan || reviewMode { overlay(p, d); drawCropGPU(p,d) }
		}
		if cropped && q.path == current { com(target,46) }
	}
	hr := com(target, 49, 0, 0)
	if failed(hr) {
		clearTiles()
		releaseTarget()
		return false
	}
	return drew
}

type bitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, SizeImage uint32
	XPels, YPels           int32
	ClrUsed, ClrImportant  uint32
}

func renderCPU(dc uintptr) bool {
	fill(dc, R(0, 0, cw, ch), bg)
	q, p := visible()
	if p == nil {
		msg := "Open an image"
		sub := "Drop a file here or press Ctrl + O"
		if current != "" {
			if !bad[req(current,false)] && dropLoadingDeferred(current) {return false}
			msg = "Loading image…"
			if isPDF(current) {msg="Loading PDF page…"}
			sub = ""
			if bad[req(current, false)] {
				msg = "Could not open image"
				sub = "A Windows codec may be missing"
				if isPDF(current) {msg="Could not open PDF page";sub=pdfErrorDetail;if sub=="" {sub="Check the portable PDF helper, PDF password or file validity"}}
				if isHDR(current) {
					sub = "Unsupported HDR/EXR encoding or memory limit"
				}
			}
		}
		if dropTraceActive && msg == "Loading image…" {startupMark("drop_loading_drawn")}
		text(dc, R(0, ch/2-S(42), cw, S(36)), msg, fg, titleFont, 1)
		if isPDF(current) && strings.Contains(sub,"\n") {
			for i,line:=range strings.Split(sub,"\n") {text(dc,R(S(8),ch/2+i*S(28),max(1,cw-S(16)),S(28)),line,muted,font,1)}
		} else {text(dc, R(0, ch/2, cw, S(30)), sub, muted, font, 1)}
		return false
	}
	if q == req(current, false) && wantFull(p) {
		if f := cache[req(current, true)]; f != nil {
			p = f
		}
	}
	d := imageRect(p)
	if clip,ok := appliedCropScreen(p,d); ok && q.path == current {
		state := call(gdi,"SaveDC",dc)
		if state != 0 {
			defer call(gdi,"RestoreDC",dc,state)
			call(gdi,"IntersectClipRect",dc,n(int(clip.L)),n(int(clip.T)),n(int(clip.R)),n(int(clip.B)))
		}
	}
	bi := bitmapInfo{Size: 40, Width: int32(p.w), Height: -int32(p.h), Planes: 1, BitCount: 32}
	call(gdi, "SetStretchBltMode", dc, 4)
	blit:=call(gdi, "StretchDIBits", dc, n(int(d.L)), n(int(d.T)), n(int(d.R-d.L)), n(int(d.B-d.T)), 0, 0, n(p.w), n(p.h), uintptr(unsafe.Pointer(&p.data[0])), ptr(&bi), 0, 0x00cc0020)
	runtime.KeepAlive(p)
	if q.path == current && q.overscan { drawEXRFrameCPU(dc, p, d) }
	if q.path == current && !q.overscan && annotationsVisible() {
		overlayCPU(dc, p, d)
		if reviewMode {
			drawMultiCPU(dc, d, p)
			drawInlineCPU(dc, d, p)
		}
	}
	if q.path == current && !q.overscan { drawCropCPU(dc,p,d) }
	return int32(blit)!=0 && int32(blit)!=-1
}

func resizeCanvas() {
	if canvas == 0 {
		return
	}
	top, bottom := chromeTopHeight(), chromeBottomHeight()
	if fullscreen {
		top, bottom = 0, 0
	}
	vp := reviewViewport(width*96/max(96, dpi), max(1, (height-top-bottom)*96/max(96, dpi)), reviewMode && !fullscreen)
	cw = max(1, width-S(vp.x)-S(184))
	if !reviewMode || fullscreen {
		cw = max(1, width)
	}
	if reviewMode && !fullscreen {
		top += S(42)
	}
	ch = max(1, height-top-bottom)
	call(user, "MoveWindow", canvas, n(S(vp.x)), n(top), n(cw), n(ch), 1)
	resizePanorama()
	if !panoramaActive() && !contactActive() {clampPan()}
	schedule()
	redraw()
}
func chromeTop(dc uintptr)    { drawHDRTop(dc) }
func chromeBottom(dc uintptr) { drawHDRBottom(dc) }
func zoomAt(v float64, pt point) {
	p := currentPixels()
	if p == nil {
		return
	}
	old := relativeZoom(p)
	actualEnabled = false
	zoom = clamp(v, math.Min(0.2, 0.2/fit(p)), math.Max(16, 8/fit(p)))
	ratio := zoom / old
	cx, cy := float64(cw)/2, float64(ch)/2
	panX = float64(pt.X) - cx - (float64(pt.X)-cx-panX)*ratio
	panY = float64(pt.Y) - cy - (float64(pt.Y)-cy-panY)*ratio

	clampPan()
	schedule()
	redraw()
}
func clampPan() {
	// VFX navigation: the canvas is a free workspace, even below fit size.
	// Double middle click always provides a way back to the image center.
	if freePan { return }
	p := currentPixels()
	if p == nil {
		return
	}
	s := scale(p)
	aw,ah := viewAnchorSize(p)
	mx := math.Max(0, (float64(aw)*s-float64(cw))/2)
	my := math.Max(0, (float64(ah)*s-float64(ch))/2)
	panX = clamp(panX, -mx, mx)
	panY = clamp(panY, -my, my)
}
func centerImage() {
	panX, panY = 0, 0
	// Keep zoom, Fit/Fill and 1:1 exactly as they were.
	if canvas != 0 { call(user, "InvalidateRect", canvas, 0, 0) }
}

func rightPanPassedThreshold(start, at point, threshold int) bool {
	dx, dy := int64(at.X)-int64(start.X), int64(at.Y)-int64(start.Y)
	t := int64(max(1, threshold))
	return dx*dx+dy*dy >= t*t
}

func center() point { return point{int32(cw / 2), int32(ch / 2)} }
func relativeZoom(p *pixels) float64 {
	if p == nil {
		return zoom
	}
	return scale(p) / fit(p)
}
func resetZoom() {
	actualEnabled = false
	zoom = 1
	panX = 0
	panY = 0
	schedule()
	redraw()
}
func toggleFit() {
	if hdrFillEnabled {
		hdrFillEnabled = false
		fitEnabled = true
	} else {
		fitEnabled = !fitEnabled
	}
	resetZoom()
}
func toggleActual() {
	if currentPixels() == nil {
		return
	}
	if actualEnabled {
		actualEnabled = false
		zoom, panX, panY = savedZoom, savedPanX, savedPanY
	} else {
		savedZoom, savedPanX, savedPanY = zoom, panX, panY
		oldScale := scale(currentPixels())
		actualEnabled = true
		// Keep the point at the center of the viewport when entering 1:1.
		panX, panY = panX/oldScale, panY/oldScale
	}
	clampPan()
	schedule()
	redraw()
}

// CF_DIBV5 uses straight alpha; WIC rendering buffers are premultiplied BGRA.
func clipboardDIB(p *pixels) uintptr {
	if p == nil || p.w != p.origW || p.h != p.origH {
		return 0
	}
	size := 124 + len(p.data)
	h := call(kernel, "GlobalAlloc", 0x42, uintptr(size))
	if h == 0 {
		return 0
	}
	addr := call(kernel, "GlobalLock", h)
	if addr == 0 {
		call(kernel, "GlobalFree", h)
		return 0
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(addr)), size)
	dibHeader(b[:124], p.w, p.h)
	straightBGRA(b[124:], p.data)
	call(kernel, "GlobalUnlock", h)
	return h
}
func putClipboard(h uintptr) bool {
	if call(user, "OpenClipboard", hwnd) == 0 {
		call(kernel, "GlobalFree", h)
		return false
	}
	defer call(user, "CloseClipboard")
	if call(user, "EmptyClipboard") == 0 || call(user, "SetClipboardData", 17, h) == 0 {
		call(kernel, "GlobalFree", h)
		return false
	}
	return true // Windows now owns the allocation.
}
func setCopyStatus(s string, expire bool) {
	copyStatus = s
	call(user, "KillTimer", hwnd, 2)
	if expire {
		call(user, "SetTimer", hwnd, 2, 2200, 0)
	}
	redraw()
}
func copyImage() {
	if current == "" || copyBusy || reviewBusy {
		return
	}
	path, h := current, hwnd
	fullReq := req(path, true)
	if !isHDR(path) {
		fullReq.look.Channel = ""
	}
	p := cache[fullReq]
	if p == nil {
		if v := cache[req(path, false)]; v != nil && v.w == v.origW && v.h == v.origH {
			p = v
			if !isHDR(path) && v.source != nil {
				copyP := *v
				copyP.data = v.source
				p = &copyP
			}
		}
	}
	copyBusy = true
	setCopyStatus("Copying image…", false)
	go func() {
		if p == nil {
			p = decode(fullReq, 0)
		}
		mem := clipboardDIB(p)
		results <- result{copy: true, clipboard: mem}
		call(user, "PostMessageW", h, doneMsg, 0, 0)
	}()
}
func contextMenu(l uintptr) {
	if contactActive() {contactContextMenu(l);return}
	call(user, "SetFocus", canvas)
	p := xy(l)
	if int32(l) == -1 {
		p = center()
		call(user, "ClientToScreen", canvas, ptr(&p))
	}
	menu := call(user, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer call(user, "DestroyMenu", menu)
	flags := uintptr(0)
	if current == "" || copyBusy {
		flags = 1
	}
	call(user, "AppendMenuW", menu, flags, 1, u("Copy image\tCtrl+C"))
	if !reviewMode && !panoramaActive() && !isPDF(current) {
		call(user, "AppendMenuW", menu, flags, 13, u("Move to Recycle Bin\tDel"))
	}
	if d := activeDoc(); !panoramaActive() && d != nil && len(d.Marks) > 0 {
		fl := uintptr(0)
		if reviewBusy || copyBusy {
			fl = 1
		}
		call(user, "AppendMenuW", menu, fl, 4, u("Copy annotated image\tCtrl+Shift+C"))
		call(user, "AppendMenuW", menu, fl, 5, u("Export annotated image...\tCtrl+E"))
	}
	fl := uintptr(0)
	if reviewMode {
		fl = 8
	}
	call(user, "AppendMenuW", menu, fl, 6, u("Review mode\tM"))
	fl = 0
	if reviewView.auto {
		fl = 8
	}
	call(user, "AppendMenuW", menu, fl, 11, u("Auto-show saved reviews"))
	fl = 0
	if reviewMode || reviewView.show {
		fl = 8
	}
	if current == "" {
		fl |= 1
	}
	call(user, "AppendMenuW", menu, fl, 12, u("Show annotations\tShift+M"))
	if reviewMode {
		if d := activeDoc(); d != nil && len(d.Marks) > 0 {
			call(user, "AppendMenuW", menu, 0, 7, u("Clear all annotations"))
		}
		if len(selectedGroup) > 1 {
			call(user, "AppendMenuW", menu, 0, 10, u("Delete selected objects\tDel"))
		}
		if _, m, ok := selectedMark(); ok {
			if _, yes := convertArrow(m); yes {
				call(user, "AppendMenuW", menu, 0, 8, u("Toggle line / arrow"))
			}
			if m.Kind == "text" || m.Kind == "pin" {
				call(user, "AppendMenuW", menu, 0, 9, u("Edit text\tEnter"))
			}
			call(user, "AppendMenuW", menu, 0, 10, u("Delete selected\tDel"))
		}
	}
	if isPDF(current) {
		if canOpenContact() {call(user,"AppendMenuW",menu,0,19,u("View PDF page contact sheet"))}
		if currentPixels()!=nil && !reviewMode {call(user,"AppendMenuW",menu,0,5,u("Export page as image..."))}
	}
	if isHDR(current) {
		call(user, "AppendMenuW", menu, 0, 14, u("Color / image info..."))
		if canOpenContact() {call(user,"AppendMenuW",menu,0,19,u("View AOV contact sheet"))}
		if canOpenPanorama() {
			label:="View HDRI 360°"
			fl:=uintptr(0)
			if panoramaActive() {label="Return to 2D view";fl=8}
			call(user,"AppendMenuW",menu,fl,17,u(label))
		}
	}
	call(user, "AppendMenuW", menu, 0x800, 0, 0)
	if panoramaActive() {
		call(user,"AppendMenuW",menu,0,18,u("Reset 360° camera"))
	} else {
		flags = 0
		if fitEnabled {
			flags = 8
		}
		call(user, "AppendMenuW", menu, flags, 2, u("Fit to window\tF"))
		flags = 0
		if actualEnabled {
			flags = 8
		}
		if currentPixels() == nil {
			flags |= 1
		}
		call(user, "AppendMenuW", menu, flags, 3, u("Actual size (1:1)\tCtrl+1"))
		flags = 0
		if freePan { flags = 8 }
		call(user, "AppendMenuW", menu, flags, 16, u("Free pan (middle / right drag)"))
		flags=0
		if wheelNavigate {flags=8}
		call(user,"AppendMenuW",menu,flags,22,u("Navigate with mouse wheel (Ctrl+wheel to zoom)"))
	}
	call(user, "AppendMenuW", menu, 0x800, 0, 0)
	appendUpdateMenu(menu)
	call(user, "AppendMenuW", menu, 0, 15, u("About Photo Lite Fast..."))
	switch call(user, "TrackPopupMenu", menu, 0x100|0x80|2, n(int(p.X)), n(int(p.Y)), 0, hwnd, 0) {
	case 1:
		copyImage()
	case 2:
		toggleFit()
	case 3:
		toggleActual()
	case 4:
		exportReview(true)
	case 5:
		exportReview(false)
	case 6:
		toggleReview()
	case 7:
		reviewAction("rvclear")
	case 8:
		reviewAction("rvconvert")
	case 9:
		reviewAction("rvedit")
	case 10:
		reviewAction("rvremove")
	case 11:
		toggleAutoNotes()
	case 12:
		toggleNotesVisibility()
	case 13:
		deleteImage()
	case 14:
		colorMenu()
	case 15:
		showAbout()
	case 16:
		freePan = !freePan
		clampPan()
		redraw()
	case 17:
		openPanorama()
	case 18:
		if panoramaActive() {pano.reset()}
	case 19:
		toggleContact()
	case 22:
		toggleWheelNavigation()
	case updateCheckMenu:
		startUpdateCheck(true)
	case updateAutoMenu:
		toggleAutomaticUpdates()
	}
}
func openDialog() {
	buf := make([]uint16, 32768)
	filter := []uint16{}
	for _, c := range "Images and PDF\x00*.pdf;*.jpg;*.jpeg;*.png;*.webp;*.bmp;*.gif;*.tif;*.tiff;*.heic;*.heif;*.avif;*.ico;*.tga;*.psd;*.psb;*.dds;*.exr;*.dpx;*.cin;*.hdr;*.hdri;*.rgbe;*.pic;*.dng;*.cr2;*.cr3;*.nef;*.nrw;*.arw;*.raf;*.orf;*.rw2;*.pef;*.srw;*.rwl;*.3fr;*.iiq;*.erf;*.mrw;*.kdc;*.mos;*.x3f\x00All files\x00*.*\x00\x00" {
		filter = append(filter, uint16(c))
	}
	f := openFileName{Owner: hwnd, Filter: ptr(&filter[0]), FilterIndex: 1, File: ptr(&buf[0]), MaxFile: uint32(len(buf)), Flags: 0x80000 | 0x800 | 4 | 8 | 0x1000 | ofnDontAddToRecent}
	f.Size = uint32(unsafe.Sizeof(f))
	if call(dlg, "GetOpenFileNameW", ptr(&f)) != 0 {
		openPath(syscall.UTF16ToString(buf))
	}
	runtime.KeepAlive(buf)
	runtime.KeepAlive(filter)
}
func toggleFull() {
	if !fullscreen {
		queueWindowState(hwnd)
	}
	windowRestoring = true
	if !fullscreen {
		oldPlacement.Len = uint32(unsafe.Sizeof(oldPlacement))
		call(user, "GetWindowPlacement", hwnd, ptr(&oldPlacement))
		oldStyle = call(user, "GetWindowLongPtrW", hwnd, n(-16))
		mon := call(user, "MonitorFromWindow", hwnd, 2)
		mi := struct {
			Size          uint32
			Monitor, Work rect
			Flags         uint32
		}{Size: 40}
		call(user, "GetMonitorInfoW", mon, ptr(&mi))
		fullscreen = true
		hideTitleLabel()
		call(user, "SetWindowLongPtrW", hwnd, n(-16), oldStyle&^0x00cf0000)
		call(user, "SetWindowPos", hwnd, 0, n(int(mi.Monitor.L)), n(int(mi.Monitor.T)), n(mi.Monitor.w()), n(mi.Monitor.h()), 0x20|0x40)
	} else {
		fullscreen = false
		call(user, "SetWindowLongPtrW", hwnd, n(-16), oldStyle)
		call(user, "SetWindowPlacement", hwnd, ptr(&oldPlacement))
		call(user, "SetWindowPos", hwnd, 0, 0, 0, 0, 0, 0x20|1|2|4)
	}
	windowRestoring = false
	requestTitleLabel()
	if !fullscreen {
		queueWindowState(hwnd)
	}
	resizeCanvas()
	clampPan()
	schedule()
}
func action(a string) {
	if hdrAction(a) {
		return
	}
	if reviewAction(a) {
		return
	}
	switch a {
	case "wheelnav":
		toggleWheelNavigation()
	case "color":
		colorMenu()
	case "open":
		openDialog()
	case "prev":
		step(-1)
	case "next":
		step(1)
	case "plus":
		zoomAt(relativeZoom(currentPixels())*1.25, center())
	case "minus":
		zoomAt(relativeZoom(currentPixels())/1.25, center())
	case "fit":
		toggleFit()
	case "fill":
		hdrFillEnabled = !hdrFillEnabled
		resetZoom()
	case "actual":
		toggleActual()
	case "copy":
		copyImage()
	case "full":
		toggleFull()
	}
}
func key(v, l uintptr) {
	// Escape closes through the same guarded path as the title-bar X.
	// Ignore autorepeat so cancelling a save prompt cannot reopen it.
	if v == 0x1b {
		if isPDF(current) && contactActive() {toggleContact();return}
		if l&(1<<30) == 0 {call(user,"PostMessageW",hwnd,0x10,0,0)}
		return
	}
	if contactKey(v,l) {return}
	if panoramaKey(v,l) {return}
	if v == 0x2e && !reviewMode {
		if l&(1<<30) == 0 && call(user, "GetKeyState", 0x11)&0x8000 == 0 && call(user, "GetKeyState", 0x10)&0x8000 == 0 {
			deleteImage()
		}
		return
	}
	if current != "" && !reviewMode && l&(1<<30) != 0 && call(user, "GetKeyState", 0x11)&0x8000 == 0 {
		if _, ok := channelShortcut(look, v); ok {
			return
		}
	}
	if v == 0x4f && !reviewMode && isEXR(current) && call(user, "GetKeyState", 0x11)&0x8000 == 0 && call(user, "GetKeyState", 0x12)&0x8000 == 0 && call(user, "GetKeyState", 0x10)&0x8000 == 0 {
		if l&(1<<30) == 0 { toggleEXROverscan() }
		return
	}
	if colorKey(v) {
		return
	}
	if reviewKey(v, l) {
		return
	}
	if l&(1<<30) != 0 && (v == 0x46 || v == 0x48 || v == 0x31 || v == 0x61 || v == 0x7a || v == 0x43) {
		return
	}
	switch v {
	case 0x25, 0x21:
		if isPDF(current) && call(user,"GetKeyState",0x11)&0x8000!=0 {if index>0 {showPath(files[index-1])};return}
		step(-1)
	case 0x27, 0x22, 0x20:
		if isPDF(current) && call(user,"GetKeyState",0x11)&0x8000!=0 {if index>=0&&index+1<len(files) {showPath(files[index+1])};return}
		step(1)
	case 0x24:
		if isPDF(current) {setPDFPage(0);return}
		if len(files) > 0 {
			showPath(files[0])
		}
	case 0x23:
		if isPDF(current) {setPDFPage(pdfPageCount-1);return}
		if len(files) > 0 {
			showPath(files[len(files)-1])
		}
	case 0x7a:
		toggleFull()
	case 0x6b, 0xbb:
		action("plus")
	case 0x6d, 0xbd:
		action("minus")
	case 0x30, 0x60:
		resetZoom()
	case 0x31, 0x61:
		action("actual")
	case 0x46:
		action("fit")
	case 0x48:
		hdrFillEnabled = false
		fitEnabled = false
		resetZoom()
	case 0x43:
		if call(user, "GetKeyState", 0x11)&0x8000 != 0 {
			copyImage()
		}
	case 0x4f:
		if call(user, "GetKeyState", 0x11)&0x8000 != 0 {
			openDialog()
		}
	}
}
func drop(w uintptr) {
	l := call(shell, "DragQueryFileW", w, 0, 0, 0)
	if l > 0 {
		b := make([]uint16, l+1)
		call(shell, "DragQueryFileW", w, 0, ptr(&b[0]), l+1)
		call(shell, "DragFinish", w)
		path:=syscall.UTF16ToString(b)
		beginDropTrace()
		if !openEmptySDRDrop(path) {openPathWithDropGrace(path,true)}
		return
	}
	call(shell, "DragFinish", w)
}
func canvasProc(h, m, w, l uintptr) uintptr {
	if contactActive() {
		switch m {
		case 0x14: return 1
		case 0x0f:
			var ps paintStruct
			dc:=call(user,"BeginPaint",h,ptr(&ps))
			paintContact(dc)
			call(user,"EndPaint",h,ptr(&ps))
			return 0
		case 0x201:
			call(user,"SetFocus",h)
			contactSelect(xy(l));return 0
		case 0x203,0x204,0x206,0x207,0x208,0x209,0x200: return 0
		case 0x205: return call(user,"DefWindowProcW",h,m,w,l)
		case 0x20a:
			contactWheel(w);return 0
		case 0x100:
			key(w,l);return 0
		}
	}
	switch m {
	case 0x20:
		if dragging && l&0xffff == 1 && (dragButton == 0x207 || dragButton == 0x204 && rightPanMoved) {
			call(user,"SetCursor",call(user,"LoadCursorW",0,32646))
			return 1
		}
		if reviewMode && l&0xffff == 1 {
			if reviewTool == "eraser" {
				call(user, "SetCursor", reviewEraserCursor())
				return 1
			}
			id := uintptr(32512)
			switch reviewTool {
			case "text":
				id = 32513
			case "hand":
				id = 32649
			case "pen", "eraser", "pin", "line", "arrow", "box", "ellipse":
				id = 32515
			}
			call(user, "SetCursor", call(user, "LoadCursorW", 0, id))
			return 1
		}
	case 0x14:
		if !panoramaActive() {paintStartupBackground(h, w, startupCanvasBrush)}
		return 1
	case 0x0f:
		var ps paintStruct
		dc := call(user, "BeginPaint", h, ptr(&ps))
		drawn:=false
		if !panoramaActive() {
			paintStartupBackground(h, dc, startupCanvasBrush)
			drawn=renderGPU()
			if !drawn {drawn=renderCPU(dc)}
		}
		call(user, "EndPaint", h, ptr(&ps))
		// The regular paint path does not inspect the cache a second time.
		if drawn&&startupTracePath!=""&&!startupTraceFlushed && call(user,"IsWindowVisible",hwnd)!=0 {
			q,p:=visible()
			if p!=nil&&q.path==current {
				startupMark("first_image_drawn")
				if !startupPainting {startupFlush()}
			}
		}
		return 0
	case 0x100:
		key(w, l)
		return 0
	case 0x204, 0x206: // Right down / double down; distinguish a click from a drag.
		if !freePan || currentPixels() == nil { break }
		if dragging || cropDragging || draft != nil || erasing || marqueeActive || groupMoving || inlineSelecting { return 0 }
		finishInline(true)
		call(user,"SetFocus",h)
		dragButton, dragging, rightPanMoved = 0x204, true, false
		rightPanStart = xy(l)
		last = rightPanStart
		call(user,"SetCapture",h)
		return 0
	case 0x205: // Right up: a normal click opens the existing context menu.
		if dragging && dragButton == 0x204 {
			at := xy(l)
			if rightPanMoved || rightPanPassedThreshold(rightPanStart,at,S(4)) {
				rightPanMoved = true
				panX += float64(at.X-last.X)
				panY += float64(at.Y-last.Y)
				call(user,"InvalidateRect",h,0,0)
			}
			moved := rightPanMoved
			dragging, dragButton, rightPanMoved = false, 0, false
			call(user,"ReleaseCapture")
			if !moved {
				// Let Windows synthesize WM_CONTEXTMENU for an ordinary click.
				return call(user,"DefWindowProcW",h,m,w,l)
			}
			return 0
		}
		if dragging || cropDragging || draft != nil || erasing || marqueeActive || groupMoving || inlineSelecting { return 0 }
		break
	case 0x209: // Middle double click: re-center, never reset zoom.
		if cropDragging || draft != nil || erasing || marqueeActive || groupMoving || inlineSelecting || (dragging && dragButton != 0x207) { return 0 }
		if dragging {
			dragging, dragButton = false, 0
			call(user,"ReleaseCapture")
		}
		centerImage()
		return 0
	case 0x201, 0x207:
		if m == 0x201 && inlineClick(xy(l)) {
			return 0
		}
		finishInline(true)
		call(user, "SetFocus", h)
		if m == 0x201 && cropBegin(xy(l)) { return 0 }
		if m == 0x201 && beginMark(xy(l)) {
			return 0
		}
		if draft != nil || erasing || marqueeActive || groupMoving || cropDragging {
			return 0
		}
		if dragging {
			return 0
		}
		dragButton = m
		dragging = true
		last = xy(l)
		call(user, "SetCapture", h)
		return 0
	case 0x202, 0x208:
		if m == 0x202 && cropDragging { cropEnd(xy(l)); return 0 }
		if m == 0x202 && inlineSelecting {
			inlineDrag(xy(l))
			inlineSelecting = false
			call(user, "ReleaseCapture")
			return 0
		}
		if m == 0x202 && (marqueeActive || groupMoving) {
			endMultiDrag(xy(l))
			return 0
		}
		if m == 0x202 && erasing {
			eraseAt(xy(l))
			finishErase(true)
			return 0
		}
		if m == 0x202 && draft != nil {
			endMark(xy(l))
			return 0
		}
		if dragButton+1 != m {
			return 0
		}
		dragging = false
		dragButton = 0
		call(user, "ReleaseCapture")
		return 0
	case 0x203:
		if reviewMode && reviewTool == "eraser" {
			if !erasing {
				beginMark(xy(l))
			}
			return 0
		}
		if inlineEdit != 0 && inlineWord(xy(l)) {
			return 0
		}
		cancelMark()
		if editMark(xy(l)) {
			return 0
		}
		if reviewMode {
			if reviewTool == "pan" {
				if a, ok := screenToMark(xy(l), false); ok {
					s := scale(currentPixels())
					startInline(mark{Kind: "text", Points: []reviewPoint{a}, Color: reviewColor, Width: float64(S(reviewWidth)) / s, FontSize: float64(S(reviewFontSize)) / s, Font: reviewFontStyle}, -1)
				}
			}
			return 0
		}
		toggleFull()
		return 0
	case 0x215:
		if cropDragging { cropDragging = false; cropDraft = cropBefore; redraw() }
		inlineSelecting = false
		if marqueeActive || groupMoving {
			cancelMultiDrag()
		}
		if erasing {
			finishErase(false)
		}
		if draft != nil {
			draft = nil
			movingIndex = -1
			editingPoint = -1
			resizingCorner = -1
			redraw()
		}
		dragging = false
		dragButton = 0
		rightPanMoved = false
		return 0
	case 0x1f: // WM_CANCELMODE
		if dragging {
			dragging, dragButton, rightPanMoved = false,0,false
			call(user,"ReleaseCapture")
			return 0
		}
		break
	case 0x200:
		if cropDragging { cropMove(xy(l)); return 0 }
		if inspectColor && current != "" {
			trackMouseLeave(h)
		}
		if !dragging && draft == nil && !erasing {
			inspectAt(xy(l))
		}
		if inlineSelecting {
			inlineDrag(xy(l))
			return 0
		}
		if marqueeActive || groupMoving {
			moveMultiDrag(xy(l))
			return 0
		}
		if erasing {
			eraseAt(xy(l))
			return 0
		}
		if draft != nil {
			moveMark(xy(l))
			return 0
		}
		if dragging {
			p := xy(l)
			if dragButton == 0x204 && !rightPanMoved {
				if !rightPanPassedThreshold(rightPanStart,p,S(4)) { return 0 }
				rightPanMoved = true
				call(user,"SetCursor",call(user,"LoadCursorW",0,32646))
			}
			panX += float64(p.X - last.X)
			panY += float64(p.Y - last.Y)
			last = p
			clampPan()
			call(user, "InvalidateRect", h, 0, 0)
		}
		return 0
	case 0x2a3:
		delete(mouseTracking, h)
		clearInspector()
		return 0
	case 0x7b:
		contextMenu(l)
		return 0
	case 0x20a:
		if cropDragging { return 0 }
		if draft != nil || erasing || marqueeActive || groupMoving {
			return 0
		}
		if handleWheelNavigation(w) {return 0}
		p := xy(l)
		call(user, "ScreenToClient", h, ptr(&p))
		delta := float64(int16(w>>16)) / 120
		zoomAt(relativeZoom(currentPixels())*math.Pow(1.18, delta), p)
		return 0
	case 0x233:
		drop(w)
		return 0
	}
	return call(user, "DefWindowProcW", h, m, w, l)
}
func wndProc(h, m, w, l uintptr) uintptr {
	switch m {
	case titleLabelMsg:
		titleLabelPending = false
		refreshTitleLabel()
		return 0
	case 0x86, 0x6, 0x18: // WM_NCACTIVATE, WM_ACTIVATE, WM_SHOWWINDOW
		result := call(user, "DefWindowProcW", h, m, w, l)
		requestTitleLabel()
		return result
	case 0x14:
		paintStartupBackground(h, w, startupChromeBrush)
		return 1
	case 0x111:
		if l == inlineEdit && w>>16 == 0x300 {
			call(user, "InvalidateRect", canvas, 0, 0)
			return 0
		}
		return call(user, "DefWindowProcW", h, m, w, l)
	case 3: // WM_MOVE
		requestTitleLabel()
		queueWindowState(h)
		return 0
	case 0x232: // WM_EXITSIZEMOVE: save once at the end of an interactive move/resize.
		if windowStateReady && !windowRestoring && !fullscreen {
			flushWindowState(h)
		}
		return 0
	case 5:
		if w == 1 {
			hideTitleLabel()
		} else {
			requestTitleLabel()
		}
		finishInline(true)
		width = int(l & 65535)
		height = int(l >> 16 & 65535)
		resizeCanvas()
		queueWindowState(h)
		return 0
	case 0x24:
		if l != 0 {
			a := (*[5]point)(unsafe.Pointer(l))
			a[3] = point{int32(S(720)), int32(S(500))}
		}
		return 0
	case 0x2e0:
		dpi = int(w & 65535)
		fonts()
		r := (*rect)(unsafe.Pointer(l))
		if !windowRestoring {
			call(user, "SetWindowPos", h, 0, n(int(r.L)), n(int(r.T)), n(r.w()), n(r.h()), 4|0x10)
		}
		resizeCanvas()
		requestTitleLabel()
		queueWindowState(h)
		return 0
	case 0x0f:
		var ps paintStruct
		dc := call(user, "BeginPaint", h, ptr(&ps))
		paintChrome(dc, ps.Paint)
		call(user, "EndPaint", h, ptr(&ps))
		return 0
	case 0x113:
		if w == 1 {
			call(user, "KillTimer", h, 1)
			idleFull = true
			schedule()
		} else if w == 2 {
			call(user, "KillTimer", h, 2)
			copyStatus = ""
			redraw()
		} else if w == dropLoadingTimer {
			call(user,"KillTimer",h,dropLoadingTimer)
			dropGracePath=""
			redraw()
		} else if w == hdrDragTimer {
			flushHDRDrag()
		} else if w == windowStateTimer {
			flushWindowState(h)
		} else if w == updateTimer {
			call(user,"KillTimer",h,updateTimer)
			// After first paint, and only contact GitHub if the user opted in.
			startBackupCleanup()
			startUpdateCheck(false)
			call(user,"SetTimer",h,updateTimer,3600000,0)
		}
		return 0
	case updateDoneMsg:
		receiveUpdateResult()
		return 0
	case sheetDoneMsg:
		receiveContactTile()
		return 0
	case doneMsg:
		handleResults()
		return 0
	case 0x100:
		key(w, l)
		return 0
	case 0x201:
		if inlineEdit == 0 {
			call(user, "SetFocus", h)
		}
		for _, b := range buttons {
			if b.enabled && b.r.inside(xy(l)) {
				if !startHDRDrag(b.action, xy(l)) {
					action(b.action)
				}
				break
			}
		}
		return 0
	case 0x203:
		if resetHDRAt(xy(l)) {
			return 0
		}
		return 0
	case 0x202:
		if hdrDrag >= 0 {
			updateHDRDrag(xy(l))
			endHDRDrag()
		}
		return 0
	case 0x215, 0x1f:
		endHDRDrag()
		return 0
	case 0x200:
		if hdrDrag >= 0 {
			updateHDRDrag(xy(l))
			return 0
		}
		a := ""
		for _, b := range buttons {
			if b.enabled && b.r.inside(xy(l)) {
				a = b.action
				break
			}
		}
		setChromeHover(a)
		trackMouseLeave(h)
		return 0
	case 0x2a3:
		delete(mouseTracking, h)
		setChromeHover("")
		return 0
	case 0x7b:
		contextMenu(l)
		return 0
	case 0x20a:
		if contactActive() {contactWheel(w);return 0}
		if panoramaActive() {pano.zoom(float64(int16(w>>16))/120);return 0}
		if handleWheelNavigation(w) {return 0}
		p := xy(l)
		call(user, "ScreenToClient", canvas, ptr(&p))
		zoomAt(relativeZoom(currentPixels())*math.Pow(1.18, float64(int16(w>>16))/120), p)
		return 0
	case 0x233:
		drop(w)
		return 0
	case 0x10:
		if updaterDownloading {
			updateMessage("An update is downloading and being verified. Close after it finishes.",0x40)
			return 0
		}
		if len(pendingDeletes) != 0 {
			closeAfterDelete = true
			setCopyStatus("Finishing recycle operations…", false)
			return 0
		}
		if reviewBusy {
			call(user, "MessageBoxW", h, u("An export or copy is still running. Close after it finishes."), u("Review"), 0x40)
			return 0
		}
		finishInline(true)
		if !closeReviewOK() {
			return 0
		}
		flushWindowState(h)
		windowStateReady = false
		call(user, "DestroyWindow", h)
		return 0
	case 2:
		startupFlush()
		shutting = true
		if isPDF(current) {cancelPDFJobs()}
		closeContact()
		closePanorama()
		destroyTitleLabel()
		if uiWrite != 0 {
			com(uiWrite, 2)
		}
		if uiStroke != 0 {
			com(uiStroke, 2)
		}
		clearTiles()
		releaseTarget()
		if factory != 0 {
			com(factory, 2)
		}
		call(user, "PostQuitMessage", 0)
		return 0
	}
	return call(user, "DefWindowProcW", h, m, w, l)
}
func main() {
	runtime.LockOSThread()
	if len(os.Args)>1 && os.Args[1]=="--apply-portable-update" {
		runPortableUpdate(os.Args[2:])
		return
	}
	var cleanupStage string
	if len(os.Args)>=3 && os.Args[1]=="--updated-from" {
		cleanupStage=os.Args[2]
		os.Args=append(os.Args[:1],os.Args[3:]...)
	}
	startStartupTrace()
	startupMark("main")
	startIcons()
	startupMark("icons")
	defer stopIcons()
	if !failed(call(ole, "CoInitializeEx", 0, 2)) {
		defer call(ole, "CoUninitialize")
	}
	startupMark("com")
	if p := user.NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(n(-4))
	}
	instance = call(kernel, "GetModuleHandleW", 0)
	dpi = int(call(user, "GetDpiForSystem"))
	if dpi < 96 {
		dpi = 96
	}
	previewLimit = max(2560, min(4096, max(int(call(user, "GetSystemMetrics", 78)), int(call(user, "GetSystemMetrics", 79)))))
	var initial *initialSDRLoad
	if len(os.Args)>1 {initial=beginInitialSDR(os.Args[1],previewLimit)}
	fonts()
	startupChromeBrush = call(gdi, "CreateSolidBrush", rgb(27, 27, 29))
	startupCanvasBrush = call(gdi, "CreateSolidBrush", rgb(19, 19, 19))
	startupMark("fonts_and_brushes")
	register := func(name string, proc uintptr, style uint32, background uintptr) bool {
		wc := wndClass{Style: style, Background: background, Proc: proc, Instance: instance, Cursor: call(user, "LoadCursorW", 0, 32512), Icon: call(user, "LoadIconW", instance, 1), ClassName: u(name)}
		wc.Size = uint32(unsafe.Sizeof(wc))
		wc.IconSmall = call(user, "LoadImageW", instance, 1, 1, uintptr(call(user, "GetSystemMetrics", 49)), uintptr(call(user, "GetSystemMetrics", 50)), 0x8000)
		if wc.IconSmall == 0 {
			wc.IconSmall = wc.Icon
		}
		return call(user, "RegisterClassExW", ptr(&wc)) != 0
	}
	if !register("FotosFastMain", syscall.NewCallback(wndProc), 11, startupChromeBrush) || !register("FotosFastCanvas", syscall.NewCallback(canvasProc), 11, startupCanvasBrush) || !register("FotosReviewPanel", syscall.NewCallback(reviewPanelProc), 3, 0) {
		return
	}
	startupMark("classes")
	hwnd = call(user, "CreateWindowExW", 0, u("FotosFastMain"), u("Photo Lite Fast"), 0x02cf0000, n(-2147483648), n(-2147483648), n(S(1120)), n(S(740)), 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	// Set the same native dark title bar before creating any child windows.
	dark := int32(1)
	call(syscall.NewLazyDLL("dwmapi.dll"), "DwmSetWindowAttribute", hwnd, 20, ptr(&dark), 4)
	canvas = call(user, "CreateWindowExW", 0, u("FotosFastCanvas"), u(""), 0x54000000, 0, 0, 1, 1, hwnd, 0, instance, 0)
	if canvas == 0 {
		return
	}
	startupMark("native_windows")
	// Panels are created on first use, not while the empty viewer starts.
	startupMark("review_panels")
	call(shell, "DragAcceptFiles", hwnd, 1)
	call(shell, "DragAcceptFiles", canvas, 1)
	resizeCanvas()
	show := restoreInitialWindow(hwnd)
	startupMark("restored_window")
	if initial!=nil {
		startupMark("initial_open_begin")
		// The file decode is already running. No synchronous stat on a NAS.
		openResolvedPath(initial.path,nil,nil)
		initial.window<-hwnd
		startupMark("initial_open_dispatched")
		initial.waitBriefly()
		handleResults()
	}
	call(user, "ShowWindow", hwnd, n(show))
	// Paint the initial invalid regions immediately; do not wait for image I/O.
	call(user, "RedrawWindow", hwnd, 0, 0, 0x80|0x100) // ALLCHILDREN | UPDATENOW
	startupPainting = false
	startupMark("initial_window_painted")
	if len(os.Args)==1 || startupHas("first_image_drawn") {startupFlush()}
	if initial!=nil {schedule()}
	requestTitleLabel()
	windowStateReady = true
	queueWindowState(hwnd)
	call(user, "SetFocus", canvas)
	if len(os.Args) > 1 && initial==nil {
		startupMark("initial_open_begin")
		openPath(os.Args[1])
		startupMark("initial_open_dispatched")
	}
	call(user,"SetTimer",hwnd,updateTimer,15000,0)
	if cleanupStage!="" {go cleanupUpdateHelper(cleanupStage)}
	var m msg
	for int32(call(user, "GetMessageW", ptr(&m), 0, 0, 0)) > 0 {
		// Child controls (including inline text) share the main Escape shortcut.
		// Native modal dialogs retain their own Escape-to-cancel behavior.
		if m.Message == 0x100 && m.W == 0x1b {key(m.W,m.L);continue}
		call(user, "TranslateMessage", ptr(&m))
		call(user, "DispatchMessageW", ptr(&m))
	}
}
