package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// PDFs are rasterized on demand. A stable high-resolution canvas per page
// keeps annotation coordinates fixed when switching between preview and full.
const pdfFullLimit = 6000

func isPDF(path string) bool { return strings.EqualFold(filepath.Ext(path), ".pdf") }

func pdfReviewPath(path string, page int) string {
	if !isPDF(path) {
		return path
	}
	return fmt.Sprintf("%s.page-%04d", path, page+1)
}

func pdfRenderBounds(full bool, limit, maxW, maxH int) (int, int) {
	w, h := pdfFullLimit, pdfFullLimit
	if maxW > 0 && maxH > 0 {
		w, h = min(w, maxW), min(h, maxH)
	} else if !full {
		w, h = max(1, min(w, limit)), max(1, min(h, limit))
	}
	return w, h
}

// Screen-sized previews avoid rasterizing several times more pixels than can
// be displayed at Fit. Keep a little headroom for small zooms and rounding.
func pdfPreviewBounds(full bool, limit, cw, ch int) (int, int) {
	if full || cw <= 0 || ch <= 0 {
		return 0, 0
	}
	return min(limit, max(640, (cw*115+99)/100)), min(limit, max(640, (ch*115+99)/100))
}

// Mouse wheels can report fractional notches (precision mice/touchpads).
func navigationWheelDelta(remainder, delta int) (steps, rest int) {
	if remainder*delta < 0 {
		remainder = 0
	}
	total := remainder + delta
	return -(total / 120), total % 120
}
