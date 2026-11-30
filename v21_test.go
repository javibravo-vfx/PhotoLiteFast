package main

import "testing"

func TestHDRCompactScaleLayout(t *testing.T) {
	for w := 690; w <= 3840; w++ {
		l := makeHDRLayout(w)
		for i, b := range l.sliders {
			if b.w < 100 || b.w > 240 || b.w != l.sliders[0].w {
				t.Fatalf("width %d invalid scale %#v", w, b)
			}
			if i > 0 {
				gap := b.x - l.sliders[i-1].x - l.sliders[i-1].w
				if gap < 20 || gap > 44 {
					t.Fatalf("width %d gap %d", w, gap)
				}
			}
		}
		left := l.sliders[0].x - 8
		right := l.zoom[0].x - 8 - l.sliders[2].x - l.sliders[2].w
		if left < 0 || right < 0 || left-right > 1 || right-left > 1 {
			t.Fatalf("width %d margins %d %d", w, left, right)
		}
		if l.inspect.w < 54 || l.reset.w < 56 || l.layer.w < 75 {
			t.Fatalf("width %d unreadable control %#v", w, l)
		}
	}
}

func TestPixelSourceValues(t *testing.T) {
	l := &linearImage{W: 2, H: 1, OW: 2, OH: 1, Data: []float32{-.5, 2, .125, .75, 4, 5, 6, 1}}
	p := sampleSource(l, .1, .5)
	if !p.Valid || p.Preview || p.X != 0 || p.Y != 0 || p.RGBA != [4]float32{-.5, 2, .125, .75} {
		t.Fatal(p)
	}
	p = sampleSource(l, .9, .5)
	if !p.Valid || p.X != 1 || p.RGBA != [4]float32{4, 5, 6, 1} {
		t.Fatal(p)
	}
	l.OW, l.OH = 8, 4
	p = sampleSource(l, .9, .5)
	if !p.Preview || p.X != 7 || p.Y != 2 {
		t.Fatal(p)
	}
	for _, xy := range [][2]float64{{1, .5}, {-.01, .5}, {.5, 1}, {.5, -.01}} {
		if sampleSource(l, xy[0], xy[1]).Valid {
			t.Fatal(xy)
		}
	}
	l.Data = nil
	if sampleSource(l, .5, .5).Valid {
		t.Fatal("invalid sample")
	}
}
func TestPixelReadoutLayout(t *testing.T) {
	for w := 690; w <= 3840; w++ {
		a, v, s := pixelRowLayout(w)
		boxes := append([]hdrBox{a}, v[:]...)
		boxes = append(boxes, s)
		for i, b := range boxes {
			if b.x < 0 || b.w < 90 || b.x+b.w > w || (i > 0 && b.x < boxes[i-1].x+boxes[i-1].w) {
				t.Fatal(w, b)
			}
		}
	}
}
func TestPixelReadoutFormat(t *testing.T) {
	for _, x := range []struct {
		v float32
		s string
	}{{0, "0.0000"}, {1, "1.0000"}, {-.5, "-0.5000"}, {2.125, "2.1250"}, {10000, "10000"}, {.000001, "1e-06"}} {
		if got := pixelValue(x.v); got != x.s {
			t.Fatal(x, got)
		}
	}
}
