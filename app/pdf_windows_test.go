//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Minimal two-page vector PDF, independent of Python packages and with
// different page aspect ratios and colors to detect stale-page reuse.
func createPDFTestFile(t *testing.T) string {
	t.Helper()
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Resources << >> /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 200] /Resources << >> /Contents 6 0 R >>",
	}
	for _, content := range []string{"1 0 0 rg\n0 0 200 300 re f\n", "0 0 1 rg\n0 0 400 200 re f\n"} {
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, o := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	path := filepath.Join(t.TempDir(), "PDF test – pages.pdf")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPDFNativeRenderer(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(filepath.Dir(exe), "PhotoLiteFastPDF.exe")); err != nil {
		if os.Getenv("PHOTO_REQUIRE_PDF_HELPER") != "" {
			t.Fatal(err)
		}
		t.Skip("native PDF helper not packaged alongside test executable")
	}
	path := createPDFTestFile(t)
	first := pdfDecode(request{path: path}, 600, 0, 0)
	second := pdfDecode(request{path: path, pdfPage: 1}, 600, 0, 0)
	if first == nil || second == nil {
		t.Fatal("native PDF render failed")
	}
	if first.pdfCount != 2 || second.pdfCount != 2 || first.w >= first.h || second.w <= second.h {
		t.Fatal("page count or aspect ratio")
	}
	if first.origH != pdfFullLimit || second.origW != pdfFullLimit {
		t.Fatal("stable full-size page coordinates")
	}
	checkColor := func(p *pixels, red bool) {
		i := ((p.h/2)*p.w + p.w/2) * 4
		if red && !(p.data[i+2] > 220 && p.data[i] < 30) || !red && !(p.data[i] > 220 && p.data[i+2] < 30) {
			t.Fatalf("wrong page pixels: %v", p.data[i:i+4])
		}
	}
	checkColor(first, true)
	checkColor(second, false)
	high := pdfDecode(request{path: path, pdfPage: 1, full: true}, 0, 0, 0)
	if high == nil || high.w != high.origW || high.h != high.origH {
		t.Fatal("full-resolution render failed")
	}
	checkColor(high, false)
	if p := pdfDecode(request{path: path, pdfPage: 2}, 600, 0, 0); p != nil {
		t.Fatal("invalid page succeeded")
	}
}

func TestPDFPageCacheIsolation(t *testing.T) {
	oldCache, oldTouched := cache, touched
	defer func() { cache, touched = oldCache, oldTouched }()
	cache = map[request]*pixels{{path: "test.pdf", pdfPage: 0}: {pdfCount: 2}}
	touched = map[request]uint64{}
	if cachedSDR(request{path: "test.pdf", pdfPage: 1}) != nil {
		t.Fatal("wrong page reused")
	}
	if cachedSDR(request{path: "test.pdf", pdfPage: 0}) == nil {
		t.Fatal("same page not reused")
	}
}
