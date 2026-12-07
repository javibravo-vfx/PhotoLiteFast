package main

import (
	"image"
	"image/jpeg"
	"image/png"
	"io"
)

type reviewExport int

const (
	exportPNG reviewExport = iota
	exportJPEG
	exportJPEG4K
)

func (f reviewExport) ext() string {
	if f == exportPNG {
		return ".png"
	}
	return ".jpg"
}

// Integer arithmetic keeps both dimensions inside the requested bounding box.
// Round to nearest pixel and never enlarge smaller images.
func fitExport(w, h, mw, mh int) (int, int) {
	if w <= 0 || h <= 0 || mw <= 0 || mh <= 0 {
		return 0, 0
	}
	if w <= mw && h <= mh {
		return w, h
	}
	if int64(w)*int64(mh) >= int64(h)*int64(mw) {
		return mw, max(1, int((int64(h)*int64(mw)+int64(w)/2)/int64(w)))
	}
	return max(1, int((int64(w)*int64(mh)+int64(h)/2)/int64(h))), mh
}

// Input is a private premultiplied BGRA composited frame. PNG preserves alpha;
// JPEG composites transparency over black (already premultiplied) and is opaque.
func encodeReview(w io.Writer, bgra []byte, width, height int, format reviewExport) error {
	for i := 0; i < len(bgra); i += 4 {
		bgra[i], bgra[i+2] = bgra[i+2], bgra[i]
		if format != exportPNG {
			bgra[i+3] = 255
		}
	}
	im := &image.RGBA{Pix: bgra, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	if format == exportPNG {
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		return enc.Encode(w, im)
	}
	return jpeg.Encode(w, im, &jpeg.Options{Quality: 92})
}
