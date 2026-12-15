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
