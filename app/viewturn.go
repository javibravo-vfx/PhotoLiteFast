package main

// Row-vector affine transform shared by Direct2D and GDI.
type viewMatrix [6]float32

func turnMatrix(turn int, x, y float64) viewMatrix {
	c, s := []float64{1, 0, -1, 0}[turn&3], []float64{0, 1, 0, -1}[turn&3]
	sign := 1.
	if turn >= 4 {
		sign = -1
	}
	return viewMatrix{float32(sign * c), float32(sign * s), float32(-s), float32(c), float32(x - sign*c*x + s*y), float32(y - sign*s*x - c*y)}
}
func (m viewMatrix) at(x, y float64) (float64, float64) {
	return x*float64(m[0]) + y*float64(m[2]) + float64(m[4]), x*float64(m[1]) + y*float64(m[3]) + float64(m[5])
}
func wheelSteps(rest, delta int) (int, int) {
	if rest*delta < 0 {
		rest = 0
	}
	total := rest + delta
	return -total / 120, total % 120
}

// The low two bits are clockwise turns after a source horizontal flip (bit 2).
func rotateState(t, d int) int { return (t & 4) | ((t + d) & 3) }
func inverseState(t int) int {
	if t&4 != 0 {
		return t
	}
	return (-t) & 3
}
func flipState(t int, vertical bool) int {
	k := -t
	if vertical {
		k += 2
	}
	return ((t ^ 4) & 4) | (k & 3)
}
func padCommand(v, l uintptr) (uintptr, bool) {
	switch {
	case v >= 0x60 && v <= 0x69:
		return v - 0x60, true
	case v == 0x6e || v == 0x6c:
		return 10, true
	case v == 0x0d && l&(1<<24) != 0:
		return 11, true
	case v == 0x6b:
		return 12, true
	case v == 0x6d:
		return 13, true
	}
	return 0, false
}
