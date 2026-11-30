//go:build windows

package main

import (
	"math"
	"runtime"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf16"
	"unsafe"
)

func liveInlineMark() mark {
	m := inlineMark
	if inlineEdit == 0 {
		return m
	}
	sz := int(call(user, "GetWindowTextLengthW", inlineEdit))
	b := make([]uint16, sz+1)
	call(user, "GetWindowTextW", inlineEdit, ptr(&b[0]), uintptr(len(b)))
	m.Text = strings.ReplaceAll(syscall.UTF16ToString(b), "\r\n", "\n")
	return m
}
func textOrigin(m mark) reviewPoint {
	a := m.Points[0]
	if m.Kind == "pin" {
		a.X += m.FontSize
		a.Y -= m.FontSize * .6
	}
	return a
}
func newReviewLayout(wf uintptr, s string, sz float64, style string, weight uintptr) (uintptr, float64, float64) {
	if wf == 0 {
		return 0, 0, 0
	}
	sz = math.Max(1, sz)
	var f, l uintptr
	family, _ := syscall.UTF16PtrFromString(fontFamily(style))
	locale, _ := syscall.UTF16PtrFromString("en-us")
	if failed(com(wf, 15, uintptr(unsafe.Pointer(family)), 0, weight, 0, 5, f32(sz), uintptr(unsafe.Pointer(locale)), uintptr(unsafe.Pointer(&f)))) || f == 0 {
		return 0, 0, 0
	}
	defer com(f, 2)
	com(f, 5, 1)
	b, e := syscall.UTF16FromString(s)
	if e != nil {
		return 0, 0, 0
	}
	lw := sz * math.Max(4, float64(len(b)+2))
	lh := sz * math.Max(4, float64(strings.Count(s, "\n")+3)*1.5)
	if failed(com(wf, 18, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)-1), f, f32(lw), f32(lh), uintptr(unsafe.Pointer(&l)))) {
		l = 0
	}
	runtime.KeepAlive(b)
	return l, lw, lh
}

type hitMetrics struct {
	Position, Length         uint32
	Left, Top, Width, Height float32
	Bidi, IsText, IsTrimmed  uint32
}

func inlineNativeText() string {
	if inlineEdit == 0 {
		return ""
	}
	sz := int(call(user, "GetWindowTextLengthW", inlineEdit))
	b := make([]uint16, sz+1)
	call(user, "GetWindowTextW", inlineEdit, ptr(&b[0]), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func nativeSelection() (uint32, uint32) {
	var a, b uint32
	call(user, "SendMessageW", inlineEdit, 0xb0, ptr(&a), ptr(&b))
	return a, b
}
func liveLayout() (uintptr, reviewPoint, float64) {
	m := liveInlineMark()
	a := textOrigin(m)
	if uiWrite == 0 {
		uiWrite = newWrite()
	}
	l, _, _ := newReviewLayout(uiWrite, inlineNativeText(), m.FontSize, m.Font, 400)
	return l, a, m.FontSize
}
func inlineClick(pt point) bool {
	i, ok := inlinePosition(pt, true)
	if !ok {
		return false
	}
	inlineAnchor = i
	if call(user, "GetKeyState", 0x10)&0x8000 != 0 {
		a, _ := nativeSelection()
		inlineAnchor = a
	}
	call(user, "SendMessageW", inlineEdit, 0xb1, uintptr(inlineAnchor), uintptr(i))
	call(user, "SetFocus", inlineEdit)
	inlineSelecting = true
	call(user, "SetCapture", canvas)
	call(user, "InvalidateRect", canvas, 0, 0)
	return true
}
func caretBoxes() (a reviewPoint, sz float64, boxes []rectF, caret rectF, ok bool) {
	l, a, sz := liveLayout()
	if l == 0 {
		return a, sz, nil, rectF{}, false
	}
	defer com(l, 2)
	i, j := nativeSelection()
	if j > i {
		b := make([]hitMetrics, 2048)
		var count uint32
		if !failed(com(l, 66, uintptr(i), uintptr(j-i), 0, 0, ptr(&b[0]), uintptr(len(b)), ptr(&count))) {
			for _, h := range b[:min(int(count), len(b))] {
				boxes = append(boxes, rectF{h.Left, h.Top, h.Left + h.Width, h.Top + h.Height})
			}
		}
	}
	var x, y float32
	var h hitMetrics
	if failed(com(l, 65, uintptr(j), 0, ptr(&x), ptr(&y), ptr(&h))) {
		x = 0
		y = 0
		h.Height = float32(sz * 1.25)
	}
	if h.Height < 1 {
		h.Height = float32(sz * 1.25)
	}
	return a, sz, boxes, rectF{x, y, x, y + h.Height}, true
}
func drawInlineGPU(r rectF, p *pixels) {
	if inlineEdit == 0 {
		return
	}
	a, _, boxes, caret, ok := caretBoxes()
	if !ok {
		return
	}
	s := scale(p)
	conv := func(q rectF) rectF {
		return rectF{r.L + float32((a.X+float64(q.L))*s), r.T + float32((a.Y+float64(q.T))*s), r.L + float32((a.X+float64(q.R))*s), r.T + float32((a.Y+float64(q.B))*s)}
	}
	c := rgba(0xffaeb8, .25)
	var b uintptr
	if failed(com(target, 8, ptr(&c[0]), 0, ptr(&b))) || b == 0 {
		return
	}
	defer com(b, 2)
	for _, q := range boxes {
		v := conv(q)
		com(target, 17, ptr(&v), b)
	}
	v := conv(caret)
	c = rgba(inlineMark.Color, 1)
	com(b, 8, ptr(&c[0]))
	com(target, 15, packed(reviewPoint{float64(v.L), float64(v.T)}), packed(reviewPoint{float64(v.R), float64(v.B)}), b, f32(float64(S(2))), 0)
}
func drawInlineCPU(dc uintptr, r rectF, p *pixels) {
	if inlineEdit == 0 {
		return
	}
	a, _, _, caret, ok := caretBoxes()
	if !ok {
		return
	}
	s := scale(p)
	x := int(float64(r.L) + (a.X+float64(caret.L))*s)
	y := int(float64(r.T) + (a.Y+float64(caret.T))*s)
	fill(dc, R(x, y, S(2), max(1, int(float64(caret.B-caret.T)*s))), uintptr(inlineMark.Color))
}

var inlineSelecting bool
var inlineAnchor uint32

func inlinePosition(pt point, requireInside bool) (uint32, bool) {
	if inlineEdit == 0 || currentPixels() == nil {
		return 0, false
	}
	l, a, sz := liveLayout()
	if l == 0 {
		return 0, false
	}
	defer com(l, 2)
	q := rawMark(pt)
	if requireInside {
		var mt textMetrics
		if failed(com(l, 60, ptr(&mt))) {
			return 0, false
		}
		if q.X < a.X-sz*.25 || q.Y < a.Y-sz*.25 || q.X > a.X+math.Max(sz, float64(mt.WidthTrailing))+sz*.4 || q.Y > a.Y+math.Max(sz, float64(mt.Height))+sz*.4 {
			return 0, false
		}
	}
	var trailing, inside uint32
	var h hitMetrics
	if failed(com(l, 64, f32(q.X-a.X), f32(q.Y-a.Y), ptr(&trailing), ptr(&inside), ptr(&h))) {
		return 0, false
	}
	i := h.Position
	if trailing != 0 {
		i += h.Length
	}
	return i, true
}
func inlineDrag(pt point) {
	if !inlineSelecting || inlineEdit == 0 {
		return
	}
	if i, ok := inlinePosition(pt, false); ok {
		call(user, "SendMessageW", inlineEdit, 0xb1, uintptr(inlineAnchor), uintptr(i))
		call(user, "InvalidateRect", canvas, 0, 0)
	}
}
func inlineWord(pt point) bool {
	if i, ok := inlinePosition(pt, true); ok {
		b := utf16.Encode([]rune(inlineNativeText()))
		a, e := min(int(i), len(b)), min(int(i), len(b))
		isWord := func(j int) bool {
			return j >= 0 && j < len(b) && (unicode.IsLetter(rune(b[j])) || unicode.IsDigit(rune(b[j])) || b[j] == '_')
		}
		for a > 0 && isWord(a-1) {
			a--
		}
		for e < len(b) && isWord(e) {
			e++
		}
		call(user, "SendMessageW", inlineEdit, 0xb1, uintptr(a), uintptr(e))
		call(user, "InvalidateRect", canvas, 0, 0)
		return true
	}
	return false
}

type textMetrics struct {
	Left, Top, Width, WidthTrailing, Height, LayoutWidth, LayoutHeight float32
	Depth, Lines                                                       uint32
}
type textMetricKey struct {
	Text  string
	Size  float64
	Style string
}

var textMetricCache = map[textMetricKey][2]float64{}

func measureNativeText(s string, sz float64, style string) (float64, float64, bool) {
	if s == "" {
		return 0, sz * 1.2, true
	}
	key := textMetricKey{s, sz, style}
	if v, ok := textMetricCache[key]; ok {
		return v[0], v[1], true
	}
	if uiWrite == 0 {
		uiWrite = newWrite()
	}
	l, _, _ := newReviewLayout(uiWrite, s, sz, style, 400)
	if l == 0 {
		return 0, 0, false
	}
	defer com(l, 2)
	var mt textMetrics
	if failed(com(l, 60, ptr(&mt))) {
		return 0, 0, false
	}
	if len(textMetricCache) > 1024 {
		textMetricCache = map[textMetricKey][2]float64{}
	}
	v := [2]float64{float64(mt.WidthTrailing), float64(mt.Height)}
	textMetricCache[key] = v
	return v[0], v[1], true
}
func init() { measureTextBounds = measureNativeText }
