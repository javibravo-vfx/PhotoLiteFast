//go:build windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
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
	path := createPDFTestFile(t)
	for _, backend := range []struct {
		name   string
		pdfium bool
	}{{"PhotoLiteFastPDFium.exe", true}, {"PhotoLiteFastPDF.exe", false}} {
		t.Run(backend.name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(exe), backend.name)); err != nil {
				if os.Getenv("PHOTO_REQUIRE_PDF_HELPER") != "" {
					t.Fatal(err)
				}
				t.Skip("PDF helper not packaged")
			}
			render := func(page int, full bool, limit int) (*pixels, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()
				return pdfRenderWith(ctx, request{path: path, pdfPage: page, full: full}, limit, 0, 0, backend.pdfium)
			}
			first, e := render(0, false, 600)
			if e != nil {
				t.Fatal(e)
			}
			second, e := render(1, false, 600)
			if e != nil {
				t.Fatal(e)
			}
			if first.pdfCount != 2 || second.pdfCount != 2 || first.w >= first.h || second.w <= second.h {
				t.Fatal("page count or aspect ratio")
			}
			if first.origH != pdfFullLimit || second.origW != pdfFullLimit {
				t.Fatal("stable full-size coordinates")
			}
			checkColor := func(p *pixels, red bool) {
				i := ((p.h/2)*p.w + p.w/2) * 4
				if red && !(p.data[i+2] > 220 && p.data[i] < 30) || !red && !(p.data[i] > 220 && p.data[i+2] < 30) {
					t.Fatalf("wrong page pixels: %v", p.data[i:i+4])
				}
			}
			checkColor(first, true)
			checkColor(second, false)
			high, e := render(1, true, 0)
			if e != nil {
				t.Fatal(e)
			}
			if high.w != high.origW || high.h != high.origH {
				t.Fatal("full-resolution render failed")
			}
			checkColor(high, false)
			if p, e := render(2, false, 600); p != nil || e == nil {
				t.Fatal("invalid page succeeded")
			}
		})
	}
	if os.Getenv("PHOTO_REQUIRE_PDF_HELPER") != "" {
		p, detail := pdfDecodeDetailed(context.Background(), request{path: path}, 600, 0, 0)
		if p == nil {
			t.Fatal(detail)
		}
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

func TestPDFPersistentSession(t *testing.T) {
	exe, _ := os.Executable()
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "PhotoLiteFastPDFium.exe")); err != nil {
		if os.Getenv("PHOTO_REQUIRE_PDF_HELPER") != "" {
			t.Fatal(err)
		}
		t.Skip("PDFium not packaged")
	}
	path := createPDFTestFile(t)
	s := newPDFSession(path)
	defer func() {
		s.cancel()
		<-s.gate
		s.stop()
		s.gate <- struct{}{}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var pid int
	for _, page := range []int{0, 1, 0, 1} {
		begin := time.Now()
		p, err := s.render(ctx, request{path: path, pdfPage: page}, 1200, 1200, 900)
		if err != nil {
			t.Fatal(err)
		}
		if p.pdfCount != 2 || p.w > 1200 || p.h > 900 {
			t.Fatal("bad page metadata")
		}
		i := ((p.h/2)*p.w + p.w/2) * 4
		if page == 0 && !(p.data[i+2] > 220 && p.data[i] < 30) || page == 1 && !(p.data[i] > 220 && p.data[i+2] < 30) {
			t.Fatal("wrong page raster", page, p.data[i:i+4])
		}
		if pid == 0 {
			pid = s.cmd.Process.Pid
		} else if pid != s.cmd.Process.Pid {
			t.Fatal("PDF reopened")
		}
		t.Logf("persistent page %d: %s", page+1, time.Since(begin))
	}
	// Same raster dimensions, fresh process and temporary file, for comparison.
	for _, page := range []int{0, 1} {
		begin := time.Now()
		if _, err := pdfRenderWith(ctx, request{path: path, pdfPage: page}, 1200, 1200, 900, true); err != nil {
			t.Fatal(err)
		}
		t.Logf("one-shot page %d: %s", page+1, time.Since(begin))
	}
}

func TestPDFPhotoPagePerformance(t *testing.T) {
	path := os.Getenv("PHOTO_PDF_PHOTO_FIXTURE")
	if path == "" {
		t.Skip("large embedded photo fixture not supplied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	s := newPDFSession(path)
	defer func() { s.cancel(); <-s.gate; s.stop(); s.gate <- struct{}{} }()
	for page := 0; page < 3; page++ {
		q := request{path: path, pdfPage: page}
		start := time.Now()
		// Previous beta rendered preview with a 2560-pixel long edge.
		old, err := pdfRenderWith(ctx, q, 2560, 0, 0, true)
		if err != nil {
			t.Fatal(err)
		}
		previous := time.Since(start)
		w, h := pdfPreviewBounds(false, 2560, 1920, 1080)
		start = time.Now()
		p, err := s.render(ctx, q, 2560, w, h)
		if err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(start)
		if p.pdfCount != 3 || p.origW != old.origW || p.origH != old.origH || p.w > w || p.h > h {
			t.Fatal("photo page dimensions")
		}
		t.Logf("large embedded photo %d: previous one-shot %s (%dx%d); session %s (%dx%d)", page+1, previous, old.w, old.h, elapsed, p.w, p.h)
	}
}
