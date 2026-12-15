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

func TestPDFPreviewAndWheel(t *testing.T) {
	if w, h := pdfPreviewBounds(false, 2560, 1920, 1080); w != 2208 || h != 1242 {
		t.Fatal(w, h)
	}
	if w, h := pdfPreviewBounds(true, 2560, 1920, 1080); w != 0 || h != 0 {
		t.Fatal(w, h)
	}
	if step, rest := navigationWheelDelta(0, 60); step != 0 || rest != 60 {
		t.Fatal(step, rest)
	}
	if step, rest := navigationWheelDelta(60, 60); step != -1 || rest != 0 {
		t.Fatal(step, rest)
	}
	if step, rest := navigationWheelDelta(0, -240); step != 2 || rest != 0 {
		t.Fatal(step, rest)
	}
	if step, rest := navigationWheelDelta(90, -60); step != 0 || rest != -60 {
		t.Fatal(step, rest)
	}
}
