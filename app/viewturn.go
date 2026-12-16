package main

// Row-vector affine transform shared by Direct2D and GDI.
type viewMatrix [6]float32

func turnMatrix(turn int, x, y float64) viewMatrix {
	c, s := []float64{1, 0, -1, 0}[turn&3], []float64{0, 1, 0, -1}[turn&3]
	return viewMatrix{float32(c), float32(s), float32(-s), float32(c), float32(x - c*x + s*y), float32(y - s*x - c*y)}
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
