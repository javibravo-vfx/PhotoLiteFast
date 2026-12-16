package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestJPEGOrientationSave(t *testing.T) {
	var buf bytes.Buffer
	if e := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2)), nil); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "a.jpg")
	comment := []byte{255, 254, 0, 5, 'a', 'b', 'c'}
	original := append(append([]byte{255, 216}, comment...), buf.Bytes()[2:]...)
	data := original
	for _, o := range []int{6, 3, 8, 1} {
		if e := os.WriteFile(path, data, 0600); e != nil {
			t.Fatal(e)
		}
		var out bytes.Buffer
		if e := saveJPEGTurn(path, &out, 1); e != nil {
			t.Fatal(e)
		}
		data = out.Bytes()
		if jpegOrientation(data) != o || !bytes.Equal(data[38:], original[2:]) {
			t.Fatal("orientation or original JPEG data changed", o, len(data))
		}
		if _, e := jpeg.Decode(bytes.NewReader(data)); e != nil {
			t.Fatal(e)
		}
	}
	for o := 1; o <= 8; o++ {
		if composeTurn(composeTurn(o, 1), 3) != o {
			t.Fatal(o)
		}
	}
}
func TestPNGTextSave(t *testing.T) {
	var buf bytes.Buffer
	if e := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 3, 2))); e != nil {
		t.Fatal(e)
	}
	chunk := append([]byte{0, 0, 0, 8}, []byte("tEXtAuthor\x00J")...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	path := filepath.Join(t.TempDir(), "test.png")
	data := append(append(append([]byte{}, buf.Bytes()[:33]...), chunk...), buf.Bytes()[33:]...)
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	if e := savePNGTurn(path, &out, 1); e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(out.Bytes(), chunk) {
		t.Fatal("metadata missing")
	}
	if _, e := png.Decode(&out); e != nil {
		t.Fatal(e)
	}
}

func TestExifMatchesViewAndExport(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := 0; i < 6; i++ {
		im.Pix[4*i] = byte(i + 1)
		im.Pix[4*i+3] = 255
	}
	for o := 1; o <= 8; o++ {
		if composeTurn(1, exifState(o)) != o {
			t.Fatal("EXIF decode", o)
		}
		base := orientImage(im, o)
		w, h := base.Bounds().Dx(), base.Bounds().Dy()
		for state := 0; state < 8; state++ {
			got := orientImage(im, composeTurn(o, state))
			dw, dh := turnedSize(w, h, state)
			if got.Bounds() != image.Rect(0, 0, dw, dh) {
				t.Fatal(o, state)
			}
			for y := 0; y < dh; y++ {
				for x := 0; x < dw; x++ {
					a, b := sourceXY(x, y, w, h, state)
					if got.At(x, y) != base.At(a, b) {
						t.Fatal("EXIF mismatch", o, state, x, y)
					}
				}
			}
		}
	}
}
