package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestColorMetadataV18(t *testing.T) {
	for _, c := range []struct{ tag, want string }{{"ACES - ACEScg", "ACEScg"}, {"ACES2065-1", "ACES2065-1"}, {"Linear Rec.709 (sRGB)", "Linear sRGB"}, {"Utility - Linear - sRGB", "Linear sRGB"}, {"sRGB", ""}, {"Unknown", ""}} {
		if got := parseColorTag(c.tag); got != c.want {
			t.Fatalf("%s -> %q", c.tag, got)
		}
	}
	s, why := resolveColor("ACEScg", "Linear sRGB", false, "default")
	if s != "Linear sRGB" || !strings.Contains(why, "conflict") {
		t.Fatal(s, why)
	}
	s, why = resolveColor("ACEScg", "Linear sRGB", true, "default")
	if s != "Linear sRGB" || !strings.Contains(why, "conflict") {
		t.Fatal(s, why)
	}
	b := append([]byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\nCOLORSPACE=ACEScg\n\n-Y 1 +X 1\n"), 128, 64, 32, 129)
	l, e := decodeRGBE(bytes.NewReader(b), 0, 0, 0)
	if e != nil || l.Space != "ACEScg" || l.ColorSource != "Color space tag" {
		t.Fatal(l, e)
	}
}
func TestEXRMetadataTagV18(t *testing.T) {
	// Insert a valid string attribute into an externally generated EXR header.
	data, e := os.ReadFile(filepath.Join("..", "tests", "fixtures", "exr0.exr"))
	if e != nil {
		t.Fatal(e)
	}
	f, e := os.CreateTemp(t.TempDir(), "*.exr")
	if e != nil {
		t.Fatal(e)
	}
	attr := append([]byte("ocio:colorspace\x00string\x00"), 6, 0, 0, 0)
	attr = append(attr, []byte("ACEScg")...)
	f.Write(data[:8])
	f.Write(attr)
	f.Write(data[8:])
	f.Seek(0, 0)
	h, e := parseEXR(f)
	f.Close()
	if e != nil || h.Space != "ACEScg" {
		t.Fatal(h, e)
	}
}
func TestPreviewSamplesV18(t *testing.T) {
	for _, file := range []string{"exr0.exr", "exr1.exr", "exr2.exr", "exr3.exr", "half.exr", "parallel.exr", "hdr.hdr"} {
		path := filepath.Join("..", "tests", "fixtures", file)
		var read func(int) (*linearImage, error)
		if file == "hdr.hdr" {
			read = func(n int) (*linearImage, error) { return readHDR(path, n, 0, 0) }
		} else {
			read = func(n int) (*linearImage, error) { return readEXR(path, n, 0, 0, "") }
		}
		full, e := read(0)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range []int{2, 7, 13, 32, 63, 96} {
			p, e := read(n)
			if e != nil {
				t.Fatal(e)
			}
			for y := 0; y < p.H; y++ {
				for x := 0; x < p.W; x++ {
					i := (y*p.W + x) * 4
					j := (((y*full.H+p.H-1)/p.H)*full.W + (x*full.W+p.W-1)/p.W) * 4
					for c := 0; c < 4; c++ {
						if p.Data[i+c] != full.Data[j+c] {
							t.Fatalf("%s size %d x%d y%d channel %d: %v vs %v", file, n, x, y, c, p.Data[i+c], full.Data[j+c])
						}
					}
				}
			}
		}
	}
}
func TestACESReferenceV18(t *testing.T) {
	initACES()
	if math.Abs(rrtCurve.eval(.18)-4.8) > 1e-6 || math.Abs(odtCurve.eval(4.8)-4.8) > 1e-6 {
		t.Fatal("mid grey spline")
	}
	for _, v := range []float64{.00001, .001, .01, .18, 1, 10, 100, 10000} {
		if math.Abs(acesLookup(v, &acesToneLUT)-acesTone(v)) > 0.00001 {
			t.Fatalf("LUT error %g", v)
		}
	}
	for _, space := range []string{"ACEScg", "ACES2065-1", "Linear sRGB"} {
		r, g, b := acesReference(.18, .18, .18, space)
		if math.Abs(r-g) > 1e-6 || math.Abs(r-b) > 1e-6 || r < .102 || r > .106 {
			t.Fatal(space, r, g, b)
		}
	}
	l := &linearImage{W: 1, H: 1, Data: []float32{.18, .18, .18, 1}, Space: "ACEScg"}
	k := defaultLook
	k.View = "ACES sRGB"
	a := displayLinear(l, k)
	k.View = "ACES Rec.709"
	b := displayLinear(l, k)
	if a[0] < 88 || a[0] > 94 || b[0] <= a[0] {
		t.Fatal(a, b)
	}
}
