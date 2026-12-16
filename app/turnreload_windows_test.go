package main

import (
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRotatedJPEGReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portrait.jpg")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	im := image.NewRGBA(image.Rect(0, 0, 3060, 4080))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i] = byte(i >> 4)
		im.Pix[i+1] = byte(i >> 8)
		im.Pix[i+2] = byte(i >> 15)
		im.Pix[i+3] = 255
	}
	if e = jpeg.Encode(f, im, nil); e != nil {
		t.Fatal(e)
	}
	f.Close()
	st, _ := os.Stat(path)
	check := func(name string) error {
		start := time.Now()
		p := decodeWIC(request{path: name}, 2560, 0, 0)
		if p == nil || p.origW != 4080 || p.origH != 3060 || p.w != 2560 || p.h != 1920 {
			t.Fatal("rotated preview failed")
		}
		t.Log("EXIF 8 preview", time.Since(start))
		return nil
	}
	if e = replaceTurn(path, st, func(out io.Writer) error { return saveJPEGTurn(path, out, 3) }, check); e != nil {
		t.Fatal(e)
	}
	check(path)
	p := decodeWIC(request{path: path, full: true}, 0, 0, 0)
	if p == nil || p.w != 4080 || p.h != 3060 {
		t.Fatal("full size")
	}
}
