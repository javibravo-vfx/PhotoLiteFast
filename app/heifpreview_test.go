package main

import "testing"

func TestIsHEIFPhoto(t *testing.T) {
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
}
