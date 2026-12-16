package main

import "testing"

func TestHEIFPreviewPolicy(t *testing.T) {
	for _, name := range []string{"a.HEIC", "a.heif", "a.HeIf"} {
		if !isHEIFPhoto(name) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"x.jpg", "a.heif.png", "b.avif", "c.exr", "d.hdr", "e.heic.tmp"} {
		if isHEIFPhoto(name) {
			t.Fatal(name)
		}
	}
	if !validHEIFThumb(320, 240, 4032, 3024) || !validHEIFThumb(240, 320, 3024, 4032) {
		t.Fatal("valid thumbnail rejected")
	}
	for _, size := range [][2]int{{0, 0}, {80, 60}, {240, 320}, {300, 300}, {2048, 1536}} {
		if validHEIFThumb(size[0], size[1], 4032, 3024) {
			t.Fatal(size)
		}
	}
}
