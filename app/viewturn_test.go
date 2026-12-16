package main

import "testing"

func TestTurnAndWheel(t *testing.T) {
	for i := 0; i < 4; i++ {
		x, y := turnMatrix(i, 400, 300).at(420, 310)
		if i == 1 && (x != 390 || y != 320) {
			t.Fatal(x, y)
		}
		a, b := turnMatrix(-i, 400, 300).at(x, y)
		if a != 420 || b != 310 {
			t.Fatal(a, b)
		}
	}
	for _, c := range [][4]int{{0, 60, 0, 60}, {60, 60, -1, 0}, {0, -240, 2, 0}, {60, -60, 0, -60}} {
		if d, r := wheelSteps(c[0], c[1]); d != c[2] || r != c[3] {
			t.Fatal(c)
		}
	}
}

func TestPadMappings(t *testing.T) {
	for i := uintptr(0); i < 10; i++ {
		if id, ok := padCommand(0x60+i, 0); !ok || id != i {
			t.Fatal(i)
		}
	}
	if _, ok := padCommand(13, 0); ok {
		t.Fatal("main Enter must not save")
	}
	if id, ok := padCommand(13, 1<<24); !ok || id != 11 {
		t.Fatal("extended Enter")
	}
	for _, v := range []uintptr{0x6c, 0x6e} {
		if id, ok := padCommand(v, 0); !ok || id != 10 {
			t.Fatal(v)
		}
	}
}
func TestAllViewTransforms(t *testing.T) {
	for state := 0; state < 8; state++ {
		if rotateState(state, 4) != state || flipState(flipState(state, false), false) != state {
			t.Fatal(state)
		}
		w, h := turnedSize(3, 2, state)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				a, b := sourceXY(x, y, 3, 2, state)
				px, py := turnMatrix(state, 0, 0).at(float64(a)-1, float64(b)-.5)
				if px != float64(x)-float64(w-1)/2 || py != float64(y)-float64(h-1)/2 {
					t.Fatal("matrix/export mismatch", state)
				}
				ax, ay := turnMatrix(inverseState(state), 0, 0).at(px, py)
				if ax != float64(a)-1 || ay != float64(b)-.5 {
					t.Fatal("review inverse", state)
				}
				for _, vert := range []bool{false, true} {
					nx, ny := x, y
					if vert {
						ny = h - 1 - y
					} else {
						nx = w - 1 - x
					}
					fx, fy := sourceXY(nx, ny, 3, 2, flipState(state, vert))
					if fx != a || fy != b {
						t.Fatal("screen flip", state, vert)
					}
				}
			}
		}
	}
}
