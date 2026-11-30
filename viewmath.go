package main

import (
	"encoding/binary"
	"fmt"
	"math"
)

func fitScale(cw, ch, w, h int, upscale bool) float64 {
	if w <= 0 || h <= 0 {
		return 1
	}
	v := math.Min(float64(max(1, cw))/float64(w), float64(max(1, ch))/float64(h))
	if !upscale {
		return math.Min(1, v)
	}
	return v
}
func fillScale(cw, ch, w, h int) float64 {
	if w <= 0 || h <= 0 {
		return 1
	}
	return math.Max(float64(max(1, cw))/float64(w), float64(max(1, ch))/float64(h))
}
func formatSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n) / 1024
	for _, u := range []string{"KB", "MB", "GB", "TB"} {
		if v < 1024 || u == "TB" {
			return fmt.Sprintf("%.1f %s", v, u)
		}
		v /= 1024
	}
	return ""
}
func dibHeader(b []byte, w, h int) {
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	put(0, 124)
	put(4, uint32(w))
	put(8, uint32(int32(-h)))
	binary.LittleEndian.PutUint16(b[12:], 1)
	binary.LittleEndian.PutUint16(b[14:], 32)
	put(16, 3)
	put(20, uint32(w*h*4))
	put(40, 0x00ff0000)
	put(44, 0x0000ff00)
	put(48, 0x000000ff)
	put(52, 0xff000000)
	put(56, 0x73524742)
	put(108, 4)
}
func straightBGRA(dst, src []byte) {
	copy(dst, src)
	for i := 0; i < len(src); i += 4 {
		a := int(src[i+3])
		if a == 255 {
			continue
		}
		if a == 0 {
			dst[i], dst[i+1], dst[i+2] = 0, 0, 0
			continue
		}
		for j := 0; j < 3; j++ {
			dst[i+j] = byte(min(255, (int(src[i+j])*255+a/2)/a))
		}
	}
}

// At true 1:1 or higher, no reduced preview is a substitute for the original.
func needsOriginal(w, h, ow, oh int, s float64) bool {
	if w == ow && h == oh {
		return false
	}
	return s >= 1 || s > float64(w)/float64(ow)*1.05 || s > float64(h)/float64(oh)*1.05
}
