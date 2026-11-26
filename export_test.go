package main

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestExportBounds(t *testing.T) {
	for _, c := range [][4]int{{7680, 4320, 3840, 2160}, {8000, 2000, 3840, 960}, {2000, 8000, 540, 2160}, {4000, 4000, 2160, 2160}, {1920, 1080, 1920, 1080}, {3840, 2160, 3840, 2160}, {1, 80000, 1, 2160}, {80000, 1, 3840, 1}, {4001, 2161, 3840, 2074}, {0, 1, 0, 0}} {
		w, h := fitExport(c[0], c[1], 3840, 2160)
		if w != c[2] || h != c[3] {
			t.Errorf("%v got %d x %d", c, w, h)
		}
	}
}
func TestReviewPNGAlpha(t *testing.T) {
	var b bytes.Buffer
	if e := encodeReview(&b, []byte{0, 0, 128, 128}, 1, 1, exportPNG); e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(&b)
	if e != nil {
		t.Fatal(e)
	}
	r, g, bl, a := im.At(0, 0).RGBA()
	if r < 32000 || r > 33500 || g != 0 || bl != 0 || a < 32000 || a > 33500 {
		t.Fatalf("RGBA: %d %d %d %d", r, g, bl, a)
	}
}
func TestReviewJPEG(t *testing.T) {
	for _, f := range []reviewExport{exportJPEG, exportJPEG4K} {
		var b bytes.Buffer
		px := bytes.Repeat([]byte{0, 0, 128, 128}, 16*16)
		if e := encodeReview(&b, px, 16, 16, f); e != nil {
			t.Fatal(e)
		}
		im, e := jpeg.Decode(&b)
		if e != nil {
			t.Fatal(e)
		}
		r, g, bl, a := im.At(8, 8).RGBA()
		if r < 30000 || r > 35000 || g > 1000 || bl > 1000 || a != 65535 {
			t.Fatalf("RGBA: %d %d %d %d", r, g, bl, a)
		}
	}
}
