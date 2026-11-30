package main

import "testing"

func TestHDRLayoutNoOverlap(t *testing.T) {
	for w := 690; w <= 3840; w++ {
		l := makeHDRLayout(w)
		groups := [][]hdrBox{{l.open, l.channel, l.layer, l.inspect, l.reset, l.review, l.full, l.display}, append(l.sliders[:], l.zoom[:]...), {l.meta, l.previous, l.count, l.next, l.input, l.source}}
		for _, g := range groups {
			for i, a := range g {
				if a.x < 0 || a.x+a.w > w || a.w <= 0 || a.h <= 0 {
					t.Fatalf("width %d invalid box %#v", w, a)
				}
				for _, b := range g[i+1:] {
					if a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h {
						t.Fatalf("width %d overlap %#v %#v", w, a, b)
					}
				}
			}
		}
	}
}
func TestHDRSliderMapping(t *testing.T) {
	for i := 0; i < 3; i++ {
		lo, m, hi := hdrSliderBounds(i)
		if hdrSliderValue(i, 0) != lo || hdrSliderValue(i, .5) != m || hdrSliderValue(i, 1) != hi {
			t.Fatal(i)
		}
		for v := lo; v <= hi; v++ {
			if hdrSliderValue(i, hdrSliderPosition(i, v)) != v {
				t.Fatalf("slider %d value %d", i, v)
			}
		}
	}
}
func TestHDRSaturation(t *testing.T) {
	l := &linearImage{W: 1, H: 1, OW: 1, OH: 1, Space: "Linear sRGB", Data: []float32{.8, .2, .1, 1}}
	k := defaultLook
	k.View = "Raw"
	k.Sat = 0
	b := displayLinear(l, k)
	if b[0] != b[1] || b[1] != b[2] || b[3] != 255 {
		t.Fatal(b)
	}
	k.Sat = 100
	b = displayLinear(l, k)
	if b[2] < 190 || b[1] < 45 || b[0] < 20 {
		t.Fatal(b)
	}
	k.Sat = 200
	b = displayLinear(l, k)
	if b[2] <= 204 || b[0] >= 26 {
		t.Fatal(b)
	}
}
func TestHDRFillScale(t *testing.T) {
	if fillScale(1000, 500, 500, 500) != 2 || fillScale(500, 1000, 500, 500) != 2 || fillScale(500, 500, 1000, 1000) != .5 {
		t.Fatal("fill")
	}
}
