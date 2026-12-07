package main

import (
	"bytes"
	"compress/zlib"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestHalfFloat(t *testing.T) {
	for _, v := range []struct {
		bits uint16
		val  float32
	}{{0, 0}, {0x3c00, 1}, {0xbc00, -1}, {0x4000, 2}, {1, 1.0 / 16777216}, {0x7bff, 65504}} {
		if got := halfFloat(v.bits); got != v.val {
			t.Fatalf("%x = %g", v.bits, got)
		}
	}
	if !math.IsInf(float64(halfFloat(0x7c00)), 1) {
		t.Fatal("inf")
	}
}
func TestDisplayLinear(t *testing.T) {
	l := &linearImage{W: 1, H: 1, Data: []float32{.18, .18, .18, .5}, Space: "ACEScg"}
	a := displayLinear(l, defaultLook)
	if a[0] < 116 || a[0] > 119 || a[3] != 255 {
		t.Fatal(a)
	}
	k := defaultLook
	k.EV = 10
	b := displayLinear(l, k)
	if b[0] <= a[0] {
		t.Fatal(b)
	}
	k.Channel = "A"
	b = displayLinear(l, k)
	if b[0] != 128 || b[1] != 128 {
		t.Fatal(b)
	}
	r, g, bv := toSRGB(1, 1, 1, "ACES2065-1")
	if math.Abs(r-1) > .0002 || math.Abs(g-1) > .0002 || math.Abs(bv-1) > .0002 {
		t.Fatal(r, g, bv)
	}
}
func TestRGBE(t *testing.T) {
	b := append([]byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 2 +X 2\n"), []byte{128, 64, 32, 129, 64, 128, 32, 129, 32, 64, 128, 130, 0, 0, 0, 0}...)
	l, e := decodeRGBE(bytes.NewReader(b), 0, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if l.W != 2 || l.H != 2 || l.Data[0] != 1 || l.Data[1] != .5 || l.Data[10] != 2 || l.Data[15] != 1 {
		t.Fatal(l)
	}
}
func TestRGBERLE(t *testing.T) {
	b := append([]byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 1 +X 8\n"), []byte{2, 2, 0, 8, 136, 128, 136, 64, 136, 32, 136, 130}...)
	l, e := decodeRGBE(bytes.NewReader(b), 4, 0, 0)
	if e != nil || l.W != 4 || l.Data[0] != 2 || l.Data[2] != .5 {
		t.Fatal(l, e)
	}
}
func TestEXRZipTransform(t *testing.T) {
	want := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 64}
	reorder := append(append([]byte{}, want[0:0]...), []byte{}...)
	for i := 0; i < len(want); i += 2 {
		reorder = append(reorder, want[i])
	}
	for i := 1; i < len(want); i += 2 {
		reorder = append(reorder, want[i])
	}
	for i := len(reorder) - 1; i > 0; i-- {
		reorder[i] = reorder[i] - reorder[i-1] + 128
	}
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	z.Write(reorder)
	z.Close()
	got, e := unpackEXR(b.Bytes(), len(want), 3)
	if e != nil || !bytes.Equal(got, want) {
		t.Fatal(got, e)
	}
}
func TestRawPreview(t *testing.T) {
	p := filepath.Join(t.TempDir(), "image.dng")
	im := image.NewRGBA(image.Rect(0, 0, 100, 80))
	im.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	b.WriteString("dummy RAW header")
	jpeg.Encode(&b, im, nil)
	os.WriteFile(p, b.Bytes(), 0600)
	got, e := rawPreview(p)
	if e != nil || got.Bounds().Dx() != 100 || got.Bounds().Dy() != 80 {
		t.Fatal(got, e)
	}
}
func TestExternalEXRFixtures(t *testing.T) {
	dir := os.Getenv("PHOTO_EXR_FIXTURES")
	if dir == "" {
		dir = filepath.Join("..", "tests", "fixtures")
	}
	for _, file := range []string{"exr0.exr", "exr1.exr", "exr2.exr", "exr3.exr", "half.exr"} {
		l, e := readEXR(filepath.Join(dir, file), 0, 0, 0, "")
		if e != nil {
			t.Fatal(file, e)
		}
		if l.W != 97 || l.H != 73 {
			t.Fatal(file, l.W, l.H)
		}
		for _, xy := range [][2]int{{0, 0}, {40, 23}, {96, 72}} {
			x, y := xy[0], xy[1]
			i := (y*l.W + x) * 4
			want := []float64{float64(x+y)/20 - 1, float64(y) / 50, float64(x) / 100, 1}
			for j := range want {
				if math.Abs(float64(l.Data[i+j])-want[j]) > .005 {
					t.Fatalf("%s %v ch%d got %f want %f", file, xy, j, l.Data[i+j], want[j])
				}
			}
		}
		p, e := readEXR(filepath.Join(dir, file), 32, 0, 0, "")
		if e != nil || p.W != 32 || p.H != 24 {
			t.Fatal(file, p, e)
		}
	}
	l, e := readHDR(filepath.Join(dir, "hdr.hdr"), 0, 0, 0)
	if e != nil || l.W != 97 || l.H != 73 {
		t.Fatal(l, e)
	}
}
