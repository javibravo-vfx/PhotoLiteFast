package main

import (
	"fmt"
	"math"
)

// Values refer to the decoded source (before the display transform).
type pixelReadout struct {
	Valid, Preview bool
	X, Y           int
	RGBA           [4]float32
}

func sampleSource(l *linearImage, x, y float64) pixelReadout {
	if l == nil || !(x >= 0 && x < 1 && y >= 0 && y < 1) || l.W <= 0 || l.H <= 0 || l.OW <= 0 || l.OH <= 0 {
		return pixelReadout{}
	}
	ix, iy := int(x*float64(l.W)), int(y*float64(l.H))
	i := (iy*l.W + ix) * 4
	if i < 0 || i+4 > len(l.Data) {
		return pixelReadout{}
	}
	p := pixelReadout{Valid: true, Preview: l.W != l.OW || l.H != l.OH, X: int(x * float64(l.OW)), Y: int(y * float64(l.OH))}
	copy(p.RGBA[:], l.Data[i:i+4])
	return p
}
func pixelValue(v float32) string {
	a := math.Abs(float64(v))
	if a >= 100 || (a > 0 && a < .0001) || math.IsNaN(a) || math.IsInf(a, 0) {
		return fmt.Sprintf("%.5g", v)
	}
	return fmt.Sprintf("%.4f", v)
}

// Inspector row has its own width; metadata/navigation stay on the next row.
func pixelRowLayout(w int) (coords hdrBox, values [4]hdrBox, status hdrBox) {
	w = max(690, w)
	coords = hdrBox{10, 0, 154, 26}
	status = hdrBox{w - 112, 0, 102, 26}
	gap := 6
	available := status.x - coords.x - coords.w - 2*gap
	cw := min(155, (available-3*gap)/4)
	start := coords.x + coords.w + gap
	for i := range values {
		values[i] = hdrBox{start + i*(cw+gap), 0, cw, 26}
	}
	return
}
