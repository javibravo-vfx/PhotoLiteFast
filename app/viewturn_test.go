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
