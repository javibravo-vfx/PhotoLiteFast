//go:build windows

package main

import "math"

var eraserCursor uintptr
var eraserCursorDPI int

// Monochrome invert cursor remains legible on both bright and dark pixels.
// It is a native cursor, so moving it does not cause canvas redraws.
func reviewEraserCursor() uintptr {
	if eraserCursor != 0 && eraserCursorDPI == dpi {
		return eraserCursor
	}
	w, h := int(call(user, "GetSystemMetrics", 13)), int(call(user, "GetSystemMetrics", 14))
	if w < 16 || h < 16 || w > 256 || h > 256 {
		return call(user, "LoadCursorW", 0, 32515)
	}
	stride := (w + 15) / 16 * 2
	andMask := make([]byte, stride*h)
	xorMask := make([]byte, stride*h)
	for i := range andMask {
		andMask[i] = 255
	}
	cx, cy := w/2, h/2
	r := math.Min(float64(S(7)), float64(min(cx, cy)-2))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dist := math.Hypot(float64(x-cx), float64(y-cy))
			if math.Abs(dist-r) < .8 || x == cx && y == cy {
				xorMask[y*stride+x/8] |= byte(0x80 >> uint(x%8))
			}
		}
	}
	c := call(user, "CreateCursor", instance, uintptr(cx), uintptr(cy), uintptr(w), uintptr(h), ptr(&andMask[0]), ptr(&xorMask[0]))
	if c == 0 {
		return call(user, "LoadCursorW", 0, 32515)
	}
	old := eraserCursor
	eraserCursor = c
	eraserCursorDPI = dpi
	if old != 0 {
		call(user, "DestroyCursor", old)
	}
	return c
}
