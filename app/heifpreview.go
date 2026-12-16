package main

import (
	"math"
	"path/filepath"
	"strings"
)

func isHEIFPhoto(path string) bool {
	ext := filepath.Ext(path)
	return strings.EqualFold(ext, ".heif") || strings.EqualFold(ext, ".heic")
}
func validHEIFThumb(w, h, ow, oh int) bool {
	if w <= 0 || h <= 0 || ow <= 0 || oh <= 0 || max(w, h) < 128 || max(w, h) > 1536 || w > ow || h > oh {
		return false
	}
	return math.Abs(float64(w)*float64(oh)/(float64(h)*float64(ow))-1) < 0.04
}
