package main

import "math"

// Layout in 96-DPI logical pixels. All controls are non-overlapping at the
// minimum client width. Scales are compact and separated even on wide screens.
type hdrBox struct{ x, y, w, h int }
type hdrLayout struct {
	open, channel, layer, inspect, reset, review, full, display hdrBox
	sliders                                                     [3]hdrBox
	zoom                                                        [6]hdrBox
	meta, previous, count, next, input, source, panorama, contact hdrBox
}

func makeHDRLayout(w int) hdrLayout {
	w = max(690, w)
	l := hdrLayout{}
	l.open = hdrBox{8, 4, 34, 30}
	channelW := 112
	if w >= 900 {
		channelW = 144
	}
	l.channel = hdrBox{48, 4, channelW, 30}
	displayW := 177
	if w >= 900 {
		displayW = 230
	}
	l.display = hdrBox{w - 8 - displayW, 4, displayW, 30}
	l.full = hdrBox{l.display.x - 38, 4, 34, 30}
	l.review = hdrBox{l.full.x - 90, 4, 84, 30}
	// Name the two formerly icon-only actions, including at minimum width.
	inspectW, resetW := 54, 56
	if w >= 1000 {
		inspectW, resetW = 140, 116
	}
	layerX := l.channel.x + channelW + 6
	layerW := min(190, l.review.x-8-layerX-6-inspectW-6-resetW)
	l.layer = hdrBox{layerX, 4, layerW, 30}
	x := l.layer.x + l.layer.w + 6
	l.inspect = hdrBox{x, 4, inspectW, 30}
	l.reset = hdrBox{x + inspectW + 6, 4, resetW, 30}
	// Right aligned zoom: minus, plus, Fit, Fill, 1:1, percentage.
	x = w - 8 - 253
	for i, v := range []int{32, 32, 43, 43, 43, 60} {
		l.zoom[i] = hdrBox{x, 43, v - 3, 31}
		x += v
	}
	// Three equal-width scales centered together in the area left of zoom.
	// Keep a visible gap even at the minimum width; avoid oversized scales.
	available := l.zoom[0].x - 16
	gap := max(20, min(44, available/20))
	sliderW := min(240, (available-2*gap)/3)
	groupW := 3*sliderW + 2*gap
	start := 8 + (available-groupW)/2
	for i := range l.sliders {
		l.sliders[i] = hdrBox{start + i*(sliderW+gap), 38, sliderW, 39}
	}
	inputW := 182
	if w >= 900 {
		inputW = min(310, w-590)
	}
	l.source = hdrBox{w - 98, 5, 90, 32}
	l.input = hdrBox{l.source.x - inputW - 6, 5, inputW, 32}
	l.next = hdrBox{l.input.x - 38, 5, 30, 32}
	l.count = hdrBox{l.next.x - 62, 5, 62, 32}
	l.previous = hdrBox{l.count.x - 30, 5, 30, 32}
	l.meta = hdrBox{10, 0, l.previous.x - 18, 42}
	return l
}

// Ticks have a centered neutral position, even for asymmetric gamma ranges.
func hdrSliderBounds(i int) (lo, neutral, hi int) {
	switch i {
	case 0:
		return -100, 0, 100
	case 1:
		return 10, 100, 300
	default:
		return 0, 100, 200
	}
}
func hdrSliderValue(i int, t float64) int {
	lo, m, hi := hdrSliderBounds(i)
	t = math.Max(0, math.Min(1, t))
	if t <= .5 {
		return int(math.Round(float64(lo) + 2*t*float64(m-lo)))
	}
	return int(math.Round(float64(m) + 2*(t-.5)*float64(hi-m)))
}
func hdrSliderPosition(i, v int) float64 {
	lo, m, hi := hdrSliderBounds(i)
	v = max(lo, min(hi, v))
	if v <= m {
		return .5 * float64(v-lo) / float64(m-lo)
	}
	return .5 + .5*float64(v-m)/float64(hi-m)
}
