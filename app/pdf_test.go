package main

import "testing"

func TestPDFPolicy(t *testing.T) {
	if !isPDF("a.PDF") || isPDF("a.pdf.png") {
		t.Fatal("PDF extension")
	}
	if a, b := pdfRenderBounds(false, 2560, 0, 0); a != 2560 || b != 2560 {
		t.Fatal(a, b)
	}
	if a, b := pdfRenderBounds(true, 0, 0, 0); a != pdfFullLimit || b != pdfFullLimit {
		t.Fatal(a, b)
	}
	if a, b := pdfRenderBounds(true, 0, 3840, 2160); a != 3840 || b != 2160 {
		t.Fatal(a, b)
	}
	if a, b := pdfRenderBounds(false, 99999, 0, 0); a != pdfFullLimit || b != pdfFullLimit {
		t.Fatal(a, b)
	}
	if pdfReviewPath("a.pdf", 0) == pdfReviewPath("a.pdf", 1) || pdfReviewPath("a.png", 1) != "a.png" {
		t.Fatal("review page identity")
	}
}
