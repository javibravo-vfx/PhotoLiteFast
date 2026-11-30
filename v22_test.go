package main

import "testing"

func TestUnifiedLayout(t *testing.T) {
	for w := 690; w <= 3840; w++ {
		for _, hdr := range []bool{false, true} {
			for _, inspect := range []bool{false, true} {
				l := makeViewerLayout(w, hdr, inspect)
				top := []hdrBox{l.open, l.channel, l.inspect, l.review, l.full, l.filename}
				bottom := []hdrBox{l.meta, l.previous, l.count, l.next}
				if hdr {
					top = append(top, l.layer, l.reset, l.display)
					top = append(top, l.sliders[:]...)
					bottom = append(bottom, l.input, l.source)
				} else {
					for _, b := range l.sliders {
						if b.w != 0 {
							t.Fatal("SDR slider")
						}
					}
					if l.input.w != 0 || l.display.w != 0 || l.layer.w != 0 {
						t.Fatal("SDR color UI")
					}
				}
				if inspect {
					y := 0
					if l.pixelInline {
						y = 4
					}
					bottom = append(bottom, hdrBox{l.pixelX, y, l.pixelW, 26})
				}
				for j, g := range [][]hdrBox{top, bottom} {
					h := l.topH
					if j == 1 {
						h = l.bottomH
					}
					for i, a := range g {
						if a.x < 0 || a.y < 0 || a.w <= 0 || a.h <= 0 || a.x+a.w > w || a.y+a.h > h {
							t.Fatalf("w%d hdr%v inspect%v invalid %v", w, hdr, inspect, a)
						}
						for _, b := range g[i+1:] {
							if a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h {
								t.Fatalf("w%d hdr%v inspect%v overlap %v %v", w, hdr, inspect, a, b)
							}
						}
					}
				}
			}
		}
	}
}
func TestReviewViewport(t *testing.T) {
	for _, w := range []int{690, 720, 1120, 1920, 3840} {
		p := reviewViewport(w, 400, true)
		if p.x != 48 || p.x+p.w != w-184 || p.w < 394 {
			t.Fatal(p)
		}
		p = reviewViewport(w, 400, false)
		if p.x != 0 || p.w != w {
			t.Fatal(p)
		}
	}
}
func TestSDRInspectorAndChannels(t *testing.T) {
	// Premultiplied BGRA: straight R=1, G=.5, B=.25, A=.5.
	b := []byte{32, 64, 128, 128, 1, 2, 3, 0}
	s := sampleBGRA(b, 2, 1, 2, 1, .1, .5)
	if !s.Valid || s.RGBA[0] != 1 || s.RGBA[1] != .5 || s.RGBA[2] != .25 || s.RGBA[3] != float32(128)/255 {
		t.Fatal(s)
	}
	for k, v := range map[string]byte{"R": 255, "G": 128, "B": 64, "A": 128} {
		d := soloBGRA(b, k)
		if d[0] != v || d[1] != v || d[2] != v || d[3] != 255 || d[4] != 0 {
			t.Fatal(k, d)
		}
	}
	if b[0] != 32 || b[2] != 128 {
		t.Fatal("original modified")
	}
	if sampleBGRA(b, 2, 1, 2, 1, 1, 0).Valid {
		t.Fatal("out of range")
	}
}
