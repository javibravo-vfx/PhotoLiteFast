package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFitScale(t *testing.T) {
	for _, c := range []struct {
		cw, ch, w, h int
		up           bool
		want         float64
	}{
		{1200, 800, 400, 200, false, 1}, {1200, 800, 400, 200, true, 3},
		{1200, 800, 2400, 1200, false, .5}, {1200, 800, 2400, 1200, true, .5},
		{1200, 800, 400, 1600, false, .5}, {1200, 800, 400, 1600, true, .5},
		{1200, 800, 200, 400, true, 2}, {1200, 800, 200, 400, false, 1},
	} {
		if got := fitScale(c.cw, c.ch, c.w, c.h, c.up); got != c.want {
			t.Errorf("fit %+v got %v", c, got)
		}
	}
}
func TestNeedsOriginal(t *testing.T) {
	if !needsOriginal(2560, 1280, 2600, 1300, 1) {
		t.Fatal("1:1 must never use reduced preview")
	}
	if needsOriginal(2560, 1280, 2600, 1300, .5) {
		t.Fatal("fit should use preview")
	}
	if needsOriginal(400, 300, 400, 300, 2) {
		t.Fatal("already original")
	}
}
func TestClipboard(t *testing.T) {
	h := make([]byte, 124)
	dibHeader(h, 2, 1)
	if binary.LittleEndian.Uint32(h) != 124 || int32(binary.LittleEndian.Uint32(h[8:])) != -1 || binary.LittleEndian.Uint32(h[52:]) != 0xff000000 || binary.LittleEndian.Uint32(h[20:]) != 8 {
		t.Fatal("invalid DIBV5 header")
	}
	src := []byte{10, 20, 30, 255, 64, 32, 16, 128, 0, 0, 0, 0}
	dst := make([]byte, len(src))
	straightBGRA(dst, src)
	if !bytes.Equal(dst, []byte{10, 20, 30, 255, 128, 64, 32, 128, 0, 0, 0, 0}) {
		t.Fatalf("alpha conversion: %v", dst)
	}
}
func TestFormatSize(t *testing.T) {
	if formatSize(1024*1024) != "1.0 MB" || formatSize(30) != "30 B" {
		t.Fatal("size")
	}
}
