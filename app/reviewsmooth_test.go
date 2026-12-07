package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestToolMarkVariants(t *testing.T) {
	cases := map[string][3]any{
		"arrow": {"arrow", false, false}, "arrowdash": {"arrow", true, false},
		"line": {"line", false, false}, "linedash": {"line", true, false},
		"pen": {"pen", false, false}, "smooth": {"pen", false, true}, "smoothdash": {"pen", true, true},
	}
	for tool, want := range cases {
		k, d, s := toolMark(tool)
		if k != want[0] || d != want[1] || s != want[2] {
			t.Errorf("%s: got %s %v %v", tool, k, d, s)
		}
	}
}

func TestSteadyInkIgnoresJitter(t *testing.T) {
	ink := reviewPoint{0, 0}
	if _, moved := steadyInk(ink, reviewPoint{3, 4}, 6); moved {
		t.Fatal("cursor inside the string must not move the ink")
	}
	p, moved := steadyInk(ink, reviewPoint{10, 0}, 6)
	if !moved || math.Abs(p.X-4) > 1e-9 || p.Y != 0 {
		t.Fatalf("got %v %v", p, moved)
	}
}

func TestSmoothInkReducesJitterKeepsEnds(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var p []reviewPoint
	for x := 0.0; x <= 300; x += 1.5 {
		p = append(p, reviewPoint{x, 50*math.Sin(x/60) + r.Float64()*6 - 3})
	}
	q := smoothInk(p, 4, 2)
	if q[0] != p[0] || q[len(q)-1] != p[len(p)-1] {
		t.Fatal("endpoints must be preserved")
	}
	if len(q) >= len(p)/2 {
		t.Fatalf("expected simplification, got %d of %d points", len(q), len(p))
	}
	rough := func(a []reviewPoint) float64 {
		s := 0.0
		for i := 1; i < len(a)-1; i++ {
			s += math.Abs(a[i-1].Y - 2*a[i].Y + a[i+1].Y)
		}
		return s / float64(len(a))
	}
	// Compare curvature noise on dense resamples of both strokes.
	if rough(q) >= rough(p) {
		t.Fatalf("smoothed stroke is not smoother: %.3f vs %.3f", rough(q), rough(p))
	}
	for _, v := range q {
		if math.Abs(v.Y-50*math.Sin(v.X/60)) > 6 {
			t.Fatalf("smoothed stroke drifted from the drawn path at %v", v)
		}
	}
}

func TestSmoothInkShortStroke(t *testing.T) {
	p := []reviewPoint{{0, 0}, {1, 1}}
	if q := smoothInk(p, 4, 2); len(q) != 2 {
		t.Fatal("two-point stroke must be kept")
	}
}

func TestDashAndSmoothAreSaved(t *testing.T) {
	var d reviewDoc
	m := mark{Kind: "pen", Points: []reviewPoint{{1, 2}, {3, 4}}, Width: 4, Dash: true, Smooth: true}
	d.add(m)
	d.rememberSaved()
	m.Dash = false
	d.replace(0, m)
	if !d.dirty {
		t.Fatal("changing the dash flag must mark the review as modified")
	}
}

func TestFitDashEndsOnDash(t *testing.T) {
	for _, l := range []float64{37, 100, 241.5, 1000} {
		w := 4.0
		p := fitDash(l, w)
		period := float64(p[0] + p[1])
		n := (l/w - float64(p[0])) / period
		if math.Abs(n-math.Round(n)) > 1e-4 {
			t.Errorf("length %v: pattern does not end on a dash (%v periods)", l, n)
		}
		if s := float64(p[0]) / float64(reviewDashPattern[0]); s < .75 || s > 1.35 {
			t.Errorf("length %v: pattern stretched too much (%v)", l, s)
		}
	}
	if fitDash(3, 4) != reviewDashPattern {
		t.Error("very short lines keep the default pattern")
	}
}
