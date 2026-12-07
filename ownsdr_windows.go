//go:build windows

package main

import "os"

// TGA and PSD/PSB: own decoders, scaled exactly like the WIC path
// (preview limit unless a full or fitted size is requested).
func decodeOwnSDR(q request, limit, maxW, maxH int) *pixels {
	img, e := decodeOwnSDRFile(q.path)
	if e != nil || img == nil {
		return nil
	}
	ow, oh := img.Rect.Dx(), img.Rect.Dy()
	w, h := ow, oh
	if maxW > 0 && maxH > 0 {
		w, h = fitExport(w, h, maxW, maxH)
	} else if !q.full && max(w, h) > limit {
		r := float64(limit) / float64(max(w, h))
		w, h = max(1, int(float64(w)*r+.5)), max(1, int(float64(h)*r+.5))
	}
	if w <= 0 || h <= 0 || int64(w)*int64(h) > maxFullPixels {
		return nil
	}
	var fileSize int64 = -1
	st, err := os.Lstat(q.path)
	if err == nil {
		fileSize = st.Size()
	}
	return &pixels{w: w, h: h, origW: ow, origH: oh, data: scaledBGRA(img, w, h), fileSize: fileSize, info: st}
}
