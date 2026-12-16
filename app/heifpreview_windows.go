package main

import (
	"unsafe"
)

// UI-only transient image. Never enters the image/texture cache, review,
// export, copy, pixel inspector or full-resolution scheduling.
var heifFlash *pixels
var heifFlashKey request

// IWICBitmapFrameDecode::GetThumbnail. Reuse the open decoder on its
// original COM thread. A missing thumbnail is normal, not a decode failure.
func heifThumbnail(factory, src uintptr, ow, oh, turn int) *pixels {
	var thumb, conv uintptr
	if failed(com(src, 10, ptr(&thumb))) || thumb == 0 {
		return nil
	}
	defer com(thumb, 2)
	var tw, th uint32
	if failed(com(thumb, 3, ptr(&tw), ptr(&th))) || !validHEIFThumb(int(tw), int(th), ow, oh) {
		return nil
	}
	if failed(com(factory, 10, ptr(&conv))) || conv == 0 {
		return nil
	}
	defer com(conv, 2)
	format := guid{0x6fddc324, 0x4e03, 0x4bfe, [8]byte{0xb1, 0x85, 0x3d, 0x77, 0x76, 0x8d, 0xc9, 0x10}}
	if failed(com(conv, 8, thumb, ptr(&format), 0, 0, 0, 0)) {
		return nil
	}
	data := make([]byte, int(tw)*int(th)*4)
	if failed(com(conv, 7, 0, uintptr(tw*4), uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])))) {
		return nil
	}
	if turn != 0 {
		data = rotatedBytes(data, int(tw), int(th), turn)
	}
	w, h := turnedSize(int(tw), int(th), turn)
	ow, oh = turnedSize(ow, oh, turn)
	return &pixels{w: w, h: h, origW: ow, origH: oh, data: data, fileSize: -1}
}
func sendHEIFPreview(q request, p *pixels, h uintptr) {
	select {
	case results <- result{req: q, p: p, heifInterim: true}:
		if h != 0 {
			call(user, "PostMessageW", h, doneMsg, 0, 0)
		}
	default:
	}
}
